-- +goose Up
-- One level of replies: a reply points at its thread root; deleting the root deletes the thread.
ALTER TABLE artefacts_comments ADD COLUMN parent_id UUID REFERENCES artefacts_comments (id) ON DELETE CASCADE;
CREATE INDEX idx_artefacts_comments_parent ON artefacts_comments (parent_id) WHERE parent_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_comments_parent;
ALTER TABLE artefacts_comments DROP COLUMN IF EXISTS parent_id;
