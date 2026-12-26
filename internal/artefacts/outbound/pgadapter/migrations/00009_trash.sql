-- +goose Up
-- Soft delete: trashed artefacts are invisible everywhere until restored or purged.
ALTER TABLE artefacts_artefacts ADD COLUMN deleted_at TIMESTAMPTZ;
CREATE INDEX idx_artefacts_artefacts_trash ON artefacts_artefacts (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_artefacts_trash;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS deleted_at;
