---
watches:
  - "internal/docdb/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
hash_mode: surface
code_hash: sha256:62c4df1f24bdc6051528c1ca11c574a3d6c60f2cc58a87494693b47327406f1b
---
# DocumentDB bounded context

## Role
Provides per-artefact isolated PostgreSQL DocumentDBs: lazily provisions schema `art_<uuid_hex>` and role `art_rw_<uuid_hex>`, stores encrypted role passwords in `docdb_schemas`, exposes JSONB CRUD/query operations, enforces size quotas with a trigger, and rotates encryption keys.

## Layout
- Domain: `internal/docdb/domain/schema.go`, `policy.go`, `query.go`, `change.go`, `instance_stats.go`, `errors.go`
- Engine port and mock: `internal/docdb/domain/engine/engine.go`, `internal/docdb/domain/repositories/schemarepo/schema.go`
- Use cases: `internal/docdb/domain/usecases/docdbuc/docdb.go`
- App: `internal/docdb/app/app.go`, `rotate.go`
- Outbound: `internal/docdb/outbound/pgadapter/admin_engine.go`, `document_engine.go`, `query_compiler.go`, `migrations.go`
- Composition root: `internal/docdb/init.go`
- Migrations: `internal/docdb/outbound/pgadapter/migrations/` (including quota trigger hardening and shared data quota)

## Public contracts and wiring
- `docdb.Module` exposes `SchemaCommands`, `DocumentCommands`, `DocumentQueries`, and `InstanceStatsQueries` to artefacts, renderer and admin.
- `docdb.New` is backend-only (admin pool can create roles/schemas and run DDL). `docdb.NewFrontendModule` explicitly disables `Admin` and only serves document operations through per-artefact roles.
- Document queries run through a per-role LRU pool keyed by artefact; `read` role callers execute in a `READ ONLY` transaction.
- `RotateMasterKey` re-encrypts role passwords transactionally, supports `--dry-run` verification; wired from `cmd/capsilo/rotate_key.go`.
- Quotas: Go pre-checks plus PostgreSQL `SECURITY DEFINER` triggers; documents and visitor files share `db_max_size_bytes` under the `capsilo_data_quota:<id>` advisory lock.

## Non-obvious gotchas
- Frontend DocumentDB queries have no admin credentials; never route DDL or schema creation through the frontend pool.
- Bucket/collection rules are enforced in the query layer and by PostgreSQL roles; changes must keep both sides aligned.
- `docdb_used_bytes(text)` is a SECURITY DEFINER function granted to `capsilo_renderer` for shared quota checks; do not grant schema access instead.
- Migration 00003 (artefacts) creates the visitor-files size helper referenced by docdb quota trigger; keep migration ordering and search_path assumptions intact.
- Role passwords are AES-256-GCM encrypted with a subkey of `security.master_key`; losing or rotating the key requires `rotate-master-key` and matching backup handling (`docs/operations.md`).
