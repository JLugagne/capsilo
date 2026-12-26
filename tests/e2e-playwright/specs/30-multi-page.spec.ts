import { test, expect, type Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

const PROBE = `<!doctype html>
<html><head><meta charset="utf-8"><title>probe</title></head>
<body>
  <div id="out">loading</div>
  <script>
  (async () => {
    for (let i = 0; i < 100; i++) {
      if (window.__artefact && window.artefactDB) break;
      await new Promise((r) => setTimeout(r, 50));
    }
    const page = window.__artefact.page;
    try {
      await window.artefactDB.put('notes', 'from-' + page, { page: page });
    } catch (e) {}
    try {
      const items = await window.artefactDB.list('notes');
      const ids = items.map((d) => d.id).sort().join(',');
      document.getElementById('out').textContent = 'PAGE:' + page + ';NOTES:' + ids;
    } catch (e) {
      document.getElementById('out').textContent = 'PAGE:' + page + ';ERR:' + e.status;
    }
  })();
  </script>
</body></html>`;

function frameOut(page: Page) {
  return page.frameLocator(FRAME).locator('#out');
}

test.describe.serial('30 — multi-page artefacts', () => {
  const tracker = new CleanupTracker();
  let artId = '';

  test.afterAll(async ({ browser }) => {
    const ctx = await browser.newContext();
    await loginContext(ctx, ALICE);
    await tracker.cleanup(ctx);
    await ctx.close();
  });

  test('pages render from their own directory, keep their data apart and are deep-linkable', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: {
        title: `PW multi-page ${Date.now()}`,
        db_enabled: true,
        project: 'pw-multi-page',
        files: [{ path: 'index.html', mime_type: 'text/html', content: PROBE }],
        pages: [{ slug: 'variant-b', title: 'Variant B', files: [{ path: 'index.html', mime_type: 'text/html', content: PROBE }] }],
      },
    });
    expect(res.status(), await res.text()).toBe(201);
    const created = await res.json();
    artId = tracker.trackArtefact(created.artefact.id);
    expect(created.pages.map((p: { slug: string }) => p.slug)).toEqual(['main', 'variant-b']);
    expect(created.artefact.origin?.source).toBe('web');
    expect(created.artefact.origin?.project).toBe('pw-multi-page');

    await page.goto(`${APP_URL}/a/${artId}`);
    const tabs = page.getByTestId('page-tab');
    await expect(tabs).toHaveCount(2);
    await expect(frameOut(page)).toHaveText('PAGE:main;NOTES:from-main', { timeout: 20_000 });

    await tabs.filter({ hasText: 'Variant B' }).click();
    await expect(page).toHaveURL(new RegExp(`/a/${artId}/p/variant-b$`));
    await expect(page.locator(FRAME)).toHaveAttribute('src', /\/t\/[^/]+\/pages\/variant-b\/$/);
    await expect(frameOut(page)).toHaveText('PAGE:variant-b;NOTES:from-variant-b', { timeout: 20_000 });

    await page.goto(`${APP_URL}/a/${artId}/p/variant-b`);
    await expect(frameOut(page)).toHaveText('PAGE:variant-b;NOTES:from-variant-b', { timeout: 20_000 });

    const projects = await context.request.get(`${APP_URL}/api/v1/projects`);
    expect(projects.status()).toBe(200);
    expect((await projects.json()).projects).toEqual(expect.arrayContaining([expect.objectContaining({ name: 'pw-multi-page' })]));
    const byProject = await context.request.get(`${APP_URL}/api/v1/artefacts?project=pw-multi-page`);
    expect(((await byProject.json()) as { id: string }[]).map((a) => a.id)).toContain(artId);
  });

  test('a public-link visitor gets the page tabs but never the provenance', async ({ browser, context }) => {
    await loginContext(context, ALICE);
    const pub = await context.request.put(`${APP_URL}/api/v1/artefacts/${artId}/public-access`, {
      data: { public_access: 'read', org_access: 'none' },
    });
    expect(pub.status()).toBe(200);

    const anon = await browser.newContext();
    try {
      const page = await anon.newPage();
      const exchange = page.waitForResponse((r) => r.url().endsWith(`/_r/${artId}/_auth/exchange`));
      await page.goto(`${APP_URL}/a/${artId}`);
      const body = await (await exchange).json();
      expect(body.pages.map((p: { slug: string; dir: string }) => [p.slug, p.dir])).toEqual([
        ['main', ''],
        ['variant-b', 'pages/variant-b'],
      ]);
      expect(JSON.stringify(body)).not.toContain('pw-multi-page');
      await expect(page.getByTestId('page-tab')).toHaveCount(2);
      await page.getByTestId('page-tab').filter({ hasText: 'Variant B' }).click();
      await expect(page.locator(FRAME)).toHaveAttribute('src', /\/pages\/variant-b\/$/);
      await expect(page.getByTestId('page-add')).toHaveCount(0);
    } finally {
      await anon.close();
    }
  });
});
