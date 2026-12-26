-- +goose Up
CREATE TABLE artefacts_templates (
    key          TEXT PRIMARY KEY,
    label        TEXT        NOT NULL,
    description  TEXT        NOT NULL DEFAULT '',
    badge        TEXT        NOT NULL DEFAULT '',
    placeholder  TEXT        NOT NULL DEFAULT '',
    kind         TEXT        NOT NULL CHECK (kind IN ('code', 'document', 'presentation')),
    entry_file   TEXT        NOT NULL,
    db_enabled   BOOLEAN     NOT NULL DEFAULT FALSE,
    sort_order   INTEGER     NOT NULL DEFAULT 1000,
    created_by   UUID        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL
);

CREATE TABLE artefacts_template_files (
    template_key TEXT  NOT NULL REFERENCES artefacts_templates (key) ON DELETE CASCADE,
    path         TEXT  NOT NULL,
    mime_type    TEXT  NOT NULL,
    content      BYTEA NOT NULL,
    PRIMARY KEY (template_key, path)
);

-- Admin enable/disable switch of any template, built-in or custom (absent = enabled).
CREATE TABLE artefacts_template_state (
    key        TEXT PRIMARY KEY,
    enabled    BOOLEAN     NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS artefacts_template_state;
DROP TABLE IF EXISTS artefacts_template_files;
DROP TABLE IF EXISTS artefacts_templates;
