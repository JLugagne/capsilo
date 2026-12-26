-- +goose Up
-- Visitor uploads: a per-artefact switch (off by default, toggled by editors and owners)
-- and per-bucket access rules (same policies as the DocumentDB collection rules).
ALTER TABLE artefacts_artefacts
    ADD COLUMN uploads_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN file_rules      JSONB   NOT NULL DEFAULT '{}'::jsonb;

-- Files uploaded by signed-in visitors through the Host Shell. name is a sanitized
-- display name that is never used in a path; content_type is the server's verdict on
-- the bytes. Deleted with the artefact on purge. The renderer role may only SELECT,
-- INSERT and DELETE rows (never UPDATE); the backend role keeps full access.
CREATE TABLE artefacts_visitor_files (
    id              UUID        PRIMARY KEY,
    artefact_id     UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    page            TEXT        NOT NULL DEFAULT '',
    bucket          TEXT        NOT NULL CHECK (bucket ~ '^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$'),
    created_by      UUID        NOT NULL,
    created_by_name TEXT        NOT NULL DEFAULT '' CHECK (char_length(created_by_name) <= 121),
    name            TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 255),
    content_type    TEXT        NOT NULL CHECK (content_type IN (
        'image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/avif', 'application/pdf',
        'audio/mpeg', 'audio/ogg', 'audio/wav', 'audio/webm', 'audio/mp4',
        'video/mp4', 'video/webm', 'video/ogg',
        'text/plain; charset=utf-8', 'text/csv; charset=utf-8', 'application/json')),
    size_bytes      BIGINT      NOT NULL CHECK (size_bytes > 0),
    sha256          TEXT        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    bytes           BYTEA       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (octet_length(bytes) = size_bytes)
);
CREATE INDEX idx_artefacts_visitor_files_bucket ON artefacts_visitor_files (artefact_id, bucket, created_at DESC, id);
CREATE INDEX idx_artefacts_visitor_files_author ON artefacts_visitor_files (artefact_id, bucket, created_by);

-- +goose Down
DROP TABLE IF EXISTS artefacts_visitor_files;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS file_rules, DROP COLUMN IF EXISTS uploads_enabled;
