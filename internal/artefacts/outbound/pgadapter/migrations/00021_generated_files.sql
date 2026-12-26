-- +goose Up
-- P1: files derived by the publish-time TSX/JSX/TS build record their source path.
-- NULL marks an authored file. The renderer role already reads this table.
ALTER TABLE artefacts_version_files ADD COLUMN generated_from TEXT;

-- +goose Down
ALTER TABLE artefacts_version_files DROP COLUMN IF EXISTS generated_from;
