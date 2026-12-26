-- +goose Up
ALTER TABLE identity_render_tickets
    ADD COLUMN user_email        TEXT   NOT NULL DEFAULT '',
    ADD COLUMN user_display_name TEXT   NOT NULL DEFAULT '',
    ADD COLUMN user_groups       TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE identity_render_sessions
    ADD COLUMN user_email        TEXT   NOT NULL DEFAULT '',
    ADD COLUMN user_display_name TEXT   NOT NULL DEFAULT '',
    ADD COLUMN user_groups       TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE identity_render_sessions
    DROP COLUMN IF EXISTS user_groups,
    DROP COLUMN IF EXISTS user_display_name,
    DROP COLUMN IF EXISTS user_email;

ALTER TABLE identity_render_tickets
    DROP COLUMN IF EXISTS user_groups,
    DROP COLUMN IF EXISTS user_display_name,
    DROP COLUMN IF EXISTS user_email;
