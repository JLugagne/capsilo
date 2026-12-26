import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

test.describe('12 — Administration console', () => {
  test('only admin group members get the console, and only through their session', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.getByTestId('nav-admin').click();
    await expect(page.getByRole('heading', { name: 'Administration' })).toBeVisible();
    await expect(page.getByText(/gives no access to artefacts, databases or comments/)).toBeVisible();
    await expect(page.getByTestId('admin-stats')).toContainText('Aggregates only');
    await expect(page.getByTestId('admin-tile').first()).toBeVisible();

    await page.getByRole('tab', { name: /Configuration/ }).click();
    const config = page.getByTestId('admin-config');
    await expect(config).toContainText('CAPSILO_AUTH__ADMIN_GROUPS');
    await expect(config).not.toContainText('postgres://');
    await expect(config).not.toContainText('0123456789abcdef');

    const pat = await context.request.post(`${APP_URL}/api/v1/pats`, { data: { name: 'pw-admin' } });
    expect(pat.ok()).toBeTruthy();
    const { token } = await pat.json();
    const viaToken = await context.request.get(`${APP_URL}/api/v1/admin/audit`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(viaToken.status()).toBe(403);
    expect(await viaToken.text()).toContain('ADMIN_SESSION_REQUIRED');

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(bobCtx, BOB);
      const bobPage = await bobCtx.newPage();
      await bobPage.goto(APP_URL, { waitUntil: 'networkidle' });
      await expect(bobPage.getByTestId('nav-inbox')).toBeVisible();
      await expect(bobPage.getByTestId('nav-admin')).toHaveCount(0);
      const denied = await bobCtx.request.get(`${APP_URL}/api/v1/admin/audit`);
      expect(denied.status()).toBe(403);
    } finally {
      await bobCtx.close();
    }

    expect(getErrors()).toEqual([]);
  });

  test('admins promote an artefact they can edit to a template and switch templates off', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    const tracker = new CleanupTracker();
    await loginContext(context, ALICE);
    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    const key = `pw-tpl-${Date.now()}`;
    let createdKey: string | null = null;
    let blankDisabled = false;

    try {
      await loginContext(bobCtx, BOB);
      const userKeys = async () => ((await (await bobCtx.request.get(`${APP_URL}/api/v1/templates`)).json()) as { key: string }[]).map((t) => t.key);

      const art = await createArtefactAPI(context, tracker, {
        title: 'PW template source',
        files: [{ path: 'index.html', content: '<h1>{{title}}</h1>' }],
      });

      await page.goto(APP_URL, { waitUntil: 'networkidle' });
      await page.getByTestId('nav-admin').click();
      await page.getByRole('tab', { name: /Templates/ }).click();
      await expect(page.getByTestId('admin-templates')).toContainText('Built-in');

      const form = page.getByTestId('admin-template-form');
      await form.getByRole('button', { name: 'From an artefact' }).click();
      await form.getByLabel('Key').fill(key);
      await form.getByLabel('Label').fill('PW template');
      await form.getByLabel('Artefact id').fill(art.id);
      createdKey = key;
      await form.getByRole('button', { name: 'Add template' }).click();
      const row = page.locator(`[data-testid="admin-template-row"][data-key="${key}"]`);
      await expect(row).toContainText('PW template');
      await expect.poll(userKeys).toContain(key);

      const blank = page.locator('[data-testid="admin-template-row"][data-key="blank"]');
      blankDisabled = true;
      await blank.getByRole('switch', { name: 'Enable blank' }).click();
      await expect(blank.getByRole('switch')).not.toBeChecked();
      await expect.poll(userKeys).not.toContain('blank');
      await blank.getByRole('switch', { name: 'Enable blank' }).click();
      await expect(blank.getByRole('switch')).toBeChecked();
      blankDisabled = false;
      await expect.poll(userKeys).toContain('blank');
      await expect(blank.getByRole('button', { name: 'Delete blank' })).toHaveCount(0);

      page.once('dialog', (d) => void d.accept());
      await row.getByRole('button', { name: `Delete ${key}` }).click();
      await expect(row).toHaveCount(0);
      createdKey = null;
      await expect.poll(userKeys).not.toContain(key);

      await page.getByRole('tab', { name: /Audit trail/ }).click();
      const audit = page.getByTestId('admin-audit');
      await expect(audit).toContainText(`template.create`);
      await expect(audit).toContainText(key);
      await expect(audit).not.toContainText(art.id);

      const denied = await bobCtx.request.post(`${APP_URL}/api/v1/admin/templates`, {
        data: { key: 'bob-tpl', label: 'Bob', artefact_id: art.id },
      });
      expect(denied.status()).toBe(403);
    } finally {
      if (blankDisabled) {
        await context.request.patch(`${APP_URL}/api/v1/admin/templates/blank`, { data: { enabled: true } }).catch(() => {});
      }
      if (createdKey) {
        await context.request.delete(`${APP_URL}/api/v1/admin/templates/${createdKey}`).catch(() => {});
      }
      await bobCtx.close();
      await tracker.cleanup(context);
    }
    expect(getErrors()).toEqual([]);
  });
});
