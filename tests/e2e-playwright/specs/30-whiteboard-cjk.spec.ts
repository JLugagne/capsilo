import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

// The whiteboard ships the full Excalidraw font set, including the 209 Xiaolai
// CJK shards, so Chinese/Japanese/Korean text must resolve without any operator
// setup. This locks in that requirement against a future "prune the fonts" build.
test.describe('30 — Whiteboard CJK fonts', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('the embedded Xiaolai shards load from the CDN host with no console errors', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: { template: 'whiteboard', title: 'PW Whiteboard CJK' },
    });
    expect(res.status(), `create failed: ${await res.text()}`).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);

    const shardResponses: number[] = [];
    page.on('response', (r) => {
      if (/\/libs\/excalidraw@0\.18\.1\/fonts\/Xiaolai\//.test(r.url())) shardResponses.push(r.status());
    });

    await page.goto(body.artefact.render_url, { waitUntil: 'domcontentloaded' });
    const frame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(frame.locator('[data-testid="whiteboard-ready"]')).toBeVisible({ timeout: 20_000 });

    const fonts = await frame.locator('body').evaluate(async () => {
      const families = new Set<string>();
      document.fonts.forEach((f) => families.add(String(f.family)));
      const cjk = Array.from(families).filter((f) => /xiaolai|kose/i.test(f));
      let loaded = 0;
      for (const family of cjk) {
        const faces = await document.fonts.load(`20px "${family}"`, '中文测试日本語');
        loaded += faces.filter((f) => f.status === 'loaded').length;
      }
      return { total: document.fonts.size, cjkFamilies: cjk, loaded };
    });

    expect(fonts.total).toBeGreaterThan(0);
    expect(fonts.cjkFamilies).toContain('Xiaolai');
    expect(fonts.loaded).toBeGreaterThan(0);
    expect(shardResponses.length).toBeGreaterThan(0);
    expect(shardResponses.every((status) => status === 200)).toBe(true);
    expect(getErrors()).toEqual([]);
  });
});
