-- +goose Up
-- An upload grant either targets an existing artefact or carries the spec of the
-- artefact it creates on upload (never both, never neither).
ALTER TABLE artefacts_upload_grants
    ALTER COLUMN artefact_id DROP NOT NULL,
    ADD COLUMN create_spec JSONB,
    ADD CONSTRAINT artefacts_upload_grants_target_chk
        CHECK ((artefact_id IS NULL) <> (create_spec IS NULL));

-- +goose Down
DELETE FROM artefacts_upload_grants WHERE artefact_id IS NULL;
ALTER TABLE artefacts_upload_grants
    DROP CONSTRAINT IF EXISTS artefacts_upload_grants_target_chk,
    DROP COLUMN IF EXISTS create_spec,
    ALTER COLUMN artefact_id SET NOT NULL;
