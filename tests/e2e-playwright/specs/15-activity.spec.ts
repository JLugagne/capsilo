import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const XSS_LABEL = `<img src=x onerror="window.__pwned=1;alert(1)">`;
const XSS_TOKEN = `<svg onload="window.__pwned=2;alert(2)"></svg><script>window.__pwned=3</script>`;

test.describe('15 — Activity: owner event log and account security activity', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('the owner activity drawer renders hostile event details as text; nobody else sees it', async ({ page: p, context, browser }) => {
    const getErrors = watchPageErrors(p);
    const dialogs: string[] = [];
    p.on('dialog', async (d) => {
      dialogs.push(`${d.type()}: ${d.message()}`);
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW activity',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">ACTIVITY</h1>' }],
    });
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    const share = await context.request.put(`${base}/shares`, { data: { principal_type: 'user', principal: BOB.email, role: 'editor' } });
    expect(share.status()).toBe(200);
    const label = await context.request.patch(`${base}/versions/1`, { data: { label: XSS_LABEL } });
    expect(label.status()).toBe(200);
    const access = await context.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } });
    expect(access.status()).toBe(200);

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-more-button').click();
    await p.getByTestId('activity-toggle').click();
    const panel = p.getByTestId('activity-panel');
    await expect(panel).toBeVisible();
    await expect(panel.getByTestId('activity-item')).toHaveCount(4, { timeout: 10_000 });
    const labelled = panel.locator('[data-testid="activity-item"][data-action="version.label"]');
    await expect(labelled).toContainText('Named a version');
    await expect(labelled.getByTestId('activity-detail').filter({ hasText: XSS_LABEL })).toHaveCount(1);
    await expect(panel.locator('[data-testid="activity-item"][data-action="share.set"]')).toContainText(BOB.email);
    await expect(p.locator('img[src="x"]')).toHaveCount(0);
    expect(await panel.locator('.activity-details dd *').count()).toBe(0);

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();
    await bobPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await bobPage.getByTestId('viewer-more-button').click();
    await expect(bobPage.getByTestId('versions-toggle')).toBeVisible();
    await expect(bobPage.getByTestId('activity-toggle')).toHaveCount(0);
    expect((await bobCtx.request.get(`${base}/events`)).status()).toBe(403);
    await bobCtx.close();

    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(eveCtx, EVE);
    expect((await eveCtx.request.get(`${base}/events`)).status()).toBe(403);
    const closed = await context.request.put(`${base}/public-access`, { data: { public_access: 'none', org_access: 'none' } });
    expect(closed.status()).toBe(200);
    expect((await eveCtx.request.get(`${base}/events`)).status()).toBe(404);
    await eveCtx.close();

    expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });

  test('the tokens page lists the account security activity as text', async ({ page: p, context }) => {
    const getErrors = watchPageErrors(p);
    const dialogs: string[] = [];
    p.on('dialog', async (d) => {
      dialogs.push(`${d.type()}: ${d.message()}`);
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const created = await context.request.post(`${APP_URL}/api/v1/pats`, { data: { name: XSS_TOKEN } });
    expect(created.status()).toBe(201);
    const { pat, token } = await created.json();
    expect((await context.request.delete(`${APP_URL}/api/v1/pats/${pat.id}`)).status()).toBe(204);

    await p.goto(APP_URL, { waitUntil: 'networkidle' });
    await p.getByTestId('nav-pats').click();
    const activity = p.getByTestId('security-activity');
    await expect(activity).toBeVisible();
    const createdItem = activity.locator('[data-testid="activity-item"][data-action="pat.create"]').first();
    await expect(createdItem).toContainText('Created an access token');
    await expect(createdItem.getByTestId('activity-detail').filter({ hasText: XSS_TOKEN })).toHaveCount(1);
    await expect(activity.locator('[data-testid="activity-item"][data-action="pat.revoke"]').first()).toBeVisible();
    await expect(activity.locator('[data-testid="activity-item"][data-action="login"]').first()).toBeVisible();
    await expect(activity).not.toContainText(token);
    await expect(p.locator('svg[onload]')).toHaveCount(0);
    expect(await activity.locator('.activity-details dd *').count()).toBe(0);

    const viaNull = await context.request.get(`${APP_URL}/api/v1/me/security-events`, { headers: { Origin: 'null' } });
    expect(viaNull.status()).toBe(403);

    expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });
});
