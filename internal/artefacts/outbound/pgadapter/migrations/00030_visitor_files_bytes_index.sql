-- +goose Up
-- Avoid casting the indexed UUID column (artefact_id::text) on every DocumentDB write:
-- validate UUID syntax and cast the parameter so PostgreSQL uses idx_artefacts_visitor_files_bucket.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.artefacts_visitor_files_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT CASE
        WHEN p_artefact ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$'
        THEN COALESCE((SELECT SUM(size_bytes) FROM public.artefacts_visitor_files WHERE artefact_id = p_artefact::uuid), 0)::BIGINT
        ELSE 0::BIGINT
    END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.artefacts_visitor_files_bytes(TEXT) FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.artefacts_visitor_files_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT COALESCE(SUM(size_bytes), 0)::BIGINT FROM public.artefacts_visitor_files WHERE artefact_id::text = p_artefact
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.artefacts_visitor_files_bytes(TEXT) FROM PUBLIC;
