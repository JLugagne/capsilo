-- +goose Up
-- Place pg_temp explicitly last in search_path so temporary objects can never
-- shadow built-in operators or functions inside this SECURITY DEFINER helper.
CREATE OR REPLACE FUNCTION public.artefacts_visitor_files_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT CASE
        WHEN p_artefact ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$'
        THEN COALESCE((SELECT SUM(size_bytes) FROM public.artefacts_visitor_files WHERE artefact_id = p_artefact::uuid), 0)::BIGINT
        ELSE 0::BIGINT
    END
$$;

-- +goose Down
CREATE OR REPLACE FUNCTION public.artefacts_visitor_files_bytes(p_artefact TEXT) RETURNS BIGINT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT CASE
        WHEN p_artefact ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$'
        THEN COALESCE((SELECT SUM(size_bytes) FROM public.artefacts_visitor_files WHERE artefact_id = p_artefact::uuid), 0)::BIGINT
        ELSE 0::BIGINT
    END
$$;
