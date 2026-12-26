-- +goose Up
-- Optional human-readable name of a version (F11). Validated by the application
-- (NormalizeVersionLabel); the CHECK is a last line of defence.
ALTER TABLE artefacts_versions
    ADD COLUMN label TEXT NOT NULL DEFAULT ''
        CONSTRAINT artefacts_versions_label_len CHECK (char_length(label) <= 80);

-- +goose Down
ALTER TABLE artefacts_versions DROP COLUMN IF EXISTS label;
