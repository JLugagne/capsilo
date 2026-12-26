-- +goose Up
-- A render ticket or session bound to a pinned artefact version (F11, /a/<id>?v=<n>).
-- 0 means the current version. Pinned tickets and sessions are always role read.
ALTER TABLE identity_render_tickets
    ADD COLUMN version_num INTEGER NOT NULL DEFAULT 0
        CONSTRAINT identity_render_tickets_pinned_read CHECK (version_num >= 0 AND (version_num = 0 OR role = 'read'));

ALTER TABLE identity_render_sessions
    ADD COLUMN version_num INTEGER NOT NULL DEFAULT 0
        CONSTRAINT identity_render_sessions_pinned_read CHECK (version_num >= 0 AND (version_num = 0 OR role = 'read'));

-- +goose Down
ALTER TABLE identity_render_sessions DROP COLUMN IF EXISTS version_num;
ALTER TABLE identity_render_tickets DROP COLUMN IF EXISTS version_num;
