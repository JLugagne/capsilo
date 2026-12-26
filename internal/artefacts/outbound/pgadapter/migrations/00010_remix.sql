-- +goose Up
-- Forks: owners opt readers into copying the source; forks remember where they came from.
ALTER TABLE artefacts_artefacts ADD COLUMN allow_remix BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE artefacts_artefacts ADD COLUMN forked_from UUID REFERENCES artefacts_artefacts (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS forked_from;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS allow_remix;
