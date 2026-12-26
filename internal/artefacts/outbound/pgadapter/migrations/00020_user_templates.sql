-- +goose Up
-- D5: artefact owners publish a snapshot of an artefact as a template for the whole
-- organisation or for one of their groups. Existing rows are administrator templates.
-- source_artefact_id is never exposed to administrators; purging the source artefact
-- deletes its templates. Still never granted to the renderer role.
ALTER TABLE artefacts_templates
    ADD COLUMN scope              TEXT NOT NULL DEFAULT 'admin',
    ADD COLUMN group_name         TEXT,
    ADD COLUMN owner_id           UUID,
    ADD COLUMN published_at       TIMESTAMPTZ,
    ADD COLUMN source_artefact_id UUID REFERENCES artefacts_artefacts (id) ON DELETE CASCADE;

ALTER TABLE artefacts_templates ADD CONSTRAINT artefacts_templates_scope CHECK (scope IN ('admin', 'org', 'group'));
ALTER TABLE artefacts_templates ADD CONSTRAINT artefacts_templates_group CHECK (
    (scope = 'group') = (group_name IS NOT NULL AND group_name <> '')
);
ALTER TABLE artefacts_templates ADD CONSTRAINT artefacts_templates_publication CHECK (
    (scope = 'admin' AND owner_id IS NULL AND published_at IS NULL AND source_artefact_id IS NULL)
    OR (scope <> 'admin' AND owner_id IS NOT NULL AND published_at IS NOT NULL AND source_artefact_id IS NOT NULL
        AND key LIKE 'u-%')
);

CREATE INDEX idx_artefacts_templates_source ON artefacts_templates (source_artefact_id) WHERE source_artefact_id IS NOT NULL;
CREATE INDEX idx_artefacts_templates_owner ON artefacts_templates (owner_id) WHERE owner_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_templates_owner;
DROP INDEX IF EXISTS idx_artefacts_templates_source;
DELETE FROM artefacts_templates WHERE scope <> 'admin';
ALTER TABLE artefacts_templates DROP CONSTRAINT IF EXISTS artefacts_templates_publication;
ALTER TABLE artefacts_templates DROP CONSTRAINT IF EXISTS artefacts_templates_group;
ALTER TABLE artefacts_templates DROP CONSTRAINT IF EXISTS artefacts_templates_scope;
ALTER TABLE artefacts_templates
    DROP COLUMN IF EXISTS source_artefact_id,
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS owner_id,
    DROP COLUMN IF EXISTS group_name,
    DROP COLUMN IF EXISTS scope;
