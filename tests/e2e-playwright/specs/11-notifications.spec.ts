import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  BOB,
  CleanupTracker,
  createArtefactAPI,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('11 — Mentions, reactions and the notification inbox', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('a mention autocompletes readers, lands in their inbox and reactions toggle', async ({ page, context, browser }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW mentions',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1>Review me</h1>' }],
    });
    const share = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'user', principal: BOB.email, role: 'read' },
    });
    expect(share.ok(), await share.text()).toBeTruthy();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();
    await bobPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });

    await bobPage.getByTestId('viewer-more-button').click();
    await expect(bobPage.getByTestId('watch-toggle')).toHaveText(/^\s*Watch\s*$/);
    await bobPage.getByTestId('comments-toggle').click();
    const drawer = bobPage.getByTestId('comments-drawer');
    const box = drawer.locator('textarea');
    await box.click();
    await box.pressSequentially('Please check @PW A');
    const list = drawer.getByTestId('mention-list');
    await expect(list).toContainText(`@${ALICE.displayName}`, { timeout: 5_000 });
    await expect(list).not.toContainText('@corp.io');
    await box.press('Enter');
    await expect(box).toHaveValue(`Please check @${ALICE.displayName} `);
    await drawer.getByRole('button', { name: /^Post$/i }).click();
    await expect(drawer.locator('.mention')).toHaveText(`@${ALICE.displayName}`);

    await drawer.getByRole('button', { name: 'Add reaction' }).first().click();
    await drawer.getByRole('menuitem', { name: 'React 👍' }).click();
    const chip = drawer.locator('.reaction-chip').first();
    await expect(chip).toHaveText(/👍\s*1/);
    await expect(chip).toHaveAttribute('aria-pressed', 'true');

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await expect(page.getByTestId('unread-count')).toBeVisible({ timeout: 10_000 });
    await page.getByTestId('nav-inbox').click();
    const item = page.getByTestId('inbox-item').filter({ hasText: '“PW mentions”' }).first();
    await expect(item).toContainText(`${BOB.displayName} mentioned you on “PW mentions”: Please check @${ALICE.displayName}`);
    await expect(page.getByTestId('webhook-settings')).toBeVisible();
    await item.click();
    await expect(page).toHaveURL(new RegExp(`/a/${art.id}$`));
    await page.getByTestId('viewer-more-button').click();
    await expect(page.getByTestId('watch-toggle')).toHaveText(/Watching/);

    await page.getByTestId('comments-toggle').click();
    const aliceChip = page.getByTestId('comments-drawer').locator('.reaction-chip').first();
    await expect(aliceChip).toHaveAttribute('aria-pressed', 'false');
    await aliceChip.click();
    await expect(aliceChip).toHaveText(/👍\s*2/);

    await bobCtx.close();
    expect(getErrors()).toEqual([]);
  });
});
