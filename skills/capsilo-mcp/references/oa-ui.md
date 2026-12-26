# oa-ui — the look and feel of Capsilo

`oa-ui` is the platform's own UI kit. Use it for any artefact with a user interface (apps,
dashboards, forms, trackers) so it matches the app, follows the viewer's **light/dark theme
live**, works on phones and handles read-only viewers. It has two halves:

| Part | Include | What it gives |
|---|---|---|
| Stylesheet | `<link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css">` | Theme tokens, Geist font, styled native controls, layout and components |
| JS helpers | `import { … } from 'oa-ui'` in a `<script type="module">` | Theme hook, role gating, confirm dialog, toasts, error messages, DOM helper |

The stylesheet is same-origin (it loads before first paint, no flash); the JS is on the
CDN library host and resolved by the injected import map. Both are optional and
independent. Never copy the CSS into the artefact: linking it keeps the artefact in step
with platform fixes.

## Theme

The runtime sets `<html data-oa-theme="light|dark">` from the viewer's preference and
updates it live; the kit falls back to `prefers-color-scheme` before it arrives. Use the
tokens instead of hex colours and both themes work with no code:

```css
.card { background: var(--oa-surface); border: 1px solid var(--oa-border); color: var(--oa-fg); }
.hint { color: var(--oa-muted); }
```

| Tokens | Use |
|---|---|
| `--oa-bg`, `--oa-surface`, `--oa-surface-2`, `--oa-surface-hover` | page, cards, wells, hover |
| `--oa-border`, `--oa-border-strong` | dividers, control borders |
| `--oa-fg`, `--oa-fg-2`, `--oa-muted`, `--oa-faint` | text (faint is decorative only) |
| `--oa-accent`, `--oa-accent-strong`, `--oa-accent-soft`, `--oa-accent-border`, `--oa-accent-fg` | links, selection, highlights |
| `--oa-primary`, `--oa-primary-fg` | primary buttons (ink, not accent) |
| `--oa-ok`, `--oa-warn`, `--oa-danger` (+ `-soft`) | status; soft variants are backgrounds |
| `--oa-series-1` … `--oa-series-8` | categorical chart colours |
| `--oa-code-bg`, `--oa-code-fg` | code blocks (dark in both themes) |
| `--oa-font`, `--oa-font-mono`, `--oa-text-xs…3xl`, `--oa-space-1…7`, `--oa-radius*`, `--oa-shadow-*`, `--oa-ring` | type, spacing, shape |

Canvas, SVG drawn from JS, Chart.js and Mermaid cannot read CSS variables by themselves:
redraw them in `onTheme`.

```js
import { onTheme, token, palette } from 'oa-ui';
onTheme((theme) => {          // called now and on every change
  chart.options.scales.x.ticks.color = token('muted');
  chart.data.datasets.forEach((d, i) => { d.backgroundColor = palette()[i]; });
  chart.update();
});
```

## Components (CSS classes)

- **Page**: `<main class="oa-page">` (centered, responsive padding; `oa-page--narrow` 760px, `--wide` 1320px, `--full`).
  Header: `<header class="oa-header"><div class="oa-header__titles"><span class="oa-eyebrow">…</span><h1>…</h1><p class="oa-subtitle">…</p></div><div class="oa-row">actions</div></header>`.
- **Layout**: `oa-stack` (vertical gap, `--sm`/`--lg`), `oa-row` (wrapping row; `--between`, `--end`, `--nowrap`), `oa-spacer`, `oa-grid` (responsive cards, set `--oa-grid-min`), `oa-split` (sidebar + content, stacks on phones; `--oa-split-side`).
- **Surfaces**: `oa-card` (`--tight`, `--flush`, `--sunken`, `--interactive`), `oa-card__head`, `oa-list` (rows with dividers), `oa-callout` (`--ok`, `--warn`, `--danger`).
- **Buttons**: plain `<button>` is the secondary style. Add `oa-btn--primary`, `--accent`, `--ghost`, `--danger`, `--danger-solid`, `--sm`, `--lg`, `--icon`, `--block`. `<a class="oa-btn">` looks like a button.
- **Forms**: `input`, `select`, `textarea`, checkboxes, radios, ranges, file and colour inputs are styled without classes. Wrap with `<div class="oa-field"><label for=…>…</label><input id=…><span class="oa-hint">…</span></div>`; `oa-check` for a checkbox/radio label; `aria-invalid="true"` + `oa-error` for errors. Always give fields a visible label, not only a placeholder.
- **Status**: `oa-badge` (`--accent`, `--ok`, `--warn`, `--danger`, `--outline`), `oa-dot`, `oa-pill`, `oa-avatar`.
- **Data**: `<div class="oa-table-wrap"><table class="oa-table">` (sticky header, `class="num"` right-aligns numbers, `aria-sort` shows the sort arrow), `oa-stat` (`__label`, `__value`, `__delta`), `oa-progress` (`<div class="oa-progress oa-progress--ok" style="--oa-value:64"><span></span></div>`).
- **Navigation**: `oa-tabs` segmented control (`role="tablist"`, buttons with `role="tab"` and `aria-selected`), `oa-toolbar` (icon toolbar, `aria-pressed`, `oa-sep`).
- **Feedback**: `oa-empty` (`__icon`, `h3`, `p`, a call to action), `oa-skeleton`, `oa-spinner`, `kbd`.
- **Text**: `oa-muted`, `oa-faint`, `oa-small`, `oa-xs`, `oa-num` (tabular figures), `oa-mono`, `oa-truncate`, `oa-prewrap`, `oa-prose` (long-form text), `oa-sr-only`.
- **Print** forces the light theme and hides `oa-no-print`, toasts and toolbars. `prefers-reduced-motion` disables animations.

## Third-party widgets

The kit styles bare elements (`button`, `input`, `select`, headings, `kbd`…) in a cascade layer
named `oa-base`. Any unlayered CSS (yours or a library's) wins over it, but properties a library
leaves unset would still inherit the kit's look. When you embed a widget that brings its own UI
(an editor, a map, a diagram tool), opt its subtree out, including dialogs it portals to `<body>`:

```css
@layer oa-base {
  #editor *, body > .widget-portal, body > .widget-portal * { all: revert-layer; }
}
```

Kit component classes (`oa-btn--primary`, `oa-card`, …) stay outside the layer.

## Roles and read-only viewers

`await user()` resolves the visitor (never throws) and sets `<html data-oa-role>`; then:

- `oa-write-only` is hidden from readers (role `read`),
- `oa-edit-only` is hidden from readers and contributors (structure changes: editors and owners),
- `oa-read-only` is shown only to readers (for example `<span class="oa-pill oa-read-only">Read only</span>`).

```js
import { user, canWrite, canEdit, displayName } from 'oa-ui';
const me = await user();          // { authenticated, id?, display_name?, role }
if (canWrite(me)) { /* contribute, editor, owner */ }
if (canEdit(me)) { /* editor, owner */ }
```

Hide write controls from readers instead of letting them fail with `FORBIDDEN`.

## Writes, errors and confirmation

`window.confirm()` is blocked (artefacts run in a sandbox without modals): use `confirm()`.

```js
import { act, confirm, toast } from 'oa-ui';

if (await confirm({ title: 'Delete this card?', message: 'This cannot be undone.', confirmLabel: 'Delete', danger: true })) {
  await act(() => artefactDB.delete('cards', id), { success: 'Card deleted' });
}

const r = await act(() => artefactDB.put('cards', id, data, doc.version), { onConflict: reload });
if (!r.ok) return;                // the user already saw a toast with a human message
toast('Saved', { tone: 'ok' });  // tones: info (default), ok, danger
```

`act()` never throws: it shows a danger toast with `errorMessage(err)` (conflicts, missing
permission, rate limits, too large) and resolves to `{ ok, value }` or `{ ok: false, error, conflict }`.

## DOM and live updates

```js
import { h, svg, deferWhileEditing, debounce } from 'oa-ui';
const list = document.getElementById('list');
const render = deferWhileEditing(() => list.replaceChildren(...items.map((it) =>
  h('li', { class: 'oa-row', onclick: () => open(it) }, h('span', { class: 'oa-truncate' }, it.title)))), list);
artefactDB.subscribe('items', debounce(() => load().then(render), 150));
```

`h(tag, attrs, ...children)` inserts children as text, never as HTML, so user data is safe.
`deferWhileEditing` postpones a re-render while the user types in a field inside the
container, so teammates' changes never wipe a draft.

Formatting: `plural(n, 'vote')`, `formatDate(value, { time: true })`, `relativeTime(value)`,
`formatNumber(n)`, `initials(name)`.

## Minimal page

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>Team tracker</title>
  <link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css" />
</head>
<body>
  <main class="oa-page">
    <header class="oa-header">
      <div class="oa-header__titles"><h1>Team tracker</h1><p class="oa-subtitle" id="who">Loading…</p></div>
      <span class="oa-pill oa-read-only">Read only</span>
    </header>
    <section id="list" class="oa-stack"></section>
  </main>
  <script type="module" src="app.js"></script>
</body>
</html>
```
