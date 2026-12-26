import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  CleanupTracker,
  createArtefactAPI,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('03 — DocumentDB Collection Switcher & Advanced window.artefactDB.query()', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('switches cleanly between collections in Studio UI and executes complex window.artefactDB.query() in browser', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const queryHtml = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>DocDB Query Test</title></head>
<body>
  <button id="run-query" type="button">Run Query</button>
  <pre id="query-out">idle</pre>
  <script>
  document.getElementById('run-query').addEventListener('click', async () => {
    try {
      const res = await window.artefactDB.query('threads', {
        where: {
          title: { $icontains: 'sso' },
          votes: { $gte: 10 },
          $or: [{ pinned: true }, { tags: { $contains: 'urgent' } }]
        },
        sort: [
          { field: 'pinned', dir: 'desc', type: 'boolean' },
          { field: 'votes', dir: 'desc', type: 'number' }
        ],
        limit: 10,
        offset: 0
      });
      document.getElementById('query-out').textContent = JSON.stringify({
        total: res.total,
        ids: res.items.map((d) => d.id)
      });
    } catch (e) {
      document.getElementById('query-out').textContent = 'ERR:' + e.message;
    }
  });
  </script>
</body>
</html>`;

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW DocDB Collections & Query',
      db_enabled: false,
      files: [{ path: 'index.html', mime_type: 'text/html', content: queryHtml }],
    });

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });

    // Open DocumentDB tab -> enable DocDB via UI button
    await page.getByRole('button', { name: /DocumentDB/i }).click();
    await page.getByRole('button', { name: /Enable DocumentDB/i }).click();
    await expect(page.getByText(/Isolated schema/i)).toBeVisible({ timeout: 10_000 });

    // Seed 3 docs in "categories" and 3 docs in "threads" via API
    for (const [id, data] of [
      ['cat-1', { name: 'General', order: 1 }],
      ['cat-2', { name: 'DevOps', order: 2 }],
      ['cat-3', { name: 'Security', order: 3 }],
    ] as const) {
      const r = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/db/collections/categories/documents/${id}`, {
        data: { data },
      });
      expect(r.ok()).toBeTruthy();
    }

    for (const [id, data] of [
      ['th-low', { title: 'SSO intro', votes: 3, pinned: false, tags: ['sso'] }],
      ['th-urgent', { title: 'SSO production fix', votes: 42, pinned: false, tags: ['sso', 'urgent'] }],
      ['th-pinned', { title: 'SSO Authentik Guide', votes: 15, pinned: true, tags: ['sso', 'guide'] }],
    ] as const) {
      const r = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/db/collections/threads/documents/${id}`, {
        data: { data },
      });
      expect(r.ok()).toBeTruthy();
    }

    // Reload tab to fetch fresh collection stats
    await page.reload({ waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /DocumentDB/i }).click();

    const catBtn = page.getByRole('button', { name: /categories\s*\(3\)/i });
    const threadsBtn = page.getByRole('button', { name: /threads\s*\(3\)/i });
    await expect(catBtn).toBeVisible();
    await expect(threadsBtn).toBeVisible();

    // Initially on categories -> verify categories docs shown
    await expect(catBtn).toHaveClass(/btn-primary/);
    await expect(page.getByText('cat-1')).toBeVisible();

    // REGRESSION TEST: Switch to threads -> button MUST stay active, input updates to "threads", threads docs shown!
    await threadsBtn.click();
    await expect(threadsBtn).toHaveClass(/btn-primary/);
    await expect(catBtn).not.toHaveClass(/btn-primary/);
    await expect(page.getByPlaceholder('collection')).toHaveValue('threads');
    await expect(page.getByText('th-urgent')).toBeVisible();
    await expect(page.getByText('th-pinned')).toBeVisible();
    await expect(page.getByText('cat-1')).not.toBeVisible();

    // Wait a moment to ensure no stale useEffect reverts it back to categories!
    await page.waitForTimeout(400);
    await expect(threadsBtn).toHaveClass(/btn-primary/);
    await expect(page.getByText('th-urgent')).toBeVisible();

    // Switch back to categories -> works cleanly
    await catBtn.click();
    await expect(catBtn).toHaveClass(/btn-primary/);
    await expect(page.getByText('cat-1')).toBeVisible();

    // Upsert a document via the UI into "threads" -> stays on threads and increments count to (4)
    await threadsBtn.click();
    await page.getByPlaceholder('id (auto if empty)').fill('th-ui-new');
    // The DocDB JSON editor lives in the Studio inspector, next to the always-mounted code editor.
    const jsonEditor = page.getByRole('complementary', { name: 'Inspector' }).locator('.cm-content');
    await jsonEditor.click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.insertText('{"title":"SSO UI Created","votes":20,"pinned":false,"tags":["urgent"]}');
    await page.getByRole('button', { name: /^Save$/i }).click();
    await expect(page.getByRole('button', { name: /threads\s*\(4\)/i })).toHaveClass(/btn-primary/);
    await expect(page.getByText('th-ui-new')).toBeVisible();

    // Verify browser-side window.artefactDB.query() in the isolated preview iframe!
    await page.getByRole('button', { name: /Preview/i }).click();
    const frame = page.frameLocator('iframe.preview-iframe');
    await expect(frame.locator('#run-query')).toBeVisible({ timeout: 10_000 });
    await frame.locator('#run-query').click();
    // Expected order: pinned=true first (th-pinned), then votes=42 (th-urgent), then votes=20 (th-ui-new). th-low (votes=3) excluded!
    await expect(frame.locator('#query-out')).toHaveText('{"total":3,"ids":["th-pinned","th-urgent","th-ui-new"]}', {
      timeout: 10_000,
    });

    expect(getErrors()).toEqual([]);
  });
});
