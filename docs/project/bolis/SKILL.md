---
name: bolis
description: Navigate repositories fast and keep docs/project/ synchronized with code using bolis. Use at task start to locate entrypoints and public surfaces via docs/project/INDEX.md and bolis skeleton, when bootstrapping discovery docs for a repository, or when syncing stale docs with bolis check, diff, and stamp.
---

# bolis

`bolis` keeps a compact, mechanically verified topology map of a repository under `docs/project/` so agents orient in 1–2 reads instead of exploring blindly. It provides freshness enforcement, path-reference verification, and on-demand structural skeletons — it is not a business specification engine, traceability tool, API doc generator, or vector index, and it never executes commands from configuration.

## Separation of Concerns

Keep each knowledge type in its own home:

- **`docs/project/` (this skill):** factual topology of *this* repository — entrypoints, module boundaries, dependency wiring, shared primitives to reuse, local commands, and key runtime flows.
- **Specs & ADRs (e.g. `<docs/specs/>`, `<docs/adr/>`):** normative business rules, invariants, and architecture decisions. Cite their paths or IDs instead of restating them here.
- **Coding conventions / language skills:** generic patterns reusable across projects. Keep them out of `docs/project/`.

---

## Mode 1 — Fast Discovery (Read-Only, Task Start)

Before running `ls`, `find`, or broad `grep` across the codebase:

1. Read `docs/project/INDEX.md` first (the routing table of the repository).
2. Open **only the 1–2 atomic sheets** relevant to your task rather than loading all of `docs/project/`.
3. Inspect exact exported types, interfaces, or signatures on demand with:
   ```bash
   bolis skeleton <file|dir|glob>
   ```
   Read full source files only for the files you need to edit or inspect in detail.
4. Treat `docs/project/` as read-only during regular implementation work unless the task asks to update docs or you are running a sync pass.

---

## Mode 2 — Bootstrap (Create `docs/project/` in a Repository)

When `docs/project/` does not exist yet (or only contains the starter stub):

1. Run `bolis init` to create `.bolis.yml` and a starter `docs/project/INDEX.md`.
2. Map the repository layout with `bolis skeleton --paths-only .` and read root manifests (e.g. `Makefile`, `Cargo.toml`, `go.mod`, `package.json`, `compose.yaml`, CI workflows, architecture configs).
3. Create concise, non-overlapping atomic sheets under `docs/project/`:
   - **`INDEX.md`** (`hash_mode: paths`, ≤ 50 lines): routing table mapping "working on X → read Y", main entrypoints, and core build/test/lint commands.
   - **One sheet per major module or bounded context** (`hash_mode: surface`, 50–80 lines): role in 1–2 sentences, key files, public entrypoints/contracts, cross-module wiring, and non-obvious gotchas.
   - **One sheet for shared primitives** (`hash_mode: surface`, when present): reusable utilities, UI primitives, auth/middleware helpers, and test harnesses so implementers reuse them instead of reinventing them.
   - **One sheet for development / build / CI workflows** (`hash_mode: raw`, when relevant): watching `Makefile`, `Dockerfile`, `compose.yaml`, scripts, and CI workflows.
4. Stamp every managed document:
   ```bash
   bolis stamp docs/project/*.md
   ```
5. **Completion gate:** run `bolis check --format md` and verify exit code `0` (zero `stale`, `uninitialized`, `empty_watch`, or `broken_ref`).

---

## Mode 3 — Incremental Sync (Keep Docs Fresh)

Run when updating documentation after code changes or when CI reports drift:

1. **Detect drift:**
   ```bash
   bolis check --format md
   ```
   `bolis check` reads only the filesystem and works without `.git`. If exit code is `0`, stop — every document is synchronized.
2. **Review every `stale`, `uninitialized`, or `broken_ref` document:**
   - Read the current document.
   - Inspect watched changes since the last stamp:
     ```bash
     bolis diff <doc-path> --format md
     ```
     Pass `--full-diff` for a filtered unified code diff or `--max-lines <N>` to cap output.
   - Decide honestly whether the body needs changes:
     - **Topology, entrypoints, public contracts, shared primitives, key flows, or cited paths changed** (or `broken_ref` reported): update the sheet minimally while following the writing rules below.
     - **Only internal refactoring or non-structural signature noise changed** and the sheet remains 100% accurate: leave the body untouched.
3. **Stamp each reviewed document:**
   - Updated body:
     ```bash
     bolis stamp <doc-path>
     ```
   - Unchanged body:
     ```bash
     bolis stamp --require-reason-if-unedited --reason "<concise factual reason>" <doc-path>
     ```
   - **Hard rule:** always inspect `bolis diff <doc-path>` before stamping; never stamp blindly.
4. **Completion gate:** run `bolis check --format md` and confirm exit code `0`.

---

## Writing Rules for `docs/project/` Sheets

- **Target length:** `INDEX.md` ≤ 50 lines; atomic sheets 50–80 lines (`bolis check` warns above 90 lines — split into two sheets to keep files manageable).
- **Sheet anatomy:** state responsibility in 1–2 sentences, list key files/directories, name public contracts and entrypoints, describe runtime wiring/boundaries with sibling modules, and call out non-obvious gotchas.
- **Concrete verified paths:** cite real repo-relative paths in backticks (e.g. `<src/main.rs>`) so `bolis check` verifies them automatically. Mark placeholders explicitly with `<...>`.
- **Topology over internals:** document *where* things live and *how* components connect. Leave exact signatures to `bolis skeleton` and avoid narrating line-by-line function bodies.
- **Tight, non-overlapping `watches`:** scope each sheet strictly to the directories/files it describes and `ignore` noisy paths (tests, fixtures, generated code) so unrelated edits do not trigger false staleness.

---

## Reference

### Document frontmatter

Managed documents start with YAML frontmatter at byte offset 0:

```yaml
---
watches:
  - "internal/billing/**"
ignore:
  - "**/testdata/**"
hash_mode: surface
code_hash: sha256:...
---
```

- `watches` is required for a managed document and lists repository-relative glob patterns.
- `ignore` is optional and uses gitignore syntax. A negation pattern `!path` re-includes a watched path.
- `hash_mode` is `surface`, `raw`, or `paths` (default comes from `.bolis.yml`).
- `code_hash` is managed exclusively by `bolis stamp`; never compute it by hand.
- A Markdown file without `watches` is unmanaged, but its path references are still checked.

### Hash modes

- `surface`: Tree-sitter extracts public declarations for Go, TypeScript, TSX, JavaScript, Rust, and Zig. Function bodies, private declarations, and comments are excluded. Syntax errors fall back to raw leaf hashing with a warning. Best for code and module sheets.
- `raw`: Hashes normalized text (CRLF → LF) or raw bytes for binary files. Best for build, config, schema, and CI workflow sheets.
- `paths`: Hashes only watched file paths and never reads file content. Best for `INDEX.md` and directory topology maps.

### Commands

````text
bolis init [--force]
bolis check [DOCUMENT...] [--format text|md|json]
bolis diff [DOCUMENT...] [--full-diff] [--max-lines N] [--format text|md|json]
bolis skeleton <FILE|DIR|GLOB>... [--paths-only] [--no-ignore] [--max-lines N] [--format text|md|json]
bolis stamp <DOCUMENT>... [--require-reason-if-unedited] [--reason TEXT] [--format text|md|json]
bolis skill [--install] [--path DIR] [--force]
````

Global flags: `--root <dir>`, `--config <path>`, `--format <text|md|json>`.

Without `--path`, `bolis skill --install` writes the skill to `<.claude/skills/bolis/SKILL.md>` and `<.agents/skills/bolis/SKILL.md>`. Pass `--path DIR` to install only under a custom skills directory.

### Exit codes

- `0`: success.
- `1`: validation failure (`stale`, `uninitialized`, `empty_watch`, `invalid_frontmatter`, broken references, unchanged body without a required reason, or an empty skeleton match).
- `2`: usage error, invalid configuration, path escape, resource bound abort, or I/O failure.
