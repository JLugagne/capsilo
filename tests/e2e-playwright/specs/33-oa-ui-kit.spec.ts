import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

// The oa-ui kit must work under the real artefact CSP: the stylesheet and its fonts come
// from /_runtime/libs/ on the artefact's own origin, the JS helpers from the CDN library
// host through the injected import map, and the tokens must follow the user's theme live.
const KIT_ARTEFACT = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css">
</head>
<body>
<main class="oa-page">
  <h1 id="title">Kit</h1>
  <button id="write" class="oa-btn--primary oa-write-only">Add</button>
  <pre id="report">RUNNING</pre>
</main>
<script type="module">
import { user, onTheme, token } from 'oa-ui';
const me = await user();
await document.fonts.ready;
onTheme((t) => { document.body.dataset.theme = t; document.body.dataset.bg = token('bg'); });
document.getElementById('report').textContent = JSON.stringify({
  role: me.role,
  font: document.fonts.check('16px Geist'),
});
</script>
</body></html>`;

test.describe('33 — oa-ui template kit', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('the kit loads under the artefact CSP and follows the user theme', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'oa-ui kit',
      files: [{ path: 'index.html', mime_type: 'text/html', content: KIT_ARTEFACT }],
    });

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator(FRAME);
    await expect(frame.locator('#report')).not.toHaveText('RUNNING', { timeout: 20_000 });
    const report = JSON.parse((await frame.locator('#report').textContent()) || '{}');
    expect(report.role).toBe('owner');
    expect(report.font).toBe(true);
    await expect(frame.locator('html')).toHaveAttribute('data-oa-role', 'owner');
    await expect(frame.locator('#write')).toBeVisible();

    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
    await expect(frame.locator('body')).toHaveAttribute('data-theme', 'dark', { timeout: 10_000 });
    await expect(frame.locator('body')).toHaveAttribute('data-bg', '#121211');
    expect(await frame.locator('body').evaluate((b) => getComputedStyle(b).backgroundColor)).toBe('rgb(18, 18, 17)');

    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'light'));
    await expect(frame.locator('body')).toHaveAttribute('data-theme', 'light', { timeout: 10_000 });
    expect(await frame.locator('body').evaluate((b) => getComputedStyle(b).backgroundColor)).toBe('rgb(246, 245, 241)');

    expect(getErrors()).toEqual([]);
  });
});
