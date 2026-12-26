package pgadapter

import (
	"context"
	"errors"
	"regexp"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/jackc/pgx/v5"
)

type searchRepository struct{ db DBTX }

func NewSearchRepository(db DBTX) searchrepo.SearchRepository { return &searchRepository{db: db} }

var (
	indexSQL = `
		INSERT INTO artefacts_search (artefact_id, document, content_text, updated_at)
		SELECT a.id,
			setweight(to_tsvector('simple', artefacts_unaccent(left(a.title || ' ' || a.description, 20000))), 'A') ||
			setweight(to_tsvector('simple', artefacts_unaccent($2::text)), 'C'),
			$2::text, now()
		FROM artefacts_artefacts a WHERE a.id = $1`
	headlineMarker = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)
)

func (r *searchRepository) Index(ctx context.Context, id domain.ArtefactID, content string) error {
	tag, err := r.db.Exec(ctx, indexSQL+`
		ON CONFLICT (artefact_id) DO UPDATE
		SET document = EXCLUDED.document, content_text = EXCLUDED.content_text, updated_at = EXCLUDED.updated_at`,
		string(id), content)
	if err != nil {
		return wrap("index artefact", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *searchRepository) IndexMissing(ctx context.Context, id domain.ArtefactID, content string) error {
	if _, err := r.db.Exec(ctx, indexSQL+` ON CONFLICT (artefact_id) DO NOTHING`, string(id), content); err != nil {
		return wrap("index missing artefact", err)
	}
	return nil
}

func (r *searchRepository) RefreshMetadata(ctx context.Context, id domain.ArtefactID) error {
	if _, err := r.db.Exec(ctx, `
		UPDATE artefacts_search s
		SET document = setweight(to_tsvector('simple', artefacts_unaccent(left(a.title || ' ' || a.description, 20000))), 'A') ||
		               setweight(to_tsvector('simple', artefacts_unaccent(s.content_text)), 'C'),
		    updated_at = now()
		FROM artefacts_artefacts a
		WHERE a.id = s.artefact_id AND s.artefact_id = $1`, string(id)); err != nil {
		return wrap("refresh search metadata", err)
	}
	return nil
}

func (r *searchRepository) ListUnindexed(ctx context.Context, after domain.ArtefactID, limit int) ([]searchrepo.Unindexed, error) {
	var afterID *string
	if after != "" {
		s := string(after)
		afterID = &s
	}
	rows, err := r.db.Query(ctx, `
		SELECT a.id, a.current_version, a.entry_file
		FROM artefacts_artefacts a
		WHERE NOT EXISTS (SELECT 1 FROM artefacts_search s WHERE s.artefact_id = a.id)
		  AND ($1::uuid IS NULL OR a.id > $1::uuid)
		ORDER BY a.id
		LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, wrap("list unindexed artefacts", err)
	}
	defer rows.Close()
	var out []searchrepo.Unindexed
	for rows.Next() {
		var (
			id, entry string
			cur       int
		)
		if err := rows.Scan(&id, &cur, &entry); err != nil {
			return nil, wrap("scan unindexed artefact", err)
		}
		out = append(out, searchrepo.Unindexed{ID: domain.ArtefactID(id), CurrentVersion: cur, EntryFile: entry})
	}
	return out, rows.Err()
}

const searchSharePredicate = `sh.artefact_id = a.id AND (
	(sh.principal_type = 'user' AND sh.principal_id = $3)
	OR (sh.principal_type = 'group' AND sh.principal_id = ANY($4)))`

func (r *searchRepository) Search(ctx context.Context, q searchrepo.Query) ([]searchrepo.Hit, error) {
	if !headlineMarker.MatchString(q.HeadlineStart) || !headlineMarker.MatchString(q.HeadlineStop) {
		return nil, errors.New("artefacts/pgadapter: headline markers must be 8 to 64 alphanumeric characters")
	}
	groups := q.Groups
	if groups == nil {
		groups = []string{}
	}
	options := "StartSel=" + q.HeadlineStart + ", StopSel=" + q.HeadlineStop +
		`, MaxWords=24, MinWords=10, ShortWord=2, MaxFragments=2, FragmentDelimiter=" … "`
	rows, err := r.db.Query(ctx, `
		SELECT `+artefactCols+`, h.share_rank, h.rank,
			ts_headline('artefacts_headline', left(a.description, 20000) || E'\n' || s.content_text, h.query, $7)
		FROM (
			SELECT s.artefact_id, a.updated_at, q.query,
				ts_rank(s.document, q.query) AS rank,
				COALESCE((
					SELECT MAX(CASE sh.role
						WHEN 'owner' THEN 4 WHEN 'editor' THEN 3
						WHEN 'contribute' THEN 2 WHEN 'read' THEN 1 ELSE 0 END)
					FROM artefacts_shares sh WHERE `+searchSharePredicate+`
				), 0) AS share_rank
			FROM websearch_to_tsquery('simple', artefacts_unaccent($1::text)) AS q(query)
			JOIN artefacts_search s ON s.document @@ q.query
			JOIN artefacts_artefacts a ON a.id = s.artefact_id
			WHERE a.deleted_at IS NULL
			  AND (a.owner_id = $2::uuid
			       OR a.org_access <> 'none'
			       OR EXISTS (SELECT 1 FROM artefacts_shares sh WHERE `+searchSharePredicate+`))
			ORDER BY rank DESC, a.updated_at DESC, s.artefact_id
			LIMIT $5 OFFSET $6
		) h
		JOIN artefacts_artefacts a ON a.id = h.artefact_id
		JOIN artefacts_search s ON s.artefact_id = h.artefact_id
		ORDER BY h.rank DESC, h.updated_at DESC, h.artefact_id`,
		q.Text, string(q.UserID), string(q.UserID), groups, q.Limit, q.Offset, options)
	if err != nil {
		return nil, wrap("search artefacts", err)
	}
	defer rows.Close()
	var out []searchrepo.Hit
	for rows.Next() {
		var (
			shareRank int
			rank      float32
			headline  string
		)
		art, err := scanArtefact(rowWithExtras{Row: rows, extras: []any{&shareRank, &rank, &headline}})
		if err != nil {
			return nil, wrap("scan search hit", err)
		}
		out = append(out, searchrepo.Hit{Artefact: art, ShareRole: roleFromRank(shareRank), Rank: float64(rank), Headline: headline})
	}
	return out, rows.Err()
}

type rowWithExtras struct {
	pgx.Row
	extras []any
}

func (r rowWithExtras) Scan(dest ...any) error {
	return r.Row.Scan(append(dest, r.extras...)...)
}
