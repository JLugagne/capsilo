-- +goose Up
ALTER TABLE artefacts_artefacts
    ADD COLUMN public_access TEXT NOT NULL DEFAULT 'none'
        CHECK (public_access IN ('none', 'read', 'contribute')),
    ADD COLUMN org_access TEXT NOT NULL DEFAULT 'none'
        CHECK (org_access IN ('none', 'read', 'contribute'));

CREATE INDEX idx_artefacts_artefacts_owner_public
    ON artefacts_artefacts (owner_id)
    WHERE public_access <> 'none' OR org_access <> 'none';

-- +goose Down
DROP INDEX IF EXISTS idx_artefacts_artefacts_owner_public;
ALTER TABLE artefacts_artefacts
    DROP COLUMN IF EXISTS org_access,
    DROP COLUMN IF EXISTS public_access;
