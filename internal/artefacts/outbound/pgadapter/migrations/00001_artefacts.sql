-- +goose Up
CREATE TABLE artefacts_folders (
    id         UUID PRIMARY KEY,
    owner_id   UUID        NOT NULL,
    parent_id  UUID        REFERENCES artefacts_folders(id) ON DELETE SET NULL,
    name       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_artefacts_folders_owner ON artefacts_folders (owner_id);

CREATE TABLE artefacts_artefacts (
    id                UUID PRIMARY KEY,
    owner_id          UUID        NOT NULL,
    folder_id         UUID        REFERENCES artefacts_folders(id) ON DELETE SET NULL,
    title             TEXT        NOT NULL,
    description       TEXT        NOT NULL DEFAULT '',
    entry_file        TEXT        NOT NULL DEFAULT 'index.html',
    current_version   INT         NOT NULL DEFAULT 1,
    db_enabled        BOOLEAN     NOT NULL DEFAULT FALSE,
    db_max_size_bytes BIGINT      NOT NULL DEFAULT 0,
    lock_version      INT         NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_artefacts_artefacts_owner ON artefacts_artefacts (owner_id, folder_id);

CREATE TABLE artefacts_versions (
    id               UUID PRIMARY KEY,
    artefact_id      UUID        NOT NULL REFERENCES artefacts_artefacts(id) ON DELETE CASCADE,
    version_num      INT         NOT NULL,
    message          TEXT        NOT NULL DEFAULT '',
    created_by       UUID        NOT NULL,
    total_size_bytes BIGINT      NOT NULL,
    file_count       INT         NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (artefact_id, version_num)
);

CREATE TABLE artefacts_version_files (
    version_id UUID   NOT NULL REFERENCES artefacts_versions(id) ON DELETE CASCADE,
    path       TEXT   NOT NULL,
    mime_type  TEXT   NOT NULL,
    content    BYTEA  NOT NULL,
    size_bytes BIGINT NOT NULL,
    sha256     TEXT   NOT NULL,
    PRIMARY KEY (version_id, path)
);

CREATE TABLE artefacts_shares (
    id              UUID PRIMARY KEY,
    artefact_id     UUID        NOT NULL REFERENCES artefacts_artefacts(id) ON DELETE CASCADE,
    principal_type  TEXT        NOT NULL,
    principal_id    TEXT        NOT NULL,
    principal_label TEXT        NOT NULL,
    role            TEXT        NOT NULL,
    created_by      UUID        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL,
    UNIQUE (artefact_id, principal_type, principal_id)
);

CREATE INDEX idx_artefacts_shares_principal ON artefacts_shares (principal_type, principal_id);

-- +goose Down
DROP TABLE IF EXISTS artefacts_shares;
DROP TABLE IF EXISTS artefacts_version_files;
DROP TABLE IF EXISTS artefacts_versions;
DROP TABLE IF EXISTS artefacts_artefacts;
DROP TABLE IF EXISTS artefacts_folders;
