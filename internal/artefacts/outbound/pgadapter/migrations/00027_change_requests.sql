-- +goose Up
-- Change requests are thread roots with kind = 'request'. Claims never expire: in_progress
-- lasts until an editor completes, declines or reopens the request. The renderer role has
-- no access to comments.
ALTER TABLE artefacts_comments
    ADD COLUMN kind              TEXT        NOT NULL DEFAULT 'comment',
    ADD COLUMN status            TEXT,
    ADD COLUMN assignee          TEXT,
    ADD COLUMN assignee_name     TEXT        NOT NULL DEFAULT '',
    ADD COLUMN claimed_by        UUID,
    ADD COLUMN claimed_by_name   TEXT        NOT NULL DEFAULT '',
    ADD COLUMN claimed_at        TIMESTAMPTZ,
    ADD COLUMN resolved_version  INTEGER,
    ADD COLUMN status_reason     TEXT        NOT NULL DEFAULT '';

ALTER TABLE artefacts_comments
    ADD CONSTRAINT artefacts_comments_kind_check CHECK (kind IN ('comment', 'request')),
    ADD CONSTRAINT artefacts_comments_status_check CHECK (status IS NULL OR status IN ('open', 'in_progress', 'done', 'declined')),
    ADD CONSTRAINT artefacts_comments_request_shape CHECK (
        (kind = 'request' AND status IS NOT NULL AND assignee IS NOT NULL AND parent_id IS NULL)
        OR (kind = 'comment' AND status IS NULL AND assignee IS NULL AND assignee_name = ''
            AND claimed_by IS NULL AND claimed_by_name = '' AND claimed_at IS NULL
            AND resolved_version IS NULL AND status_reason = '')
    ),
    ADD CONSTRAINT artefacts_comments_assignee_check CHECK (
        assignee IS NULL OR assignee = 'any_agent'
        OR assignee ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
    ),
    ADD CONSTRAINT artefacts_comments_claim_check CHECK (
        (claimed_by IS NULL) = (claimed_at IS NULL)
        AND (status IS DISTINCT FROM 'open' OR claimed_by IS NULL)
        AND (status IS DISTINCT FROM 'in_progress' OR claimed_by IS NOT NULL)
    ),
    ADD CONSTRAINT artefacts_comments_done_version_check CHECK (
        (status = 'done') = (resolved_version IS NOT NULL) OR status IS NULL
    ),
    ADD CONSTRAINT artefacts_comments_version_positive CHECK (resolved_version IS NULL OR resolved_version >= 1),
    ADD CONSTRAINT artefacts_comments_reason_check CHECK (
        status IS NULL OR (status = 'declined') = (status_reason <> '')
    ),
    ADD CONSTRAINT artefacts_comments_reason_length CHECK (char_length(status_reason) <= 500),
    ADD CONSTRAINT artefacts_comments_request_resolved CHECK (
        status IS NULL OR (status IN ('done', 'declined')) = resolved
    );

CREATE INDEX idx_artefacts_comments_requests ON artefacts_comments (artefact_id, created_at DESC) WHERE kind = 'request';

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_comments_requests;
ALTER TABLE artefacts_comments
    DROP CONSTRAINT IF EXISTS artefacts_comments_request_resolved,
    DROP CONSTRAINT IF EXISTS artefacts_comments_reason_length,
    DROP CONSTRAINT IF EXISTS artefacts_comments_reason_check,
    DROP CONSTRAINT IF EXISTS artefacts_comments_version_positive,
    DROP CONSTRAINT IF EXISTS artefacts_comments_done_version_check,
    DROP CONSTRAINT IF EXISTS artefacts_comments_claim_check,
    DROP CONSTRAINT IF EXISTS artefacts_comments_assignee_check,
    DROP CONSTRAINT IF EXISTS artefacts_comments_request_shape,
    DROP CONSTRAINT IF EXISTS artefacts_comments_status_check,
    DROP CONSTRAINT IF EXISTS artefacts_comments_kind_check;
ALTER TABLE artefacts_comments
    DROP COLUMN IF EXISTS status_reason,
    DROP COLUMN IF EXISTS resolved_version,
    DROP COLUMN IF EXISTS claimed_at,
    DROP COLUMN IF EXISTS claimed_by_name,
    DROP COLUMN IF EXISTS claimed_by,
    DROP COLUMN IF EXISTS assignee_name,
    DROP COLUMN IF EXISTS assignee,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS kind;
