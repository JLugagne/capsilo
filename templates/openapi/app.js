import { h, user, canEdit, act, toast, plural, deferWhileEditing, debounce } from 'oa-ui';

const METHODS = ['get', 'put', 'post', 'delete', 'patch', 'options', 'head'];
const METHOD_TONE = { get: 'oa-badge--ok', post: 'oa-badge--accent', put: 'oa-badge--warn', patch: 'oa-badge--warn', delete: 'oa-badge--danger' };
const MAX_SPEC = 200000;
const SAMPLE = {
  openapi: '3.0.3',
  info: { title: 'Beacon Tasks API', version: '1.0.0', description: 'A small sample API for managing tasks. Edit the spec to document your own.' },
  servers: [{ url: '/v1', description: 'Relative base path' }],
  tags: [{ name: 'tasks', description: 'Create and track tasks' }],
  paths: {
    '/tasks': {
      get: {
        tags: ['tasks'], summary: 'List tasks', operationId: 'listTasks',
        parameters: [
          { name: 'status', in: 'query', required: false, description: 'Only return tasks with this status', schema: { type: 'string', enum: ['open', 'done'] } },
          { name: 'limit', in: 'query', required: false, description: 'Maximum number of items', schema: { type: 'integer', maximum: 100 } },
        ],
        responses: { 200: { description: 'A page of tasks', content: { 'application/json': { schema: { type: 'array', items: { $ref: '#/components/schemas/Task' } } } } } },
      },
      post: {
        tags: ['tasks'], summary: 'Create a task', operationId: 'createTask',
        requestBody: { required: true, content: { 'application/json': { schema: { $ref: '#/components/schemas/NewTask' } } } },
        responses: { 201: { description: 'Created', content: { 'application/json': { schema: { $ref: '#/components/schemas/Task' } } } }, 400: { description: 'Invalid payload' } },
      },
    },
    '/tasks/{id}': {
      get: {
        tags: ['tasks'], summary: 'Get a task', operationId: 'getTask',
        parameters: [{ name: 'id', in: 'path', required: true, schema: { type: 'string', format: 'uuid' } }],
        responses: { 200: { description: 'The task', content: { 'application/json': { schema: { $ref: '#/components/schemas/Task' } } } }, 404: { description: 'Not found' } },
      },
      delete: { tags: ['tasks'], summary: 'Delete a task', deprecated: true, parameters: [{ name: 'id', in: 'path', required: true, schema: { type: 'string' } }], responses: { 204: { description: 'Deleted' } } },
    },
  },
  components: {
    schemas: {
      NewTask: { type: 'object', required: ['title'], properties: { title: { type: 'string', description: 'Short summary' }, priority: { type: 'string', enum: ['low', 'normal', 'high'] } } },
      Task: { allOf: [{ $ref: '#/components/schemas/NewTask' }, { type: 'object', properties: { id: { type: 'string', format: 'uuid' }, subtasks: { type: 'array', items: { $ref: '#/components/schemas/Task' } } } }] },
    },
  },
};

const me = await user();
const editor = canEdit(me);
const docEl = document.getElementById('doc');
const navEl = document.getElementById('nav');
const headActionsEl = document.getElementById('head-actions');
const filterEl = h('input', { id: 'filter', type: 'search', 'aria-label': 'Filter operations', placeholder: 'Filter operations' });
let spec = SAMPLE;
let specDoc = null;
let sampleMode = true;
let filter = '';

const sampleBadgeEl = h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample');
const filterWrapEl = h('div', { class: 'oa-field' }, filterEl);
const editBtnEl = editor ? h('button', { type: 'button', class: 'oa-edit-only', onclick: openEditor }, 'Edit spec') : null;
headActionsEl.replaceChildren(...[sampleMode ? sampleBadgeEl : null, filterWrapEl, editBtnEl].filter(Boolean));

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const FORBIDDEN_KEYS = new Set(['__proto__', 'constructor', 'prototype']);

function resolve(ref) {
  if (typeof ref !== 'string' || !ref.startsWith('#/')) return null;
  let cur = spec;
  for (const part of ref.slice(2).split('/')) {
    const key = part.replace(/~1/g, '/').replace(/~0/g, '~');
    if (FORBIDDEN_KEYS.has(key)) return null;
    if (!cur || typeof cur !== 'object' || !Object.prototype.hasOwnProperty.call(cur, key)) return null;
    cur = cur[key];
  }
  return cur && typeof cur === 'object' ? cur : null;
}

function schemaItem(name, required, sch, seen, depth) {
  const line = h('div', { class: 'row-line' });
  const li = h('li', null, line);
  if (name != null) line.append(h('span', { class: 'api-name' }, name));
  if (!sch || typeof sch !== 'object') { line.append(h('span', { class: 'api-type' }, 'any')); return li; }
  let node = sch;
  if (sch.$ref) {
    const refName = str(sch.$ref).split('/').pop();
    const target = resolve(sch.$ref);
    if (!target) { line.append(h('span', { class: 'oa-badge oa-badge--warn' }, 'unresolved ' + refName)); return li; }
    line.append(h('span', { class: 'oa-badge oa-badge--outline' }, refName));
    if (seen.includes(sch.$ref) || depth > 6) { line.append(h('span', { class: 'desc' }, 'recursive reference')); return li; }
    seen = seen.concat(sch.$ref);
    node = target;
  }
  const combo = ['allOf', 'oneOf', 'anyOf'].find((k) => Array.isArray(node[k]));
  const kids = [];
  if (combo) {
    line.append(h('span', { class: 'api-type' }, { allOf: 'all of', oneOf: 'one of', anyOf: 'any of' }[combo]));
    for (const sub of node[combo].slice(0, 12)) kids.push(schemaItem(null, false, sub, seen, depth + 1));
  } else {
    let type = str(node.type || (node.properties ? 'object' : 'any'));
    if (node.format) type += ' (' + str(node.format, 40) + ')';
    line.append(h('span', { class: 'api-type' }, type));
    if (Array.isArray(node.enum)) line.append(h('span', { class: 'desc' }, 'one of ' + node.enum.slice(0, 20).map(String).join(', ')));
    if (node.type === 'array' || node.items) kids.push(schemaItem('items', false, node.items, seen, depth + 1));
    if (node.properties && typeof node.properties === 'object') {
      const req = Array.isArray(node.required) ? node.required : [];
      for (const [pn, sub] of Object.entries(node.properties).slice(0, 60)) kids.push(schemaItem(pn, req.includes(pn), sub, seen, depth + 1));
    }
  }
  if (required) line.append(h('span', { class: 'oa-badge oa-badge--danger' }, 'required'));
  if (node.description) line.append(h('span', { class: 'desc' }, str(node.description)));
  if (kids.length) li.append(h('ul', null, kids));
  return li;
}

function schemaBlock(sch) {
  return h('div', { class: 'schema-box' }, h('ul', { class: 'schema' }, schemaItem(null, false, sch, [], 0)));
}

function content(c) {
  if (!c || typeof c !== 'object') return null;
  return Object.entries(c).slice(0, 6).map(([type, v]) => h('div', { class: 'oa-stack oa-stack--sm' }, h('span', { class: 'api-media' }, type), schemaBlock(v && v.schema)));
}

function methodBadge(method) {
  return h('span', { class: 'oa-badge api-method ' + (METHOD_TONE[method] || 'oa-badge--outline') }, method);
}

function codeTone(code) {
  const c = String(code)[0];
  return c === '2' ? 'oa-badge--ok' : c === '4' ? 'oa-badge--warn' : c === '5' ? 'oa-badge--danger' : 'oa-badge--outline';
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('Copied', { tone: 'ok' });
  } catch (_) {
    toast('Copy is not available here. Select the text instead.', { tone: 'danger' });
  }
}

function opEl(id, path, method, op, shared) {
  const params = [].concat(shared || [], op.parameters || []).map((p) => (p && p.$ref ? resolve(p.$ref) : p)).filter(Boolean);
  const body = op.requestBody && op.requestBody.$ref ? resolve(op.requestBody.$ref) : op.requestBody;
  const resp = Object.entries(op.responses && typeof op.responses === 'object' ? op.responses : {});
  const summary = h('summary', null,
    methodBadge(method),
    h('span', { class: 'path' + (op.deprecated ? ' dep' : '') }, path),
    op.deprecated ? h('span', { class: 'oa-badge oa-badge--warn' }, 'Deprecated') : null,
    h('span', { class: 'summary-text' }, str(op.summary)));
  return h('details', { class: 'op oa-card oa-card--flush', id }, summary, h('div', { class: 'body' },
    h('div', { class: 'oa-row oa-row--between' },
      op.operationId ? h('span', { class: 'oa-muted oa-small' }, 'Operation ID ', h('code', null, str(op.operationId, 120))) : h('span'),
      h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => copy(method.toUpperCase() + ' ' + path) }, 'Copy endpoint')),
    op.description ? h('p', { class: 'oa-prewrap' }, str(op.description)) : null,
    params.length ? h('div', null, h('h3', null, 'Parameters'), h('ul', { class: 'api-params' }, params.map((p) => h('li', null,
      h('div', { class: 'head' },
        h('span', { class: 'api-name' }, str(p.name, 120)),
        h('span', { class: 'api-type' }, str((p.schema && (p.schema.type || str(p.schema.$ref).split('/').pop())) || '', 80)),
        h('span', { class: 'oa-badge oa-badge--outline' }, str(p.in, 20)),
        p.required ? h('span', { class: 'oa-badge oa-badge--danger' }, 'required') : null),
      p.description ? h('span', { class: 'oa-muted oa-small' }, str(p.description)) : null)))) : null,
    body ? h('div', null, h('h3', null, 'Request body' + (body.required ? ' (required)' : '')), content(body.content)) : null,
    resp.length ? h('div', null, h('h3', null, 'Responses'), resp.map(([code, r]) => {
      const rr = r && r.$ref ? resolve(r.$ref) : r;
      return h('div', { class: 'api-resp' },
        h('div', { class: 'head' }, h('span', { class: 'oa-badge code ' + codeTone(code) }, str(code, 8)), h('span', null, str(rr && rr.description))),
        content(rr && rr.content));
    })) : null));
}

function collect() {
  const groups = new Map();
  let n = 0;
  for (const [path, item] of Object.entries(spec.paths)) {
    if (!item || typeof item !== 'object') continue;
    for (const method of METHODS) {
      const op = item[method];
      if (!op || typeof op !== 'object') continue;
      const hay = (path + ' ' + method + ' ' + (op.summary || '') + ' ' + (op.operationId || '') + ' ' + (Array.isArray(op.tags) ? op.tags : []).join(' ')).toLowerCase();
      if (filter && !hay.includes(filter)) continue;
      const tag = str((Array.isArray(op.tags) && op.tags[0]) || 'default', 80);
      if (!groups.has(tag)) groups.set(tag, []);
      groups.get(tag).push({ id: 'op-' + (n++), path, method, op, shared: item.parameters });
    }
  }
  return groups;
}

function jump(id) {
  const el = document.getElementById(id);
  if (!el) return;
  el.open = true;
  el.scrollIntoView({ block: 'start', behavior: 'smooth' });
}

function render() {
  document.getElementById('sub').textContent = spec && spec.info ? str(spec.info.title || 'API', 120) + ' · version ' + str(spec.info.version || '–', 40) : 'API reference';
  if (sampleMode) {
    if (!sampleBadgeEl.parentNode) headActionsEl.insertBefore(sampleBadgeEl, filterWrapEl);
  } else if (sampleBadgeEl.parentNode) {
    sampleBadgeEl.remove();
  }
  const notice = document.getElementById('notice');
  notice.replaceChildren(...(sampleMode && editor ? [h('div', { class: 'oa-callout oa-edit-only' }, h('div', { class: 'oa-stack oa-stack--sm' },
    h('strong', null, 'This is a sample API'),
    h('span', null, 'Everyone sees it until you save your own spec. Keep it to edit it, or paste your OpenAPI document with Edit spec.'),
    h('div', { class: 'oa-row' }, h('button', { type: 'button', class: 'oa-btn--primary', onclick: keepSample }, 'Keep this sample'))))] : []));
  if (!spec || typeof spec !== 'object' || !spec.paths || typeof spec.paths !== 'object') {
    navEl.replaceChildren();
    docEl.replaceChildren(h('div', { class: 'oa-empty' }, h('h3', null, 'Not a valid OpenAPI document'), h('p', null, 'The saved spec has no "paths" object.')));
    return;
  }
  const info = spec.info || {};
  const groups = collect();
  const tagDesc = new Map((Array.isArray(spec.tags) ? spec.tags : []).map((t) => [t && t.name, t && t.description]));
  const servers = Array.isArray(spec.servers) ? spec.servers.filter((s) => s && s.url) : [];
  let total = 0;
  groups.forEach((ops) => { total += ops.length; });
  navEl.replaceChildren(...Array.from(groups, ([tag, ops]) => h('div', null, h('h2', null, tag), ops.map((o) => h('button', { type: 'button', onclick: () => jump(o.id) },
    methodBadge(o.method), h('span', { class: 'api-nav__path' }, o.path))))));
  docEl.replaceChildren(
    h('div', { class: 'oa-card api-info oa-stack oa-stack--sm' },
      h('div', { class: 'oa-row' }, h('h2', null, str(info.title || 'API', 160)), h('span', { class: 'oa-badge oa-badge--outline' }, 'v' + str(info.version || '?', 40)), h('span', { class: 'oa-muted oa-small' }, plural(total, 'operation'))),
      info.description ? h('p', { class: 'oa-prewrap oa-muted' }, str(info.description, 3000)) : null,
      servers.length ? h('div', { class: 'oa-stack oa-stack--sm' }, servers.slice(0, 6).map((s) => h('span', { class: 'api-server' },
        h('span', { class: 'oa-muted oa-small' }, str(s.description, 80) || 'Server'), h('code', null, str(s.url, 300)),
        h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', 'aria-label': 'Copy server URL ' + str(s.url, 80), onclick: () => copy(str(s.url, 300)) }, 'Copy')))) : null),
    ...Array.from(groups, ([tag, ops]) => h('div', { class: 'api-tag oa-stack oa-stack--sm' }, h('h2', null, tag),
      tagDesc.get(tag) ? h('span', { class: 'oa-muted' }, str(tagDesc.get(tag), 300)) : null,
      ops.map((o) => opEl(o.id, o.path, o.method, o.op, o.shared)))),
    ...(groups.size === 0 ? [h('div', { class: 'oa-empty' }, h('h3', null, 'No operation matches'), h('p', null, 'Try another filter.'),
      h('button', { type: 'button', onclick: () => { filterEl.value = ''; filter = ''; render(); } }, 'Clear filter'))] : []));
}

async function load() {
  try {
    specDoc = await window.artefactDB.get('spec', 'main');
    if (specDoc && specDoc.data && typeof specDoc.data.text === 'string') {
      spec = JSON.parse(specDoc.data.text);
      sampleMode = false;
    }
  } catch (_) {
    if (!specDoc) { spec = SAMPLE; sampleMode = true; }
  }
  request();
}

async function keepSample() {
  const r = await act(() => window.artefactDB.put('spec', 'main', { text: JSON.stringify(SAMPLE) }, specDoc ? specDoc.version : undefined), { success: 'Sample saved, you can now edit it', onConflict: load });
  if (r.ok) await load();
}

const editorEl = document.getElementById('editor');
const specEl = document.getElementById('spec');
const msgEl = document.getElementById('msg');

function openEditor() {
  specEl.value = JSON.stringify(spec, null, 2);
  msgEl.textContent = '';
  editorEl.hidden = false;
  specEl.focus();
}

filterEl.addEventListener('input', () => { filter = filterEl.value.trim().toLowerCase(); render(); });
document.getElementById('cancel').addEventListener('click', () => { editorEl.hidden = true; });
document.getElementById('file').addEventListener('change', async (e) => {
  const f = e.target.files && e.target.files[0];
  if (f) specEl.value = await f.text();
});
document.getElementById('save').addEventListener('click', async () => {
  let parsed;
  try { parsed = JSON.parse(specEl.value); } catch (err) { msgEl.textContent = 'Invalid JSON: ' + err.message; return; }
  if (!parsed || typeof parsed !== 'object' || typeof parsed.paths !== 'object' || !parsed.paths) { msgEl.textContent = 'The document needs a "paths" object.'; return; }
  const text = JSON.stringify(parsed);
  if (text.length > MAX_SPEC) { msgEl.textContent = 'Spec too large (200 KB max).'; return; }
  msgEl.textContent = '';
  const r = await act(() => window.artefactDB.put('spec', 'main', { text }, specDoc ? specDoc.version : undefined), { success: 'Spec saved', onConflict: load });
  if (!r.ok) return;
  specDoc = r.value;
  spec = parsed;
  sampleMode = false;
  editorEl.hidden = true;
  render();
});

const request = deferWhileEditing(render, docEl);
await load();
window.artefactDB.subscribe('spec', debounce(load, 150));
