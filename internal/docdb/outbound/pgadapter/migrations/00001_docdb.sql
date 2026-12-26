-- +goose Up
CREATE TABLE docdb_schemas (
    artefact_id        TEXT PRIMARY KEY,
    schema_name        TEXT        NOT NULL UNIQUE,
    role_name          TEXT        NOT NULL UNIQUE,
    encrypted_password TEXT        NOT NULL,
    max_size_bytes     BIGINT      NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS docdb_schemas;
