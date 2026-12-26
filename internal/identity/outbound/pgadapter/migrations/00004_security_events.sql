-- +goose Up
-- A user's own security activity (F10): token creation and revocation, sign-ins and
-- MCP client authorizations. details holds small plain-text values: never IP addresses,
-- secrets or tokens. Kept 180 days by the backend purge. Never granted to the renderer role.
CREATE TABLE identity_security_events (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES identity_users (id) ON DELETE CASCADE,
    action     TEXT        NOT NULL,
    details    JSONB       NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_identity_security_events_user ON identity_security_events (user_id, id DESC);
CREATE INDEX idx_identity_security_events_created ON identity_security_events (created_at);

-- +goose Down
DROP TABLE IF EXISTS identity_security_events;
