-- +goose Up
-- Last replacement of a template's files (administrator "Replace files" or a gallery
-- "Update publication"); published_at keeps the first publication.
ALTER TABLE artefacts_templates ADD COLUMN updated_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE artefacts_templates DROP COLUMN IF EXISTS updated_at;
