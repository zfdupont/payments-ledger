package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrInvalidToken is wrapped by every error that means the presented bearer
// token is bad (malformed, wrong algorithm, bad signature, wrong claims).
// Any other error from TokenValidator.Validate means the issuer's keys could
// not be fetched, which is a server-side failure and not the caller's fault.
var ErrInvalidToken = errors.New("invalid bearer token")

const (
	// jwksTTL is how long fetched keys are trusted before the next lookup
	// refetches them.
	jwksTTL = time.Hour
	// jwksMinRefetch bounds how often a token naming an unknown kid can make
	// the validator hit the issuer, so garbage tokens cannot be used to flood it.
	jwksMinRefetch = time.Minute
	// clockSkew is the leeway for nbf. exp is checked strictly.
	clockSkew = 30 * time.Second
	// minRSABits is the smallest RSA modulus accepted from a JWKS.
	minRSABits = 2048
	// maxFetchBytes caps discovery and JWKS response bodies.
	maxFetchBytes = 1 << 20
	fetchTimeout  = 5 * time.Second
)

// TokenValidator validates RS256 JWT access tokens from one OIDC issuer.
// It finds the signing keys by OIDC discovery and caches the JWKS. It is safe
// for concurrent use.
type TokenValidator struct {
	issuer   string
	audience string
	client   *http.Client
	now      func() time.Time

	mu        sync.Mutex // guards the fields below; held across a fetch so requests share one refresh
	jwksURI   string
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time // last refresh attempt, successful or not
}

// NewTokenValidator returns a validator for tokens issued by issuer (the
// OAUTH_ISSUER_URL, matched exactly against the iss claim) for audience (the
// OAUTH_AUDIENCE). It does no network I/O: discovery happens on first use, so
// the service can start before the issuer is reachable.
func NewTokenValidator(issuer, audience string) (*TokenValidator, error) {
	if issuer == "" {
		return nil, errors.New("OAUTH_ISSUER_URL must not be empty")
	}
	if audience == "" {
		return nil, errors.New("OAUTH_AUDIENCE must not be empty")
	}
	return &TokenValidator{
		issuer:   issuer,
		audience: audience,
		client:   &http.Client{Timeout: fetchTimeout},
		now:      time.Now,
	}, nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidToken, fmt.Sprintf(format, args...))
}

type jwtHeader struct {
	Alg  string          `json:"alg"`
	Kid  string          `json:"kid"`
	Crit json.RawMessage `json:"crit"`
}

// audience is the aud claim, which is a string or an array of strings.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return errors.New("aud must be a string or an array of strings")
	}
	*a = many
	return nil
}

type jwtClaims struct {
	Iss string   `json:"iss"`
	Sub string   `json:"sub"`
	Aud audience `json:"aud"`
	Exp *float64 `json:"exp"`
	Nbf *float64 `json:"nbf"`
}

// Validate checks token and returns the client id, which is the token's sub
// claim. The token must be a compact JWT signed with RS256 by a key in the
// issuer's JWKS, with iss equal to the configured issuer, aud containing the
// configured audience, a future exp, an nbf not in the future (within
// clockSkew), and a sub that is a valid client id.
func (v *TokenValidator) Validate(ctx context.Context, token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", invalid("not a compact JWT")
	}
	var h jwtHeader
	if err := decodePart(parts[0], &h); err != nil {
		return "", invalid("header: %v", err)
	}
	// Pin the algorithm. Never choose it from the token beyond this check, so
	// "none" and HMAC keyed with the public key are both refused.
	if h.Alg != "RS256" {
		return "", invalid("alg %q is not RS256", h.Alg)
	}
	if len(h.Crit) > 0 {
		return "", invalid("crit header is not supported")
	}
	if h.Kid == "" {
		return "", invalid("missing kid")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", invalid("signature encoding")
	}

	key, err := v.key(ctx, h.Kid)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return "", invalid("bad signature")
	}

	var c jwtClaims
	if err := decodePart(parts[1], &c); err != nil {
		return "", invalid("claims: %v", err)
	}
	if c.Iss != v.issuer {
		return "", invalid("iss %q is not the configured issuer", c.Iss)
	}
	if !contains(c.Aud, v.audience) {
		return "", invalid("aud does not include %q", v.audience)
	}
	now := v.now()
	if c.Exp == nil || !now.Before(numericDate(*c.Exp)) {
		return "", invalid("missing or past exp")
	}
	if c.Nbf != nil && numericDate(*c.Nbf).After(now.Add(clockSkew)) {
		return "", invalid("nbf is in the future")
	}
	if err := checkClientID(c.Sub); err != nil {
		return "", invalid("sub: %v", err)
	}
	return c.Sub, nil
}

func decodePart(s string, dst any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return errors.New("not base64url")
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return errors.New("not JSON of the expected shape")
	}
	return nil
}

func numericDate(secs float64) time.Time {
	return time.Unix(0, int64(secs*float64(time.Second)))
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// key returns the cached key for kid, fetching the JWKS when the cache is
// empty or stale, and once more (at most every jwksMinRefetch) for an unknown
// kid, which is how a rotated key gets picked up.
func (v *TokenValidator) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	if v.keys == nil || now.Sub(v.fetchedAt) >= jwksTTL {
		if err := v.refresh(ctx, now); err != nil && v.keys == nil {
			return nil, err
		}
	}
	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	if now.Sub(v.fetchedAt) >= jwksMinRefetch {
		if err := v.refresh(ctx, now); err != nil {
			return nil, err
		}
		if k, ok := v.keys[kid]; ok {
			return k, nil
		}
	}
	return nil, invalid("unknown kid %q", kid)
}

type discoveryDoc struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// refresh discovers the JWKS URI if needed and replaces the cached keys. The
// caller holds v.mu. fetchedAt is set even on failure so a down issuer is
// retried at most every jwksMinRefetch instead of on every request.
func (v *TokenValidator) refresh(ctx context.Context, now time.Time) error {
	v.fetchedAt = now
	if v.jwksURI == "" {
		var doc discoveryDoc
		if err := v.getJSON(ctx, strings.TrimSuffix(v.issuer, "/")+"/.well-known/openid-configuration", &doc); err != nil {
			return fmt.Errorf("oidc discovery: %w", err)
		}
		if doc.Issuer != v.issuer {
			return fmt.Errorf("oidc discovery: issuer %q does not match configured issuer", doc.Issuer)
		}
		if doc.JWKSURI == "" {
			return errors.New("oidc discovery: no jwks_uri")
		}
		v.jwksURI = doc.JWKSURI
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := v.getJSON(ctx, v.jwksURI, &set); err != nil {
		return fmt.Errorf("fetch jwks: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if pub := k.rsaKey(); pub != nil {
			keys[k.Kid] = pub
		}
	}
	v.keys = keys
	return nil
}

// rsaKey returns the key as an RSA public key, or nil when it is not a usable
// RS256 signature key.
func (k jwk) rsaKey() *rsa.PublicKey {
	if k.Kty != "RSA" || k.Kid == "" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256") {
		return nil
	}
	n, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil
	}
	e, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil
	}
	mod, exp := new(big.Int).SetBytes(n), new(big.Int).SetBytes(e)
	if mod.BitLen() < minRSABits || !exp.IsInt64() || exp.Int64() < 3 || exp.Int64() > 1<<31-1 {
		return nil
	}
	return &rsa.PublicKey{N: mod, E: int(exp.Int64())}
}

func (v *TokenValidator) getJSON(ctx context.Context, url string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxFetchBytes)).Decode(dst)
}
