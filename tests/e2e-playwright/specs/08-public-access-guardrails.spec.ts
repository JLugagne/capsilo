import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';

/**
 * Public access guardrails: public "contribute" (anonymous writes) needs an explicit
 * acknowledgement in the UI and the API, and expires (24h by default).
 */
test.describe('08 — Public access guardrails', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('API refuses unconfirmed anonymous writes; UI requires the checkbox and sets a 24h expiry', async ({ context, page }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Guarded Poll',
      db_enabled: true,
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><p>poll</p>' }],
    });

    // API: no confirmation, no anonymous writes.
    const refused = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/public-access`, {
      data: { public_access: 'contribute', org_access: 'none' },
    });
    expect(refused.status()).toBe(400);
    expect(await refused.text()).toContain('ANONYMOUS_WRITE_NOT_CONFIRMED');

    // UI: choosing contribute opens a confirmation instead of applying it.
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /Sharing/i }).click();
    const publicSelect = page.locator('.access-row').first().locator('select').first();
    await publicSelect.selectOption('contribute');

    const confirm = page.getByRole('group', { name: 'Confirm anonymous contribute' });
    await expect(confirm).toBeVisible();
    const allow = confirm.getByRole('button', { name: 'Allow anonymous contribute' });
    await expect(allow).toBeDisabled();
    await expect(confirm.getByTestId('contribute-duration')).toHaveValue('24');

    // Still private until confirmed.
    let summary = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}`)).json();
    expect(summary.artefact.public_access).toBe('none');

    await confirm.getByTestId('confirm-anonymous-write').check();
    await expect(allow).toBeEnabled();
    const before = Date.now();
    await allow.click();

    await expect(page.getByTestId('public-access-expiry')).toBeVisible();
    await expect(page.locator('.access-warning').first()).toContainText('write to it without signing in');

    summary = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}`)).json();
    expect(summary.artefact.public_access).toBe('contribute');
    const expires = Date.parse(summary.artefact.public_access_expires_at);
    expect(Math.abs(expires - (before + 24 * 3600_000))).toBeLessThan(5 * 60_000);

    // The app and public artefact viewer are not indexable.
    const viewer = await context.request.get(`${APP_URL}/a/${art.id}`);
    expect(viewer.headers()['x-robots-tag']).toContain('noindex');
  });
});
