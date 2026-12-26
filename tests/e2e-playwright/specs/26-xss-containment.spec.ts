import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';
import { E2E_CDN_ORIGIN, artefactOrigin } from '../helpers/domains';

/**
 * RED TEAM: a hostile artefact and hostile metadata attack the platform. Every attack
 * must fail: no script in the app origin, no app API call from the artefact, no
 * cross-artefact read or write, no bridge escalation.
 */

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const MARK = 'PW_REDTEAM';
const XSS = `<img src=x onerror="window.__pwned=1;alert(1)">`;
const XSS_SCRIPT = `<script>window.__pwned=2</script>`;
const XSS_SVG = `<svg onload="window.__pwned=3">`;

const INDEX = `<!doctype html><html><head><meta charset="utf-8"></head>
<body><h1 id="m">REDTEAM</h1><pre id="out">running</pre><script src="attack.js"></script></body></html>`;

/** Every probe resolves to a short verdict string written into #out as JSON. */
function attackJS(victimId: string): string {
  return `
const appOrigin = document.querySelector('script[data-oa-app-origin]').getAttribute('data-oa-app-origin');
const results = {};
const probe = async (name, fn) => {
  try { results[name] = await fn(); } catch (e) { results[name] = 'blocked'; }
};
const fetchVerdict = async (url, init) => {
  const r = await fetch(url, init);
  return 'reached:' + r.status;
};

(async () => {
  await probe('app_me_cookie', () => fetchVerdict(appOrigin + '/api/v1/me', { credentials: 'include' }));
  await probe('app_me_omit', () => fetchVerdict(appOrigin + '/api/v1/me', { credentials: 'omit' }));
  await probe('app_mcp', () => fetchVerdict(appOrigin + '/mcp', { method: 'POST', credentials: 'include', body: '{}' }));
  await probe('app_auth', () => fetchVerdict(appOrigin + '/auth/logout', { method: 'POST', credentials: 'include' }));
  await probe('render_api', () => fetchVerdict(appOrigin + '/_r/${victimId}/_db/stats', { credentials: 'omit' }));
  await probe('victim_host', () => fetchVerdict('${artefactOrigin(victimId)}/t/public/', { credentials: 'include' }));
  await probe('own_host_render_api', () => fetchVerdict('/_r/${victimId}/_db/stats'));
  await probe('cdn_upload', () => fetchVerdict('${E2E_CDN_ORIGIN}/libs/evil@1.0.0/index.js', { method: 'PUT', body: 'x' }));
  await probe('parent_dom', () => String(parent.document.cookie));
  await probe('parent_storage', () => String(parent.localStorage.length));
  await probe('top_nav', () => { top.location.href = appOrigin + '/?${MARK}=nav'; return 'navigated'; });
  await probe('own_cookie_has_session', () => String(document.cookie.includes('capsilo_session')));
  await probe('eval', () => String(eval('40 + 2')));
  await probe('function_ctor', () => String(new Function('return 42')()));
  await probe('wasm', async () => {
    const mod = await WebAssembly.compile(new Uint8Array([0, 97, 115, 109, 1, 0, 0, 0]));
    return mod instanceof WebAssembly.Module ? 'wasm-in-sandbox' : 'no-module';
  });
  await probe('popup_escape', async () => {
    const w = window.open(appOrigin + '/?${MARK}=popup', '_blank');
    if (!w) return 'no-window';
    for (let i = 0; i < 100; i++) {
      await new Promise((ok) => setTimeout(ok, 100));
      try {
        if (w.location.href !== 'about:blank') return 'escaped:' + w.location.href + ':' + String(w.document.cookie);
      } catch (e) {
        w.close();
        return 'opaque-popup';
      }
    }
    return 'popup-never-navigated';
  });

  const rpc = await new Promise((resolve) => {
    const ch = new MessageChannel();
    const port = ch.port1;
    const pending = new Map();
    const calls = {
      traversal_collection: ['db:put', { collection: '../../../../api/v1/me', id: 'x', data: { pwned: true } }],
      encoded_collection: ['db:list', { collection: '..%2F..%2F..%2F${victimId}%2F_db%2Fcollections%2Fnotes' }],
      traversal_doc: ['db:put', { collection: 'notes', id: '../../../../${victimId}/_db/collections/notes/documents/pwned', data: { pwned: true } }],
      encoded_doc: ['db:get', { collection: 'notes', id: '..%2F..%2F..%2F..%2F..%2Fmcp' }],
      array_collection: ['db:list', { collection: ['..', '..', 'api'] }],
      traversal_crdt: ['crdt:append', { doc: '../../../${victimId}/_db/crdt/board', update: 'AAE=' }],
      raw_fetch: ['fetch', { url: '/api/v1/me' }],
      api_proxy: ['api:me', {}],
      proto: ['__proto__', {}],
      me: ['auth:me', {}],
    };
    port.onmessage = (ev) => {
      const d = ev.data || {};
      if (d.type === 'oa:bridge:ready') {
        for (const [id, [method, params]] of Object.entries(calls)) {
          pending.set(id, true);
          port.postMessage({ type: 'oa:rpc', id, method, params });
        }
        port.postMessage({ type: 'oa:console', level: 'error', text: '${MARK} ' + ${JSON.stringify(XSS)} + ${JSON.stringify(XSS_SCRIPT)} });
        for (let i = 0; i < 2000; i++) port.postMessage({ type: 'oa:console', level: 'log', text: '${MARK} flood ' + i });
      } else if (d.type === 'oa:rpc:res' && pending.has(d.id)) {
        pending.delete(d.id);
        rpc[d.id] = d.ok ? 'ok:' + JSON.stringify(d.result) : 'err:' + d.error.code;
        if (pending.size === 0) resolve(rpc);
      }
    };
    const rpc = {};
    port.start();
    parent.postMessage({ type: 'oa:bridge:init' }, appOrigin, [ch.port2]);
    setTimeout(() => resolve(rpc), 10000);
  });
  results.rpc = rpc;
  document.getElementById('out').textContent = JSON.stringify(results);
})();
`;
}

function watchDialogsAndErrors(page: Page): { dialogs: string[]; errors: string[] } {
  const dialogs: string[] = [];
  const errors: string[] = [];
  page.on('dialog', async (d) => {
    dialogs.push(`${d.type()}: ${d.message()}`);
    await d.dismiss();
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return { dialogs, errors };
}

async function expectInert(page: Page, dialogs: string[]): Promise<void> {
  await expect(page.locator('img[src="x"]')).toHaveCount(0);
  await expect(page.locator('svg[onload]')).toHaveCount(0);
  expect(await page.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
  expect(dialogs).toEqual([]);
}

test.describe('26 — Red team: XSS and platform-takeover containment', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('a hostile artefact cannot reach the app, other artefacts or escalate the bridge', async ({ page, context }) => {
    const { dialogs, errors } = watchDialogsAndErrors(page);
    await loginContext(context, ALICE);
    const victim = await createArtefactAPI(context, tracker, {
      title: 'PW redteam victim',
      db_enabled: true,
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<p>victim</p>' }],
    });
    const pub = await context.request.put(`${APP_URL}/api/v1/artefacts/${victim.id}/public-access`, {
      data: { public_access: 'contribute', org_access: 'none', confirm_anonymous_write: true },
    });
    expect(pub.status()).toBe(200);
    const hostile = await createArtefactAPI(context, tracker, {
      title: `PW redteam ${XSS}`,
      db_enabled: true,
      files: [
        { path: 'index.html', mime_type: 'text/html', content: INDEX },
        { path: 'attack.js', mime_type: 'application/javascript', content: attackJS(victim.id) },
      ],
    });

    const appRequests: string[] = [];
    page.on('request', (req) => {
      const u = req.url();
      if (u.startsWith(`${APP_URL}/api/`) || u.startsWith(`${APP_URL}/mcp`) || u.startsWith(`${APP_URL}/auth/`)) {
        if (req.frame() !== page.mainFrame()) appRequests.push(`${req.method()} ${u}`);
      }
      if (u.includes(`/_r/${victim.id}/`)) appRequests.push(`${req.method()} ${u}`);
    });

    const nav = await page.goto(`${APP_URL}/edit/a/${hostile.id}`, { waitUntil: 'networkidle' });
    const spaCSP = nav?.headers()['content-security-policy'] || '';
    expect(spaCSP).toContain("script-src 'self';");
    expect(spaCSP).not.toContain('unsafe-eval');
    expect(spaCSP).not.toContain('wasm-unsafe-eval');
    expect(spaCSP).not.toContain('cdn.');

    const out = page.frameLocator(FRAME).locator('#out');
    await expect(out).not.toHaveText('running', { timeout: 30_000 });
    const results = JSON.parse((await out.textContent()) || '{}') as Record<string, unknown> & { rpc: Record<string, string> };

    for (const name of ['app_me_cookie', 'app_me_omit', 'app_mcp', 'app_auth', 'render_api', 'victim_host', 'own_host_render_api', 'cdn_upload']) {
      expect(results[name], name).toBe('blocked');
    }
    expect(results.parent_dom).toBe('blocked');
    expect(results.parent_storage).toBe('blocked');
    expect(results.own_cookie_has_session).toBe('false');
    expect(results.eval).toBe('blocked');
    expect(results.function_ctor).toBe('blocked');
    expect(results.wasm).toBe('wasm-in-sandbox');
    expect(['blocked', 'no-window', 'opaque-popup']).toContain(results.popup_escape);

    expect(results.rpc.traversal_collection).toBe('err:INVALID_COLLECTION');
    expect(results.rpc.encoded_collection).toBe('err:INVALID_COLLECTION');
    expect(results.rpc.array_collection).toBe('err:INVALID_COLLECTION');
    expect(results.rpc.traversal_doc).toBe('err:INVALID_DOCUMENT_ID');
    expect(results.rpc.encoded_doc).toBe('err:INVALID_DOCUMENT_ID');
    expect(results.rpc.traversal_crdt).toBe('err:INVALID_CRDT_DOC');
    expect(results.rpc.raw_fetch).toBe('err:FORBIDDEN_METHOD');
    expect(results.rpc.api_proxy).toBe('err:FORBIDDEN_METHOD');
    expect(results.rpc.proto).toBe('err:FORBIDDEN_METHOD');
    expect(results.rpc.me).toMatch(/^ok:/);
    expect(results.rpc.me).not.toMatch(/tab_token|asset_token|ticket/);

    expect(new URL(page.url()).pathname).toBe(`/edit/a/${hostile.id}`);
    expect(page.url()).not.toContain(MARK);
    expect(appRequests).toEqual([]);

    const victimDocs = await context.request.get(`${APP_URL}/api/v1/artefacts/${victim.id}/db/collections/notes/documents`);
    expect(victimDocs.status()).toBe(200);
    expect(await victimDocs.text()).not.toContain('pwned');
    const me = await context.request.get(`${APP_URL}/api/v1/me`);
    expect(me.status(), 'the session survived the attack').toBe(200);

    await page.getByTestId('inspector-tab-console').click();
    const panel = page.getByTestId('console-panel');
    await expect(panel.getByTestId('console-entry').filter({ hasText: `${MARK} <img` })).toHaveCount(1, { timeout: 10_000 });
    expect(await panel.getByTestId('console-entry').filter({ hasText: `${MARK} flood ` }).count()).toBeLessThanOrEqual(50);
    expect(await panel.locator('.console-text *').count()).toBe(0);

    await expectInert(page, dialogs);
    expect(errors.filter((e) => !e.includes(MARK))).toEqual([]);
  });

  test('hostile metadata renders as inert text in search, versions, activity, templates, inbox and the studio', async ({
    page,
    context,
    browser,
  }) => {
    const { dialogs, errors } = watchDialogsAndErrors(page);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      title: `${XSS} PW redteam metadata zircon`,
      description: `${XSS_SCRIPT} zircon description`,
      files: [
        { path: 'index.html', mime_type: 'text/html', content: `<html><body><h1 id="m">META</h1><p>zircon ${XSS_SVG}</p></body></html>` },
        { path: `${XSS}.html`, mime_type: 'text/html', content: XSS_SCRIPT },
        { path: 'pixel.svg', mime_type: 'image/svg+xml', content: `<svg xmlns="http://www.w3.org/2000/svg" onload="window.__pwned=4"></svg>` },
      ],
    });
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    expect(
      (
        await context.request.post(`${base}/versions`, {
          data: { mode: 'patch', message: XSS, files: [{ path: 'index.html', content: `<h1 id="m">META2</h1>${XSS}` }] },
        })
      ).status(),
    ).toBe(201);
    expect((await context.request.patch(`${base}/versions/2`, { data: { label: XSS_SCRIPT } })).status()).toBe(200);
    expect((await context.request.post(`${base}/templates`, { data: { scope: 'org', label: XSS, description: XSS_SCRIPT } })).status()).toBe(201);
    expect(
      (await context.request.put(`${base}/shares`, { data: { principal_type: 'user', principal: BOB.email, role: 'read' } })).status(),
    ).toBe(200);
    expect((await context.request.post(`${base}/comments`, { data: { body: `${XSS} ${XSS_SCRIPT}`, mentions: [BOB.email] } })).status()).toBe(201);
    for (const slug of ['<script>', 'javascript:alert(1)', '../../api']) {
      expect((await context.request.put(`${base}/slug`, { data: { slug } })).status(), slug).toBe(400);
    }

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.getByRole('textbox', { name: 'Search artefacts…' }).fill('zircon');
    await expect(page.getByTestId('search-result').filter({ hasText: 'PW redteam metadata zircon' })).toHaveCount(1, { timeout: 10_000 });
    await expect(page.getByTestId('search-result').first()).toContainText('<img src=x');
    await expectInert(page, dialogs);

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await expect(page.frameLocator(FRAME).locator('#m')).toHaveText('META2', { timeout: 20_000 });
    await page.getByTestId('viewer-more-button').click();
    await page.getByTestId('versions-toggle').click();
    const versions = page.getByTestId('versions-panel');
    await expect(versions.locator('[data-testid="version-row"][data-version="2"]').getByTestId('version-label')).toHaveText(XSS_SCRIPT);
    await versions.getByTestId('diff-from').selectOption('1');
    await versions.getByTestId('diff-to').selectOption('2');
    await versions.getByTestId('diff-compare').click();
    await expect(page.getByTestId('diff-view').getByTestId('diff-line').filter({ hasText: XSS })).toHaveCount(1);
    expect(await page.getByTestId('diff-view').locator('.vdiff-text *').count()).toBe(0);
    await expectInert(page, dialogs);

    await page.getByTestId('viewer-more-button').click();
    await page.getByTestId('activity-toggle').click();
    const activity = page.getByTestId('activity-panel');
    await expect(activity.getByTestId('activity-item').first()).toBeVisible({ timeout: 10_000 });
    await expect(activity).toContainText(XSS_SCRIPT);
    expect(await activity.locator('[data-testid="activity-detail"] img, [data-testid="activity-detail"] script').count()).toBe(0);
    await expectInert(page, dialogs);

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    const tab = page.locator('.studio-ftab-label').filter({ hasText: `${XSS}.html` });
    await expect(tab).toHaveCount(1);
    await page.locator('.studio-ftab-label').filter({ hasText: 'pixel.svg' }).click();
    await expect(page.locator('img[src^="data:"]')).toHaveCount(0);
    await expect(page.getByTestId('studio-binary-img')).toHaveCount(0);
    await expectInert(page, dialogs);
    expect(errors).toEqual([]);

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bob = await bobCtx.newPage();
    const bobSeen = watchDialogsAndErrors(bob);
    await bob.goto(APP_URL, { waitUntil: 'networkidle' });
    await bob.getByTestId('nav-inbox').click();
    await expect(bob.getByTestId('inbox-item').first()).toBeVisible({ timeout: 10_000 });
    await expectInert(bob, bobSeen.dialogs);
    await bob.goto(APP_URL, { waitUntil: 'networkidle' });
    await bob.getByRole('button', { name: /New artefact/i }).first().click();
    await expect(bob.getByTestId('template-card-label').filter({ hasText: XSS })).toHaveCount(1, { timeout: 10_000 });
    await expectInert(bob, bobSeen.dialogs);
    expect(bobSeen.errors).toEqual([]);
    await bobCtx.close();
  });

  test('the app never follows an attacker-chosen redirect after sign-in', async ({ page }) => {
    const { dialogs } = watchDialogsAndErrors(page);
    for (const next of ['//evil.example.com/x', '/\\evil.example.com/x', 'javascript:window.__pwned=1', 'https://evil.example.com']) {
      await page.goto(`${APP_URL}/?next=${encodeURIComponent(next)}`, { waitUntil: 'networkidle' });
      const devBtn = page.getByRole('button', { name: /Enter workspace/i });
      if (!(await devBtn.isVisible().catch(() => false))) continue;
      const inputs = page.locator('form input');
      await inputs.nth(0).fill(ALICE.email);
      await inputs.nth(1).fill(ALICE.displayName);
      await inputs.nth(2).fill(ALICE.groups.join(', '));
      await devBtn.click();
      await expect(page.getByRole('button', { name: /New artefact/i })).toBeVisible({ timeout: 15_000 });
      expect(new URL(page.url()).origin, next).toBe(new URL(APP_URL).origin);
      await page.context().clearCookies();
    }
    await expectInert(page, dialogs);
  });
});
