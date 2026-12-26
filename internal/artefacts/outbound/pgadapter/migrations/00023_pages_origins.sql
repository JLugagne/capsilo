-- +goose Up
-- Multi-page artefacts: the page manifest of a version (NULL: one implicit root page).
-- The renderer role already reads artefacts_versions and needs it to resolve pages.
ALTER TABLE artefacts_versions ADD COLUMN pages JSONB;

-- Comments are bound to a page slug ('' = the root or first page).
ALTER TABLE artefacts_comments ADD COLUMN page TEXT NOT NULL DEFAULT '';

-- Origins name repositories, branches and local paths declared by agents: they are only
-- ever shown to owners and editors and are NEVER granted to the renderer role.
CREATE TABLE artefacts_origins (
    artefact_id UUID PRIMARY KEY REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    project     TEXT        NOT NULL DEFAULT '',
    origin      JSONB       NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_artefacts_origins_project ON artefacts_origins (project) WHERE project <> '';

CREATE TABLE artefacts_version_origins (
    version_id  UUID PRIMARY KEY REFERENCES artefacts_versions (id) ON DELETE CASCADE,
    artefact_id UUID  NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    origin      JSONB NOT NULL
);

CREATE INDEX idx_artefacts_version_origins_artefact ON artefacts_version_origins (artefact_id);

-- +goose Down
DROP TABLE IF EXISTS artefacts_version_origins;
DROP TABLE IF EXISTS artefacts_origins;
ALTER TABLE artefacts_comments DROP COLUMN IF EXISTS page;
ALTER TABLE artefacts_versions DROP COLUMN IF EXISTS pages;
