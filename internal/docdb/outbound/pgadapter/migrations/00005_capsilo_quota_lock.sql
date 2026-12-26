-- +goose Up
-- Rename the shared artefact data quota transaction advisory lock from
-- 'oa_data_quota:' to 'capsilo_data_quota:', matching internal/artefacts/outbound/pgadapter/visitor_files.go.
-- Preserves the hardened SECURITY DEFINER search_path and fail-closed NULL check from 00004.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.docdb_enforce_quota() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    v_artefact TEXT;
    v_max      BIGINT;
    v_current  BIGINT;
    v_files    BIGINT := 0;
    v_delta    BIGINT;
BEGIN
    SELECT artefact_id INTO v_artefact FROM public.docdb_schemas WHERE schema_name = TG_TABLE_SCHEMA;
    IF v_artefact IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended('capsilo_data_quota:' || v_artefact, 0));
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
    IF v_max IS NULL OR v_current + COALESCE(v_files, 0) + v_delta > v_max THEN
        RAISE EXCEPTION 'QUOTA_EXCEEDED' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.docdb_enforce_quota() FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.docdb_enforce_quota() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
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
    IF v_max IS NULL OR v_current + COALESCE(v_files, 0) + v_delta > v_max THEN
        RAISE EXCEPTION 'QUOTA_EXCEEDED' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.docdb_enforce_quota() FROM PUBLIC;
