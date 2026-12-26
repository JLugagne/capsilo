import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const XSS_TITLE = `<img src=x onerror="window.__pwned=1;alert(1)">`;
const XSS_GUESS = `<svg onload="window.__pwned=2;alert(2)"></svg>`;
const UNAMBIGUOUS = /^[ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789]{20,}$/;

function trapDialogs(p: Page): string[] {
  const dialogs: string[] = [];
  p.on('dialog', async (d) => {
    dialogs.push(`${d.type()}: ${d.message()}`);
    await d.dismiss();
  });
  return dialogs;
}

async function storageDump(p: Page): Promise<string> {
  return p.evaluate(() => {
    const dump = (s: Storage) => Array.from({ length: s.length }, (_, i) => `${s.key(i)}=${s.getItem(s.key(i) || '')}`).join('\n');
    return `${dump(window.localStorage)}\n${dump(window.sessionStorage)}\n${document.cookie}`;
  });
}

test.describe('16 — Public link password and view counts', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('the owner sets a generated password shown once; visitors must enter it, kept in memory only', async ({ page: p, context, browser }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: XSS_TITLE,
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">PROTECTED-CONTENT</h1>' }],
    });
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    expect((await context.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
    expect((await context.request.put(`${base}/shares`, { data: { principal_type: 'user', principal: BOB.email, role: 'read' } })).status()).toBe(200);

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-share-button').click();
    const control = p.getByTestId('public-password');
    await expect(control.getByTestId('public-password-status')).toHaveText('no password');
    await control.getByTestId('public-password-edit').click();
    const input = control.getByTestId('public-password-input');
    const generated = await input.inputValue();
    expect(generated).toMatch(UNAMBIGUOUS);
    await input.fill('short');
    await expect(control.getByTestId('public-password-save')).toBeDisabled();
    await input.fill(generated);
    await control.getByTestId('public-password-save').click();
    await expect(control.getByTestId('public-password-value')).toHaveText(generated);
    await expect(control.getByTestId('public-password-status')).toHaveText('password required');
    expect(await storageDump(p)).not.toContain(generated);

    const summary = await (await context.request.get(base)).text();
    expect(summary).toContain('"public_password":true');
    expect(summary).not.toContain(generated);
    expect(summary).not.toContain('argon2');

    // Anonymous visitor: password gate, wrong guess rendered inertly, then the right password.
    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const anon = await anonCtx.newPage();
      const anonErrors: string[] = [];
      anon.on('pageerror', (e) => anonErrors.push(e.message));
      const anonDialogs = trapDialogs(anon);
      expect((await anonCtx.request.get(`${APP_URL}/_r/${art.id}/_auth/me`)).status()).toBe(401);
      await anon.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      const gate = anon.getByTestId('public-password-gate');
      await expect(gate).toBeVisible();
      await expect(anon.getByTestId('sandboxed-artefact-frame')).toHaveCount(0);
      await gate.getByTestId('public-password-gate-input').fill(XSS_GUESS);
      await gate.getByTestId('public-password-gate-submit').click();
      await expect(anon.getByTestId('public-password-gate-error')).toHaveText(/Wrong password/);
      await expect(anon.locator('svg[onload]')).toHaveCount(0);

      await anon.getByTestId('public-password-gate-input').fill(generated);
      await anon.getByTestId('public-password-gate-submit').click();
      const frame = anon.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
      await expect(frame.locator('#m')).toHaveText('PROTECTED-CONTENT', { timeout: 10_000 });
      expect(anon.url()).not.toContain(generated);
      expect(await anon.getByTestId('sandboxed-artefact-frame').getAttribute('src')).not.toContain(generated);
      expect(await storageDump(anon)).not.toContain(generated);
      expect(await frame.locator('html').innerHTML()).not.toContain(generated);
      expect(await anon.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
      expect(anonDialogs).toEqual([]);
      expect(anonErrors).toEqual([]);
    } finally {
      await anonCtx.close();
    }

    // A signed-in user without their own access needs the password too; a share holder does not.
    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(eveCtx, EVE);
      expect((await eveCtx.request.get(base)).status()).toBe(404);
      const eve = await eveCtx.newPage();
      await eve.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      await expect(eve.getByTestId('public-password-gate')).toBeVisible();
    } finally {
      await eveCtx.close();
    }
    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(bobCtx, BOB);
      const bob = await bobCtx.newPage();
      await bob.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      const frame = bob.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
      await expect(frame.locator('#m')).toHaveText('PROTECTED-CONTENT', { timeout: 10_000 });
      await expect(bob.getByTestId('public-password-gate')).toHaveCount(0);
    } finally {
      await bobCtx.close();
    }

    // Removing the password reopens the link.
    await control.getByTestId('public-password-remove').click();
    await expect(control.getByTestId('public-password-status')).toHaveText('no password');
    const anon2 = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const page2 = await anon2.newPage();
      await page2.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      await expect(page2.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#m')).toHaveText('PROTECTED-CONTENT', {
        timeout: 10_000,
      });
    } finally {
      await anon2.close();
    }

    await expect(p.locator('img[src="x"]')).toHaveCount(0);
    expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });

  test('password exchange guardrails: no existence oracle, sandbox origins refused, no cookies', async ({ context }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW private',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><p>private</p>' }],
    });
    const exchange = (id: string, data: Record<string, string>, origin = APP_URL) =>
      context.request.post(`${APP_URL}/_r/${id}/_auth/exchange`, { data, headers: { Origin: origin } });

    for (const id of [art.id, '00000000-0000-4000-8000-000000000000']) {
      for (const body of [{}, { password: 'Some-Password-123' }] as Record<string, string>[]) {
        const res = await exchange(id, body);
        expect(res.status()).toBe(401);
        expect((await res.json()).code).toBe('UNAUTHORIZED');
        expect(res.headers()['set-cookie']).toBeUndefined();
      }
    }
    for (const origin of ['null', `https://${art.id}.u.example.net:8443`]) {
      expect((await exchange(art.id, { password: 'Some-Password-123' }, origin)).status()).toBe(403);
    }
    const viaNull = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/public-password`, {
      data: { password: 'Some-Password-123' },
      headers: { Origin: 'null' },
    });
    expect(viaNull.status()).toBe(403);
  });

  test('the owner sees daily view counts with zoom and fullscreen; others cannot read them', async ({ page: p, context, browser }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW views',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1>views</h1>' }],
    });
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    expect((await context.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
    expect((await context.request.put(`${base}/shares`, { data: { principal_type: 'user', principal: BOB.email, role: 'editor' } })).status()).toBe(200);

    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    const anon = await anonCtx.newPage();
    await anon.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await expect(anon.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('h1')).toHaveText('views', { timeout: 10_000 });
    await anonCtx.close();

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-more-button').click();
    await p.getByTestId('activity-toggle').click();
    const panel = p.getByTestId('views-panel');
    await expect(panel).toBeVisible();
    await expect(panel.getByTestId('views-total')).not.toHaveText('0', { timeout: 10_000 });
    await panel.getByTestId('views-range-7').click();
    await expect(panel.locator('rect')).toHaveCount(7);
    await panel.getByTestId('views-fullscreen').click();
    const modal = p.getByTestId('views-modal');
    await expect(modal).toBeVisible();
    await expect(modal.locator('rect')).toHaveCount(7);
    await p.keyboard.press('Escape');
    await expect(modal).toHaveCount(0);

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    expect((await bobCtx.request.get(`${base}/views`)).status()).toBe(403);
    await bobCtx.close();
    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(eveCtx, EVE);
    expect((await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/00000000-0000-4000-8000-000000000000/views`)).status()).toBe(404);
    await eveCtx.close();

    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });
});
