import { test, expect, Page, BrowserContext } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const XSS_LINE = `console.log("</script><img src=x onerror=\\"window.__pwned=1;alert(1)\\">")`;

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
  expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
  expect(dialogs).toEqual([]);
}

async function createFromTemplate(ctx: BrowserContext, tracker: CleanupTracker, template: string, title: string): Promise<string> {
  const res = await ctx.request.post(`${APP_URL}/api/v1/artefacts`, { data: { template, title } });
  expect(res.status(), await res.text()).toBe(201);
  return tracker.trackArtefact((await res.json()).artefact.id);
}

async function patchFile(ctx: BrowserContext, id: string, path: string, content: string): Promise<void> {
  const res = await ctx.request.post(`${APP_URL}/api/v1/artefacts/${id}/versions`, { data: { mode: 'patch', files: [{ path, content }] } });
  expect(res.status(), await res.text()).toBe(201);
}

async function fileOf(ctx: BrowserContext, id: string, path: string): Promise<string | undefined> {
  const body = await (await ctx.request.get(`${APP_URL}/api/v1/artefacts/${id}`)).json();
  return (body.files as { path: string; content: string }[]).find((f) => f.path === path)?.content;
}

test.describe('35 — Template upgrades', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('an admin replaces template files and an editor merges the update, conflicts shown as text', async ({ page: p, context }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const key = `pw-up-${Date.now()}`;

    const v1 = await createArtefactAPI(context, tracker, {
      title: 'PW upgrade v1',
      files: [
        { path: 'index.html', content: '<!doctype html><title>{{title}}</title><h1 id="m">UPGRADE-V1</h1><script src="app.js"></script>' },
        { path: 'app.js', content: 'console.log("v1")\n' },
      ],
    });
    const created = await context.request.post(`${APP_URL}/api/v1/admin/templates`, { data: { key, label: 'PW upgrade', artefact_id: v1.id } });
    expect(created.status(), await created.text()).toBe(201);

    try {
      const id = await createFromTemplate(context, tracker, key, 'PW upgraded');
      const updateURL = `${APP_URL}/api/v1/artefacts/${id}/template-update`;
      expect(((await (await context.request.get(updateURL)).json()) as { available: boolean }).available).toBe(false);
      await patchFile(context, id, 'app.js', 'console.log("mine")\n');

      const v2 = await createArtefactAPI(context, tracker, {
        title: 'PW upgrade v2',
        files: [
          { path: 'index.html', content: '<!doctype html><title>{{title}}</title><h1 id="m">UPGRADE-V2</h1><script src="app.js"></script>' },
          { path: 'app.js', content: `${XSS_LINE}\n` },
        ],
      });

      const builtin = await context.request.put(`${APP_URL}/api/v1/admin/templates/blank/files`, { data: { artefact_id: v2.id } });
      expect(builtin.status()).toBe(409);
      expect(await builtin.text()).toContain('BUILTIN_TEMPLATE');

      await p.goto(APP_URL, { waitUntil: 'networkidle' });
      await p.getByTestId('nav-admin').click();
      await p.getByRole('tab', { name: /Templates/ }).click();
      const row = p.locator(`[data-testid="admin-template-row"][data-key="${key}"]`);
      await row.getByTestId('admin-template-replace').click();
      const form = p.getByTestId('admin-template-replace-form');
      await form.getByRole('button', { name: 'From an artefact' }).click();
      await form.getByTestId('admin-template-replace-artefact').fill(v2.id);
      await form.getByTestId('admin-template-replace-submit').click();
      await expect(form).toHaveCount(0);
      await expect.poll(async () => ((await (await context.request.get(updateURL)).json()) as { available: boolean }).available).toBe(true);

      await p.getByRole('tab', { name: /Audit trail/ }).click();
      const audit = p.getByTestId('admin-audit');
      await expect(audit).toContainText('template.replace_files');
      await expect(audit).not.toContainText(v2.id);

      await p.goto(`${APP_URL}/a/${id}`, { waitUntil: 'networkidle' });
      const banner = p.getByTestId('template-update-banner');
      await expect(banner).toContainText('Template update available');
      await expect(banner).toContainText('1 conflict');
      await banner.getByTestId('template-update-review').click();
      const dialog = p.getByTestId('template-update-dialog');
      const conflict = dialog.locator('[data-testid="template-update-conflict"][data-path="app.js"]');
      await expect(conflict.getByTestId('template-update-diff')).toContainText('<img src=x onerror=');
      await expect(dialog).toContainText('index.html');
      await expectInert(p, dialogs);
      await conflict.getByTestId('template-update-take-template').check();
      await dialog.getByTestId('template-update-apply').click();
      await expect(dialog).toHaveCount(0);
      await expect(banner).toHaveCount(0);
      await expect(p.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#m')).toHaveText('UPGRADE-V2', { timeout: 15_000 });
      expect(await fileOf(context, id, 'app.js')).toBe(`${XSS_LINE}\n`);
      await expectInert(p, dialogs);

      const events = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${id}/events`)).json();
      const upgrade = (events.items as { action: string; details: Record<string, string> }[]).find((e) => e.action === 'template.upgrade');
      expect(upgrade?.details.template).toBe(key);
      expect(upgrade?.details.conflicts).toBe('1');

      const stale = await context.request.post(updateURL, { data: { expected_version: 1 } });
      expect(stale.status()).toBe(409);
    } finally {
      await context.request.delete(`${APP_URL}/api/v1/admin/templates/${key}`).catch(() => {});
    }
    expect(getErrors()).toEqual([]);
  });

  test('an owner updates a gallery publication; copies are offered the update, readers and strangers are not', async ({ page: p, context, browser }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const src = await createArtefactAPI(context, tracker, {
      title: 'PW gallery upgrade',
      files: [{ path: 'index.html', content: '<!doctype html><h1 id="m">{{title}} GALLERY-V1</h1>' }],
    });
    const published = await context.request.post(`${APP_URL}/api/v1/artefacts/${src.id}/templates`, { data: { scope: 'org', label: 'PW gallery upgrade' } });
    expect(published.status(), await published.text()).toBe(201);
    const key = (await published.json()).key as string;

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    const bobTracker = new CleanupTracker();
    try {
      await loginContext(bobCtx, BOB);
      await loginContext(eveCtx, EVE);
      const copy = await createFromTemplate(bobCtx, bobTracker, key, 'Bob copy');
      const share = await bobCtx.request.put(`${APP_URL}/api/v1/artefacts/${copy}/shares`, {
        data: { principal_type: 'user', principal: EVE.email, role: 'read' },
      });
      expect(share.ok(), await share.text()).toBeTruthy();

      await patchFile(context, src.id, 'index.html', '<!doctype html><h1 id="m">{{title}} GALLERY-V2</h1>');
      const putURL = `${APP_URL}/api/v1/artefacts/${src.id}/templates/${key}`;
      expect((await bobCtx.request.put(putURL)).status()).toBe(404);

      await p.goto(`${APP_URL}/a/${src.id}`, { waitUntil: 'networkidle' });
      await p.getByTestId('viewer-share-button').click();
      const item = p.locator(`[data-testid="template-publish-item"][data-key="${key}"]`);
      await item.getByTestId('template-update-publication').click();
      const confirm = item.getByTestId('template-update-publication-confirm');
      await expect(confirm).toContainText('become readable by everyone in the whole organisation');
      await confirm.getByTestId('template-update-publication-confirm-button').click();
      await expect(confirm).toHaveCount(0);
      await expect(item.getByTestId('template-publish-item-updated')).toContainText('updated');
      const listed = (await (await context.request.get(`${APP_URL}/api/v1/artefacts/${src.id}/templates`)).json()) as { key: string; published_at: string; updated_at?: string }[];
      const entry = listed.find((t) => t.key === key);
      expect(entry?.updated_at).toBeTruthy();
      const events = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${src.id}/events`)).json();
      expect((events.items as { action: string }[]).map((e) => e.action)).toContain('template.update');
      await expectInert(p, dialogs);

      expect((await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/${copy}/template-update`)).status()).toBe(403);
      expect((await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/${src.id}/template-update`)).status()).toBe(404);
      const eve = await eveCtx.newPage();
      await eve.goto(`${APP_URL}/a/${copy}`, { waitUntil: 'networkidle' });
      await expect(eve.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#m')).toContainText('GALLERY-V1', { timeout: 15_000 });
      await expect(eve.getByTestId('template-update-banner')).toHaveCount(0);

      const bob = await bobCtx.newPage();
      const bobErrors = watchPageErrors(bob);
      await bob.goto(`${APP_URL}/edit/a/${copy}`, { waitUntil: 'networkidle' });
      const banner = bob.getByTestId('template-update-banner');
      await expect(banner).toContainText('PW gallery upgrade');
      await banner.getByTestId('template-update-review').click();
      const dialog = bob.getByTestId('template-update-dialog');
      await expect(dialog.getByTestId('template-update-conflict')).toHaveCount(0);
      await expect(dialog).toContainText('index.html');
      await dialog.getByTestId('template-update-apply').click();
      await expect(banner).toHaveCount(0);
      await expect.poll(() => fileOf(bobCtx, copy, 'index.html')).toBe('<!doctype html><h1 id="m">Bob copy GALLERY-V2</h1>');
      expect(bobErrors()).toEqual([]);
    } finally {
      await bobTracker.cleanup(bobCtx);
      await bobCtx.close();
      await eveCtx.close();
    }
    expect(getErrors()).toEqual([]);
  });
});
