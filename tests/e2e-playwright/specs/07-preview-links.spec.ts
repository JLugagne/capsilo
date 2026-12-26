import { test, expect, request as pwRequest, APIRequestContext } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';
import { artefactOrigin } from '../helpers/domains';

const EXPECTED_SANDBOX = 'allow-scripts allow-forms allow-popups allow-downloads allow-same-origin';
const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

/**
 * Preview links (MCP `create_preview_url`): a signed-out headless browser renders a
 * PRIVATE artefact chromeless, in its real sandbox, exactly once per link.
 */
test.describe('07 — Preview links', () => {
  const tracker = new CleanupTracker();
  let anon: APIRequestContext;

  test.beforeAll(async () => {
    anon = await pwRequest.newContext({ ignoreHTTPSErrors: true });
  });
  test.afterAll(async () => {
    await anon.dispose();
  });
  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('signed-out browser renders a private artefact once, chromeless and sandboxed', async ({ context, browser }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PREVIEW_TARGET',
      db_enabled: true,
      files: [{
        path: 'index.html',
        mime_type: 'text/html',
        content: `<!doctype html>
<h1 id="m">PREVIEW_MARKER</h1>
<div id="write-check">pending</div>
<script>
(async () => {
  for (let i = 0; i < 40; i++) {
    if (window.artefactDB) break;
    await new Promise((r) => setTimeout(r, 50));
  }
  try {
    await window.artefactDB.put('notes', 'n1', { bad: true });
    document.getElementById('write-check').textContent = 'WRITE_ALLOWED';
  } catch (e) {
    document.getElementById('write-check').textContent = 'WRITE_DENIED:' + (e && e.status);
  }
})();
</script>`,
      }],
    });

    const patRes = await context.request.post(`${APP_URL}/api/v1/pats`, { data: { name: 'e2e-preview' } });
    expect(patRes.status()).toBe(201);
    const pat = (await patRes.json()).token;
    const mcp = await anon.post(`${APP_URL}/mcp`, {
      headers: { Authorization: `Bearer ${pat}` },
      data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'create_preview_url', arguments: { artefact_id: art.id } } },
    });
    expect(mcp.status()).toBe(200);
    const result = (await mcp.json()).result;
    expect(result.isError, result.content[0].text).toBeFalsy();
    const { preview_url: previewURL } = JSON.parse(result.content[0].text);
    expect(previewURL).toContain(`/a/${art.id}#capsilo-preview=`);

    // A fresh, signed-out browser.
    const viewer = await browser.newContext({ ignoreHTTPSErrors: true });
    const page = await viewer.newPage();
    await page.goto(previewURL);

    const iframe = page.locator(FRAME);
    await expect(iframe).toBeVisible({ timeout: 15_000 });
    expect(await iframe.getAttribute('sandbox')).toBe(EXPECTED_SANDBOX);
    expect(((await iframe.getAttribute('src')) || '').startsWith(`${artefactOrigin(art.id)}/t/`)).toBeTruthy();
    await expect(page.frameLocator(FRAME).locator('#m')).toHaveText('PREVIEW_MARKER', { timeout: 15_000 });
    // Preview sessions are always read-only, even when minted by the owner.
    await expect(page.frameLocator(FRAME).locator('#write-check')).toContainText('WRITE_DENIED:', { timeout: 15_000 });
    const notesRes = await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/db/collections/notes/documents`);
    expect(notesRes.status()).toBe(200);
    expect(await notesRes.text()).not.toContain('bad');

    // The ticket is stripped from the address bar; the page is chromeless.
    expect(new URL(page.url()).hash).toBe('');
    await expect(page.locator('header.header-bar')).toHaveCount(0);
    const box = await iframe.boundingBox();
    const vp = page.viewportSize();
    expect(box && vp && Math.round(box.width) === vp.width && Math.round(box.height) === vp.height).toBeTruthy();

    // Single use: the same link does not render again.
    const again = await viewer.newPage();
    await again.goto(previewURL);
    await expect(again.getByText(/invalid, expired or already used/)).toBeVisible({ timeout: 15_000 });
    await expect(again.locator(FRAME)).toHaveCount(0);
    await viewer.close();
  });
});
