-- +goose Up
-- Per-user template examples. A seed row means the automatic seeding of the user
-- happened: it is inserted with ON CONFLICT DO NOTHING and never removed, so deleting
-- the examples never brings them back automatically. artefacts_examples maps each
-- example artefact to its template; purging the artefact forgets the mapping.
-- Never granted to the renderer role.
CREATE TABLE artefacts_example_seeds (
    user_id   UUID PRIMARY KEY,
    seeded_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE artefacts_examples (
    artefact_id  UUID PRIMARY KEY REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL,
    template_key TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_artefacts_examples_user ON artefacts_examples (user_id, template_key);

-- +goose Down
DROP TABLE IF EXISTS artefacts_examples;
DROP TABLE IF EXISTS artefacts_example_seeds;
