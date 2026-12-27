# go-ddd templates

Replace `<module>`, `<c>` (context), `<x>`/`<X>` (aggregate, e.g. `order`/`Order`). Every package starts with a doc comment stating its role.

## domain/errors.go

```go
// Package domain holds the <c> context's entities, value objects, pure
// services and errors.
package domain

// Error is a domain error with a stable machine Code and a human Message,
// optionally filed under a category sentinel so adapters can map a whole family
// to one transport status with errors.Is.
type Error struct {
	Code    string
	Message string
	parent  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.parent }

// NewError creates a category sentinel.
func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }

// Wrap creates a concrete error filed under category.
func Wrap(category *Error, code, message string) *Error {
	return &Error{Code: code, Message: message, parent: category}
}

var (
	ErrNotFound     = NewError("NOT_FOUND", "resource not found")
	ErrValidation   = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict     = NewError("CONFLICT", "conflicting state")
	ErrForbidden    = NewError("FORBIDDEN", "operation not permitted")
	ErrUnauthorized = NewError("UNAUTHORIZED", "authentication required")
)

var (
	ErrXNotFound = Wrap(ErrNotFound, "X_NOT_FOUND", "x not found")
	ErrInvalidID = Wrap(ErrValidation, "INVALID_ID", "invalid identifier")
)
```

## domain/ids.go

```go
type XID string

// NewID mints a time-ordered UUIDv7, so ids sort by creation time.
func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

func parseUUID(raw string) (string, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", ErrInvalidID
	}
	return id.String(), nil
}

func ParseXID(raw string) (XID, error) {
	id, err := parseUUID(raw)
	return XID(id), err
}
```

## domain/<x>.go (entity)

```go
// XAttributes are the editable attributes of an X.
type XAttributes struct {
	Name string
}

// X is ...
type X struct {
	id        XID
	attrs     XAttributes
	createdAt time.Time
	updatedAt time.Time
}

// NewX validates attrs.
func NewX(attrs XAttributes, now time.Time) (*X, error) {
	x := &X{id: XID(NewID()), createdAt: now}
	if err := x.Update(attrs, now); err != nil {
		return nil, err
	}
	return x, nil
}

// ReconstituteX rebuilds an X from trusted storage without validation.
func ReconstituteX(id XID, attrs XAttributes, createdAt, updatedAt time.Time) *X {
	return &X{id: id, attrs: attrs, createdAt: createdAt, updatedAt: updatedAt}
}

func (x *X) ID() XID                  { return x.id }
func (x *X) Attributes() XAttributes  { return x.attrs } // clone slices/maps
func (x *X) CreatedAt() time.Time     { return x.createdAt }
func (x *X) UpdatedAt() time.Time     { return x.updatedAt }

// Update validates and replaces every attribute.
func (x *X) Update(attrs XAttributes, now time.Time) error {
	// validate / normalize, return Err... from errors.go
	x.attrs = attrs
	x.updatedAt = now
	return nil
}
```

## domain/repositories/xrepo/x.go (outbound port)

```go
// Package xrepo declares the outbound persistence port for xs.
package xrepo

// XFilter narrows List.
type XFilter struct {
	Query string
	Limit int
}

// XRepository persists xs. FindByID and Update return domain.ErrXNotFound
// when no row matches.
type XRepository interface {
	Create(ctx context.Context, x *domain.X) error
	Update(ctx context.Context, x *domain.X) error
	FindByID(ctx context.Context, id domain.XID) (*domain.X, error)
	List(ctx context.Context, f XFilter) ([]*domain.X, error)
}
```

## domain/repositories/xrepo/xrepotest/mock.go (mock)

```go
// Package xrepotest provides function-based test doubles for the xrepo ports.
// An unset func panics so unexpected calls surface.
package xrepotest

type MockXRepository struct {
	CreateFn   func(ctx context.Context, x *domain.X) error
	UpdateFn   func(ctx context.Context, x *domain.X) error
	FindByIDFn func(ctx context.Context, id domain.XID) (*domain.X, error)
	ListFn     func(ctx context.Context, f xrepo.XFilter) ([]*domain.X, error)
}

var _ xrepo.XRepository = (*MockXRepository)(nil)

func (m *MockXRepository) Create(ctx context.Context, x *domain.X) error {
	if m.CreateFn == nil {
		panic("MockXRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, x)
}
// ... one method per interface method, same shape
```

Same shape for every port: `uowtest.MockUnitOfWork{DoFn}`, `uowtest.MockRepositories{XsFn func() xrepo.XRepository}`, `policytest.MockVisibility`, `eventpubtest.MockPublisher`, ... Fixture packages for adapters (`outbound/<tech>/<tech>test`) hold builders, not mocks.

## domain/uow/uow.go

```go
// Package uow declares the unit of work used for writes spanning several
// repositories.
package uow

// Repositories are bound to the running transaction.
type Repositories interface {
	Xs() xrepo.XRepository
}

// UnitOfWork runs fn in one transaction: committed when fn returns nil,
// rolled back otherwise, fn's error returned unchanged.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, r Repositories) error) error
}
```

## domain/usecases/xuc/x.go (inbound port)

```go
// Package xuc declares the inbound use-case ports for xs.
package xuc

// XView is an x with derived read data.
type XView struct {
	X     *domain.X
	Count int
}

// XCommands mutate xs.
type XCommands interface {
	CreateX(ctx context.Context, actor *domain.Actor, attrs domain.XAttributes) (*domain.X, error)
	UpdateX(ctx context.Context, actor *domain.Actor, id domain.XID, attrs domain.XAttributes) (*domain.X, error)
}

// XQueries never mutate state.
type XQueries interface {
	GetX(ctx context.Context, actor *domain.Actor, id domain.XID) (*XView, error)
}
```

## app/app.go, app/ports.go, app/x.go

```go
// Package app implements the <c> use-case ports by orchestrating the
// repositories, the unit of work and the publishers. Dependencies are
// injected through New.
package app

// Deps are the app's collaborators; Now defaults to time.Now.
type Deps struct {
	Xs     xrepo.XRepository
	UoW    uow.UnitOfWork
	Events eventpub.Publisher
	Now    func() time.Time
}

// App implements every <c> use-case port.
type App struct {
	xs     xrepo.XRepository
	uow    uow.UnitOfWork
	events eventpub.Publisher
	now    func() time.Time
}

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &App{xs: d.Xs, uow: d.UoW, events: d.Events, now: now}
}

func requireActor(actor *domain.Actor) error {
	if actor == nil {
		return domain.ErrActorRequired
	}
	return nil
}

func (a *App) publish(ctx context.Context, events ...domain.Event) {
	if a.events == nil {
		return
	}
	for _, e := range events {
		if _, err := a.events.Publish(ctx, e); err != nil {
			logger.FromContext(ctx).Warn("<c>: publish event", slog.Any("error", err))
		}
	}
}
```

```go
// ports.go
var (
	_ xuc.XCommands = (*App)(nil)
	_ xuc.XQueries  = (*App)(nil)
)
```

```go
// x.go
func (a *App) CreateX(ctx context.Context, actor *domain.Actor, attrs domain.XAttributes) (*domain.X, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	x, err := domain.NewX(attrs, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.xs.Create(ctx, x); err != nil {
		return nil, err
	}
	return x, nil
}

// Multi-repository write: everything inside uow.Do, events published after.
func (a *App) UpdateX(ctx context.Context, actor *domain.Actor, id domain.XID, attrs domain.XAttributes) (*domain.X, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	var out *domain.X
	var events []domain.Event
	err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		x, err := r.Xs().FindByID(ctx, id)
		if err != nil {
			return err
		}
		if err := x.Update(attrs, a.now()); err != nil {
			return err
		}
		if err := r.Xs().Update(ctx, x); err != nil {
			return err
		}
		events = append(events, domain.NewEvent(domain.EventXUpdated, map[string]any{"x_id": string(x.ID())}, a.now()))
		out = x
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events...)
	return out, nil
}
```

## outbound/pgadapter

```go
// migrations.go
// Package pgadapter implements the <c> persistence ports and the unit of
// work on PostgreSQL (pgx).
package pgadapter

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrations returns the goose migrations of the <c> context.
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

// DBTX is satisfied by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const uniqueViolation = "23505"

func pgCode(err error) (string, string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

func wrap(op string, err error) error { return errors.Join(errors.New("pgadapter: "+op), err) }
```

```go
// x.go
type xRepository struct{ db DBTX }

func NewXRepository(db DBTX) xrepo.XRepository { return &xRepository{db: db} }

const xColumns = `x.id, x.name, x.created_at, x.updated_at`

func scanX(row pgx.Row) (*domain.X, error) {
	var (
		id, name         string
		created, updated time.Time
	)
	if err := row.Scan(&id, &name, &created, &updated); err != nil {
		return nil, err
	}
	return domain.ReconstituteX(domain.XID(id), domain.XAttributes{Name: name}, created, updated), nil
}

func (r *xRepository) FindByID(ctx context.Context, id domain.XID) (*domain.X, error) {
	x, err := scanX(r.db.QueryRow(ctx, `SELECT `+xColumns+` FROM <c>_xs x WHERE x.id = $1`, string(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrXNotFound
	}
	if err != nil {
		return nil, wrap("find x", err)
	}
	return x, nil
}
```

```go
// uow.go
type unitOfWork struct{ pool *pgxpool.Pool }

func NewUnitOfWork(pool *pgxpool.Pool) uow.UnitOfWork { return &unitOfWork{pool: pool} }

func (u *unitOfWork) Do(ctx context.Context, fn func(ctx context.Context, r uow.Repositories) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin transaction", err)
	}
	if err := fn(ctx, txRepositories{tx: tx}); err != nil {
		if rbErr := tx.Rollback(context.WithoutCancel(ctx)); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return errors.Join(err, wrap("rollback", rbErr))
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit", err)
	}
	return nil
}

type txRepositories struct{ tx pgx.Tx }

func (r txRepositories) Xs() xrepo.XRepository { return NewXRepository(r.tx) }
```

`internal/<c>/outbound/pgadapter/migrations/00001_core.sql`:
```sql
-- +goose Up
CREATE TABLE <c>_xs (
    id         UUID PRIMARY KEY,
    name       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE <c>_xs;
```

## inbound/http

```go
// router.go
// Package http is the <c> context's HTTP inbound adapter.
package http

// App is satisfied by *app.App.
type App interface {
	commands.App
	queries.App
}

// SetupRouter mounts every <c> route under api (the /api/v1 subrouter),
// behind requireUser.
func SetupRouter(api *mux.Router, a App, requireUser func(http.Handler) http.Handler) {
	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(requireUser))
	commands.SetupRouter(protected, a)
	queries.SetupRouter(protected, a)
}
```

```go
// commands/commands.go
// Package commands holds the <c> write-side HTTP handlers.
package commands

// App is the use-case surface the command handlers need.
type App interface {
	xuc.XCommands
}

type svc struct{ app App }

// SetupRouter registers every write route on api.
func SetupRouter(api *mux.Router, app App) {
	s := svc{app: app}
	api.HandleFunc("/xs", shared.WithActor(s.createX)).Methods(http.MethodPost)
	api.HandleFunc("/xs/{id}", shared.WithActor(s.updateX)).Methods(http.MethodPut)
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var req T
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return req, false
	}
	return req, true
}

func (s svc) createX(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	req, ok := decode[v1.XRequest](w, r)
	if !ok {
		return
	}
	x, err := s.app.CreateX(r.Context(), actor, converters.ToXAttributes(req))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicX(x))
}
```

```go
// shared/shared.go
// WriteDomainError maps a domain error family to an HTTP status; unknown
// errors become a generic 500 so internals never leak.
func WriteDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, httpjson.ErrBadRequest):
		httpjson.Error(w, r, http.StatusBadRequest, "BAD_REQUEST", "malformed request body")
		return
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	}
	var derr *domain.Error
	if status != http.StatusInternalServerError && errors.As(err, &derr) {
		httpjson.Error(w, r, status, derr.Code, derr.Message)
		return
	}
	logger.FromContext(r.Context()).Error("<c>: unexpected error", "error", err)
	httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}

// WithActor resolves the authenticated actor before calling fn.
func WithActor(fn func(w http.ResponseWriter, r *http.Request, actor *domain.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := ActorFromRequest(r)
		if err != nil {
			WriteDomainError(w, r, err)
			return
		}
		fn(w, r, actor)
	}
}

// PathID parses the {name} route variable.
func PathID[T ~string](r *http.Request, name string, parse func(string) (T, error)) (T, error) {
	return parse(mux.Vars(r)[name])
}
```

```go
// converters/converters.go
// Package converters maps <c> domain values to and from the public v1 contract.
package converters

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func ToPublicX(x *domain.X) v1.X {
	a := x.Attributes()
	return v1.X{ID: string(x.ID()), Name: a.Name, CreatedAt: ts(x.CreatedAt()), UpdatedAt: ts(x.UpdatedAt())}
}

func ToXAttributes(r v1.XRequest) domain.XAttributes { return domain.XAttributes{Name: r.Name} }
```

## pkg/<c>/http/v1/types.go

```go
package v1

type X struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type XRequest struct {
	Name string `json:"name"`
}
```

## bridge/<other>adapter (anti-corruption layer)

```go
// Package otheradapter is the anti-corruption layer between the <c> context
// and <other>: it implements the <other> port on top of <other>'s use cases,
// translating types and errors in both directions.
package otheradapter

// Adapter is safe for concurrent use.
type Adapter struct {
	commands otheruc.OtherCommands
}

var _ otherport.Other = (*Adapter)(nil)

func New(commands otheruc.OtherCommands) *Adapter { return &Adapter{commands: commands} }

func (a *Adapter) DoThing(ctx context.Context, id string) error {
	oid, err := odomain.ParseThingID(id)
	if err != nil {
		return domain.ErrThingNotFound // translate into OUR domain error
	}
	err = a.commands.DoThing(ctx, oid)
	switch {
	case errors.Is(err, odomain.ErrNotFound):
		return domain.ErrThingNotFound
	case err != nil:
		return err
	}
	return nil
}
```

## internal/<c>/init.go (composition root)

```go
// Package <c> is the composition root of the <c> bounded context: it runs
// the migrations, builds the adapters, injects them into the app and mounts
// the HTTP routes under /api/v1.
package <c>

// Deps are the shared resources of the context.
type Deps struct {
	Ctx         context.Context
	Router      *mux.Router
	Pool        *pgxpool.Pool
	RequireUser func(http.Handler) http.Handler
	Log         *slog.Logger
}

// Module is what other contexts may use from <c>, exposed as ports only.
type Module struct {
	app *app.App
}

func (m *Module) XQueries() xuc.XQueries { return m.app }

// Migrate applies the <c> migrations; it is idempotent.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	return postgres.Migrate(ctx, pool, pgadapter.Migrations(), "<c>", log)
}

// New wires the <c> context.
func New(d Deps) (*Module, error) {
	if err := Migrate(d.Ctx, d.Pool, d.Log); err != nil {
		return nil, err
	}
	application := app.New(app.Deps{
		Xs:  pgadapter.NewXRepository(d.Pool),
		UoW: pgadapter.NewUnitOfWork(d.Pool),
	})
	api := d.Router.PathPrefix("/api/v1").Subrouter()
	httpinbound.SetupRouter(api, application, d.RequireUser)
	return &Module{app: application}, nil
}
```

## main.go / cmd

```go
// Command <app> runs ... from a single binary.
package main

import "<module>/cmd/<app>"

func main() { <app>.Execute() }
```

`cmd/<app>/serve.go`: load config → `backends.New` (pool) → `httpserver.New` → identity context `New` → `<c>.New(<c>.Deps{..., RequireUser: identity.RequireUser})` → other contexts receive `<c>Module.XQueries()` → `errgroup` run until signal.
