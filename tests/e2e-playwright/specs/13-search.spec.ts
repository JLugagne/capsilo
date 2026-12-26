import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const XSS_TITLE = `<img src=x onerror="window.__pwned=1;alert(1)"> PW search quasar`;
const XSS_CONTENT =
  '<!doctype html><p>The quasar <b>nebula</b> survey <img src=y onerror="window.__pwned=2;alert(2)"></p>' +
  '<script>window.__pwned = 3;</script>';

test.describe('13 — Server-side full-text search', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('dashboard search queries the server and renders hostile titles and snippets as text', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: XSS_TITLE,
      description: '"><svg onload=alert(4)> orbit notes',
      files: [
        { path: 'index.html', mime_type: 'text/html', content: XSS_CONTENT },
        { path: 'notes.md', mime_type: 'text/markdown', content: '# quasar <iframe src="javascript:alert(5)"></iframe>' },
      ],
    });

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    const box = page.getByRole('textbox', { name: 'Search artefacts…' });

    const searchCall = page.waitForResponse((r) => r.url().includes('/api/v1/search?') && r.url().includes('q=quasar'));
    await box.fill('quasar');
    expect((await searchCall).status()).toBe(200);

    const result = page.getByTestId('search-result').filter({ hasText: 'PW search quasar' });
    await expect(result).toHaveCount(1, { timeout: 10_000 });
    await expect(result.locator('.dash-result-title')).toHaveText(XSS_TITLE);
    await expect(result.locator('.dash-result-desc')).toHaveText('"><svg onload=alert(4)> orbit notes');
    await expect(result.locator('.dash-snippet mark').first()).toHaveText(/quasar/i);
    await expect(result.locator('.dash-snippet')).toContainText('nebula');

    await expect(page.locator('img[src="x"], img[src="y"], svg[onload], iframe[src^="javascript"]')).toHaveCount(0);
    await expect(result.locator('mark')).not.toHaveCount(0);
    expect(await result.locator('.dash-snippet *:not(mark)').count()).toBe(0);
    expect(await page.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();

    await box.fill('q');
    await expect(page.getByTestId('search-result')).toHaveCount(0);
    await expect(page.locator('.dash-subtitle')).toContainText(/artefact/);

    await box.fill('"nebula survey" -zebra');
    await expect(page.getByTestId('search-result').filter({ hasText: 'PW search quasar' })).toHaveCount(1, { timeout: 10_000 });
    expect(await page.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();
    await bobPage.goto(APP_URL, { waitUntil: 'networkidle' });
    await bobPage.getByRole('textbox', { name: 'Search artefacts…' }).fill('quasar');
    await expect(bobPage.getByRole('heading', { name: 'No results' })).toBeVisible({ timeout: 10_000 });
    await expect(bobPage.getByTestId('search-result')).toHaveCount(0);
    await bobCtx.close();

    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });
});
