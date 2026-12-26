import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

// The whiteboard must use the platform's standard artefact comments, not a
// second comment system rendered inside the Excalidraw canvas.
test.describe('31 — Whiteboard uses platform artefact comments', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('no in-canvas comment UI, and Pin annotations work over the Excalidraw canvas', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: { template: 'whiteboard', title: 'PW Whiteboard artefact comments' },
    });
    expect(res.status(), `create failed: ${await res.text()}`).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);

    await page.goto(body.artefact.render_url, { waitUntil: 'domcontentloaded' });
    const frame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(frame.locator('[data-testid="whiteboard-ready"]')).toBeVisible({ timeout: 20_000 });

    // No duplicate comment concept inside the canvas.
    await expect(frame.locator('#oa-wb-comment')).toHaveCount(0);
    await expect(frame.locator('#oa-wb-pins')).toHaveCount(0);
    await expect(frame.locator('#oa-wb-popover')).toHaveCount(0);
    // Excalidraw's own menu (Open / Save / Excalidraw links) is disabled.
    await expect(frame.locator('[data-testid="main-menu-trigger"]')).toBeHidden();

    // The platform's own annotation overlay must still work over the canvas.
    await page.getByTestId('viewer-annotate-button').click();
    await page.getByTestId('annotate-pin').click();
    await page.waitForTimeout(250);
    const iframeBox = await page.locator('iframe[data-testid="sandboxed-artefact-frame"]').boundingBox();
    expect(iframeBox).not.toBeNull();
    await page.mouse.click(iframeBox!.x + 260, iframeBox!.y + 300);

    const drawer = page.locator('aside').last();
    await expect(drawer.getByText(/Pin on the page/i)).toBeVisible({ timeout: 5_000 });
    await drawer.locator('textarea').fill('Annotate the whiteboard');
    await drawer.getByRole('button', { name: /^Post$/i }).click();
    await expect(frame.locator('.oa-pin', { hasText: '1' })).toBeVisible({ timeout: 5_000 });

    const cRes = await context.request.get(`${APP_URL}/api/v1/artefacts/${body.artefact.id}/comments`);
    expect(cRes.status()).toBe(200);
    const saved = await cRes.json();
    expect(saved).toHaveLength(1);
    expect(saved[0].anchor_data.kind).toBe('point');

    expect(getErrors()).toEqual([]);
  });
});
