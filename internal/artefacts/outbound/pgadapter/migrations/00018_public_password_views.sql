-- +goose Up
-- D3: optional password on the public link, stored as an argon2id PHC string (salt and
-- parameters included). The renderer role reads it (SELECT on artefacts_artefacts) to
-- verify the anonymous exchange; no API ever returns it.
ALTER TABLE artefacts_artefacts ADD COLUMN public_password_hash TEXT;

-- D3: anonymous-free daily view counters, incremented on each successful render
-- exchange. No IP, user agent or visitor identifier is ever stored. The renderer role
-- may only INSERT/UPDATE (upsert) rows here.
CREATE TABLE artefacts_view_counts (
    artefact_id UUID   NOT NULL REFERENCES artefacts_artefacts (id) ON DELETE CASCADE,
    day         DATE   NOT NULL,
    views       BIGINT NOT NULL DEFAULT 0 CHECK (views >= 0),
    PRIMARY KEY (artefact_id, day)
);

-- +goose Down
DROP TABLE IF EXISTS artefacts_view_counts;
ALTER TABLE artefacts_artefacts DROP COLUMN IF EXISTS public_password_hash;
