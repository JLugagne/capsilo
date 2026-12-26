-- +goose Up
-- The role a signed-in user holds on an artefact WITHOUT public access ('none' included),
-- recorded on render tickets and sessions. A session whose role is above it only holds
-- that role through the public link: the renderer re-checks the link (level, expiry,
-- password) on every use and falls back to own_role once it no longer admits the user.
-- '' means not recorded (preview tickets, sessions opened before this migration).
ALTER TABLE identity_render_tickets
    ADD COLUMN own_role TEXT NOT NULL DEFAULT ''
        CONSTRAINT identity_render_tickets_own_role CHECK (own_role IN ('', 'none', 'read', 'contribute', 'editor', 'owner'));

ALTER TABLE identity_render_sessions
    ADD COLUMN own_role TEXT NOT NULL DEFAULT ''
        CONSTRAINT identity_render_sessions_own_role CHECK (own_role IN ('', 'none', 'read', 'contribute', 'editor', 'owner'));

-- +goose Down
ALTER TABLE identity_render_sessions DROP COLUMN IF EXISTS own_role;
ALTER TABLE identity_render_tickets DROP COLUMN IF EXISTS own_role;
