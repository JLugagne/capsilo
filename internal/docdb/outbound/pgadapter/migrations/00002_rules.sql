-- +goose Up
-- Per-collection access rules and document authorship (created_by) for every
-- already provisioned artefact schema.
ALTER TABLE docdb_schemas ADD COLUMN rules JSONB NOT NULL DEFAULT '{}'::jsonb;

-- +goose StatementBegin
DO $$
DECLARE
    s TEXT;
BEGIN
    FOR s IN SELECT schema_name FROM docdb_schemas LOOP
        EXECUTE format('ALTER TABLE %I.documents ADD COLUMN IF NOT EXISTS created_by TEXT NOT NULL DEFAULT ''''', s);
        EXECUTE format('CREATE INDEX IF NOT EXISTS idx_documents_created_by ON %I.documents (collection, created_by)', s);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE docdb_schemas DROP COLUMN IF EXISTS rules;
