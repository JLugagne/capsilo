import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

test.describe('40 — dashboard live artefact list', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('new and trashed artefacts appear and disappear without reloading the dashboard', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const stream = page.waitForResponse((r) => r.url().endsWith('/api/v1/events') && r.status() === 200, {
      timeout: 15_000,
    });
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    const sse = await stream;
    expect(sse.headers()['content-type']).toContain('text/event-stream');
    expect(sse.headers()['cache-control']).toBe('no-store');

    // A marker on window survives only if the page is not reloaded or navigated.
    await page.evaluate(() => {
      (window as unknown as { __oaLiveListMarker?: string }).__oaLiveListMarker = 'kept';
    });

    const title = `PW Live List ${Date.now()}`;
    const created = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: {
        title,
        files: [{ path: 'index.html', mime_type: 'text/html', content: '<p>Live list</p>' }],
      },
    });
    expect(created.status(), await created.text()).toBe(201);
    const body = (await created.json()) as { artefact: { id: string } };
    tracker.trackArtefact(body.artefact.id);

    const card = page.locator('article', { hasText: title });
    await expect(card).toBeVisible({ timeout: 10_000 });
    expect(await page.evaluate(() => (window as unknown as { __oaLiveListMarker?: string }).__oaLiveListMarker)).toBe('kept');

    const deleted = await context.request.delete(`${APP_URL}/api/v1/artefacts/${body.artefact.id}`);
    expect(deleted.ok(), await deleted.text()).toBeTruthy();
    await expect(card).toHaveCount(0, { timeout: 10_000 });
    expect(await page.evaluate(() => (window as unknown as { __oaLiveListMarker?: string }).__oaLiveListMarker)).toBe('kept');

    expect(getErrors()).toEqual([]);
  });
});
