# Browser Runtime SDK & DocumentDB Reference

Complete API and code patterns for artefacts rendered from their own dedicated origin `https://<uuid>.<artefact domain>` (a different registrable domain from the app). The artefact owns real `localStorage`/`IndexedDB` isolated to that origin and cannot reach app cookies, storage or `/api`.

## `window.artefactDB` SDK

Injected automatically via `/_runtime/artefact.js`. Every call is securely bridged over a private `MessageChannel` through the trusted Host Shell (`/a/<uuid>` or `/edit/a/<uuid>`) to the artefact's isolated PostgreSQL schema (`art_<id>`) and role (`art_rw_<id>`).

```js
// Storage usage & collections
const stats = await window.artefactDB.stats();
// -> { artefact_id, schema_name, used_bytes, max_size_bytes, collections: [{ name, count }] }

// List documents in a collection (simple JSONB containment filter + pagination)
const openTasks = await window.artefactDB.list('tasks', {
  filter: { status: 'open', priority: 'high' },
  limit: 50,
  offset: 0,
});
// -> [{ collection, id, data: {...}, version, mine, created_at, updated_at }]
// `mine` is true for documents created by the current viewer (signed-in user, or the same anonymous browser tab).

// Advanced structured query (operators, multi-field sort, total count)
const queryRes = await window.artefactDB.query('tasks', {
  where: {
    title: { $icontains: 'release' },
    votes: { $gte: 5 },
    $or: [{ pinned: true }, { tags: { $contains: 'urgent' } }],
  },
  sort: [
    { field: 'pinned', dir: 'desc', type: 'boolean' },
    { field: 'votes', dir: 'desc', type: 'number' },
  ],
  limit: 20,
  offset: 0,
});
// -> { items: [{ collection, id, data, version, created_at, updated_at }], total: 12 }

// Supported where operators:
//   $eq, $ne, $gt, $gte, $lt, $lte, $in, $nin,
//   $contains, $icontains, $prefix, $exists, $and, $or, $not

// Read one document (throws err with err.status === 404 if missing)
// Tip: prefer list(col) when checking optional singleton docs to avoid 404 console logs!
const doc = await window.artefactDB.get('tasks', 'task-1');

// Create or upsert a JSON object (requires contribute+ role)
// Pass expectedVersion (optional integer) for optimistic locking (409 on mismatch).
const saved = await window.artefactDB.put('tasks', 'task-1', {
  title: 'Ship release',
  status: 'open',
  priority: 'high',
}, doc?.version);

// Delete a document (requires contribute+ role)
await window.artefactDB.delete('tasks', 'task-1');
```

### Live updates: `artefactDB.subscribe`

Stream every committed change of a collection (from any viewer, MCP or the API) instead of polling:

```js
const stop = window.artefactDB.subscribe('tasks', { status: 'open' }, (evt) => {
  // evt.type === 'put'    -> evt.document (same shape as get(), incl. version and mine)
  // evt.type === 'delete' -> removed, or (evt.filtered === true) no longer matching the filter
  if (evt.type === 'put') upsertRow(evt.document);
  else removeRow(evt.id);
});
// later: stop();
```

- The filter is optional (`subscribe('tasks', cb)`) and uses the `query().where` operators, evaluated in the browser.
- Events respect the collection rules: `read_own` documents only reach their author and editors.
- Load the initial state with `list()`/`query()` after subscribing, and compare `version` to ignore stale events.
- Your own writes come back as events too; keep handlers idempotent.
- Delivery is best effort (a reconnecting tab can miss events): refetch on `visibilitychange` if exactness matters.

### Error handling pattern

```js
async function safeSave(col, id, data, expectedVersion) {
  try {
    return await window.artefactDB.put(col, id, data, expectedVersion);
  } catch (err) {
    if (err.status === 403) {
      showNotice('Read-only mode: ask for the contribute role to edit data.');
    } else if (err.status === 413) {
      const st = await window.artefactDB.stats();
      showNotice(`Quota exceeded (${st.used_bytes} / ${st.max_size_bytes} bytes).`);
    } else if (err.status === 409) {
      showNotice('Version conflict: reload the document before retrying.');
    } else {
      showNotice(err.message);
    }
    throw err;
  }
}
```

## Collection access rules (multi-user data)

Every collection has an access policy, enforced by the server (editors and owners bypass them all):

| Policy | Contributors (and anonymous public contributors) can |
|---|---|
| `owner_write` (**default**) | create documents, and only update/delete the ones they created |
| `open` | create, update and delete any document |
| `append_only` | only create new documents (no update, no delete) |
| `read_own` | like `owner_write`, but only see their own documents (surveys, private answers) |
| `editor_only` | nothing: only editors and owners write (config, content) |

- Anonymous visitors are identified per browser tab, so they can edit their own vote but never someone else's.
- A refused write throws with `err.status === 403` and `err.code === 'DOCDB_POLICY_DENIED'`.
- Pick the rules with the MCP tool `docdb_set_rules` (owner), or declare them in an `artefact.json` file at the bundle root, applied when the **owner** publishes:

```json
{ "docdb": { "rules": { "default": "owner_write", "collections": { "votes": "owner_write", "log": "append_only", "settings": "editor_only" } } } }
```

Design patterns: one document per user and choice (`vote-<choice>-<random>`) with `owner_write` for polls; `append_only` for chat/guestbooks/logs; `read_own` for forms whose answers must stay private; `open` only for genuinely shared boards where anyone may move anyone's card.

## Visitor files: `window.artefactFiles`

Signed-in visitors with `contribute`+ can upload files once an editor turns uploads on (`set_visitor_uploads`, off by default). Anonymous visitors never upload (`401 SIGN_IN_REQUIRED`) but anyone who can read the artefact can list and display files.

```js
const f    = await window.artefactFiles.upload('photos', input.files[0], { name: input.files[0].name });
const page = await window.artefactFiles.list('photos', { mine: false, limit: 50, offset: 0 }); // { items, total }
const meta = await window.artefactFiles.get('photos', f.id);
img.src    = window.artefactFiles.url(f.id);   // same-origin /t/<token>/_files/<id>: <img>, <audio>, <video>, fetch (also available as meta.url)
await window.artefactFiles.download(f.id, f.name);
await window.artefactFiles.delete('photos', f.id);
```

- Items: `id`, `bucket`, `page`, `name`, `content_type`, `size`, `sha256`, `created_at`, `mine`, `url` (`created_by_name` for editors only). Show names with `textContent`, never `innerHTML`.
- `download(fileId, name)` triggers a browser download using `name` as the suggested filename (optional; defaults to `file`).
- Accepted types are sniffed from the bytes: PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, UTF-8 text, CSV, JSON. SVG, HTML, XML and scripts are refused (`415 UNSUPPORTED_FILE_TYPE`). 10 MiB per file by default (`413 FILE_TOO_LARGE`); DocumentDB and files share the artefact data quota (`413 QUOTA_EXCEEDED`), which the owner sets with `set_data_quota`, DocumentDB on or off.
- Other errors: `403 FILES_POLICY_DENIED`, `409 UPLOADS_DISABLED`, `400 INVALID_BUCKET`, `429 RATE_LIMITED`. Page buckets are prefixed `<slug>--` transparently.
- Bucket rules use the DocumentDB policy names (`owner_write` default, `open`, `append_only`, `read_own`, `editor_only`), set by the owner with `files_set_rules` or the owner's `artefact.json` (which replaces every bucket rule, like `docdb.rules`; an editor's publish leaves them unchanged): `{ "files": { "photos": "read_own" } }`.
- No live feed yet: poll `list`, or write a DocumentDB document after an upload and `subscribe` to it.

## Presence

```js
const p = window.__artefact.presence;
p.self();                       // { id, user, name, color, anonymous } of this tab, or null
p.onChange((peers) => render(peers)); // the other tabs: [{ id, user, name, color, anonymous, state }]
p.set({ cursor: { x, y } });    // this tab's shared state (throttled to 20/s, max 4 KiB)
p.send({ emoji: '🎉' });         // ephemeral message to every other tab (max 4 KiB)
p.onMessage(({ from, data }) => showReaction(from.name, data));
```

- Never persisted. Presence only exposes a display name (an email is cut at the `@`), a colour and per-artefact ids; anonymous viewers appear as `Guest NNNN`. `user` groups the tabs of one viewer.
- Every viewer joins, including read-only and anonymous public viewers. Messages are rate limited per tab (20/s, burst 40) and per artefact; excess messages are dropped.
- Store anything that must survive a reload in the DocumentDB instead.

## Real-time co-editing: `__artefact.yjs`

```js
const provider = await window.__artefact.yjs('board'); // resolves once the stored state is loaded
const { doc, Y } = provider;                             // a Y.Doc and the Yjs module
const items = doc.getMap('items');
items.observe(render);                                   // local and remote changes
items.set('n1', { x: 10, y: 20, text: 'Hello' });        // shared with every viewer and saved
const undo = new Y.UndoManager(items);                   // per-tab undo/redo
provider.readOnly;                                       // true for read viewers
provider.onError((err) => showBanner(err.message));
provider.destroy();                                      // stop syncing this document
```

- Load nothing yourself: the provider loads `/_runtime/libs/yjs.min.js` (Yjs 13.6.33) on demand and reuses `window.Y` if you included it.
- Up to 8 documents per artefact (names: 1–64 letters, digits, `_` or `-`). Each change batch is at most 1 MiB; the stored state of an artefact is capped at 32 MiB.
- `contribute`+ viewers write (including anonymous viewers of a public `contribute` link, rate limited per client and per artefact). `read` viewers receive live changes but their local edits are never sent.
- Use `__artefact.presence` for cursors and selections: they are ephemeral and should not grow the document.
- The document is independent of the DocumentDB and needs no `db_enabled`.
- Model shared state as Yjs types (`Y.Map` of plain JSON items, `Y.Array`, `Y.Text`); replace whole item values on change so concurrent edits of different items never conflict.
- Seed initial content only when the document is still empty after `await __artefact.yjs(...)`, and only if `!provider.readOnly`.
- The whiteboard template is a complete example: it mounts the real `@excalidraw/excalidraw@0.18.1` editor and keeps its scene in a shared `Y.Map` (`__artefact.yjs('board')`), with Excalidraw's own undo stack, presence cursors through `__artefact.presence`, and `viewModeEnabled` for `read` viewers.

## `window.__artefact` SSO Identity, Live-Reload & Dirty Control

```js
// Authenticated SSO identity (or { authenticated: false, role } on anonymous public links)
const me = await window.__artefact.getUser();
// -> { authenticated: true, id, email, display_name, groups: [...], role }

window.__artefact.version;       // integer: currently rendered version number
window.__artefact.artefactId;    // UUID of this artefact
window.__artefact.basePath;      // capability asset base path
window.__artefact.page;          // slug of the currently rendered page ("" for the root page)
window.__artefact.isDirty();     // boolean: true if any form input or manual flag is dirty
window.__artefact.setDirty(true);  // blocks auto-reload; shows Shadow-DOM update toast instead
window.__artefact.setDirty(false); // if a newer version arrived while dirty, triggers reload
window.__artefact.reload();        // requests Host Shell to reload the sandboxed frame
window.__artefact.cdn;             // base URL of the shared library host: https://cdn.<artefact domain>/libs/
window.__artefact.lib('d3@7.9.2/d3.mjs'); // absolute URL of a library file (see runtime-libraries.md)
await window.__artefact.export('pdf');    // export current page ('pdf' | 'pptx'); signed-in sessions only
window.__artefact.theme;                  // resolved viewer theme: 'light' | 'dark' | null (before ready)
const stop = window.__artefact.onThemeChange((theme) => applyTheme(theme)); // called immediately and on change
```

## Storage & cookies

Each artefact runs on its own origin (`https://<uuid>.<artefact domain>`), so `localStorage`, `sessionStorage` and `IndexedDB` are isolated per artefact and shared between the viewer and the studio. Prefer them, or the artefact DocumentDB (`window.artefactDB`), for persistent state.

Do **not** use cookies as a trusted store. All artefacts of one Capsilo instance share the artefact domain (same site, different origins), so a malicious artefact can set a cookie with `Domain=<artefact domain>` that your JavaScript will see in `document.cookie`. The server sets no cookies on artefact hosts and ignores any cookie it receives there; authentication is the Host Shell's `tab_token`, not a cookie.

If cookies are unavoidable:
- use **host-only** cookies (no `Domain` attribute) with the `__Host-` prefix, which requires `Secure`, `Path=/` and no `Domain`; other artefacts cannot overwrite them;
- validate values read back before trusting them.

## Multi-file ES Module + SPA Pattern (Per-artefact Origin)

In `index.html`, you may use root-relative URLs (`/css/app.css`, `/js/main.mjs`, `/_runtime/libs/mermaid.min.js`) — the renderer rewrites HTML `src`/`href` attributes automatically.

Inside JavaScript ES modules (`/js/main.mjs`), **always use relative imports** (`import { renderBoard } from './board.mjs';`) because JS module specifiers are resolved against the module URL, not HTML attribute rewriting!

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>My SPA Artefact</title>
  <link rel="stylesheet" href="css/app.css" />
</head>
<body>
  <div id="app"></div>
  <script type="module" src="js/main.mjs"></script>
</body>
</html>
```

`/_runtime/artefact.js` provides real `localStorage` / `sessionStorage` / `IndexedDB` scoped to the artefact's own origin (with an in-memory fallback when the browser blocks third-party storage) and a legacy History API shim for opaque origins. If you use `history.pushState` routing, read the route from `location.pathname`; the hash shim only applies if the document ever runs in an opaque origin.

## Patching a Single File via MCP

When iterating on a multi-file artefact (including binary images or bundled scripts), always use `mode: "patch"`:

```json
{
  "artefact_id": "<uuid>",
  "mode": "patch",
  "message": "Fix filter query in board view",
  "files": [
    {
      "path": "js/board.mjs",
      "content": "export function renderBoard() { /* updated */ }"
    }
  ],
  "delete_paths": ["js/old-helper.mjs"]
}
```

Untouched files (`index.html`, `css/app.css`, `assets/logo.png`) are copied forward into the new version automatically.

## MCP Tools Quick Reference

| Area | Tools | Min role |
|---|---|---|
| Context | `whoami`, `get_skill` (install/update this skill), resource `artefact://sdk-docs` | authenticated |
| Templates | `list_templates`, `create_from_template` | authenticated |
| Folders | `list_folders`, `create_folder`, `rename_folder`, `delete_folder` | folder owner |
| Artefacts | `list_artefacts` (`project`, `limit`/`offset`), `list_projects`, `get_artefact` (manifest + pages; `paths`/`include_content` for contents), `read_file`, `list_artefact_versions` | `read` (projects: owner/editor) |
| Search | `search_artefacts` (`query` 2-200 chars, `limit` ≤ 50, `cursor`): full-text over title, description and current text files, accent/case-insensitive, `"phrases"`, `OR`, `-exclusion`; returns `rank`, plain-text `snippet`, `highlights`, `next_cursor` | `read` (owned, shared, org-wide) |
| Versions | `diff_versions` (`artefact_id`, `from`, `to`): per-file `status` (`added`/`removed`/`modified`/`binary_changed`), `additions`, `deletions` and a unified `diff` text; capped, `truncated: true` when cut | `read` |
| Template updates | `check_template_update` (per page: `status`, `added`, `replaced`, `removed`, `rules_added`, `conflicts` with `resolvable` and a unified `diff`, `default_rule`, `db_expected`, and the `version` to send back), `apply_template_update` (`expected_version`, `resolutions` page → path → `mine`/`template`): one new version, new DocumentDB collection rules added; existing rules, the `default` policy, the entry file (`entry_file_removed` conflicts are always kept) and the DocumentDB switch are never changed | `editor` |
| Named versions | `label_version` (`artefact_id`, `version`, `label` ≤ 80 chars, empty clears) | `editor` |
| Authoring | `create_artefact` (`files` and/or `pages`), `create_upload_url`, `edit_artefact_file` (exact string replace), `update_artefact_files` (`expected_version`), `rollback_artefact_version` (publishes a new version copying the old files); always pass `origin` | `editor` (create: any) |
| Preview | `create_preview_url` (single-use, read-only link with `#capsilo-preview=` fragment) | `read` |
| Pages | `add_page`, `update_page`, `reorder_pages`, `delete_page` | `editor` |
| Fork | `fork_artefact` (current files + DocumentDB rules, never data/shares/comments) | `editor`, or `read` with `allow_remix` |
| Admin | `update_artefact_metadata` (omitted fields kept, `allow_remix`, `project`), `delete_artefact` (to the trash, restorable for 30 days by default) | `owner` |
| Trash | `list_trash`, `restore_artefact` (public access stays off after a restore) | `owner` |
| Sharing | `list_shares`, `share_artefact`, `unshare_artefact` (`principal`: email, user ID or group), `set_public_access` | `owner` |
| Notifications | `list_notifications`, `watch_artefact`, `unwatch_artefact` | authenticated (`watch`/`unwatch`: `read`) |
| Comments | `list_comments` (replies have `parent_id`), `read_all_comments`, `add_comment` (`page` slug; supports `point`/`text`/`element` anchors), `reply_comment` (answer a thread root); both accept `mentions` (emails or user IDs of people who already have access), `resolve_comment` (whole thread), `list_change_requests`, `claim_change_request`, `complete_change_request`, `decline_change_request` (editor+; `add_comment` takes `kind: "request"` and `assignee`) | `read` (`resolve`: thread author/`editor`+) |
| DocumentDB read | `docdb_stats`, `docdb_list_documents`, `docdb_query_documents`, `docdb_get_document` | `read` |
| DocumentDB rules | `docdb_get_rules` (read+), `docdb_set_rules` (owner) | |
| DocumentDB write | `docdb_put_document`, `docdb_delete_document` | `contribute` |
| DocumentDB provision | `docdb_enable` | `owner` |
| Visitor files | `list_visitor_files` (no `bucket`: buckets, editor+), `read_visitor_file` (text/CSV/JSON only, 64 KB; untrusted data), `files_get_rules` | `read` |
| Visitor file admin | `set_visitor_uploads`, `delete_visitor_file` | `editor` |
| Visitor file rules & data quota | `files_set_rules`, `set_data_quota` | `owner` |
