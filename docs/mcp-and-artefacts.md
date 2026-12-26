# MCP Server, Browser Runtime & Agent Skill

## 1. Connecting to the MCP server

The MCP server (Streamable HTTP, JSON-RPC 2.0) is exposed at `https://app.<domain>/mcp` (or `http://localhost:8080/mcp` under Docker Compose) and **always runs on the `backend` pod**.

Two authentication methods are supported (both inherit your RBAC rights and your SSO/SAML groups):

### Option A — Personal Access Token (PAT)

1. Log in to the dashboard → **MCP & API Keys** tab.
2. Generate a PAT (`oat_...`).
3. Configure your client:

**Claude Code CLI:**
```bash
claude mcp add --transport http capsilo https://app.<domain>/mcp \
  --header "Authorization: Bearer oat_YOUR_TOKEN"
```

**Codex (`~/.codex/config.toml`, token read from `CAPSILO_PAT`):**
```toml
[mcp_servers.capsilo]
url = "https://app.<domain>/mcp"
bearer_token_env_var = "CAPSILO_PAT"
```

**OpenCode (`~/.config/opencode/opencode.json`):**
```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "capsilo": {
        "type": "remote",
        "url": "https://app.<domain>/mcp",
        "oauth": false,
        "headers": { "Authorization": "Bearer {env:CAPSILO_PAT}" }
      }
    }
  }
}
```

**Antigravity (`agy`):**
```bash
agy mcp add --type http -H "Authorization: Bearer oat_YOUR_TOKEN" capsilo https://app.<domain>/mcp
```

**Cursor (`~/.cursor/mcp.json`):**
```json
{
  "mcpServers": {
    "capsilo": {
      "url": "https://app.<domain>/mcp",
      "headers": {
        "Authorization": "Bearer oat_YOUR_TOKEN"
      }
    }
  }
}
```

**VS Code / Copilot (`~/.copilot/mcp-config.json`):**
```json
{
  "mcpServers": {
    "capsilo": {
      "type": "http",
      "url": "https://app.<domain>/mcp",
      "headers": { "Authorization": "Bearer ${CAPSILO_PAT}" },
      "tools": ["*"]
    }
  }
}
```

**Claude Desktop / claude.ai:** add a custom connector (Settings → Connectors) with `https://app.<domain>/mcp`; it signs in through OAuth (Option B), no PAT needed.

The **MCP & API Keys** tab shows these snippets with your server URL and freshly generated token filled in.

### Option B — OAuth 2.1 + PKCE (automatic MCP discovery)

OAuth 2.1-compatible clients automatically discover authentication via:
- `GET /.well-known/oauth-protected-resource` (RFC 9728, advertised in `WWW-Authenticate` on `401`)
- `GET /.well-known/oauth-authorization-server` (RFC 8414)
- `POST /oauth/register` (Dynamic Client Registration)
- `GET/POST /oauth/authorize` (redirects to your Authentik SSO when not logged in)
- `POST /oauth/token` (PKCE S256 mandatory)

---

## 2. Available MCP tools (65 tools + resources)

| Category | Tools | Required role |
|---|---|---|
| **Context** | `whoami`, `get_skill` (install/update the companion skill), resources `artefact://sdk-docs` and `skill://capsilo-mcp/*` | authenticated |
| **Folders** | `list_folders`, `create_folder`, `rename_folder`, `delete_folder` (moves the folder's artefacts and subfolders to the root). In the dashboard, deleting a folder asks whether to keep its artefacts (same behaviour) or delete them too: `DELETE /api/v1/folders/{id}?contents=delete` moves every artefact of the folder and its subfolders to the trash, then deletes the subfolders; an artefact that cannot be deleted stops the call before any folder is removed. | owner |
| **Read** | `list_artefacts` (supports `public_only`), `get_artefact`, `list_artefact_versions` | `read`+ |
| **Search** | `search_artefacts` (`query`, optional `limit` up to 50 and `cursor`): PostgreSQL full-text search (`simple` configuration + `unaccent`, so language-neutral, accent- and case-insensitive; `websearch_to_tsquery` syntax: `"phrase"`, `OR`, `-word`) over the title and description (weight A) and the text files of the current version (weight C: HTML text, CSS, JS, JSON, SVG, Markdown, CSV; binaries, source maps and `artefact.json` skipped, at most 200 KB per artefact). Only artefacts the caller can read through ownership, a user/group share or organization access are searched (never trashed ones, never ones only reachable by a public link). Results are ranked (`ts_rank`) with the caller's `role`, a plain-text `snippet` and its matched `highlights`, and a `next_cursor`. Same engine as `GET /api/v1/search?q=&limit=&cursor=`, which returns the snippet as segments (`[{text, match}]`) that the SPA renders as text with `<mark>` elements. | `read`+ |
| **Versions** | `diff_versions` (`artefact_id`, `from`, `to`): files `added` / `removed` / `modified` / `binary_changed` with addition and deletion counts and a unified line diff per text file, computed server-side ([go-udiff](https://github.com/aymanbagabas/go-udiff)) and capped (5000 lines, 1 MB of text, 512 KB per file, 4 KB per line; `truncated: true` when a cap is hit; unchanged files are only counted). Same engine as `GET /api/v1/artefacts/{id}/versions/{from}/diff/{to}`, whose hunks are structured lines the SPA renders as text. | `read`+ |
| **Named versions** | `label_version` (`artefact_id`, `version`, `label`): names a version (at most 80 characters, no control characters, empty clears it); labels show in `list_artefact_versions` and the SPA history. Same as `PATCH /api/v1/artefacts/{id}/versions/{n}` `{"label": "..."}`. | `editor`+ |
| **Editing** | `create_artefact` (`kind`: `code` / `document` / `presentation`), `update_artefact_files` (`patch`/`replace`), `rollback_artefact_version` (restores an old version by publishing a NEW version with its files: history is never rewritten) | `editor`+ (creation: everyone) |
| **Templates** | `list_templates`, `create_from_template` (`template`, `title`, optional `db_enabled` defaulting to the template's). Starters (25 built in: whiteboard, presentation, document, motion, app-db, blank and the 19 roadmap templates `kanban`, `poll`, `retro`, `availability`, `okr`, `mindmap`, `csv`, `sheet`, `calculator`, `openapi`, `notebook`, `status`, `postmortem`, `adr`, `roadmap`, `scrolly`, `quiz`, `tutorial`, `review`) live in `templates/<key>/` (`manifest.json` + files, `{{title}}` HTML-escaped and `{{title_json}}` as a JS string literal) and are embedded in the binary; administrators add custom templates (stored in the database) and switch any template off from the admin console, and disabled templates disappear from the catalogue; artefact owners publish a snapshot of an artefact as a template for the organisation or one of their groups (sharing panel, `POST /api/v1/artefacts/{id}/templates`), and the catalogue of each caller only holds built-in, administrator, organisation templates and those of the groups the caller belongs to at call time (each entry carries `scope`: `builtin`, `admin`, `org` or `group` with `group`), other keys answer not found; the SPA creation dialog and `GET /api/v1/templates` use the same catalogue, and `POST /api/v1/artefacts` accepts `template` instead of `files`. Every user also finds an "Examples" dashboard folder with one private example artefact per enabled built-in or administrator template, created once when the dashboard first loads (`POST /api/v1/examples/ensure`) and never again after deletion; the dashboard "Add examples" button (`POST /api/v1/examples`) re-adds the missing ones and moves back into the folder the examples left at the root (for example after the folder was deleted, which moves its artefacts to the root). These are plain artefacts owned by the user, editable and deletable like any other; there is no MCP tool for them. | authenticated |
| **Template updates** | `check_template_update` (`artefact_id`): for each page created from a template (root page `""`, other pages by slug), `status` `up_to_date` / `update_available` / `template_unavailable` (deleted, switched off, or a group template the caller is no longer a member of), the files the update would add, replace and remove, the DocumentDB collections it would add (page prefix included), the `conflicts` (files changed both here and in the template, with `resolvable` and a unified `diff` from this artefact's file to the template's), `default_rule: {current, template}` when the template's default DocumentDB policy differs from the artefact's, and `db_expected: true` when the template enables a DocumentDB that is off here, plus the `version` the report was computed on. An upgrade never removes or renames an entry file (artefact or page): a template that drops or renames it yields an `entry_file_removed` conflict (`resolvable: false`) that is always kept, and the template's new entry file is added like any file; it never changes the `default` policy (an `artefact.json` added or taken from the template loses its `default`) and never enables the DocumentDB. `apply_template_update` (`artefact_id`, `expected_version` required, optional `resolutions` mapping a page to `{path: "mine" or "template"}`; unlisted conflicts keep "mine") publishes ONE new version through the normal publish path (quota, limits, TSX builds; provenance source `template-upgrade`), adds the new DocumentDB collection rules without ever changing or removing existing ones, and moves the recorded base so kept files are not flagged again until the template changes. Same as `GET/POST /api/v1/artefacts/{id}/template-update` (the SPA shows a "Template update available" banner with the diffs rendered as text). Errors: `STALE_VERSION` (409), `NO_TEMPLATE_UPDATE` (409), `EXPECTED_VERSION_REQUIRED` and `INVALID_TEMPLATE_RESOLUTION` (400, also for `"template"` on an `entry_file_removed` conflict). The server records, per page, the template key, the title it was rendered with and the SHA-256 of every rendered file when an artefact or page is created from a template (forks copy it); administrators replace the files of their templates (`PUT /api/v1/admin/templates/{key}/files`, a zip or an artefact they can edit, audited as `template.replace_files`; built-ins upgrade with the server binary) and owners update a gallery publication (`PUT /api/v1/artefacts/{id}/templates/{key}`, event `template.update`; `published_at` keeps the first publication and `updated_at` records the update). | `editor`+ |
| **Preview** | `create_preview_url`: single-use, read-only link valid 5 minutes (`<app>/a/<id>#capsilo-preview=<ticket>`) that renders the artefact chromeless in its real sandbox without signing in, for headless-browser screenshots. The ticket travels in the URL fragment (never sent to the server or logged), is stripped from the address bar on load, and is exchanged once like a viewer ticket. | `read`+ |
| **Presigned upload** | `create_upload_url`: single-use URL valid 5 minutes for `curl -F "path=@file" URL` (no token). With `artefact_id` (an ID or any link to the artefact) the upload publishes a new version; without it, `title` is required and the upload creates the artefact with the files as version 1. Browser requests (any `Origin`) are refused; only the token hash is stored; the token is redacted from logs. A lone `zip` form field (`curl -F "zip=@site.zip"`) is expanded server-side within the same limits (at most 500 files, per-file and per-version sizes measured on the real uncompressed bytes, no traversal paths, symlinks or duplicates). | `editor`+ (creation: everyone) |
| **Fork** | `fork_artefact`: copies the current version (files, kind, entry file, DocumentDB rules) into a new artefact owned by the caller, in their root folder, as version 1, with `forked_from` set. DocumentDB data, shares, comments and public access are never copied. Readers can fork only when the owner sets `allow_remix` (which hands them the sources). | `editor`+, or `read`+ with `allow_remix` |
| **Administration** | `update_artefact_metadata` (partial: omitted fields are kept; `folder_id: ""` moves to the root; `allow_remix`), `delete_artefact` (moves the artefact to the trash: `404` everywhere and public access cut at once) | `owner` |
| **Trash** | `list_trash` (`deleted_at`, `purge_at`), `restore_artefact` (versions, shares, comments and DocumentDB come back; public access stays `none`). Entries are purged for good after `artefacts.trash_retention` (30 days by default, `0` = immediate hard delete) by a loop on the backend pod; the SPA has a Trash view with "Delete for good" (`DELETE /api/v1/trash/{id}`) and "Empty trash" (`DELETE /api/v1/trash`, confirmed in a dialog, returns `{"purged": n}`), which purge the artefacts with their versions, shares, comments and DocumentDB at once. Emptying only touches the caller's own trash; an artefact that fails to purge stays in the trash and the next call or the purge loop retries it. | `owner` |
| **Sharing** | `list_shares`, `share_artefact`, `unshare_artefact`, `set_public_access` (`none`/`read`/`contribute`). Public `contribute` (anonymous DocumentDB writes) requires `confirm_anonymous_write: true` and always expires (24h by default, max 30 days, `public_access_expires_at`); public `read` expires only when asked (max 365 days). Expired access is enforced as `none` on both pods. The response carries `warnings` when the DocumentDB becomes publicly readable/writable. The public link password (`PUT/DELETE /api/v1/artefacts/{id}/public-password`) and the daily view counts (`GET /api/v1/artefacts/{id}/views`) are REST/SPA only: no MCP tool ever sets or reads a password. | `owner` |
| **Comments** | `list_comments` (replies carry `parent_id`), `add_comment` (with localized `anchor_data`: word/phrase/HTML tag/slide), `reply_comment` (one level of replies; the anchor lives on the thread root); both take an optional `mentions` array of emails or user IDs (only users who can already read the artefact are notified, others are silently ignored), `resolve_comment` (resolves or reopens the whole thread; a reply ID targets its root). Deleting a thread root deletes its replies. Authenticated users only. | `read`+ (`resolve`: thread author or `editor`+) |
| **Agent loop** | `read_all_comments` (optional `artefact_id`, `since` as RFC 3339, `limit`, `cursor`): unresolved threads (root plus `replies`, `last_activity`) across every artefact the caller can edit (owned, or shared as `editor`+ with the user or a group), newest activity first, paginated; a filter on an artefact the caller cannot edit is a 404. `watch_artefact` / `unwatch_artefact` (`artefact_id`) set the same explicit watch as `PUT /api/v1/artefacts/{id}/watch`. `list_notifications` (`unread_only`, `limit` up to 100, `mark_read`) returns the inbox of `GET /api/v1/notifications` with the unread count; entries of artefacts the caller can no longer read are hidden. | `editor`+ (`read_all_comments`), `read`+ (`watch_artefact`, `unwatch_artefact`) |
| **Change requests** | `add_comment` with `kind: "request"` (and optional `assignee`: `any_agent`, an email or a user ID of a user who can edit; a user assignee needs `editor`+, else `400 INVALID_ASSIGNEE`) files a request on a thread root. `list_change_requests` (optional `artefact_id`, `status` `open`, `in_progress`, `done` or `declined` (default open and in_progress; done and declined are opt-in history with `resolved_version` / `status_reason`), `assigned_to_me`, `any_agent`, `limit`, `cursor`): requests with anchor, page, body and `replies` on every artefact the caller can edit, newest first (`requests`, `next_cursor`, each with the artefact `current_version`). `claim_change_request` (`open` to `in_progress`; claims never expire), `complete_change_request` (`resolved_version`, an existing version number, required) and `decline_change_request` (`reason` required, at most 500 characters). Completing or declining resolves the thread and posts a "Done in version N" / "Declined: reason" reply authored by the caller; the author is notified (`change_request.done` / `change_request.declined`); claiming notifies the author (`change_request.claimed`), reopening the author and a user assignee (`change_request.reopened`), withdrawing a user assignee (`change_request.withdrawn`). Agent loop: list, claim, edit the artefact (publish a version), complete with that version, or decline with a reason; never complete without publishing. Over REST: `POST /api/v1/artefacts/{id}/comments` with `kind: "request"`, `POST .../comments/{cid}/request/claim`, `complete`, `decline`, `reopen`, `withdraw` `PATCH .../comments/{cid}/request` (`assignee`) and `GET .../assignee-candidates?q=` (editor+: users who can edit, display name and email). Errors: `USE_REQUEST_STATUS` (plain resolve of a request), `INVALID_RESOLVED_VERSION`, `REQUEST_REASON_REQUIRED`, `NOT_A_CHANGE_REQUEST` (400), `REQUEST_STATE_CONFLICT` (409). | `read`+ (file, withdraw your own), `editor`+ (claim, complete, decline, reopen, assign, list) |
| **DocumentDB** | `docdb_stats`, `docdb_list_documents`, `docdb_query_documents` (filters `$gt/$icontains/$or/...` + `sort` + `total`), `docdb_get_document` | `read`+ |
| **DocumentDB rules** | `docdb_get_rules`, `docdb_set_rules` (per-collection policy: `owner_write` default, `open`, `append_only`, `read_own`, `editor_only`; editors and owners bypass them) | `read`+ / `owner` |
| **DocumentDB writes** | `docdb_put_document`, `docdb_delete_document` (subject to the collection rules) | `contribute`+ |
| **DocumentDB activation** | `docdb_enable` | `owner` |
| **Visitor files** | `set_visitor_uploads` (`enabled`: turn visitor uploads on or off; turning on needs the owner below their storage quota), `list_visitor_files` (`bucket`, `mine`, `limit`, `offset`; without `bucket`, the buckets holding files with their policy, count and bytes, editor+), `read_visitor_file` (metadata, plus the content of text, CSV and JSON files capped at 64 KB with `truncated`; images, audio, video and PDF are never returned; the content is untrusted visitor data), `delete_visitor_file` | `read`+ (bucket listing, `set_visitor_uploads`, `delete_visitor_file`: `editor`+) |
| **Visitor file rules** | `files_get_rules`, `files_set_rules` (per-bucket policy, same names as the DocumentDB rules: `owner_write` default, `open`, `append_only`, `read_own`, `editor_only`; editors and owners bypass them) | `read`+ / `owner` |

**Zip export & import.** Editors and owners download any version with `GET /api/v1/artefacts/{id}/versions/{n}/export.zip` (viewer "Zip" button, History tab); readers get `403` since sources are never handed to them. Archives come back in through a presigned upload (`zip` field) or the "Import zip" option of the creation dialog, which unzips in the browser and sends the files through the regular, fully validated creation API.

---

## 3. Injected browser SDK (`/_runtime/artefact.js`)

Automatically injected into every HTML page served by the renderer (no need to add it in the source code):

### `window.artefactDB` (isolated PostgreSQL DocumentDB)

```js
const stats = await window.artefactDB.stats();
const docs  = await window.artefactDB.list('notes', { filter: { archived: false }, limit: 50, offset: 0 });
const res   = await window.artefactDB.query('posts', {
  where: {
    status: 'open',
    votes: { $gte: 5 },
    title: { $icontains: 'sso' },
    $or: [{ pinned: true }, { tags: { $contains: 'urgent' } }],
  },
  sort: [
    { field: 'pinned', dir: 'desc', type: 'boolean' },
    { field: 'votes', dir: 'desc', type: 'number' },
    { field: 'created_at', dir: 'desc' },
  ],
  limit: 20,
  offset: 0,
}); // -> { items: [...], total: 42 }
const one   = await window.artefactDB.get('notes', 'note-1');
const saved = await window.artefactDB.put('notes', 'note-1', { text: 'Hello', archived: false }, one?.version);
await window.artefactDB.delete('notes', 'note-1');
```

**Live updates.** `window.artefactDB.subscribe(collection, [where], cb)` returns an unsubscribe function and calls `cb` with `{type: 'put', document}` or `{type: 'delete', id, filtered?}` for every committed write, whoever made it (viewers, MCP, API). The document engine publishes the change with `pg_notify` inside the write transaction; each renderer replica loads the document once and fans it out over the Host Shell WebSocket, filtered per viewer with the collection rules (`read_own` documents only reach their author and editors) and stamped with that viewer's `mine`. The `where` filter (query operators) runs in the browser. WebSocket sessions are re-validated every 30 seconds, so revoked shares and expired public links stop receiving events.

- `403` on `put`/`delete`: the user only has the `read` role, or (`code: DOCDB_POLICY_DENIED`) the collection rule forbids the write.
- Every document carries `mine: true` when the current viewer created it.

#### Collection access rules

Each collection has a policy enforced server-side inside the SQL statement; editors and owners bypass every rule.

| Policy | Contributors (incl. anonymous public contributors) can |
|---|---|
| `owner_write` (default) | create documents; update/delete only their own |
| `open` | create, update, delete any document |
| `append_only` | create only |
| `read_own` | `owner_write` + only see their own documents |
| `editor_only` | nothing (editors only) |

Anonymous visitors get a per-tab pseudonym: the Host Shell generates a random key in the app origin's `sessionStorage` and sends it as `X-OA-Anon-Key` (never exposed to the artefact); the renderer derives `anon:<hash(artefact, key)>`, unlinkable across artefacts. Owners set rules with `docdb_set_rules`, `PUT /api/v1/artefacts/{id}/db/rules`, the studio DocumentDB tab, or an `artefact.json` manifest (`{"docdb":{"rules":{...}}}`) applied when the owner publishes (`MANIFEST_IGNORED` warning otherwise).
- `413` (`QUOTA_EXCEEDED`): maximum DocumentDB size quota reached.
- `409` (`VERSION_CONFLICT`): optimistic locking conflict (`expectedVersion`).

### `window.artefactFiles` (visitor file uploads)

Editors and owners turn uploads on (studio toggle, `set_visitor_uploads`, `PUT /api/v1/artefacts/{id}/visitor-uploads` `{"enabled": true}`; off by default). Signed-in visitors with `contribute`+ can then upload; anonymous visitors never can (`401 SIGN_IN_REQUIRED`), but anyone who can read the artefact, public readers included, can list and display files.

```js
const f    = await window.artefactFiles.upload('photos', input.files[0], { name: 'holiday.jpg' });
const page = await window.artefactFiles.list('photos', { mine: false, limit: 50, offset: 0 }); // { items, total }
const meta = await window.artefactFiles.get('photos', f.id);
img.src    = window.artefactFiles.url(f.id);           // /t/<token>/_files/<id>, same origin
await window.artefactFiles.download(f.id);              // saves the file through the artefact frame
await window.artefactFiles.delete('photos', f.id);
```

- Items carry `id`, `bucket`, `page`, `name`, `content_type`, `size`, `sha256`, `created_at`, `mine`; editors and owners also get `created_by_name`.
- Buckets match `^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`; pages get their own buckets (`<slug>--<name>`), prefixed transparently like DocumentDB collections.
- `url(id)` works in `<img>`, `<audio>`, `<video>` and `fetch` (no CSP change needed). Files are served with `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'` and, for non-media types, `Content-Disposition: attachment`; no `Range` requests yet.
- The type is sniffed from the bytes, never taken from the browser: PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, UTF-8 text, CSV and JSON (must parse). SVG, HTML, XML, scripts and anything else are refused.
- Errors: `401 SIGN_IN_REQUIRED`, `403 FILES_POLICY_DENIED` (bucket rule), `409 UPLOADS_DISABLED`, `413 FILE_TOO_LARGE` (over `artefacts.visitor_file_max_bytes`, 10 MiB by default; the Host Shell refuses it before sending), `413 QUOTA_EXCEEDED` (the artefact data quota is shared by DocumentDB and visitor files; owners set it with `PUT /api/v1/artefacts/{id}/data-quota`, MCP `set_data_quota` or the studio Settings, DocumentDB on or off), `415 UNSUPPORTED_FILE_TYPE`, `400 INVALID_BUCKET` / `EMPTY_FILE` / `INVALID_FILE_NAME`, `429 RATE_LIMITED` (30 uploads per minute per user, 120 per artefact).
- No live feed yet (`artefactFiles.subscribe` is a follow-up): poll `list` or signal new files through the DocumentDB.

#### Bucket access rules

Same policies as the DocumentDB collection rules (`owner_write` default: contributors upload and delete their own files; `open`; `append_only`; `read_own`: `owner_write` + non-editors only list and open their own files, enforced on serving too; `editor_only`), set by the owner only, like the DocumentDB rules, with `files_set_rules`, `PUT /api/v1/artefacts/{id}/visitor-files/rules`, the studio Files panel, or `artefact.json`. As with `docdb.rules`, the owner's create or publish replaces every bucket rule (the default goes back to `owner_write`), while an editor's publish leaves the rules unchanged and returns a `MANIFEST_IGNORED` warning:

```json
{ "files": { "photos": "read_own", "submissions": "append_only" } }
```

While uploads are off, files stay readable and only editors and owners delete them. Editors moderate from the studio Files panel (`GET /api/v1/artefacts/{id}/visitor-files/buckets`, `GET /api/v1/artefacts/{id}/visitor-files?bucket=`, `DELETE /api/v1/artefacts/{id}/visitor-files/{file_id}`) or MCP. Visitor files count toward the owner's storage (`visitor_files_bytes` in `/api/v1/me/usage`), which only gates turning uploads on.

### `window.__artefact` (SSO identity, live reload & dirty detection)

- **Logged-in user identity (SSO)** — ideal for forums, votes or collaborative apps:
  ```js
  const me = await window.__artefact.getUser();
  // Logged-in user: { authenticated: true, id, email, display_name, groups, role }
  // Anonymous visitor (public link): { authenticated: false, role }
  ```
- All `<input>`, `<textarea>`, `<select>` and `[contenteditable]` are tracked automatically (including dynamically added ones) and reset on `submit`/`reset`.
- For editable state outside an HTML form (canvas, JS draft), call:
  ```js
  window.__artefact.setDirty(true);  // blocks auto-reload and shows the Shadow DOM banner
  window.__artefact.setDirty(false); // re-enables reload (and reloads if a version is waiting)
  ```

### `window.__artefact.export` (PDF & PowerPoint download)

Sandboxed artefacts cannot call `window.print()` (no `allow-modals`). Export buttons call the platform instead:

```js
try {
  const { filename } = await window.__artefact.export('pdf'); // or 'pptx'
} catch (err) {
  // err.code: SIGN_IN_REQUIRED (anonymous public-link visitor), EXPORT_BUSY,
  // PPTX_UNAVAILABLE (not a deck), RATE_LIMITED, INVALID_ARGUMENT, EXPORT_FAILED, EXPORT_TIMEOUT
}
```

- Only signed-in viewers with `read` or more can export; the Host Shell records the export (activity log `export.pdf` / `export.pptx`, 12 per minute per user) before the file is built, and the viewer toolbar offers the same "Export" menu.
- **PDF**: a page with `section.slide` elements gives one page per slide (each slide is shown as active, with every `[data-step]` revealed); any other page is captured whole and cut into A4 portrait pages.
- **PPTX**: only for decks. A `slides.json` presentation downloads an editable deck built by the server (titles, bullets, notes; images are not embedded); an HTML deck gives one picture per slide, with `data-notes` as speaker notes.
- Elements with the `oa-no-print` class are blanked in the capture, and elements with `data-oa-export-ignore` are left out (use them for toolbars and buttons). The capture loads html2canvas-pro, jsPDF and pptxgenjs from the library host on first use; it cannot see cross-origin iframes (there are none: `frame-src 'none'`) and draws web fonts inside SVG `foreignObject` labels with fallback fonts.

### `window.__artefact.presence` (who is here, cursors, ephemeral messages)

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

Presence is relayed by the renderer over the Host Shell WebSocket and between renderer replicas through PostgreSQL `LISTEN/NOTIFY` (`artefact_presence`); replicas announce their peers every 30 seconds so tabs drop the peers of a replica that died. The viewer header shows the other viewers as avatars.

### `window.__artefact.yjs` (real-time co-editing with Yjs)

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

The server never parses Yjs. Writers send batched updates to the renderer (`/_r/<id>/_db/crdt/<name>`), which appends them to a bounded log per document and relays them to every subscribed tab over the WebSocket (and to the other renderer replicas through `LISTEN/NOTIFY` on `artefact_crdt`). When the log grows past 200 updates or 512 KiB, a writer uploads a merged snapshot that replaces the log up to its position (compare-and-swap, so concurrent compactions are harmless). Tabs track the log position and reload what they missed after a gap or a reconnection.

### Artefact types (`code` · `document` · `presentation`)

- **`code`**: HTML/JS/CSS/SPA bundles + DocumentDB.
- **`document` (Word)**: rich TipTap WYSIWYG editor (`document.html`), `.docx` import/export and PDF export (`index.html` generated automatically when created via MCP with only `document.html`).
- **`presentation` (PowerPoint)**: 16:9 slide editor (`slides.json`), themes, layouts, presenter notes, fullscreen mode, `.pptx` import/export and PDF export (interactive `index.html` generated automatically).

### Runtime libraries (`cdn.<artefact domain>`)

The frontend pod serves pinned, self-hosted libraries from one shared origin, `https://cdn.<artefact domain>/libs/<name>@<version>/<file>`. That host serves only these static files (GET/HEAD, `Access-Control-Allow-Origin: *`, `Cross-Origin-Resource-Policy: cross-origin`, immutable cache): never artefact files, cookies, the app or any API. The artefact CSP allows it in `script-src`, `style-src`, `img-src`, `font-src` and `connect-src`, and adds `'wasm-unsafe-eval'` so WebAssembly compiles; `'unsafe-eval'` is never allowed.

| Library | Bare import | CDN path below `/libs/` |
|---|---|---|
| Preact 11.3.0 (+ hooks, compat, jsx-runtime; `react`, `react-dom`, `react/jsx-runtime` alias compat) | `preact`, `preact/hooks`, `preact/compat`, `preact/jsx-runtime` | `preact@11.3.0/*.mjs` |
| htm 3.1.1 | `htm`, `htm/preact` | `htm@3.1.1/htm.mjs`, `preact.mjs` |
| D3 7.9.2 | `d3` | `d3@7.9.2/d3.mjs` |
| Observable Plot 0.6.19 | `@observablehq/plot` | `plot@0.6.19/plot.mjs` |
| marked 18.4.2 | `marked` | `marked@18.4.2/marked.mjs` |
| DOMPurify 3.5.1 | `dompurify` | `dompurify@3.5.1/purify.mjs` |
| PapaParse 5.7.2 | `papaparse` | `papaparse@5.7.2/papaparse.mjs` |
| Lucide 1.94.0 | `lucide` | `lucide@1.94.0/lucide.mjs` |
| Three.js 0.187.0 | `three`, `three/addons/OrbitControls.js`, `three/addons/GLTFLoader.js` | `three@0.187.0/three.module.js`, `addons/` |
| Leaflet 1.9.4 (no tile proxy: bundle tiles/images in the artefact) | `leaflet` | `leaflet@1.9.4/leaflet.esm.js`, `leaflet.js`, `leaflet.css` |
| PDF.js 6.5.438 | `pdfjs-dist` | `pdfjs@6.5.438/pdf.min.mjs`, `pdf.worker.min.mjs`, `standard_fonts/` |
| sql.js 1.17.0 | (classic script) | `sql.js@1.17.0/sql-wasm.js`, `sql-wasm.wasm` |
| Shiki 4.6.1 | `shiki` | `shiki@4.6.1/shiki.mjs` |
| Apache Arrow 17.0.0 | `apache-arrow` | `apache-arrow@17.0.0/arrow.mjs` |
| html2canvas-pro 2.6.8 (used by `__artefact.export`) | `html2canvas-pro` | `html2canvas-pro@2.6.8/html2canvas-pro.mjs` |
| jsPDF 4.2.1 (used by `__artefact.export`; optional canvg/DOMPurify/html2canvas imports removed) | `jspdf` | `jspdf@4.2.1/jspdf.mjs` |
| pptxgenjs 4.0.1 (used by `__artefact.export`) | `pptxgenjs` | `pptxgenjs@4.0.1/pptxgen.mjs` |
| oa-ui 1.0.1 (first-party UI helpers; its stylesheet is `/_runtime/libs/oa-ui@1/oa-ui.css`, see below) | `oa-ui` | `oa-ui@1.0.1/oa-ui.mjs` |
| Excalidraw 0.18.1 + React 19.3.1 (self-contained ESM, no bare imports; powers the `whiteboard` starter) | (load with `__artefact.lib(...)` + `import()`) | `excalidraw@0.18.1/index.mjs`, `index.css`, `chunks/`, `fonts/`, `LICENSE.txt`, `THIRD_PARTY_NOTICES.md`, `FONT_LICENSES.md` |
| DuckDB-WASM 1.32.0 (Docker image only) | | `duckdb-wasm@1.32.0/duckdb-browser.mjs`, `*.wasm`, `*.worker.js` |
| Pyodide 314.0.8 + NumPy, pandas, matplotlib (Docker image only, no micropip) | | `pyodide@314.0.8/pyodide.mjs` |

- **Bare imports**: the renderer injects a `<script type="importmap">` into every HTML document that has no import map of its own, so module scripts can `import { h, render } from 'preact'`.
- **`window.__artefact.lib(path)`** returns the absolute URL of a library file and **`window.__artefact.cdn`** the base URL, for classic scripts, `locateFile`, workers and WASM. Never hard-code the host: it differs per instance.
- **Not available**: DuckDB-WASM and Pyodide come from the Docker image (`/usr/share/capsilo/libs`, `CAPSILO_RUNTIME__EXTRA_LIBS_DIR`). A binary run without that directory answers `404`; artefacts should probe with `fetch(url, { method: 'HEAD' })` and show "not available on this instance".
- The skill reference `references/runtime-libraries.md` (served by `get_skill`) has a snippet for each library. The libraries are rebuilt with `tools/cdnlibs` (`npm ci && npm run build`, pinned versions) and committed under `internal/pkg/cdnlibs/libs/`.

### Template kit (`oa-ui`)

Starters and artefacts share one look and feel, maintained by the platform:

- **Stylesheet** `/_runtime/libs/oa-ui@1/oa-ui.css`, served same-origin like the other `/_runtime/libs/` files so it loads before first paint. It defines the `--oa-*` tokens (light and dark values following `<html data-oa-theme>`, which the runtime sets from the viewer's theme and updates live, with a `prefers-color-scheme` fallback), bundles the Geist font (SIL OFL 1.1) and styles native controls plus `oa-*` components (page, cards, tables, badges, tabs, empty states, dialog, toasts). `/_runtime/libs/` is cached for one day, so a kit fix reaches existing artefacts within a day; breaking changes get a new major path (`oa-ui@2`).
- **JS helpers** `import … from 'oa-ui'` (CDN library host, versioned path through the import map): `onTheme`/`token`/`palette` for canvas, SVG and chart colours, `user`/`canWrite`/`canEdit` (sets `<html data-oa-role>` so `oa-write-only`, `oa-edit-only` and `oa-read-only` elements show or hide), `confirm()` (a `<dialog>`: `window.confirm` is blocked in the sandbox), `act()`/`toast()`/`errorMessage()` for write feedback, `h()`/`deferWhileEditing()` for rendering.
- Source: `internal/renderer/inbound/http/libs/oa-ui@1/` (CSS, fonts) and `tools/cdnlibs/oa-ui/` (JS, copied by `npm run build`). Skill reference: `references/oa-ui.md`.
- `tests/templates-preview` renders every starter against a stubbed runtime (no Docker stack): `npm --prefix tests/templates-preview ci && npm --prefix tests/templates-preview test`.

### TSX/JSX build on publish

- Every `.tsx`, `.jsx` and `.ts` file of a published version (not `.d.ts`, at most 64) is an entry point bundled to the same path with a `.js` extension (`src/app.tsx` → `src/app.js`): ESM, not minified, inline source map. Reference the output from HTML: `<script type="module" src="src/app.js"></script>`. Sources are kept.
- JSX uses the automatic runtime of Preact (`preact/jsx-runtime`). Local imports are relative (`./components/Button`, extensions `.tsx .ts .jsx .js .mjs .json` and `index.*` are tried). Bare imports are allowed only for the runtime libraries of the CDN host (`preact`, `preact/hooks`, `preact/compat`, `htm`, `react`, `react-dom`, `react-dom/client`, `react/jsx-runtime` aliased to Preact compat, and the other libraries listed above) and are rewritten to their absolute `cdn.<artefact domain>` URLs. Anything else is a build error: absolute paths, `../` outside the artefact files, URLs, `node:` modules, npm packages, CSS or HTML imports (link them from HTML), and `import()`/`require()` with a computed path (template literal or concatenation). A `tsconfig.json` or `package.json` among the files is ignored.
- Derived files carry `generated_from` (their source path) in every file manifest (REST `files[].generated_from`, MCP write results and `get_artefact`); the studio shows them read-only. They start with a `// Generated by Capsilo from "<source>"` banner: sending them back unchanged (studio, MCP replace, zip import) is not a conflict, they are rebuilt, and they disappear when their source is deleted. Edit the source, never the output.
- A build failure rejects the whole publish with `400 BUILD_FAILED` and esbuild's diagnostics (`file:line:col: message`); an authored file at an output path (e.g. both `app.tsx` and a hand-written `app.js`) gives `400 BUILD_OUTPUT_CONFLICT`. Builds time out after 10 s; each source is at most 1 MiB, and one user runs one build at a time (`409 BUILD_IN_PROGRESS` for a concurrent publish with TSX/JSX). A source too deeply nested to compile is rejected with `400 BUILD_FAILED`.
- The build only transforms text on the backend; the output runs exclusively inside the sandboxed artefact frame under the artefact CSP, like any other artefact script. The CDN URLs embed the instance's artefact domain: if it changes, publish again to rebuild.

### SPA & CSP best practices

- The default CSP blocks external CDNs: use the platform libraries above, or include your JS/CSS dependencies directly in the artefact files.
- Prefer relative URLs (`style.css`, `js/app.mjs`): the renderer injects `<base href="/t/<token>/">`, so they resolve correctly even after History API routing (`/dashboard/42`). Root-relative URLs (`/style.css`) are only rewritten in HTML `src`/`href` attributes, not in CSS `url()`, `srcset`, JS `import` or `fetch()`.
- Every write (`create_artefact`, `update_artefact_files`, presigned uploads) returns a file manifest without contents (derived TSX/JSX outputs carry `generated_from`) plus non-blocking `warnings` (`ABSOLUTE_PATH`, `MISSING_FILE`, `EXTERNAL_RESOURCE`, `FRAME_BLOCKED`).

---

## 4. Companion skill `capsilo-mcp`

The server distributes a ready-made skill that teaches AI agents how to build artefacts with it. The skill sources live in `skills/capsilo-mcp/` (`.agents/skills/capsilo-mcp` is a symlink to it) and are embedded in the server binary.

**The skill version is always the server version** (one semver, taken from the git tag). The server stamps it into the `metadata.version` field of the SKILL.md frontmatter and returns it as `serverInfo.version` in the MCP `initialize` response, together with an `instructions` string telling the agent to call `get_skill` when its installed skill is missing or stale.

Ways to install and update it:

- **MCP tool `get_skill`** (any MCP agent): call it with the optional `installed_version` argument. It returns `up_to_date`, the install locations and, when the skill is missing or stale, every file to write. The skill files are also exposed as MCP resources (`skill://capsilo-mcp/<path>`).
- **Zip download** (public, no authentication; `null` and artefact origins are refused like on every `/api/v1` route): `GET /api/v1/skills/capsilo-mcp.zip`, linked from the "Access tokens & MCP" page of the app. `GET /api/v1/skills` returns the name, version and download URL as JSON.
  - Claude Code: unzip into `~/.claude/skills/` (user) or `.claude/skills/` (project).
  - Claude.ai: upload the zip under Settings > Capabilities > Skills.
  - Other agents: unzip into `.agents/skills/`.

The server version comes from `capsilo --version`. Build the image with `--build-arg VERSION=x.y.z` (the release workflow derives it from the git tag); without it the version is `0.0.0-dev`.
