-- +goose Up
-- D4: vanity slug resolving to an artefact (/a/<slug> in the SPA). Unique among live
-- artefacts and always cleared when an artefact is trashed. The shape is re-checked
-- here as defence in depth (the domain also rejects UUID-shaped and reserved slugs).
ALTER TABLE artefacts_artefacts ADD COLUMN slug TEXT;
ALTER TABLE artefacts_artefacts ADD CONSTRAINT artefacts_artefacts_slug_shape CHECK (
    slug IS NULL OR (char_length(slug) BETWEEN 3 AND 64 AND slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$')
);
ALTER TABLE artefacts_artefacts ADD CONSTRAINT artefacts_artefacts_slug_live CHECK (
    slug IS NULL OR deleted_at IS NULL
);
CREATE UNIQUE INDEX idx_artefacts_artefacts_slug ON artefacts_artefacts (slug) WHERE slug IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_artefacts_slug;
ALTER TABLE artefacts_artefacts DROP CONSTRAINT IF EXISTS artefacts_artefacts_slug_live;
ALTER TABLE artefacts_artefacts DROP CONSTRAINT IF EXISTS artefacts_artefacts_slug_shape;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS slug;
