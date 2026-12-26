-- +goose Up
CREATE TABLE admin_audit (
    id         UUID PRIMARY KEY,
    actor_id   UUID        NOT NULL,
    actor_name TEXT        NOT NULL,
    action     TEXT        NOT NULL,
    target     TEXT        NOT NULL,
    details    JSONB       NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_admin_audit_created ON admin_audit (created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS admin_audit;
