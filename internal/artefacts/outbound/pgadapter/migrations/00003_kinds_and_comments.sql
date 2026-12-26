-- +goose Up
ALTER TABLE artefacts_artefacts
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'code'
        CHECK (kind IN ('code', 'document', 'presentation'));

CREATE TABLE artefacts_comments (
    id           UUID        PRIMARY KEY,
    artefact_id  UUID        NOT NULL REFERENCES artefacts_artefacts(id) ON DELETE CASCADE,
    author_id    UUID        NOT NULL,
    author_email TEXT        NOT NULL,
    author_name  TEXT        NOT NULL,
    body         TEXT        NOT NULL,
    anchor       TEXT        NOT NULL DEFAULT '',
    resolved     BOOLEAN     NOT NULL DEFAULT FALSE,
    resolved_by  UUID,
    resolved_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_artefacts_comments_artefact ON artefacts_comments (artefact_id, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS artefacts_comments;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS kind;
