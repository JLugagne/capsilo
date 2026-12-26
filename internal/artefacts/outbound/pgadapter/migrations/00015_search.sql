-- +goose Up
-- unaccent is a trusted extension: the database owner can create it without superuser.
CREATE EXTENSION IF NOT EXISTS unaccent;

-- unaccent() is only STABLE (it depends on search_path); this wrapper pins the
-- dictionary at creation time so it can be used for indexing.
CREATE FUNCTION artefacts_unaccent(input TEXT) RETURNS TEXT
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    RETURN unaccent('unaccent'::regdictionary, input);

-- Same lexemes as to_tsvector('simple', artefacts_unaccent(...)), used only by
-- ts_headline so that snippets keep the original accents.
CREATE TEXT SEARCH CONFIGURATION artefacts_headline (COPY = pg_catalog.simple);
ALTER TEXT SEARCH CONFIGURATION artefacts_headline
    ALTER MAPPING FOR asciiword, asciihword, hword_asciipart, word, hword, hword_part
    WITH unaccent, simple;

-- One entry per artefact: title and description (weight A) and the text of the
-- current version (weight C). Never granted to the renderer role.
CREATE TABLE artefacts_search (
    artefact_id  UUID        PRIMARY KEY REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    document     TSVECTOR    NOT NULL,
    content_text TEXT        NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_artefacts_search_document ON artefacts_search USING GIN (document);

-- +goose Down
DROP TABLE IF EXISTS artefacts_search;
DROP TEXT SEARCH CONFIGURATION IF EXISTS artefacts_headline;
DROP FUNCTION IF EXISTS artefacts_unaccent(TEXT);
DROP EXTENSION IF EXISTS unaccent;
