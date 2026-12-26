-- +goose Up
-- Owner-only event log of an artefact (F10). details holds small plain-text values,
-- never content, secrets or tokens. Kept 180 days by the backend purge. Never granted
-- to the renderer role.
CREATE TABLE artefacts_events (
    id          UUID        PRIMARY KEY,
    artefact_id UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    actor_id    UUID,
    actor_name  TEXT        NOT NULL DEFAULT '',
    action      TEXT        NOT NULL,
    details     JSONB       NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_artefacts_events_artefact ON artefacts_events (artefact_id, id DESC);
CREATE INDEX idx_artefacts_events_created ON artefacts_events (created_at);

-- +goose Down
DROP TABLE IF EXISTS artefacts_events;
