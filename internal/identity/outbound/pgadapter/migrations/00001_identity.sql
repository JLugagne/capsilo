-- +goose Up
CREATE TABLE identity_users (
    id           UUID PRIMARY KEY,
    provider     TEXT        NOT NULL,
    external_sub TEXT        NOT NULL,
    email        TEXT        NOT NULL,
    display_name TEXT        NOT NULL,
    groups       TEXT[]      NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    UNIQUE (provider, external_sub)
);

CREATE INDEX idx_identity_users_email ON identity_users (LOWER(email));

CREATE TABLE identity_sessions (
    id         UUID PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    token_hash TEXT        NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_identity_sessions_expires ON identity_sessions (expires_at);

CREATE TABLE identity_pats (
    id           UUID PRIMARY KEY,
    user_id      UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    prefix       TEXT        NOT NULL,
    token_hash   TEXT        NOT NULL UNIQUE,
    scopes       TEXT[]      NOT NULL DEFAULT '{}',
    expires_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_identity_pats_user ON identity_pats (user_id);

CREATE TABLE identity_oauth_clients (
    client_id     TEXT PRIMARY KEY,
    name          TEXT        NOT NULL,
    redirect_uris TEXT[]      NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE TABLE identity_oauth_codes (
    code_hash      TEXT PRIMARY KEY,
    client_id      TEXT        NOT NULL REFERENCES identity_oauth_clients(client_id) ON DELETE CASCADE,
    user_id        UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    redirect_uri   TEXT        NOT NULL,
    code_challenge TEXT        NOT NULL,
    scopes         TEXT[]      NOT NULL DEFAULT '{}',
    expires_at     TIMESTAMPTZ NOT NULL,
    used_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL
);

CREATE TABLE identity_oauth_tokens (
    token_hash TEXT PRIMARY KEY,
    client_id  TEXT        NOT NULL REFERENCES identity_oauth_clients(client_id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    scopes     TEXT[]      NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE identity_render_tickets (
    id          UUID PRIMARY KEY,
    token_hash  TEXT        NOT NULL UNIQUE,
    user_id     UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    artefact_id TEXT        NOT NULL,
    role        TEXT        NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE identity_render_sessions (
    id             UUID PRIMARY KEY,
    user_id        UUID        NOT NULL REFERENCES identity_users(id) ON DELETE CASCADE,
    artefact_id    TEXT        NOT NULL,
    role           TEXT        NOT NULL,
    cookie_hash    TEXT        NOT NULL UNIQUE,
    tab_token_hash TEXT        NOT NULL UNIQUE,
    expires_at     TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_identity_render_sessions_artefact ON identity_render_sessions (artefact_id);

-- +goose Down
DROP TABLE IF EXISTS identity_render_sessions;
DROP TABLE IF EXISTS identity_render_tickets;
DROP TABLE IF EXISTS identity_oauth_tokens;
DROP TABLE IF EXISTS identity_oauth_codes;
DROP TABLE IF EXISTS identity_oauth_clients;
DROP TABLE IF EXISTS identity_pats;
DROP TABLE IF EXISTS identity_sessions;
DROP TABLE IF EXISTS identity_users;
