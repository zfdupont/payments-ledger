package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrKeyNotFound is returned by Revoke when no key has the given prefix.
var ErrKeyNotFound = errors.New("api key not found")

// maxClientIDBytes matches the api_keys.client_id check.
const maxClientIDBytes = 255

// Admin is the connection the issuance operations run on. *pgx.Conn and
// *pgxpool.Pool satisfy it. It must connect as the owner role: the service
// role can only read api_keys.
type Admin interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// IssuedKey is a newly created key. Full is the only copy of the secret.
type IssuedKey struct {
	ClientID string
	Prefix   string
	Full     string
}

// KeyInfo describes a stored key. It carries no secret and no hash.
type KeyInfo struct {
	ClientID  string
	Prefix    string
	CreatedAt time.Time
	RevokedAt *time.Time
}

// checkClientID enforces the one client-id namespace shared by API keys (the
// id given to Create) and bearer tokens (the sub claim).
func checkClientID(clientID string) error {
	if clientID == "" || len(clientID) > maxClientIDBytes {
		return fmt.Errorf("client id must be 1 to %d bytes", maxClientIDBytes)
	}
	for _, r := range clientID {
		if unicode.IsControl(r) {
			return errors.New("client id must not contain control characters")
		}
	}
	return nil
}

// Create issues a key for clientID and stores its prefix and peppered hash.
func Create(ctx context.Context, db Admin, pepper []byte, clientID string) (IssuedKey, error) {
	if err := checkClientID(clientID); err != nil {
		return IssuedKey{}, err
	}
	// A prefix collision is astronomically unlikely (64 random bits); retry
	// a few times anyway so it can never surface as a failed issuance.
	for range 3 {
		full, prefix, hash, err := newKey(pepper)
		if err != nil {
			return IssuedKey{}, err
		}
		_, err = db.Exec(ctx,
			"INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ($1, $2, $3)",
			clientID, prefix, hash)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			continue
		}
		if err != nil {
			return IssuedKey{}, fmt.Errorf("store api key: %w", err)
		}
		return IssuedKey{ClientID: clientID, Prefix: prefix, Full: full}, nil
	}
	return IssuedKey{}, errors.New("store api key: could not find an unused prefix")
}

// Revoke marks the key with prefix revoked. Revoking a revoked key is a
// no-op that keeps the original revoked_at. It returns ErrKeyNotFound when no
// key has that prefix.
func Revoke(ctx context.Context, db Admin, prefix string) error {
	tag, err := db.Exec(ctx,
		"UPDATE api_keys SET revoked_at = coalesce(revoked_at, now()) WHERE prefix = $1", prefix)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrKeyNotFound
	}
	return nil
}

// List returns every key, oldest first. It never reads key_hash.
func List(ctx context.Context, db Admin) ([]KeyInfo, error) {
	rows, err := db.Query(ctx, "SELECT client_id, prefix, created_at, revoked_at FROM api_keys ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()
	var keys []KeyInfo
	for rows.Next() {
		var k KeyInfo
		if err := rows.Scan(&k.ClientID, &k.Prefix, &k.CreatedAt, &k.RevokedAt); err != nil {
			return nil, fmt.Errorf("list api keys: %w", err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	return keys, nil
}
