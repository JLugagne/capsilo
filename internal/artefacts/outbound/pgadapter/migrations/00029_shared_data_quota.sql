-- +goose Up
-- Visitor file bytes of one artefact, read by the DocumentDB quota trigger
-- (public.docdb_enforce_quota) so documents and visitor files share the data quota.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.artefacts_visitor_files_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT COALESCE(SUM(size_bytes), 0)::BIGINT FROM public.artefacts_visitor_files WHERE artefact_id::text = p_artefact
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.artefacts_visitor_files_bytes(TEXT) FROM PUBLIC;

-- +goose Down
DROP FUNCTION IF EXISTS public.artefacts_visitor_files_bytes(TEXT);
