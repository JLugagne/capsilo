-- +goose Up
-- Content-addressed file storage: every distinct file content is stored once,
-- keyed by its SHA-256, and versions only reference it.
CREATE TABLE artefacts_blobs (
    sha256     TEXT   PRIMARY KEY,
    content    BYTEA  NOT NULL,
    size_bytes BIGINT NOT NULL
);

INSERT INTO artefacts_blobs (sha256, content, size_bytes)
SELECT DISTINCT ON (sha256) sha256, content, size_bytes
FROM artefacts_version_files
ORDER BY sha256;

ALTER TABLE artefacts_version_files
    DROP COLUMN content,
    ADD CONSTRAINT artefacts_version_files_blob_fk
        FOREIGN KEY (sha256) REFERENCES artefacts_blobs (sha256);

CREATE INDEX idx_artefacts_version_files_sha256 ON artefacts_version_files (sha256);

-- +goose Down
ALTER TABLE artefacts_version_files
    DROP CONSTRAINT IF EXISTS artefacts_version_files_blob_fk,
    ADD COLUMN content BYTEA;
UPDATE artefacts_version_files f SET content = b.content FROM artefacts_blobs b WHERE b.sha256 = f.sha256;
ALTER TABLE artefacts_version_files ALTER COLUMN content SET NOT NULL;
DROP INDEX IF EXISTS idx_artefacts_version_files_sha256;
DROP TABLE IF EXISTS artefacts_blobs;
