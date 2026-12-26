-- +goose Up
-- Mentions are resolved when a comment is posted (only users who had access).
ALTER TABLE artefacts_comments ADD COLUMN mentions JSONB NOT NULL DEFAULT '[]';

CREATE TABLE artefacts_comment_reactions (
    comment_id UUID        NOT NULL REFERENCES artefacts_comments (id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL,
    emoji      TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id, user_id, emoji)
);

-- watching = false records an explicit opt-out that automatic watching never overrides.
CREATE TABLE artefacts_watchers (
    artefact_id UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    user_id     UUID        NOT NULL,
    watching    BOOLEAN     NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (artefact_id, user_id)
);
CREATE INDEX idx_artefacts_watchers_user ON artefacts_watchers (user_id);

-- webhook_state: none (no webhook), pending (batch open or waiting), sending, sent, failed.
CREATE TABLE artefacts_notifications (
    id            UUID        PRIMARY KEY,
    user_id       UUID        NOT NULL,
    artefact_id   UUID        NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL,
    actor_name    TEXT        NOT NULL DEFAULT '',
    excerpt       TEXT        NOT NULL DEFAULT '',
    comment_id    UUID,
    version       INTEGER     NOT NULL DEFAULT 0,
    count         INTEGER     NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    read_at       TIMESTAMPTZ,
    webhook_state TEXT        NOT NULL DEFAULT 'none',
    webhook_claimed_at TIMESTAMPTZ
);
CREATE INDEX idx_artefacts_notifications_inbox ON artefacts_notifications (user_id, updated_at DESC);
CREATE INDEX idx_artefacts_notifications_batch ON artefacts_notifications (user_id, artefact_id, kind, updated_at DESC) WHERE read_at IS NULL;
CREATE INDEX idx_artefacts_notifications_webhook ON artefacts_notifications (updated_at) WHERE webhook_state IN ('pending', 'sending');

CREATE TABLE artefacts_webhooks (
    user_id          UUID        PRIMARY KEY,
    url              TEXT        NOT NULL,
    last_error       TEXT        NOT NULL DEFAULT '',
    last_delivery_at TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS artefacts_webhooks;
DROP TABLE IF EXISTS artefacts_notifications;
DROP TABLE IF EXISTS artefacts_watchers;
DROP TABLE IF EXISTS artefacts_comment_reactions;
ALTER TABLE artefacts_comments DROP COLUMN IF EXISTS mentions;
