-- 0007_api_keys: API keys for authenticating clients.
--
-- One row per issued key. The full key is shown once at issuance and never
-- stored: prefix is the public, unique lookup handle, and key_hash is the
-- HMAC-SHA256 of the secret part keyed with API_KEY_PEPPER (32 bytes). A key
-- is revoked by setting revoked_at; rows are never deleted.
--
-- ledger_app (the service role) gets SELECT only: the service can look keys
-- up to authenticate requests but cannot mint, alter or revoke them. Issuance
-- and revocation run as the owner through `ledger apikey`.
--
-- Not a ledger table: it has no append-only triggers.
-- No BEGIN/COMMIT and no schema qualification: the caller owns the
-- transaction and the search_path.

CREATE TABLE api_keys (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id  text        NOT NULL CHECK (octet_length(client_id) BETWEEN 1 AND 255),
    prefix     text        NOT NULL UNIQUE CHECK (octet_length(prefix) BETWEEN 1 AND 64),
    key_hash   bytea       NOT NULL CHECK (octet_length(key_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);

GRANT SELECT ON api_keys TO ledger_app;
