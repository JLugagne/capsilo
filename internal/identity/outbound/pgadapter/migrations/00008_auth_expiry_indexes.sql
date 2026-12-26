-- +goose Up
CREATE INDEX IF NOT EXISTS identity_oauth_codes_expires_idx ON identity_oauth_codes (expires_at);
CREATE INDEX IF NOT EXISTS identity_oauth_tokens_expires_idx ON identity_oauth_tokens (expires_at);
CREATE INDEX IF NOT EXISTS identity_render_tickets_expires_idx ON identity_render_tickets (expires_at);
CREATE INDEX IF NOT EXISTS identity_render_sessions_expires_idx ON identity_render_sessions (expires_at);

-- +goose Down
DROP INDEX IF EXISTS identity_render_sessions_expires_idx;
DROP INDEX IF EXISTS identity_render_tickets_expires_idx;
DROP INDEX IF EXISTS identity_oauth_tokens_expires_idx;
DROP INDEX IF EXISTS identity_oauth_codes_expires_idx;
