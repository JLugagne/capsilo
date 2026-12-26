-- +goose Up
-- Template upgrades: the template each page of an artefact was created from ('' = the
-- root page) and the base later template changes are merged from: the title the files
-- were rendered with and the SHA-256 of every authored template file (base_files, path
-- relative to the page directory) with their combined revision. Never granted to the
-- renderer role; forks copy the rows, purging the artefact deletes them.
CREATE TABLE artefacts_template_origins (
    artefact_id   UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    page          TEXT        NOT NULL DEFAULT '',
    template_key  TEXT        NOT NULL,
    title_used    TEXT        NOT NULL,
    base_revision TEXT        NOT NULL,
    base_files    JSONB       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (artefact_id, page)
);

CREATE INDEX idx_artefacts_template_origins_key ON artefacts_template_origins (template_key);

-- +goose Down
DROP TABLE IF EXISTS artefacts_template_origins;
