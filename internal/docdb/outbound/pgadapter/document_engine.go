package pgadapter

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	docDBMaxConnsPerArtefact      int32 = 2
	docDBMaxConcurrentPerArtefact       = 4
	docDBMaxConcurrentTxPerPod          = 32
	docDBMaxConnIdleTime                = 30 * time.Second
	docDBStatementTimeoutMS             = "5000"
	docDBLockTimeoutMS                  = "2000"
	docDBIdleInTxTimeoutMS              = "10000"
)

type cachedPool struct {
	pool     *pgxpool.Pool
	roleName string
	passHash [sha256.Size]byte
	lastUsed time.Time
	inUse    int
	evicted  bool
}

type artefactSem struct {
	ch     chan struct{}
	active int
}

type documentEngine struct {
	baseCfg        *pgxpool.Config
	maxCachedPools int
	idleTTL        time.Duration
	connSem        chan struct{}

	mu      sync.Mutex
	pools   map[string]*cachedPool
	artSems map[string]*artefactSem
}

// NewDocumentEngine creates a per-artefact-role DocumentEngine connecting using
// the host/port/database from baseDSN, substituting each artefact's isolated role & password.
func NewDocumentEngine(baseDSN string, maxCachedPools int, idleTTL time.Duration) (engine.DocumentEngine, error) {
	cfg, err := pgxpool.ParseConfig(baseDSN)
	if err != nil {
		return nil, wrap("parse base dsn", err)
	}
	if maxCachedPools <= 0 {
		maxCachedPools = 64
	}
	if idleTTL <= 0 {
		idleTTL = 10 * time.Minute
	}
	return &documentEngine{
		baseCfg:        cfg,
		maxCachedPools: maxCachedPools,
		idleTTL:        idleTTL,
		connSem:        make(chan struct{}, docDBMaxConcurrentTxPerPod),
		pools:          make(map[string]*cachedPool),
		artSems:        make(map[string]*artefactSem),
	}, nil
}

func (e *documentEngine) acquireArtefactSem(ctx context.Context, artefactID string) (func(), error) {
	e.mu.Lock()
	as, ok := e.artSems[artefactID]
	if !ok {
		as = &artefactSem{ch: make(chan struct{}, docDBMaxConcurrentPerArtefact)}
		e.artSems[artefactID] = as
	}
	as.active++
	e.mu.Unlock()

	releaseRef := func() {
		e.mu.Lock()
		as.active--
		if as.active == 0 && e.artSems[artefactID] == as {
			delete(e.artSems, artefactID)
		}
		e.mu.Unlock()
	}

	select {
	case as.ch <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-as.ch
				releaseRef()
			})
		}, nil
	case <-ctx.Done():
		releaseRef()
		return nil, wrap("acquire artefact docdb slot", ctx.Err())
	}
}

// acquirePool returns a reference-counted artefact pool and a release callback that MUST
// be deferred by the caller. Pool eviction and creation never hold e.mu across blocking
// Close() or network dial calls, preventing a slow tenant from stalling the pod.
func (e *documentEngine) acquirePool(ctx context.Context, creds engine.Credentials) (*pgxpool.Pool, func(), error) {
	if err := validateIdent(creds.RoleName); err != nil {
		return nil, nil, err
	}
	if err := validateIdent(creds.SchemaName); err != nil {
		return nil, nil, err
	}

	releaseArt, err := e.acquireArtefactSem(ctx, creds.ArtefactID)
	if err != nil {
		return nil, nil, err
	}

	select {
	case e.connSem <- struct{}{}:
	case <-ctx.Done():
		releaseArt()
		return nil, nil, wrap("acquire docdb slot", ctx.Err())
	}

	passHash := sha256.Sum256([]byte(creds.Password))

	releaseFor := func(cp *cachedPool) func() {
		var once sync.Once
		return func() {
			once.Do(func() {
				var closePool *pgxpool.Pool
				e.mu.Lock()
				cp.inUse--
				if cp.evicted && cp.inUse == 0 {
					closePool = cp.pool
				}
				e.mu.Unlock()
				<-e.connSem
				releaseArt()
				if closePool != nil {
					go closePool.Close()
				}
			})
		}
	}

	now := time.Now()
	var toClose []*pgxpool.Pool

	e.mu.Lock()
	if cp, ok := e.pools[creds.ArtefactID]; ok && cp.roleName == creds.RoleName && cp.passHash == passHash {
		cp.lastUsed = now
		cp.inUse++
		e.mu.Unlock()
		return cp.pool, releaseFor(cp), nil
	}
	if prev, ok := e.pools[creds.ArtefactID]; ok {
		delete(e.pools, creds.ArtefactID)
		prev.evicted = true
		if prev.inUse == 0 && prev.pool != nil {
			toClose = append(toClose, prev.pool)
		}
	}
	// Evict idle pools first; if still at capacity, evict LRU without blocking on Close().
	for k, cp := range e.pools {
		if now.Sub(cp.lastUsed) > e.idleTTL {
			delete(e.pools, k)
			cp.evicted = true
			if cp.inUse == 0 && cp.pool != nil {
				toClose = append(toClose, cp.pool)
			}
		}
	}
	for len(e.pools) >= e.maxCachedPools {
		var oldestKey string
		var oldestTime time.Time
		for k, cp := range e.pools {
			if oldestKey == "" || cp.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = cp.lastUsed
			}
		}
		if oldestKey == "" {
			break
		}
		cp := e.pools[oldestKey]
		delete(e.pools, oldestKey)
		cp.evicted = true
		if cp.inUse == 0 && cp.pool != nil {
			toClose = append(toClose, cp.pool)
		}
	}
	e.mu.Unlock()

	for _, p := range toClose {
		go p.Close()
	}

	pcfg := e.baseCfg.Copy()
	pcfg.ConnConfig.User = creds.RoleName
	pcfg.ConnConfig.Password = creds.Password
	if pcfg.ConnConfig.RuntimeParams == nil {
		pcfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	pcfg.ConnConfig.RuntimeParams["statement_timeout"] = docDBStatementTimeoutMS
	pcfg.ConnConfig.RuntimeParams["lock_timeout"] = docDBLockTimeoutMS
	pcfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = docDBIdleInTxTimeoutMS
	pcfg.MaxConns = docDBMaxConnsPerArtefact
	pcfg.MinConns = 0
	pcfg.MaxConnIdleTime = docDBMaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		<-e.connSem
		releaseArt()
		return nil, nil, wrap("connect artefact role pool", err)
	}

	e.mu.Lock()
	if existing, ok := e.pools[creds.ArtefactID]; ok && existing.roleName == creds.RoleName && existing.passHash == passHash {
		existing.lastUsed = time.Now()
		existing.inUse++
		e.mu.Unlock()
		go pool.Close()
		return existing.pool, releaseFor(existing), nil
	}
	if prev, ok := e.pools[creds.ArtefactID]; ok {
		prev.evicted = true
		if prev.inUse == 0 && prev.pool != nil {
			go prev.pool.Close()
		}
	}
	cp := &cachedPool{
		pool:     pool,
		roleName: creds.RoleName,
		passHash: passHash,
		lastUsed: time.Now(),
		inUse:    1,
	}
	e.pools[creds.ArtefactID] = cp
	e.mu.Unlock()
	return cp.pool, releaseFor(cp), nil
}

func (e *documentEngine) EvictPool(artefactID string) {
	var closePool *pgxpool.Pool
	e.mu.Lock()
	if cp, ok := e.pools[artefactID]; ok {
		delete(e.pools, artefactID)
		cp.evicted = true
		if cp.inUse == 0 {
			closePool = cp.pool
		}
	}
	e.mu.Unlock()
	if closePool != nil {
		go closePool.Close()
	}
}

func (e *documentEngine) Stats(ctx context.Context, creds engine.Credentials) (domain.Stats, error) {
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return domain.Stats{}, err
	}
	defer release()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Stats{}, wrap("begin stats tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var used, maxBytes int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(pg_total_relation_size('documents'::regclass), 0)`).Scan(&used); err != nil {
		return domain.Stats{}, wrap("relation size", err)
	}
	if err := tx.QueryRow(ctx, `SELECT max_bytes FROM _quota WHERE id = 1`).Scan(&maxBytes); err != nil {
		return domain.Stats{}, wrap("read quota", err)
	}
	rows, err := tx.Query(ctx, `SELECT collection, COUNT(*) FROM documents GROUP BY collection ORDER BY collection`)
	if err != nil {
		return domain.Stats{}, wrap("collection stats", err)
	}
	defer rows.Close()

	var cols []domain.CollectionStat
	for rows.Next() {
		var cs domain.CollectionStat
		if err := rows.Scan(&cs.Name, &cs.Count); err != nil {
			return domain.Stats{}, wrap("scan collection stat", err)
		}
		cols = append(cols, cs)
	}
	if err := rows.Err(); err != nil {
		return domain.Stats{}, wrap("rows err", err)
	}
	return domain.Stats{
		ArtefactID:   creds.ArtefactID,
		SchemaName:   creds.SchemaName,
		UsedBytes:    used,
		MaxSizeBytes: maxBytes,
		Collections:  cols,
	}, nil
}

const documentColumns = "collection, id, data, version, created_by, created_at, updated_at"

func scanDocument(row pgx.Row, access domain.Access) (domain.Document, error) {
	var d domain.Document
	if err := row.Scan(&d.Collection, &d.ID, &d.Data, &d.Version, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return domain.Document{}, err
	}
	d.Mine = access.Principal != "" && d.CreatedBy == access.Principal
	return d, nil
}

func collectDocuments(rows pgx.Rows, access domain.Access) ([]domain.Document, error) {
	defer rows.Close()
	docs := make([]domain.Document, 0)
	for rows.Next() {
		d, err := scanDocument(rows, access)
		if err != nil {
			return nil, wrap("scan document", err)
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

func (e *documentEngine) List(ctx context.Context, creds engine.Credentials, collection string, opts engine.ListOptions, access domain.Access) ([]domain.Document, error) {
	if access.ReadOwnOnly && access.Principal == "" {
		return []domain.Document{}, nil
	}
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer release()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, wrap("begin list tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	args := []any{collection}
	where := "collection = $1"
	if access.ReadOwnOnly {
		args = append(args, access.Principal)
		where += fmt.Sprintf(" AND created_by = $%d", len(args))
	}
	if len(opts.Filter) > 0 {
		args = append(args, string(opts.Filter))
		where += fmt.Sprintf(" AND data @> $%d::jsonb", len(args))
	}
	args = append(args, opts.Limit, opts.Offset)
	listSQL := fmt.Sprintf( // #nosec G201 -- fixed SQL fragments, every value is a bound parameter
		"SELECT %s FROM documents WHERE %s ORDER BY updated_at DESC, id ASC LIMIT $%d OFFSET $%d",
		documentColumns, where, len(args)-1, len(args))
	rows, err := tx.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, wrap("list documents", err)
	}
	return collectDocuments(rows, access)
}

func (e *documentEngine) Query(ctx context.Context, creds engine.Credentials, collection string, spec domain.QuerySpec, access domain.Access) (domain.QueryResult, error) {
	if access.ReadOwnOnly && access.Principal == "" {
		return domain.QueryResult{Items: []domain.Document{}}, nil
	}
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return domain.QueryResult{}, err
	}
	defer release()
	owner := ""
	if access.ReadOwnOnly {
		owner = access.Principal
	}
	compiled, err := compileQuery(collection, owner, spec)
	if err != nil {
		return domain.QueryResult{}, err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.QueryResult{}, wrap("begin query tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM documents WHERE %s", compiled.whereSQL) // #nosec G201 -- strictly parameterized SQL from validated QuerySpec
	var total int64
	if err := tx.QueryRow(ctx, countSQL, compiled.whereArgs...).Scan(&total); err != nil {
		return domain.QueryResult{}, wrap("count documents", err)
	}

	limitParam := len(compiled.allArgs) + 1
	offsetParam := len(compiled.allArgs) + 2
	listSQL := fmt.Sprintf( // #nosec G201 -- strictly parameterized SQL from validated QuerySpec
		"SELECT %s FROM documents WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d",
		documentColumns, compiled.whereSQL, compiled.orderBySQL, limitParam, offsetParam,
	)
	listArgs := make([]any, 0, len(compiled.allArgs)+2)
	listArgs = append(listArgs, compiled.allArgs...)
	listArgs = append(listArgs, spec.Limit, spec.Offset)

	rows, err := tx.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return domain.QueryResult{}, wrap("query documents", err)
	}
	docs, err := collectDocuments(rows, access)
	if err != nil {
		return domain.QueryResult{}, wrap("iterate queried documents", err)
	}
	return domain.QueryResult{Items: docs, Total: total}, nil
}

func (e *documentEngine) Get(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) (domain.Document, error) {
	if access.ReadOwnOnly && access.Principal == "" {
		return domain.Document{}, domain.ErrDocumentNotFound
	}
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return domain.Document{}, err
	}
	defer release()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Document{}, wrap("begin get tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	owner := ""
	if access.ReadOwnOnly {
		owner = access.Principal
	}
	d, err := scanDocument(tx.QueryRow(ctx, `
		SELECT `+documentColumns+`
		FROM documents WHERE collection = $1 AND id = $2 AND ($3 = '' OR created_by = $3)`, collection, id, owner), access)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Document{}, domain.ErrDocumentNotFound
	}
	if err != nil {
		return domain.Document{}, wrap("get document", err)
	}
	return d, nil
}

func (e *documentEngine) Put(ctx context.Context, creds engine.Credentials, collection, id string, data json.RawMessage, expectedVersion *int, access domain.Access) (domain.Document, error) {
	if access.Write == domain.WriteNone || (access.Write == domain.WriteCreateOnly && expectedVersion != nil) {
		return domain.Document{}, domain.ErrPolicyDenied
	}
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return domain.Document{}, err
	}
	defer release()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Document{}, wrap("begin put tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	ownOnly := access.Write == domain.WriteOwn
	var d domain.Document
	switch {
	case expectedVersion != nil:
		d, err = scanDocument(tx.QueryRow(ctx, `
			UPDATE documents
			SET data = $3::jsonb, version = version + 1, updated_at = NOW()
			WHERE collection = $1 AND id = $2 AND version = $4
			  AND (NOT $5 OR (created_by = $6 AND $6 <> ''))
			RETURNING `+documentColumns,
			collection, id, string(data), *expectedVersion, ownOnly, access.Principal), access)
		if errors.Is(err, pgx.ErrNoRows) {
			if ownOnly && !access.ReadOwnOnly && e.ownedByOther(ctx, tx, collection, id, access.Principal) {
				return domain.Document{}, domain.ErrPolicyDenied
			}
			return domain.Document{}, domain.ErrVersionConflict
		}
	case access.Write == domain.WriteCreateOnly:
		d, err = scanDocument(tx.QueryRow(ctx, `
			INSERT INTO documents (collection, id, data, version, created_by, created_at, updated_at)
			VALUES ($1, $2, $3::jsonb, 1, $4, NOW(), NOW())
			ON CONFLICT (collection, id) DO NOTHING
			RETURNING `+documentColumns,
			collection, id, string(data), access.Principal), access)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Document{}, domain.ErrPolicyDenied
		}
	default:
		d, err = scanDocument(tx.QueryRow(ctx, `
			INSERT INTO documents (collection, id, data, version, created_by, created_at, updated_at)
			VALUES ($1, $2, $3::jsonb, 1, $4, NOW(), NOW())
			ON CONFLICT (collection, id) DO UPDATE SET
				data = EXCLUDED.data,
				version = documents.version + 1,
				updated_at = NOW()
			WHERE NOT $5 OR (documents.created_by = $4 AND $4 <> '')
			RETURNING `+documentColumns,
			collection, id, string(data), access.Principal, ownOnly), access)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Document{}, domain.ErrPolicyDenied
		}
	}
	if err != nil {
		return domain.Document{}, mapPGError("put document", err)
	}
	if err := notifyChange(ctx, tx, domain.Change{
		ArtefactID: creds.ArtefactID, Collection: collection, ID: id,
		Op: domain.ChangePut, Version: d.Version, CreatedBy: d.CreatedBy,
	}); err != nil {
		return domain.Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Document{}, mapPGError("commit put", err)
	}
	return d, nil
}

func notifyChange(ctx context.Context, tx pgx.Tx, c domain.Change) error {
	payload, err := json.Marshal(c)
	if err != nil {
		return wrap("marshal change", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, domain.ChangeChannel, string(payload)); err != nil {
		return wrap("notify change", err)
	}
	return nil
}

func (e *documentEngine) ownedByOther(ctx context.Context, db pgx.Tx, collection, id, principal string) bool {
	var createdBy string
	err := db.QueryRow(ctx, `SELECT created_by FROM documents WHERE collection = $1 AND id = $2`, collection, id).Scan(&createdBy)
	return err == nil && (principal == "" || createdBy != principal)
}

func (e *documentEngine) Delete(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) error {
	if access.Write != domain.WriteAny && access.Write != domain.WriteOwn {
		return domain.ErrPolicyDenied
	}
	pool, release, err := e.acquirePool(ctx, creds)
	if err != nil {
		return err
	}
	defer release()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin delete tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	ownOnly := access.Write == domain.WriteOwn
	var createdBy string
	err = tx.QueryRow(ctx, `
		DELETE FROM documents
		WHERE collection = $1 AND id = $2
		  AND (NOT $3 OR (created_by = $4 AND $4 <> ''))
		RETURNING created_by`,
		collection, id, ownOnly, access.Principal).Scan(&createdBy)
	if errors.Is(err, pgx.ErrNoRows) {
		if ownOnly && !access.ReadOwnOnly && e.ownedByOther(ctx, tx, collection, id, access.Principal) {
			return domain.ErrPolicyDenied
		}
		return domain.ErrDocumentNotFound
	}
	if err != nil {
		return wrap("delete document", err)
	}
	if err := notifyChange(ctx, tx, domain.Change{
		ArtefactID: creds.ArtefactID, Collection: collection, ID: id,
		Op: domain.ChangeDelete, CreatedBy: createdBy,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit delete", err)
	}
	return nil
}

func mapPGError(op string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "P0001" && pgErr.Message == "QUOTA_EXCEEDED" {
		return domain.ErrQuotaExceeded
	}
	return wrap(op, err)
}
