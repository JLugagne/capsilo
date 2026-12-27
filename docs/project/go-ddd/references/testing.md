# go-ddd test strategy

| Level | Location | Package | Doubles | What it proves |
|---|---|---|---|---|
| Domain unit | `internal/<c>/domain/*_test.go` | `domain_test` (black box) | none | entity invariants, parsers, pure services |
| App unit | `internal/<c>/app/<x>_test.go` | `app_test` | `<port>test.Mock*` + `uowtest` | orchestration, authz, error propagation, events |
| App internal | `internal/<c>/app/<x>_internal_test.go` | `app` | none | unexported helpers only (matching, scoring...) |
| Adapter unit | `internal/<c>/outbound/<tech>/*_test.go` | `<tech>` or `<tech>_test` | `httptest.Server`, `<tech>test` fixtures | wire format of an external API (HTTP client against a stub server), pure SQL helpers |
| Adapter integration | `internal/<c>/outbound/<tech>/*_test.go` | | testcontainers (object storage, broker, ...) | real backend behaviour; `t.Skip` when Docker is missing or `testing.Short()` |
| Inbound HTTP | `internal/<c>/inbound/http/*_test.go` | | `httptest` + mock App | request parsing, status mapping |
| Config | `internal/<c>/config/config_test.go` | | koanf `confmap` | defaults and validation |
| E2E API | `tests/e2e-api/<c>_test.go` | `e2eapi_test` | real Postgres via testcontainers (`postgres:19-alpine`), fakes injected through `<c>.Deps` overrides (external APIs, storage) | full stack through HTTP: composition root, migrations (run twice = idempotent), adapters, error codes |

Rules
- Mocks are function-field structs; set only the funcs the test expects to be called — any other call panics, which is the assertion that it did not happen.
- Inject a fixed clock: `app.New(app.Deps{..., Now: func() time.Time { return fixed }})`.
- Build stored aggregates with `domain.Reconstitute<X>` to control version/timestamps.
- Simulate the UoW by running the callback on mock repositories:
  ```go
  repos := &uowtest.MockRepositories{XsFn: func() xrepo.XRepository { return xs }}
  a := app.New(app.Deps{
      UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
          return fn(ctx, repos)
      }},
  })
  ```
- Assert errors with `errors.Is(err, domain.ErrX)`, never by string.
- Table-driven tests for parsers and matchers; `t.Helper()` in builders.
- E2E helpers: `startPostgres(t)` (skips in `-short` and without Docker), `newEnv(t)` builds `httpserver` + modules exactly like `cmd/<app>/serve.go`, `client` with cookie jar, `expect(t, step, resp, status)`.
- Bug fix: write the failing test first, then fix.
- Commands: `make test-short` (no containers), `make test` (`go test -race -count=1 ./...`), `make lint`.
