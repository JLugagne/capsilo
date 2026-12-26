-- +goose Up
-- Instance policy on public links, set by administrators only. A single row: every
-- query loading an artefact reads the mode in the same statement, so a change applies
-- at once on every replica and on both pods, without any cache. The renderer role may
-- SELECT only (id, public_access_mode), never the group list.
CREATE TABLE artefacts_instance_policy (
    id                   SMALLINT    PRIMARY KEY CHECK (id = 1),
    public_access_mode   TEXT        NOT NULL DEFAULT 'all'
                                     CHECK (public_access_mode IN ('all', 'read_only', 'off')),
    public_access_groups TEXT[]      NOT NULL DEFAULT '{}',
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO artefacts_instance_policy (id) VALUES (1);

-- Per-user storage quota overrides set by administrators (0 = unlimited). Never
-- granted to the renderer role.
CREATE TABLE artefacts_user_quotas (
    user_id    UUID        PRIMARY KEY,
    max_bytes  BIGINT      NOT NULL CHECK (max_bytes >= 0),
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS artefacts_user_quotas;
DROP TABLE IF EXISTS artefacts_instance_policy;
