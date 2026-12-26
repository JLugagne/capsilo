import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  CleanupTracker,
  createArtefactAPI,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('02 — Code Studio, SPA Runtime, SSO getUser, Live-Reload & Cross-Artefact Isolation', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('renders multi-file SPA in opaque sandbox, resizes splitter, exposes SSO getUser, blocks cross-artefact fetch, and handles clean vs dirty live-reload', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    // Create target Artefact B with a secret DocumentDB record to verify cross-artefact isolation
    const artB = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Victim B',
      db_enabled: true,
      files: [{ path: 'index.html', content: '<!doctype html><html><body><h1>Victim B</h1></body></html>' }],
    });
    const putB = await context.request.put(`${APP_URL}/api/v1/artefacts/${artB.id}/db/collections/secrets/documents/s1`, {
      data: { data: { secret: 'TOP_SECRET_B' } },
    });
    expect(putB.ok()).toBeTruthy();

    // Create Artefact A with root-relative JS, SPA History API routing (shimmed in opaque origin), SSO getUser(), dirty form, and XSS probe
    const htmlV1 = (verLabel: string) => `<!doctype html>
<html>
<head>
  <meta charset="utf-8" />
  <title>App ${verLabel}</title>
  <link rel="stylesheet" href="/style.css" />
</head>
<body>
  <h1 id="ver">${verLabel}</h1>
  <div id="user-out">loading</div>
  <div id="route-out"></div>
  <button id="go-analytics" type="button">Analytics</button>
  <button id="xss-probe" type="button">Probe B</button>
  <div id="xss-out">idle</div>
  <form><input id="draft" name="draft" value="" /></form>
  <script src="/app.js"></script>
</body>
</html>`;

    const appJS = `
(async () => {
  const baseEl = document.querySelector('base');
  const base = (baseEl ? baseEl.getAttribute('href') : '/').replace(/\\/$/, '');
  const routeOut = document.getElementById('route-out');
  const renderRoute = () => {
    const hashRoute = location.hash ? location.hash.replace(/^#/, '') : '';
    const rel = hashRoute || (location.pathname.startsWith(base) ? (location.pathname.slice(base.length) || '/') : location.pathname);
    routeOut.textContent = 'route:' + rel;
  };
  renderRoute();
  document.getElementById('go-analytics').addEventListener('click', () => {
    history.pushState({}, '', base + '/analytics');
    renderRoute();
  });

  // Fetch verified SSO identity via MessageChannel runtime SDK
  const waitSDK = async () => {
    for (let i = 0; i < 40; i++) {
      if (window.__artefact && window.__artefact.getUser) return;
      await new Promise((r) => setTimeout(r, 50));
    }
  };
  await waitSDK();
  try {
    const me = await window.__artefact.getUser();
    document.getElementById('user-out').textContent = JSON.stringify(me);
  } catch (e) {
    document.getElementById('user-out').textContent = 'ERR:' + e.message;
  }

  // Cross-artefact XSS probe: attempt to fetch Artefact B's DB stats directly
  document.getElementById('xss-probe').addEventListener('click', async () => {
    try {
      const resp = await fetch('/_r/${artB.id}/_db/stats');
      document.getElementById('xss-out').textContent = 'LEAK:' + resp.status;
    } catch (err) {
      document.getElementById('xss-out').textContent = 'BLOCKED:' + err.name;
    }
  });
})();
`;

    const artA = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Runtime Studio A',
      db_enabled: true,
      files: [
        { path: 'index.html', mime_type: 'text/html', content: htmlV1('VERSION_1') },
        { path: 'style.css', mime_type: 'text/css', content: 'body { font-family: sans-serif; color: #111; background: #fff; }' },
        { path: 'app.js', mime_type: 'application/javascript', content: appJS },
      ],
    });

    // Legacy /artefacts/<uuid> auto-redirects to /edit/a/<uuid>
    await page.goto(`${APP_URL}/artefacts/${artA.id}`, { waitUntil: 'networkidle' });
    await expect(page).toHaveURL(`${APP_URL}/edit/a/${artA.id}`);
    await expect(page.locator('.cm-editor')).toBeVisible();

    // 1. Test resizable splitter drag changes editor pane width
    const editorPane = page.locator('.studio-pane').first();
    const beforeBox = await editorPane.boundingBox();
    const handleBox = await page.locator('.split-handle').boundingBox();
    expect(beforeBox).not.toBeNull();
    expect(handleBox).not.toBeNull();
    await page.mouse.move(handleBox!.x + handleBox!.width / 2, handleBox!.y + handleBox!.height / 2);
    await page.mouse.down();
    await page.mouse.move(handleBox!.x - 160, handleBox!.y + handleBox!.height / 2, { steps: 6 });
    await page.mouse.up();
    const afterBox = await editorPane.boundingBox();
    expect(afterBox!.width).toBeLessThan(beforeBox!.width - 80);

    // 2. Verify iframe renders v1, SSO getUser(), SPA route, and blocks cross-artefact XSS fetch
    const frame = page.frameLocator('iframe.preview-iframe');
    await expect(frame.locator('#ver')).toHaveText('VERSION_1', { timeout: 10_000 });
    await expect(frame.locator('#route-out')).toHaveText('route:/');

    await expect(frame.locator('#user-out')).toContainText('"authenticated":true');
    await expect(frame.locator('#user-out')).toContainText('"email":"pw-alice@corp.io"');
    await expect(frame.locator('#user-out')).toContainText('"display_name":"PW Alice"');
    await expect(frame.locator('#user-out')).toContainText('"role":"owner"');

    // SPA client-side route navigation (via History API shim inside opaque origin!)
    await frame.locator('#go-analytics').click();
    await expect(frame.locator('#route-out')).toHaveText('route:/analytics');

    // Cross-artefact fetch MUST be blocked by sandbox CSP!
    await frame.locator('#xss-probe').click();
    await expect(frame.locator('#xss-out')).toContainText('BLOCKED:');

    // 3. Open full-screen /a/<uuid> viewer tab -> test clean WebSocket live-reload & dirty-form Shadow DOM banner
    const [isolated] = await Promise.all([
      page.waitForEvent('popup'),
      page.getByRole('button', { name: /Open isolated/i }).click(),
    ]);
    let wsReadyCount = 0;
    isolated.on('websocket', (ws) => {
      if (!ws.url().includes(`/_r/${artA.id}/_ws`)) return;
      ws.on('framereceived', (ev) => {
        try {
          const msg = JSON.parse(String(ev.payload));
          if (msg.type === 'ready') wsReadyCount += 1;
        } catch {
          // ignore non-JSON frames
        }
      });
    });
    await isolated.waitForLoadState('networkidle');
    expect(isolated.url()).toBe(`${APP_URL}/a/${artA.id}`);
    const isoFrame = isolated.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(isoFrame.locator('#ver')).toHaveText('VERSION_1', { timeout: 10_000 });

    // Wait for the live-reload WebSocket handshake to reach "ready", then publish v2 -> clean tab MUST auto-reload!
    await expect.poll(() => wsReadyCount, { timeout: 10_000 }).toBeGreaterThanOrEqual(1);
    const pub2 = await context.request.post(`${APP_URL}/api/v1/artefacts/${artA.id}/versions`, {
      data: {
        mode: 'patch',
        message: 'bump v2',
        files: [{ path: 'index.html', mime_type: 'text/html', content: htmlV1('VERSION_2') }],
      },
    });
    expect(pub2.ok()).toBeTruthy();
    await expect(isoFrame.locator('#ver')).toHaveText('VERSION_2', { timeout: 10_000 });

    // Wait for the post-reload WebSocket handshake to reach "ready" (or stay connected if already ready).
    await expect.poll(() => wsReadyCount, { timeout: 10_000 }).toBeGreaterThanOrEqual(1);
    await isoFrame.locator('#draft').fill('unsaved important text');
    const pub3 = await context.request.post(`${APP_URL}/api/v1/artefacts/${artA.id}/versions`, {
      data: {
        mode: 'patch',
        message: 'bump v3',
        files: [{ path: 'index.html', mime_type: 'text/html', content: htmlV1('VERSION_3') }],
      },
    });
    expect(pub3.ok()).toBeTruthy();
    // Confirm the Shadow DOM toast container mounts inside the sandboxed iframe without reloading.
    await expect(isoFrame.locator('[data-oa-banner="1"]')).toBeAttached({ timeout: 10_000 });
    await expect(isoFrame.locator('#ver')).toHaveText('VERSION_2');
    await expect(isoFrame.locator('#draft')).toHaveValue('unsaved important text');
    await isolated.close();

    const unexpected = getErrors().filter((e) => !e.includes('Content Security Policy') && !e.includes('Failed to fetch'));
    expect(unexpected).toEqual([]);
  });
});
