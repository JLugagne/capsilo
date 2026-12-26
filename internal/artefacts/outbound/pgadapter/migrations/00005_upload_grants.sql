-- +goose Up
-- Single-use presigned upload grants. Only the SHA-256 of the raw token is stored.
-- Backend-only: the restricted renderer role is never granted access to this table.
CREATE TABLE artefacts_upload_grants (
    token_hash  TEXT PRIMARY KEY,
    artefact_id UUID NOT NULL REFERENCES artefacts_artefacts(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL,
    mode        TEXT NOT NULL CHECK (mode IN ('patch', 'replace')),
    message     TEXT NOT NULL DEFAULT '',
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX artefacts_upload_grants_expires_idx ON artefacts_upload_grants (expires_at);

-- +goose Down
DROP TABLE IF EXISTS artefacts_upload_grants;
