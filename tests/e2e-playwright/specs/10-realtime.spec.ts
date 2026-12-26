import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  BOB,
  CleanupTracker,
  createArtefactAPI,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('10 — Real-time collaboration', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('artefactDB.subscribe streams filtered DocumentDB changes into the sandboxed frame', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const html = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Live feed</title></head>
<body>
  <p id="state">starting</p>
  <ol id="events"></ol>
  <script>
  const seen = [];
  let live = false;
  window.artefactDB.subscribe('cards', { done: false }, (evt) => {
    if (evt.id === 'probe') { live = true; document.getElementById('state').textContent = 'live'; return; }
    const li = document.createElement('li');
    li.textContent = evt.type + ':' + evt.id + (evt.filtered ? ':filtered' : '') + (evt.document ? ':' + evt.document.data.title + ':' + evt.document.mine : '');
    document.getElementById('events').appendChild(li);
  });
  (async function probe() {
    while (!live) {
      await window.artefactDB.put('cards', 'probe', { done: false, title: 'probe' }).catch(() => {});
      await new Promise((r) => setTimeout(r, 400));
    }
  })();
  </script>
</body>
</html>`;

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW live feed',
      db_enabled: true,
      files: [{ path: 'index.html', mime_type: 'text/html', content: html }],
    });

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(frame.locator('#state')).toHaveText('live', { timeout: 15_000 });

    const docURL = (id: string) => `${APP_URL}/api/v1/artefacts/${art.id}/db/collections/cards/documents/${id}`;
    let r = await context.request.put(docURL('c1'), { data: { data: { done: false, title: 'Ship it' } } });
    expect(r.ok()).toBeTruthy();
    await expect(frame.locator('#events li')).toHaveText(['put:c1:Ship it:true'], { timeout: 10_000 });

    r = await context.request.put(docURL('c1'), { data: { data: { done: true, title: 'Ship it' } } });
    expect(r.ok()).toBeTruthy();
    await expect(frame.locator('#events li').nth(1)).toHaveText('delete:c1:filtered', { timeout: 10_000 });

    r = await context.request.delete(docURL('c1'));
    expect(r.status()).toBe(204);
    await expect(frame.locator('#events li').nth(2)).toHaveText('delete:c1', { timeout: 10_000 });

    expect(getErrors()).toEqual([]);
  });

  test('__artefact.presence shows other viewers and relays ephemeral messages', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const html = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Presence</title></head>
<body>
  <p id="self"></p>
  <p id="peers"></p>
  <p id="cursor"></p>
  <p id="inbox"></p>
  <button id="wave" type="button">wave</button>
  <button id="move" type="button">move</button>
  <script>
  const p = window.__artefact.presence;
  p.onChange((peers) => {
    document.getElementById('self').textContent = p.self() ? p.self().name : '';
    document.getElementById('peers').textContent = peers.map((x) => x.name).sort().join(',');
    const withCursor = peers.find((x) => x.state && x.state.cursor);
    document.getElementById('cursor').textContent = withCursor ? withCursor.name + '@' + withCursor.state.cursor.x : '';
  });
  p.onMessage((m) => { document.getElementById('inbox').textContent = m.from.name + ':' + m.data.emoji; });
  document.getElementById('wave').addEventListener('click', () => p.send({ emoji: 'wave' }));
  document.getElementById('move').addEventListener('click', () => p.set({ cursor: { x: 42 } }));
  </script>
</body>
</html>`;

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW presence',
      files: [{ path: 'index.html', mime_type: 'text/html', content: html }],
    });
    const share = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'user', principal: BOB.email, role: 'read' },
    });
    expect(share.ok(), await share.text()).toBeTruthy();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await bobPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const aliceFrame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    const bobFrame = bobPage.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');

    await expect(aliceFrame.locator('#peers')).toHaveText(BOB.displayName, { timeout: 15_000 });
    await expect(bobFrame.locator('#peers')).toHaveText(ALICE.displayName, { timeout: 15_000 });
    await expect(aliceFrame.locator('#self')).toHaveText(ALICE.displayName);
    await expect(page.getByTestId('presence-avatar')).toHaveCount(1);
    await expect(page.getByTestId('presence-avatars')).not.toContainText('@');

    await bobFrame.locator('#move').click();
    await expect(aliceFrame.locator('#cursor')).toHaveText(`${BOB.displayName}@42`, { timeout: 10_000 });
    await aliceFrame.locator('#wave').click();
    await expect(bobFrame.locator('#inbox')).toHaveText(`${ALICE.displayName}:wave`, { timeout: 10_000 });

    await bobCtx.close();
    await expect(aliceFrame.locator('#peers')).toHaveText('', { timeout: 15_000 });
    await expect(page.getByTestId('presence-avatar')).toHaveCount(0);

    expect(getErrors()).toEqual([]);
  });

  test('__artefact.yjs merges concurrent edits live and persists them', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const html = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Shared notes</title></head>
<body>
  <p id="state">loading</p>
  <p id="notes"></p>
  <input id="who" />
  <button id="add" type="button">add</button>
  <script>
  (async () => {
    const provider = await window.__artefact.yjs('notes');
    const list = provider.doc.getArray('items');
    const render = () => { document.getElementById('notes').textContent = list.toArray().slice().sort().join(','); };
    list.observe(render);
    render();
    document.getElementById('state').textContent = provider.readOnly ? 'read-only' : 'ready';
    document.getElementById('add').addEventListener('click', () => list.push([document.getElementById('who').value]));
  })().catch((e) => { document.getElementById('state').textContent = 'error:' + e.message; });
  </script>
</body>
</html>`;

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW shared notes',
      files: [{ path: 'index.html', mime_type: 'text/html', content: html }],
    });
    const share = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'user', principal: BOB.email, role: 'contribute' },
    });
    expect(share.ok(), await share.text()).toBeTruthy();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await bobPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const aliceFrame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    const bobFrame = bobPage.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(aliceFrame.locator('#state')).toHaveText('ready', { timeout: 15_000 });
    await expect(bobFrame.locator('#state')).toHaveText('ready', { timeout: 15_000 });

    await aliceFrame.locator('#who').fill('alice');
    await bobFrame.locator('#who').fill('bob');
    await aliceFrame.locator('#add').click();
    await bobFrame.locator('#add').click();
    await expect(aliceFrame.locator('#notes')).toHaveText('alice,bob', { timeout: 10_000 });
    await expect(bobFrame.locator('#notes')).toHaveText('alice,bob', { timeout: 10_000 });

    await bobPage.reload({ waitUntil: 'networkidle' });
    await expect(bobFrame.locator('#notes')).toHaveText('alice,bob', { timeout: 15_000 });

    await bobCtx.close();
    expect(getErrors()).toEqual([]);
  });
});
