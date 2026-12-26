import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS = `<img src=x onerror="window.__pwned=1;alert(1)">`;

const INDEX = `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="style.css"></head>
<body><h1 id="title">SOFT</h1><input id="draft"><button id="count">0</button><script src="app.js"></script></body></html>`;
const CSS_V1 = `#title { color: rgb(255, 0, 0); }`;
const JS_V1 = `window.__boot = (window.__boot || 0) + 1;
document.getElementById('count').addEventListener('click', (e) => { e.target.textContent = String(Number(e.target.textContent) + 1); });`;

function watch(page: Page): { dialogs: string[]; errors: string[] } {
  const dialogs: string[] = [];
  const errors: string[] = [];
  page.on('dialog', async (d) => {
    dialogs.push(d.message());
    await d.dismiss();
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return { dialogs, errors };
}

test.describe('25 - Studio ergonomics (S2, S3)', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('find in files, rename and lazy Prettier render hostile content inertly', async ({ page, context }) => {
    const { dialogs, errors } = watch(page);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW studio',
      files: [
        { path: 'index.html', mime_type: 'text/html', content: INDEX },
        { path: 'style.css', mime_type: 'text/css', content: 'h1{color:red}\n' },
        { path: 'app.js', mime_type: 'application/javascript', content: `const a = 1\nconst note = '${XSS}'\n` },
      ],
    });

    let prettierRequests = 0;
    page.on('request', (r) => {
      if (/\/assets\/(standalone|babel|estree|postcss|html|markdown|typescript)-/.test(r.url())) prettierRequests++;
    });

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    expect(prettierRequests).toBe(0);

    await page.getByTestId('find-toggle').click();
    await page.getByTestId('find-input').fill('onerror');
    const results = page.getByTestId('find-results');
    await expect(results).toContainText('app.js:2');
    await expect(page.locator('.studio-find-text img')).toHaveCount(0);
    await results.locator('button').first().click();
    await expect(page.locator('.studio-ftab.active')).toContainText('app.js');

    await page.getByTestId('find-input').fill('not-present-anywhere');
    await expect(page.getByTestId('find-count')).toHaveText('No results');

    await page.locator('.studio-ftab', { hasText: 'style.css' }).getByTestId('rename-file').click({ force: true });
    await page.getByTestId('rename-input').fill('../evil.css');
    await page.getByTestId('rename-input').press('Enter');
    await expect(page.getByRole('alert')).toBeVisible();
    await page.getByTestId('rename-input').fill('css/main.css');
    await page.getByTestId('rename-input').press('Enter');
    await expect(page.locator('.studio-ftab-label', { hasText: 'css/main.css' })).toBeVisible();

    await page.locator('.studio-ftab-btn', { hasText: 'css/main.css' }).click();
    await page.getByTestId('format-file').click();
    await expect.poll(() => prettierRequests).toBeGreaterThan(0);
    await expect(page.locator('.cm-content')).toContainText('color: red;');

    expect(dialogs).toEqual([]);
    expect(errors).toEqual([]);
  });

  test('the inspector panel is resizable by dragging and remembers its width', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW inspector resize',
      files: [{ path: 'index.html', mime_type: 'text/html', content: INDEX }],
    });
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });

    const inspector = page.locator('.studio-inspector');
    const handle = page.getByRole('separator', { name: 'Resize inspector' });
    await expect(handle).toBeVisible();
    const before = await inspector.boundingBox();
    const handleBox = await handle.boundingBox();
    expect(before).not.toBeNull();
    expect(handleBox).not.toBeNull();

    await page.mouse.move(handleBox!.x + handleBox!.width / 2, handleBox!.y + handleBox!.height / 2);
    await page.mouse.down();
    await page.mouse.move(handleBox!.x - 90, handleBox!.y + handleBox!.height / 2, { steps: 6 });
    await page.mouse.up();
    await expect.poll(async () => (await inspector.boundingBox())!.width).toBeGreaterThan(before!.width + 50);
    const resized = await inspector.boundingBox();

    await page.reload({ waitUntil: 'networkidle' });
    await expect.poll(async () => Math.abs((await inspector.boundingBox())!.width - resized!.width)).toBeLessThan(2);

    await handle.dblclick();
    await expect.poll(async () => (await inspector.boundingBox())!.width).toBeCloseTo(360, 0);
  });

  test('a CSS-only save is applied in place; a JS save keeps the dirty-form banner', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW soft reload',
      files: [
        { path: 'index.html', mime_type: 'text/html', content: INDEX },
        { path: 'style.css', mime_type: 'text/css', content: CSS_V1 },
        { path: 'app.js', mime_type: 'application/javascript', content: JS_V1 },
      ],
    });
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator(FRAME);
    await expect(frame.locator('#title')).toHaveText('SOFT', { timeout: 15_000 });
    await frame.locator('#draft').fill('keep me');
    await frame.locator('#count').click();
    await page.waitForTimeout(1000);

    const publish = (files: { path: string; mime_type: string; content: string }[]) =>
      context.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/versions`, { data: { mode: 'patch', message: 'edit', files } });

    expect((await publish([{ path: 'style.css', mime_type: 'text/css', content: '#title { color: rgb(0, 0, 255); }' }])).ok()).toBeTruthy();
    await expect(frame.locator('#title')).toHaveCSS('color', 'rgb(0, 0, 255)', { timeout: 10_000 });
    await expect(frame.locator('#draft')).toHaveValue('keep me');
    await expect(frame.locator('#count')).toHaveText('1');

    expect(
      (await publish([{ path: 'app.js', mime_type: 'application/javascript', content: JS_V1 + '\n// changed' }])).ok(),
    ).toBeTruthy();
    await expect(frame.locator('[data-oa-banner="1"]')).toBeAttached({ timeout: 10_000 });
    await expect(frame.locator('#draft')).toHaveValue('keep me');
    await frame.locator('#draft').fill('');
    await expect(frame.locator('#count')).toBeVisible();
  });
});
