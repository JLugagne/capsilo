-- +goose Up
-- D3: anonymous render sessions opened by the public link password exchange. They have
-- no user, are never pinned, carry only the public roles read or contribute, and store
-- the binding of the password they were opened with (the renderer refuses them once
-- the password changes). The tab token of a signed-in session never has a binding.
ALTER TABLE identity_render_sessions ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE identity_render_sessions
    ADD COLUMN anon_binding TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT identity_render_sessions_anonymous CHECK (
        user_id IS NOT NULL
        OR (version_num = 0 AND role IN ('read', 'contribute') AND anon_binding <> '')
    );

-- +goose Down
DELETE FROM identity_render_sessions WHERE user_id IS NULL;
ALTER TABLE identity_render_sessions DROP CONSTRAINT IF EXISTS identity_render_sessions_anonymous;
ALTER TABLE identity_render_sessions DROP COLUMN IF EXISTS anon_binding;
ALTER TABLE identity_render_sessions ALTER COLUMN user_id SET NOT NULL;
