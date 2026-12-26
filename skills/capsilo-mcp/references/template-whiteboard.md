# Template: Excalidraw Infinite Whiteboard

Build interactive whiteboards, architecture canvases, user-journey maps, mindmaps, and retrospective boards that run the **real `@excalidraw/excalidraw@0.18.1` editor** (MIT) — loaded as a pinned platform library from `cdn.<artefact_host>/libs/excalidraw@0.18.1/` via **`window.__artefact.lib(...)`** — with **`window.__artefact.yjs('board')`** for live co-editing and **`window.__artefact.presence`** for live cursors. It is the genuine Excalidraw engine, **not** a Rough.js canvas or a hand-drawn imitation.

The `whiteboard` template key, its `order: 1` and `db_enabled: false` are unchanged. Artefacts created from the previous custom-canvas starter keep their own file copies and keep working.

## Why this beats static diagrams
- The full Excalidraw toolset: shapes, bound arrows, freehand drawing, text, images, frames, laser pointer, an infinite pan/zoom canvas, undo/redo, and PNG/SVG export.
- Multiple people edit one scene live: every peer sees element changes and cursors; the scene is saved automatically in the shared Yjs document.
- `read` viewers get Excalidraw's `viewModeEnabled` (view-only), while contributors keep the full editor.
- Comments are the platform's **standard artefact comments** (Pin / Text / HTML tag in the artefact topbar, backed by `/api/v1/.../comments`). The renderer's generic annotation overlay is injected into every artefact and works unchanged over the canvas. There is deliberately **no second, in-canvas comment system**.
- The Excalidraw main menu is disabled: the platform owns Open / Save / Export / Help, and Excalidraw's own menu links to third-party sites blocked by the artefact CSP.
- No new Host Shell RPC methods, no `/api/v1/*` proxying from the iframe, and the artefact CSP is unchanged.
- **AI pre-population**: the board IS Excalidraw. Pre-populate a scene with Excalidraw element JSON passed as `initialData.elements` — do not hand-draw it with a custom `{x, y, x2, y2}` arrow schema.

## Template files
- `index.html` — the visible root `<div id="board">` (the id is kept for compatibility), the sync/status pill `#oa-wb-status`, and the error banner `#oa-wb-error`.
- `board.js` — loads the pinned Excalidraw library (`excalidraw@0.18.1`) through `window.__artefact.lib(...)`, mounts the editor into `#board`, and wires Yjs, presence and the user's theme. It does not implement comments.
- `style.css` — full-viewport layout for the editor, light/dark variables for the status pill, and the rule that hides Excalidraw's main menu trigger.
- `manifest.json` — template metadata (`db_enabled: false`, `order: 1`, `entry_file: index.html`).
- The old `geometry.js` is deleted. There is no `<canvas id="board">`, no `#btn-style`, no "Sketchy / Clean FigJam" toggle, no emoji toolbar, and no in-canvas comment button, pins or composer.

## DOM hooks
- `#board` is a visible root `<div>`; Excalidraw mounts inside it and adds its own `.excalidraw` element.
- `board.js` sets `data-testid="whiteboard-ready"` on the root once the editor has mounted (use it to wait in Playwright).
- `#oa-wb-status` is the sync/status pill.
- `#oa-wb-error` is shown only when the CDN library is unavailable.

## Theme

The board follows the **user's** light/dark preference, not just `prefers-color-scheme`. The Host Shell pushes the resolved value (`light` or `dark`) over the already-authenticated MessageChannel port as `{ type: 'oa:theme', theme }` — once at handshake and again whenever `<html data-theme>` changes or the OS scheme changes. `runtime.js` sets `data-oa-theme` on the artefact document and exposes `window.__artefact.theme` / `window.__artefact.onThemeChange(cb)`. `board.js` resolves a sensible theme before first paint, passes it as Excalidraw's `theme` prop, and re-applies it live with `api.updateScene({ appState: { theme } })`. The scene background stays white in both themes: Excalidraw's dark theme inverts the canvas via CSS (`filter: invert(0.93) hue-rotate(180deg)`), so passing a dark `viewBackgroundColor` would be inverted back into a light grey canvas. Theme is local UI state: it is deliberately **not** stored in the shared Yjs document. The message is outbound and informational — no new RPC method, no CSP/sandbox change.

## Pre-populating a scene (`initialData.elements`)

The editor is the real `@excalidraw/excalidraw@0.18.1`, so pre-populate it with **Excalidraw element JSON**, not a hand-drawn `{x, y, x2, y2}` arrow schema. Pass the scene as `initialData.elements` when mounting, using the library's own element schema (`type`, `id`, `x`, `y`, `width`, `height`, `points`, bindings, stroke/background colors, and so on):

```js
const initialData = {
  elements: [
    // ... Excalidraw element objects (rectangle, diamond, arrow, text, ...)
  ],
};
// board.js seeds the shared Yjs document from these elements
// only when the board is empty and the viewer can write.
```

Point at the pinned library version `excalidraw@0.18.1` on the shared library host `cdn.<artefact_host>/libs/` through `window.__artefact.lib(...)`; never guess the host, it differs per instance (see `references/runtime-libraries.md`).

## Persistence & co-editing pattern
- `const provider = await window.__artefact.yjs('board');` resolves once the saved scene is loaded; the provider's `Y.Doc` holds a shared `Y.Map` of Excalidraw elements keyed by element id (referred to below as `map`). The Yjs document is independent of the DocumentDB, so no `db_enabled` is needed.
- If the map is empty and `!provider.readOnly`, seed the `initialData.elements` array inside one `provider.doc.transact(...)` (`map.set(el.id, el)` for each element).
- Apply the map to the Excalidraw scene and re-apply it in `map.observe(...)`; defer remote refreshes while the user is actively editing an element.
- On mutation, write only the changed elements (`map.set(id, element)`) and deleted ids (`map.delete(id)`) in one transaction with a local origin. Undo/redo is Excalidraw's own history; its changes flow back through `onChange` into the shared document.
- `provider.readOnly` is true for `read` viewers: pass `viewModeEnabled` to Excalidraw and discard local edits.
- Share cursors with `__artefact.presence.set({ cursor: { x, y } })` in scene coordinates and draw `peer.state.cursor` with `peer.color` and `peer.name`.
- No DocumentDB needed (`db_enabled: false`).
