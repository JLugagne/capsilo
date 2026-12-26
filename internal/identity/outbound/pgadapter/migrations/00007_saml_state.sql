-- +goose Up
CREATE TABLE identity_saml_requests (
    relay_token_hash TEXT PRIMARY KEY,
    request_id       TEXT NOT NULL,
    next_url         TEXT NOT NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_identity_saml_requests_expires_at ON identity_saml_requests (expires_at);

CREATE TABLE identity_saml_replays (
    assertion_id TEXT PRIMARY KEY,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_identity_saml_replays_expires_at ON identity_saml_replays (expires_at);

-- +goose Down
DROP TABLE IF EXISTS identity_saml_replays;
DROP TABLE IF EXISTS identity_saml_requests;
