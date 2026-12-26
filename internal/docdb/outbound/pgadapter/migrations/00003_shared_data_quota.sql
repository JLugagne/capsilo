-- +goose Up
-- The artefact data quota (docdb_schemas.max_size_bytes / <schema>._quota) covers the
-- DocumentDB AND the artefact's visitor files. Document writes and visitor uploads of one
-- artefact serialise on the same transaction advisory lock ('oa_data_quota:' || id), so
-- concurrent writes never overshoot the quota together. Visitor file bytes come from
-- public.artefacts_visitor_files_bytes(text) (artefacts context) when it exists.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.docdb_enforce_quota() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    v_artefact TEXT;
    v_max      BIGINT;
    v_current  BIGINT;
    v_files    BIGINT := 0;
    v_delta    BIGINT;
BEGIN
    SELECT artefact_id INTO v_artefact FROM public.docdb_schemas WHERE schema_name = TG_TABLE_SCHEMA;
    IF v_artefact IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended('oa_data_quota:' || v_artefact, 0));
        IF to_regprocedure('public.artefacts_visitor_files_bytes(text)') IS NOT NULL THEN
            EXECUTE 'SELECT public.artefacts_visitor_files_bytes($1)' INTO v_files USING v_artefact;
        END IF;
    END IF;
    EXECUTE format('SELECT max_bytes FROM %I._quota WHERE id = 1', TG_TABLE_SCHEMA) INTO v_max;
    v_current := COALESCE(pg_total_relation_size(format('%I.documents', TG_TABLE_SCHEMA)::regclass), 0);
    IF TG_OP = 'INSERT' THEN
        v_delta := octet_length(NEW.data::text) + octet_length(NEW.collection) + octet_length(NEW.id);
    ELSE
        v_delta := GREATEST(0, octet_length(NEW.data::text) - octet_length(OLD.data::text));
    END IF;
    IF v_current + COALESCE(v_files, 0) + v_delta > v_max THEN
        RAISE EXCEPTION 'QUOTA_EXCEEDED' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.docdb_enforce_quota() FROM PUBLIC;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.docdb_used_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    v_schema TEXT;
BEGIN
    SELECT schema_name INTO v_schema FROM public.docdb_schemas WHERE artefact_id = p_artefact;
    IF v_schema IS NULL OR to_regclass(format('%I.documents', v_schema)) IS NULL THEN
        RETURN 0;
    END IF;
    RETURN COALESCE(pg_total_relation_size(format('%I.documents', v_schema)::regclass), 0);
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.docdb_used_bytes(TEXT) FROM PUBLIC;

-- +goose StatementBegin
DO $$
DECLARE
    s TEXT;
BEGIN
    FOR s IN SELECT schema_name FROM docdb_schemas LOOP
        IF to_regclass(format('%I.documents', s)) IS NOT NULL THEN
            EXECUTE format('DROP TRIGGER IF EXISTS trg_enforce_quota ON %I.documents', s);
            EXECUTE format('CREATE TRIGGER trg_enforce_quota BEFORE INSERT OR UPDATE ON %I.documents FOR EACH ROW EXECUTE FUNCTION public.docdb_enforce_quota()', s);
            EXECUTE format('DROP FUNCTION IF EXISTS %I.enforce_quota()', s);
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    s TEXT;
BEGIN
    FOR s IN SELECT schema_name FROM docdb_schemas LOOP
        IF to_regclass(format('%I.documents', s)) IS NOT NULL THEN
            EXECUTE format('DROP TRIGGER IF EXISTS trg_enforce_quota ON %I.documents', s);
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS public.docdb_used_bytes(TEXT);
DROP FUNCTION IF EXISTS public.docdb_enforce_quota();
