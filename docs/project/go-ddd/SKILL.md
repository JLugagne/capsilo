---
name: go-ddd
description: Hexagonal / DDD layout for Go services organised in bounded contexts (internal/<context>/{domain,app,inbound,outbound}), with per-port packages, sibling `<port>test` mock packages, an `app` that implements use-case ports, a composition root per context, anti-corruption bridges between contexts, public HTTP contracts in pkg/<context>/http/v1 and go-arch-lint boundaries. Use when creating a new Go project or bounded context, adding an aggregate, a repository/outbound port, a use case, an HTTP handler, a Postgres adapter, a mock, or a cross-context dependency, or when checking that Go code respects these boundaries.
---

# go-ddd: bounded-context hexagonal architecture for Go

Templates for every file kind are in `docs/project/go-ddd/references/templates.md`, the test strategy in `docs/project/go-ddd/references/testing.md`, the arch-lint config in `docs/project/go-ddd/references/go-arch-lint.yml`.

## 1. Repository layout

```
main.go                         # calls cmd/<app>.Execute(); nothing else
cmd/<app>/                      # cobra commands (serve, worker, migrate): load config, build backends, call <context>.New(...)
cmd/<tool>/                     # extra binaries, same rules as cmd/<app>
configs/                        # sample YAML config
internal/
  pkg/                          # shared technical kernel, NO business code, depends on nothing internal
    backends/ config/ httpjson/ httpserver/ logger/ postgres/ buildinfo/ ...
  <context>/                    # one directory per bounded context
    init.go                     # composition root: Deps, Module, Migrate(), New()
    config/                     # (optional) koanf subtree of this context -> domain values
    domain/                     # the core: entities, value objects, errors, ports
      *.go                      #   entities, VOs, typed IDs, errors.go, events, pure services
      domain_test.go            #   package domain_test
      repositories/<x>repo/     #   persistence port (interface + filter structs)
        <x>repotest/mock.go     #   function-field mock of that port
      usecases/<x>uc/           #   inbound port: <X>Commands + <X>Queries interfaces + views/queries
      uow/  + uowtest/          #   unit-of-work port (transaction over several repos)
      publishers/<x>pub/ + <x>pubtest/   # outbound event/notification ports
      policy/ + policytest/     #   authorization/visibility port
      <otherport>/ + <otherport>test/    # any other outbound port (external API, file storage, queue...)
      <othercontext>port/ + ...porttest/ # port toward ANOTHER context (implemented by bridge/)
      catalog/                  #   (optional) static seed data
    app/                        # use-case implementation: ONE App struct implementing every *uc port
      app.go                    #   Deps, App, New(), shared helpers (requireActor, publish...)
      ports.go                  #   var _ xuc.XCommands = (*App)(nil) ... compile-time checks
      <aggregate>.go            #   one file per aggregate / use-case family
      *_test.go                 #   package app_test, uses the *test mocks
      *_internal_test.go        #   package app, for unexported helpers only
    inbound/                    # driving adapters
      http/
        router.go               #   App interface = union of the sub-package App interfaces; SetupRouter()
        commands/               #   write handlers (POST/PUT/PATCH/DELETE)
        queries/                #   read handlers (GET)
        converters/             #   domain <-> pkg/<context>/http/v1 mapping
        shared/                 #   ActorFromRequest, WithActor, WriteDomainError, PathID, query parsing
        stream/                 #   (optional) SSE
      <transport>/              #   other drivers: mail receiver, poller, cli...
    outbound/                   # driven adapters, one package per technology
      pgadapter/                #   all repositories + UoW + event bus on pgx; migrations/ embedded (goose)
      <tech>/                   #   one package per technology or vendor
        <tech>test/             #   (optional) fixtures/fakes for that adapter's tests
    bridge/<other>adapter/      # anti-corruption layer: implements domain/<other>port with the other context's *uc ports
    <tech>jobs/                 # (optional) job transport implementing a queue port + workers
pkg/
  <context>/http/v1/            # PUBLIC API contract: JSON DTOs only (request/response structs), no logic, no imports of internal/
tests/
  e2e-api/                      # black-box API tests over real Postgres (testcontainers), package e2eapi_test
.go-arch-lint.yml               # boundaries (see §3)
.golangci.yml                   # standard + bodyclose errorlint gosec misspell noctx revive unconvert unparam; gofmt+goimports
Makefile                        # build, test (-race -count=1), test-short, lint (vet + golangci + arch-lint), arch-lint
```

Package naming: port packages are `<noun>repo`, `<noun>uc`, `<noun>pub`, `<noun>port`; their mocks are always the same name + `test` in a **sub-directory** (`orderrepo/orderrepotest`). Never put mocks next to the interface or in `app`.

## 2. Layers and what each one may contain

| Layer | Contains | Must NOT contain |
|---|---|---|
| `domain` (root pkg) | Entities with **unexported fields** + getters, `New<Entity>(...) (*E, error)` validating constructor, `Reconstitute<Entity>(...)` trusted rebuild from storage (no validation), behaviour methods taking `now time.Time`, `<Entity>Attributes` struct for editable fields, typed IDs (`type OrderID string`, `Parse<X>ID`, `NewID()` = UUIDv7), enum types with `Parse<Enum>`, `Actor` (user/system), events, errors | SQL, JSON tags, HTTP, `time.Now()` calls, logging, any import of another layer or context |
| `domain/<port>` | One Go interface per concern + its parameter/result structs (filters, matches, views). Doc comment states which domain errors each method returns | Implementations |
| `domain/<port>/<port>test` | `Mock<Iface>` with one `<Method>Fn` field per method; unset func **panics** `"Mock<Iface>.<Method>Fn not set"`; `var _ port.Iface = (*MockIface)(nil)` | Logic, state, assertions |
| `domain/usecases/<x>uc` | `<X>Commands` (mutations) and `<X>Queries` (never mutate) interfaces, first args always `(ctx, actor *domain.Actor, ...)`; read models (`<X>View`, `ListQuery`) | Implementation |
| `app` | `Deps` struct (exported fields, all ports + `Now func() time.Time`), `App` struct (unexported copies), `New(Deps) *App` defaulting `Now` to `time.Now`; orchestration: authz check, load via repo, call entity behaviour, persist, publish events **after** commit, log publish failures without failing | SQL, HTTP, concrete adapters, business rules that belong on the entity |
| `inbound/http` | gorilla/mux handlers on a `svc{app App}` value; each sub-package declares the narrow `App` interface it needs (embedding `*uc` ports). Handler = decode v1 request → converters → app call → converters → `httpjson.Respond`. All errors via `shared.WriteDomainError` | Business logic, repositories |
| `outbound/<tech>` | Constructors return the **port interface** (`func NewOrderRepository(db DBTX) orderrepo.OrderRepository`), private struct, private DTOs/scan funcs, map DB errors (unique violation `23505` → domain conflict error, `pgx.ErrNoRows` → `Err<X>NotFound`), wrap others (`errors.Join(errors.New("pgadapter: "+op), err)`) | Imports of `app`, `inbound`, other contexts |
| `bridge/<other>adapter` | Implements `domain/<other>port.<Iface>` by calling the other context's `*uc` ports, translating types, IDs, actors and errors both ways | Imports of the other context's app/adapters |
| `init.go` (composition root) | `Deps` (shared resources: ctx, router, pool, guards, logger), `Module` (what other contexts may use, exposed as **port interfaces** via methods), `Migrate()`, `New(Deps) (*Module, error)` building adapters → `app.New` → `SetupRouter` | Business logic |
| `pkg/<ctx>/http/v1` | JSON structs with snake_case tags; timestamps as RFC3339 strings; optional values as pointers | Anything from `internal/` |

### Errors
`internal/<c>/domain/errors.go` defines a `*Error{Code, Message, parent}` with `NewError` for **category sentinels** (`ErrNotFound`, `ErrValidation`, `ErrConflict`, `ErrForbidden`, `ErrUnauthorized`) and `Wrap(category, CODE, msg)` for concrete errors (`ErrOrderNotFound = Wrap(ErrNotFound, "ORDER_NOT_FOUND", ...)`). Inbound maps families with `errors.Is` to status codes and writes `{code, message}`; unknown errors become a logged generic 500. Each context has its own `errors.go`; never share error values across contexts (the bridge translates).

### Unit of work
`domain/uow`: `Repositories` interface (one accessor per tx-bound repo) + `UnitOfWork.Do(ctx, fn func(ctx, r Repositories) error) error` (commit on nil, rollback otherwise, fn's error returned unchanged). The pg implementation builds the same repository constructors on `pgx.Tx` thanks to the `DBTX` interface (satisfied by `*pgxpool.Pool` and `pgx.Tx`). Events produced inside `Do` are collected and published after it returns.

### Persistence
- Each context owns its tables, prefixed by context name (`<c>_orders`), and its own goose migrations in `internal/<c>/outbound/pgadapter/migrations/NNNNN_name.sql`, embedded with `//go:embed migrations/*.sql` and exposed by `Migrations() fs.FS`; `internal/pkg/postgres.Migrate(ctx, pool, fs, "<context>", log)` runs them with a per-context version table. `Migrate` must be idempotent; `New` calls it.
- Optimistic locking with a `version` column for concurrently edited aggregates (`ErrVersionConflict`).

## 3. Boundaries (go-arch-lint, `.go-arch-lint.yml`)

Test files are excluded from the check. Allowed dependencies per component (per context `<c>`):

| Component (`in`) | mayDependOn |
|---|---|
| `<c>_domain` (`internal/<c>/domain/**`) | `<c>_domain` only |
| `<c>_app` (`internal/<c>/app/**`) | `<c>_domain`, `shared_pkg` |
| `<c>_inbound` (`internal/<c>/inbound/**`) | `<c>_domain`, `<c>_inbound`, `shared_pkg`, `public_pkg` |
| `<c>_outbound` (`internal/<c>/outbound/**`) | `<c>_domain`, `<c>_outbound` |
| `<c>_config` | `<c>_domain` (or itself) |
| `<c>_bridge` (`internal/<c>/bridge/**`) | `<c>_domain`, `<other>_domain` |
| `<c>_jobs` | `<c>_domain` |
| `<c>_composition` (`internal/<c>`, exact) | every `<c>_*`, `<other>_domain` if bridged, `shared_pkg`, `public_pkg` |
| `shared_pkg` (`internal/pkg/**`) | `shared_pkg` |
| `public_pkg` (`pkg/**`) | nothing |
| `cmd` | all `*_composition`, `shared_pkg`, web assets |
| `entrypoint` (`.`) | `cmd` |

Consequences to respect even where the linter is lax:
- `app` never imports `outbound`/`inbound`; `outbound` never imports `app`; adapters never import each other across contexts.
- Cross-context calls go: context A's `app` → A's `domain/<b>port` interface → A's `bridge/<b>adapter` → B's `domain/usecases/*uc` interfaces (from B's `Module`). Never reach B's app, repos or tables.
- `shared_pkg` (`internal/pkg`) is pure technical plumbing (HTTP server, JSON helpers, logger in ctx, config loading, Postgres pool/migrate). If it needs a domain type, it is in the wrong place.
- `pkg/<c>/http/v1` is the only thing an external client (frontend, CLI tools, other services) may import.

Copy `docs/project/go-ddd/references/go-arch-lint.yml` and add one block per context. `make lint` runs `go vet`, `golangci-lint run` and `go-arch-lint check`.

## 4. Workflows

### New bounded context `<c>`
1. Create `internal/<c>/{domain,app,inbound/http/{commands,queries,converters,shared},outbound/pgadapter/migrations}` and `pkg/<c>/http/v1`.
2. `internal/<c>/domain/errors.go` (categories + Wrap), `internal/<c>/domain/ids.go`, `internal/<c>/domain/actor.go` if the context needs an actor.
3. `init.go` with `Deps`, `Module`, `Migrate`, `New`.
4. Add the context's components and deps to `.go-arch-lint.yml`; wire `<c>.New` in `cmd/<app>/serve.go` (and `worker.go` / `migrate.go`).
5. Add an e2e test file in `tests/e2e-api/<c>_test.go` with a `new<C>Env(t)`.

### New aggregate / use case `<x>` in an existing context
1. Domain entity `domain/<x>.go` (+ IDs, enums, errors) and tests in `domain_test.go` (or `<x>_test.go`, package `domain_test`).
2. Port `domain/repositories/<x>repo/<x>.go` and its mock `<x>repotest/mock.go` (if the go-surgeon `interface` tool is available, use it to generate interface + mock together; otherwise follow the mock template exactly).
3. If written inside a transaction, add the accessor to `uow.Repositories`, `uowtest.MockRepositories` and `pgadapter.txRepositories`.
4. Use-case port `domain/usecases/<x>uc/<x>.go` (`<X>Commands`, `<X>Queries`).
5. `app/<x>.go` implementation, add the dependency to `app.Deps`/`App`/`New`, add `var _` lines in `internal/<c>/app/ports.go`.
6. Write `app/<x>_test.go` (package `app_test`) using mocks. When fixing a bug: failing test first, then the fix.
7. Postgres: migration `NNNNN_<name>.sql`, `outbound/pgadapter/<x>.go` (constructor returns the port), wire it in `init.go`.
8. HTTP: v1 DTOs in `pkg/<c>/http/v1`, converters, handlers in `commands/`/`queries/`, extend the sub-package `App` interface, register routes in `SetupRouter`.
9. e2e scenario in `tests/e2e-api`.
10. `make test-short`, `make test`, `make lint`.

### New outbound dependency (external API, object storage, mail...)
Port `domain/<name>/<name>.go` + `domain/<name>/<name>test/mock.go`; adapter `outbound/<tech>/` whose constructor returns the port; inject via `app.Deps`; let `<c>.Deps` accept an override for tests (e.g. a storage or external-API client) so e2e can swap fakes.

### Dependency on another context
Define what you need as a port in **your** domain (`domain/<other>port`, your own types), implement it in `bridge/<other>adapter` from the other context's `Module` getters, wire it in your `init.go`, and declare `<c>_bridge` + `<other>_domain` in arch-lint.

## 5. Checklist before finishing
- [ ] Domain imports nothing from app/inbound/outbound/other contexts/`internal/pkg`.
- [ ] Every new interface has a `<pkg>test` sibling mock with panic-on-unset funcs and a `var _` assertion.
- [ ] `App` asserts every `*uc` interface it implements in `ports.go`.
- [ ] Constructors of adapters return the port interface.
- [ ] Time comes from `app.now`, IDs from `domain.NewID()`; entities take `now` as a parameter.
- [ ] Errors are domain `Wrap`ped errors; HTTP mapping only in `inbound/http/shared`.
- [ ] Events published after the UoW commits; publish failures logged, not returned.
- [ ] Public JSON only in `pkg/<c>/http/v1`.
- [ ] `go-arch-lint check` passes.
