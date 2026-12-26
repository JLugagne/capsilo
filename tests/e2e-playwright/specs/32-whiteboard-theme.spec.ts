import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

// The whiteboard must follow the USER's theme (capsilo_theme / <html data-theme>),
// which is pushed into the sandboxed frame over the authenticated bridge.
test.describe('32 — Whiteboard user theme', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('dark and light preferences propagate into the Excalidraw canvas', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: { template: 'whiteboard', title: 'PW Whiteboard theme' },
    });
    expect(res.status(), `create failed: ${await res.text()}`).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);

    await page.goto(body.artefact.render_url, { waitUntil: 'domcontentloaded' });
    const frame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(frame.locator('[data-testid="whiteboard-ready"]')).toBeVisible({ timeout: 20_000 });
    // The Host Shell pushes the resolved theme at handshake.
    await expect(frame.locator('html')).toHaveAttribute('data-oa-theme', /^(light|dark)$/, { timeout: 10_000 });

    // Switch to dark using the exact DOM attribute the SPA's applyTheme() uses.
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
    await expect(frame.locator('html')).toHaveAttribute('data-oa-theme', 'dark', { timeout: 10_000 });
    await expect(frame.locator('.excalidraw')).toHaveClass(/theme--dark/, { timeout: 10_000 });
    // Excalidraw inverts the canvas in dark mode; the scene background must
    // stay white or the inversion turns it back into a light grey canvas.
    const darkFilter = await frame.locator('canvas.excalidraw__canvas.static').evaluate(
      (c) => getComputedStyle(c).filter);
    expect(darkFilter).toContain('invert');

    // Switch back to light; the canvas must follow live, without a reload.
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'light'));
    await expect(frame.locator('html')).toHaveAttribute('data-oa-theme', 'light', { timeout: 10_000 });
    await expect(frame.locator('.excalidraw')).not.toHaveClass(/theme--dark/, { timeout: 10_000 });

    expect(getErrors()).toEqual([]);
  });
});
