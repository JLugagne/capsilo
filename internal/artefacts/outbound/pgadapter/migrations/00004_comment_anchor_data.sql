-- +goose Up
ALTER TABLE artefacts_comments
    ADD COLUMN anchor_data JSONB;

-- +goose Down
ALTER TABLE artefacts_comments
    DROP COLUMN IF EXISTS anchor_data;
