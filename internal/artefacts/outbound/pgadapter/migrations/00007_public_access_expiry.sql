-- +goose Up
-- Anonymous access can expire (public contribute always does: 24h by default).
-- Expired public access is treated as 'none' everywhere it is enforced.
ALTER TABLE artefacts_artefacts
    ADD COLUMN public_access_expires_at TIMESTAMPTZ;

-- Existing public contribute grants predate the explicit-confirmation guardrail:
-- give them the default 24h lifetime from now instead of leaving them open forever.
UPDATE artefacts_artefacts
   SET public_access_expires_at = now() + interval '24 hours'
 WHERE public_access = 'contribute';

-- +goose Down
ALTER TABLE artefacts_artefacts
    DROP COLUMN IF EXISTS public_access_expires_at;
