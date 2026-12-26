import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  BOB,
  CleanupTracker,
  createArtefactAPI,
  EVE,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('05 — Sharing, Public Links, Anonymous Restrictions & Anti-IDOR', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('public read link works anonymously without write/comment, SSO group share works for Bob, Eve gets 404 anti-IDOR', async ({
    browser,
    context,
    page,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const probeHTML = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Shared Board</title></head>
<body>
  <h1 id="title">Shared Board</h1>
  <div id="me">loading</div>
  <div id="db-read">loading</div>
  <button id="write-btn" type="button">Try Write</button>
  <div id="db-write">idle</div>
  <script>
  (async () => {
    for (let i = 0; i < 40; i++) {
      if (window.__artefact && window.artefactDB) break;
      await new Promise((r) => setTimeout(r, 50));
    }
    const me = await window.__artefact.getUser();
    document.getElementById('me').textContent = JSON.stringify(me);
    try {
      const items = await window.artefactDB.list('items');
      document.getElementById('db-read').textContent = 'READ_OK:' + items.length;
    } catch (e) {
      document.getElementById('db-read').textContent = 'READ_ERR:' + e.status;
    }
    document.getElementById('write-btn').addEventListener('click', async () => {
      try {
        await window.artefactDB.put('items', 'probe-' + Date.now(), { ok: true });
        document.getElementById('db-write').textContent = 'WRITE_OK';
      } catch (e) {
        document.getElementById('db-write').textContent = 'WRITE_ERR:' + e.status;
      }
    });
  })();
  </script>
</body>
</html>`;

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Shared & Public Board',
      db_enabled: true,
      files: [{ path: 'index.html', mime_type: 'text/html', content: probeHTML }],
    });
    await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/db/collections/items/documents/i1`, {
      data: { data: { label: 'Seed' } },
    });

    // 1. Alice configures Public Read + Group "engineering" Contribute via Sharing UI
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /Sharing/i }).click();

    // First select is public_access -> choose "read"
    const publicSelect = page.locator('.access-row').first().locator('select');
    await publicSelect.selectOption('read');
    await expect(page.locator('.access-link-bar code')).toHaveText(art.render_url);

    // Add SSO group share: engineering -> contribute
    const shareForm = page.locator('form.panel.row');
    await shareForm.locator('input').fill('engineering');
    await shareForm.locator('select').nth(1).selectOption('contribute');
    await shareForm.getByRole('button', { name: /Grant access/i }).click();
    await expect(page.getByRole('main').getByText('engineering')).toBeVisible();

    // Verify artefact appears in Alice's "Public links" sidebar view
    await page.getByRole('button', { name: /My artefacts/i }).click();
    await page.getByRole('button', { name: /Public links/i }).click();
    await expect(page.locator('article', { hasText: 'PW Shared & Public Board' })).toBeVisible();

    // 2. Anonymous context (zero cookies): can view & read DocDB at /a/<uuid>, CANNOT write DocDB (403) or comment (401)!
    const anonCtx = await browser.newContext();
    try {
      const anonPage = await anonCtx.newPage();
      await anonPage.goto(art.render_url, { waitUntil: 'networkidle' });
      expect(anonPage.url()).toBe(`${APP_URL}/a/${art.id}`);
      const anonFrame = anonPage.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
      await expect(anonPage).toHaveTitle('PW Shared & Public Board · Capsilo');
      await expect(anonFrame.locator('#title')).toHaveText('Shared Board', { timeout: 10_000 });
      await expect(anonFrame.locator('#me')).toContainText('"authenticated":false');
      await expect(anonFrame.locator('#me')).toContainText('"role":"read"');
      await expect(anonFrame.locator('#db-read')).toHaveText('READ_OK:1');
      await anonFrame.locator('#write-btn').click();
      await expect(anonFrame.locator('#db-write')).toHaveText('WRITE_ERR:403');

      const anonCommentRes = await anonCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments`, {
        data: { body: 'Anonymous spam' },
      });
      expect(anonCommentRes.status()).toBe(401);
    } finally {
      await anonCtx.close();
    }

    // 3. Bob (SSO group "engineering", contribute): sees artefact in "Shared with me", CAN write DocDB & post SSO comment!
    const bobCtx = await browser.newContext();
    try {
      await loginContext(bobCtx, BOB);
      const bobPage = await bobCtx.newPage();
      await bobPage.goto(APP_URL, { waitUntil: 'networkidle' });
      await bobPage.getByRole('button', { name: /Shared with me/i }).click();
      const bobCard = bobPage.locator('article', { hasText: 'PW Shared & Public Board' });
      await expect(bobCard).toBeVisible();
      // Card click opens the isolated viewer in a new tab; the card's Edit action opens the studio in place.
      await bobCard.getByRole('button', { name: /^(Edit|Studio)$/i }).click();
      await expect(bobPage).toHaveURL(`${APP_URL}/edit/a/${art.id}`);

      const bobFrame = bobPage.frameLocator('iframe.preview-iframe');
      await expect(bobFrame.locator('#me')).toContainText('"email":"pw-bob@corp.io"');
      await expect(bobFrame.locator('#me')).toContainText('"role":"contribute"');
      await bobFrame.locator('#write-btn').click();
      await expect(bobFrame.locator('#db-write')).toHaveText('WRITE_OK');

      // Bob posts an authenticated comment -> bound to PW Bob
      await bobPage.getByTestId('inspector-tab-comments').click();
      await bobPage.locator('textarea.textarea').fill('Bob authenticated comment');
      await bobPage.getByRole('button', { name: /^Post$/i }).click();
      await expect(bobPage.getByText('Bob authenticated comment')).toBeVisible();
      await expect(bobPage.getByText('PW Bob').first()).toBeVisible();
    } finally {
      await bobCtx.close();
    }

    // 4. Revoke public access -> Eve (external, no share) gets strict 404 Anti-IDOR!
    const revokeRes = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/public-access`, {
      data: { public_access: 'none', org_access: 'none' },
    });
    expect(revokeRes.ok()).toBeTruthy();

    const eveCtx = await browser.newContext();
    try {
      await loginContext(eveCtx, EVE);
      const eveGet = await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/${art.id}`);
      expect(eveGet.status()).toBe(404);
      const eveComment = await eveCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments`, {
        data: { body: 'IDOR attempt' },
      });
      expect(eveComment.status()).toBe(404);
    } finally {
      await eveCtx.close();
    }

    expect(getErrors()).toEqual([]);
  });
});
