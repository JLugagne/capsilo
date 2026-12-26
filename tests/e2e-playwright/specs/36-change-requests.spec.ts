import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const HOSTILE = '<img src=x onerror="window.__pwned=1;alert(1)"> shorten this title';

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

test.describe('36 — Change requests', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('a reader files a request, an editor claims, publishes and completes it; a stranger gets 404', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    const dialogs = trapDialogs(page);
    await loginContext(context, ALICE);

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW change requests',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1>A very long product title</h1>' }],
    });
    const share = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'user', principal: BOB.email, role: 'read' },
    });
    expect(share.ok(), await share.text()).toBeTruthy();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const anchored = await bobCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments`, {
      data: { kind: 'request', body: HOSTILE, anchor_data: { kind: 'text', quote: 'A very long product title' } },
    });
    expect(anchored.status(), await anchored.text()).toBe(201);
    const request = await anchored.json();
    expect(request.kind).toBe('request');
    expect(request.request.status).toBe('open');
    expect(request.request.assignee).toBe('any_agent');

    const bobPage = await bobCtx.newPage();
    const bobDialogs = trapDialogs(bobPage);
    await bobPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await bobPage.getByTestId('comments-toggle').click();
    const bobDrawer = bobPage.getByTestId('comments-drawer');
    const bobCard = bobDrawer.getByTestId('change-request').first();
    await expect(bobCard).toContainText('shorten this title');
    await expect(bobCard).toContainText('<img src=x');
    await expect(bobCard.getByTestId('request-status')).toContainText('Open');
    await expectInert(bobPage, bobDialogs);

    await expect(bobCard.getByTestId('request-claim')).toHaveCount(0);
    await expect(bobCard.getByTestId('request-complete')).toHaveCount(0);
    await expect(bobCard.getByTestId('request-withdraw')).toBeVisible();
    await expect(bobDrawer.getByTestId('request-assignee')).toHaveCount(0);

    await bobDrawer.getByTestId('composer-kind-request').click();
    await bobDrawer.locator('textarea').fill('Also use a darker blue');
    await bobDrawer.getByRole('button', { name: /^Request change$/i }).click();
    await expect(bobDrawer.getByTestId('change-request')).toHaveCount(2, { timeout: 10_000 });

    const denied = await bobCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments/${request.id}/request/claim`);
    expect(denied.status()).toBe(403);
    const deniedDone = await bobCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments/${request.id}/request/complete`, {
      data: { resolved_version: 1 },
    });
    expect(deniedDone.status()).toBe(403);

    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(eveCtx, EVE);
    for (const action of ['claim', 'reopen', 'withdraw']) {
      const res = await eveCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments/${request.id}/request/${action}`);
      expect(res.status(), action).toBe(404);
    }
    const eveList = await eveCtx.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/comments`);
    expect(eveList.status()).toBe(404);
    const eveFile = await eveCtx.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/comments`, { data: { kind: 'request', body: 'x' } });
    expect(eveFile.status()).toBe(404);
    await eveCtx.close();

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByTestId('comments-toggle').click();
    const drawer = page.getByTestId('comments-drawer');
    const card = drawer.getByTestId('change-request').filter({ hasText: 'shorten this title' });
    await expect(card).toBeVisible();
    await expectInert(page, dialogs);
    await expect(card.getByTestId('request-withdraw')).toHaveCount(0);

    await card.getByTestId('request-claim').click();
    await expect(card.getByTestId('request-status')).toContainText('In progress', { timeout: 10_000 });
    await expect(card).toContainText('Claimed by PW Alice');

    const published = await context.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/versions`, {
      data: { mode: 'patch', files: [{ path: 'index.html', content: '<!doctype html><h1>Short title</h1>' }] },
    });
    expect(published.status(), await published.text()).toBe(201);
    const version = (await published.json()).version.version as number;

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByTestId('comments-toggle').click();
    const card2 = page.getByTestId('comments-drawer').getByTestId('change-request').filter({ hasText: 'shorten this title' });
    await card2.getByTestId('request-complete').click();
    await expect(page.getByTestId('request-version-input')).toHaveValue(String(version));
    await page.getByTestId('request-complete-submit').click();

    await page.getByTestId('comments-filter-requests').click();
    const done = page.getByTestId('comments-drawer').getByTestId('change-request').filter({ hasText: 'shorten this title' });
    await expect(done.getByTestId('request-status')).toContainText('Done', { timeout: 10_000 });
    await expect(done).toContainText(`Done in version ${version}`);
    await expect(done.getByTestId('request-version-link')).toHaveAttribute('href', `/a/${art.id}?v=${version}`);
    await expect(done.getByTestId('request-reopen')).toBeVisible();

    const comments = await (await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/comments`)).json();
    const root = comments.find((c: { id: string }) => c.id === request.id);
    expect(root.resolved).toBe(true);
    expect(root.request.resolved_version).toBe(version);
    const systemReply = comments.find((c: { parent_id?: string }) => c.parent_id === request.id);
    expect(systemReply.body).toBe(`Done in version ${version}`);
    expect(systemReply.author_email).toBe(ALICE.email);

    const inbox = await (await bobCtx.request.get(`${APP_URL}/api/v1/notifications`)).json();
    expect(inbox.items.some((n: { kind: string }) => n.kind === 'change_request.done')).toBeTruthy();

    await expectInert(page, dialogs);
    await bobCtx.close();
    expect(getErrors()).toEqual([]);
  });
});
