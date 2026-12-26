import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';

const PASSWORD = 'Remember-Me-Password-2026';
const NEW_PASSWORD = 'Changed-Password-2026-B';

async function storageDump(p: Page): Promise<string> {
  return p.evaluate(() => {
    const dump = (s: Storage) => Array.from({ length: s.length }, (_, i) => `${s.key(i)}=${s.getItem(s.key(i) || '')}`).join('\n');
    return `${dump(window.localStorage)}\n${dump(window.sessionStorage)}\n${document.cookie}`;
  });
}

test.describe('39 — Public link password remembered across reloads', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('a visitor who entered the right password is not asked again after a reload', async ({ context, browser }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW remember',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">REMEMBERED-CONTENT</h1>' }],
    });
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    expect((await context.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
    expect((await context.request.put(`${base}/public-password`, { data: { password: PASSWORD } })).status()).toBe(200);

    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const anon = await anonCtx.newPage();
      await anon.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      const gate = anon.getByTestId('public-password-gate');
      await expect(gate).toBeVisible();
      await gate.getByTestId('public-password-gate-input').fill(PASSWORD);
      await gate.getByTestId('public-password-gate-submit').click();
      const frame = anon.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
      await expect(frame.locator('#m')).toHaveText('REMEMBERED-CONTENT', { timeout: 10_000 });

      await anon.reload({ waitUntil: 'networkidle' });
      await expect(frame.locator('#m')).toHaveText('REMEMBERED-CONTENT', { timeout: 10_000 });
      await expect(anon.getByTestId('public-password-gate')).toHaveCount(0);

      // The unlock cookie is HttpOnly and the password itself is never stored.
      expect(await anon.evaluate(() => document.cookie)).not.toContain('capsilo_unlock');
      expect(await storageDump(anon)).not.toContain(PASSWORD);
      expect(await frame.locator('html').innerHTML()).not.toContain(PASSWORD);
      const jar = await anonCtx.cookies(`${APP_URL}/_r/${art.id}/_auth/exchange`);
      const unlock = jar.find((c) => c.name === '__Secure-capsilo_unlock');
      expect(unlock?.httpOnly).toBe(true);
      expect(unlock?.secure).toBe(true);
      expect(unlock?.sameSite).toBe('Strict');
      expect(unlock?.path).toBe(`/_r/${art.id}/_auth/exchange`);
      expect(unlock?.value).not.toContain(PASSWORD);
      expect(await frame.locator('html').innerHTML()).not.toContain(unlock?.value || 'never');

      // A new password ends the remembered unlock: the gate is back after a reload.
      expect((await context.request.put(`${base}/public-password`, { data: { password: NEW_PASSWORD } })).status()).toBe(200);
      await anon.reload({ waitUntil: 'networkidle' });
      await expect(anon.getByTestId('public-password-gate')).toBeVisible();
      await expect(anon.getByTestId('sandboxed-artefact-frame')).toHaveCount(0);
      await anon.getByTestId('public-password-gate-input').fill(NEW_PASSWORD);
      await anon.getByTestId('public-password-gate-submit').click();
      await expect(frame.locator('#m')).toHaveText('REMEMBERED-CONTENT', { timeout: 10_000 });

      // Closing the link ends it too: nothing is shown any more.
      expect((await context.request.put(`${base}/public-access`, { data: { public_access: 'none', org_access: 'none' } })).status()).toBe(200);
      await anon.reload({ waitUntil: 'networkidle' });
      await expect(anon.getByTestId('sandboxed-artefact-frame')).toHaveCount(0);
      await expect(anon.getByTestId('public-password-gate')).toHaveCount(0);
      await expect(anon.getByText('REMEMBERED-CONTENT')).toHaveCount(0);
      expect(await storageDump(anon)).not.toContain(NEW_PASSWORD);
    } finally {
      await anonCtx.close();
    }
  });
});
