-- +goose Up
-- Shared CRDT documents (Yjs): opaque update logs compacted by clients into snapshots.
CREATE TABLE artefacts_crdt_docs (
    artefact_id    UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    name           TEXT        NOT NULL,
    snapshot       BYTEA,
    snapshot_bytes BIGINT      NOT NULL DEFAULT 0,
    snapshot_seq   BIGINT      NOT NULL DEFAULT 0,
    head_seq       BIGINT      NOT NULL DEFAULT 0,
    log_count      INTEGER     NOT NULL DEFAULT 0,
    log_bytes      BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (artefact_id, name)
);

CREATE TABLE artefacts_crdt_updates (
    artefact_id UUID   NOT NULL,
    name        TEXT   NOT NULL,
    seq         BIGINT NOT NULL,
    data        BYTEA  NOT NULL,
    PRIMARY KEY (artefact_id, name, seq),
    FOREIGN KEY (artefact_id, name) REFERENCES artefacts_crdt_docs (artefact_id, name) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE IF EXISTS artefacts_crdt_updates;
DROP TABLE IF EXISTS artefacts_crdt_docs;
