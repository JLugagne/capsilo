// Package pgadapter implements artefacts repositories, FileStore, UoW, and PG NOTIFY publisher.
package pgadapter

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VersionNotifyChannel is the PostgreSQL LISTEN/NOTIFY channel for version broadcasts.
const VersionNotifyChannel = "artefact_versions"

//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func wrap(op string, err error) error {
	return errors.Join(errors.New("artefacts/pgadapter: "+op), err)
}

type unitOfWork struct{ pool *pgxpool.Pool }

func NewUnitOfWork(pool *pgxpool.Pool) uow.UnitOfWork { return &unitOfWork{pool: pool} }

func (u *unitOfWork) Do(ctx context.Context, fn func(ctx context.Context, r uow.Repositories) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin tx", err)
	}
	if err := fn(ctx, txRepositories{tx: tx}); err != nil {
		if rbErr := tx.Rollback(context.WithoutCancel(ctx)); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return errors.Join(err, wrap("rollback", rbErr))
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit tx", err)
	}
	return nil
}

type txRepositories struct{ tx pgx.Tx }

func (r txRepositories) Folders() folderrepo.FolderRepository { return NewFolderRepository(r.tx) }
func (r txRepositories) Artefacts() artefactrepo.ArtefactRepository {
	return NewArtefactRepository(r.tx)
}
func (r txRepositories) Comments() commentrepo.CommentRepository { return NewCommentRepository(r.tx) }
func (r txRepositories) Shares() sharerepo.ShareRepository       { return NewShareRepository(r.tx) }
func (r txRepositories) Files() filestore.FileStore              { return NewFileStore(r.tx) }
func (r txRepositories) Search() searchrepo.SearchRepository {
	return NewSearchRepository(r.tx)
}

func (r txRepositories) Examples() examplerepo.ExampleRepository {
	return NewExampleRepository(r.tx)
}

func (r txRepositories) Origins() originrepo.OriginRepository { return NewOriginRepository(r.tx) }

func (r txRepositories) Quotas() quotarepo.QuotaRepository { return NewQuotaRepository(r.tx) }

func (r txRepositories) TemplateOrigins() templateoriginrepo.TemplateOriginRepository {
	return NewTemplateOriginRepository(r.tx)
}

type pgVersionPublisher struct{ db DBTX }

func NewVersionPublisher(db DBTX) versionpub.Publisher { return &pgVersionPublisher{db: db} }

func (p *pgVersionPublisher) PublishVersion(ctx context.Context, evt versionpub.VersionEvent) error {
	payload, err := json.Marshal(evt)
	if err != nil {
		return wrap("marshal version event", err)
	}
	_, err = p.db.Exec(ctx, `SELECT pg_notify($1, $2)`, VersionNotifyChannel, string(payload))
	if err != nil {
		return wrap("pg_notify", err)
	}
	return nil
}
