import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const XSS_TITLE = `<img src=x onerror="window.__pwned=1;alert(1)">`;
const XSS_LABEL = `<svg onload="window.__pwned=2;alert(2)">Gallery kit`;

function trapDialogs(p: Page): string[] {
  const dialogs: string[] = [];
  p.on('dialog', async (d) => {
    dialogs.push(`${d.type()}: ${d.message()}`);
    await d.dismiss();
  });
  return dialogs;
}

async function expectInert(p: Page, dialogs: string[]): Promise<void> {
  await expect(p.locator('img[src="x"]')).toHaveCount(0);
  await expect(p.locator('svg[onload]')).toHaveCount(0);
  expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
  expect(dialogs).toEqual([]);
}

test.describe('18 — Template gallery', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('an owner publishes to a group, members use it, admins only see its size, and the owner unpublishes', async ({ page: p, context, browser }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: XSS_TITLE,
      description: XSS_TITLE,
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">GALLERY-SNAPSHOT</h1>' }],
    });

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-share-button').click();
    const control = p.getByTestId('template-publish');
    await expect(control.getByTestId('template-publish-count')).toHaveText('0 published');
    await control.getByTestId('template-publish-start').click();
    await expect(control.getByTestId('template-publish-label')).toHaveValue(XSS_TITLE);
    await control.getByTestId('template-publish-audience').selectOption('group:engineering');
    await control.getByTestId('template-publish-label').fill(XSS_LABEL);
    await control.getByTestId('template-publish-next').click();
    const warning = control.getByTestId('template-publish-warning');
    await expect(warning).toContainText('become readable by everyone in the group engineering');
    await control.getByTestId('template-publish-confirm-button').click();
    const item = control.getByTestId('template-publish-item');
    await expect(item).toHaveCount(1);
    await expect(item.getByTestId('template-publish-item-label')).toHaveText(XSS_LABEL);
    await expect(item).toContainText('Group: engineering');
    const key = (await item.getAttribute('data-key')) || '';
    expect(key).toMatch(/^u-[a-z2-7]{12}$/);
    await expectInert(p, dialogs);

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(bobCtx, BOB);
      await loginContext(eveCtx, EVE);
      const keysOf = async (ctx: typeof bobCtx) =>
        ((await (await ctx.request.get(`${APP_URL}/api/v1/templates`)).json()) as { key: string }[]).map((t) => t.key);
      expect(await keysOf(eveCtx)).not.toContain(key);
      expect((await eveCtx.request.post(`${APP_URL}/api/v1/artefacts`, { data: { template: key, title: 'x' } })).status()).toBe(404);
      expect((await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/templates`)).status()).toBe(404);
      expect((await eveCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/templates`, { data: { scope: 'org' } })).status()).toBe(404);

      const bob = await bobCtx.newPage();
      const bobErrors = watchPageErrors(bob);
      const bobDialogs = trapDialogs(bob);
      await bob.goto(APP_URL, { waitUntil: 'networkidle' });
      await bob.getByRole('button', { name: /New artefact/i }).first().click();
      const card = bob.locator(`[data-testid="template-card"][data-key="${key}"]`);
      await expect(card.getByTestId('template-card-label')).toHaveText(XSS_LABEL);
      await expect(card.getByTestId('template-card-scope')).toHaveText('Group: engineering');
      await card.click();
      await bob.getByPlaceholder('Optional').fill('from the gallery');
      const title = `PW from gallery ${Date.now()}`;
      await bob.locator('form input[required]').fill(title);
      await bob.getByRole('button', { name: 'Create artefact' }).click();
      await expect(bob).toHaveURL(/\/edit\/a\/[0-9a-f-]{36}$/, { timeout: 15_000 });
      const bobArt = new URL(bob.url()).pathname.split('/').pop() || '';
      await bob.goto(`${APP_URL}/a/${bobArt}`, { waitUntil: 'networkidle' });
      await expect(bob.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#m')).toHaveText('GALLERY-SNAPSHOT', { timeout: 15_000 });
      expect((await bobCtx.request.get(`${APP_URL}/api/v1/artefacts/${art.id}`)).status()).toBe(404);
      await bobCtx.request.delete(`${APP_URL}/api/v1/artefacts/${bobArt}`).catch(() => {});
      await expectInert(bob, bobDialogs);
      expect(bobErrors()).toEqual([]);
    } finally {
      await bobCtx.close();
      await eveCtx.close();
    }

    await p.goto(APP_URL, { waitUntil: 'networkidle' });
    await p.getByTestId('nav-admin').click();
    await p.getByRole('tab', { name: /Templates/ }).click();
    const row = p.locator(`[data-testid="admin-template-row"][data-key="${key}"]`);
    await expect(row.getByTestId('admin-template-redacted')).toHaveText('Content hidden (group template)');
    await expect(row.getByTestId('admin-template-origin')).toContainText('group engineering');
    await expect(row).not.toContainText('Gallery kit');
    await expect(row.getByRole('button', { name: `Delete ${key}` })).toHaveCount(0);
    const adminList = await (await context.request.get(`${APP_URL}/api/v1/admin/templates`)).text();
    expect(adminList).not.toContain('Gallery kit');
    expect(adminList).not.toContain(art.id);
    await expectInert(p, dialogs);

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-share-button').click();
    const again = p.getByTestId('template-publish');
    await again.locator(`[data-testid="template-publish-item"][data-key="${key}"]`).getByTestId('template-unpublish').click();
    await expect(again.getByTestId('template-publish-item')).toHaveCount(0);
    const events = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/events`)).json();
    const actions = (events.items as { action: string }[]).map((e) => e.action);
    expect(actions).toContain('template.publish');
    expect(actions).toContain('template.unpublish');
    await expectInert(p, dialogs);
    expect(getErrors()).toEqual([]);
  });

  test('publishing to a foreign group or by a non-owner is refused server-side', async ({ context, browser }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      title: 'PW gallery guard',
      files: [{ path: 'index.html', content: '<p>guard</p>' }],
    });
    const url = `${APP_URL}/api/v1/artefacts/${art.id}/templates`;
    const foreign = await context.request.post(url, { data: { scope: 'group', group_name: 'external' } });
    expect(foreign.status()).toBe(403);
    expect(await foreign.text()).toContain('GROUP_NOT_MEMBER');
    expect((await context.request.post(url, { data: { scope: 'admin' } })).status()).toBe(400);
    for (const origin of ['null', 'https://evil.example.org']) {
      const res = await context.request.post(url, { data: { scope: 'org' }, headers: { Origin: origin } });
      expect(res.status(), origin).toBe(403);
    }

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(bobCtx, BOB);
      expect((await bobCtx.request.post(url, { data: { scope: 'org' } })).status()).toBe(404);
    } finally {
      await bobCtx.close();
    }
    const list = await context.request.get(url);
    expect(list.status()).toBe(200);
    expect(list.headers()['cross-origin-resource-policy']).toBe('same-origin');
    expect(list.headers()['x-robots-tag']).toContain('noindex');
    expect(await list.json()).toEqual([]);
  });
});
