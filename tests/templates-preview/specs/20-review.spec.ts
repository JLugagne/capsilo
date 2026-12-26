import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  reviews: {
    r1: {
      title: 'PR-12 — Checkout retries',
      kind: 'code',
      target: 'web/src/checkout.ts',
      summary: 'Adds automatic retries to the checkout request.',
      scope: 'Checkout form and network client.',
      status: 'in_review',
      author: 'Alice Martin',
      created: '2026-12-01T10:00:00Z',
      updated: '2026-12-01T10:00:00Z',
    },
  },
  findings: {
    f1: {
      review: 'r1',
      title: 'Retry without backoff',
      severity: 'high',
      location: 'web/src/checkout.ts:42',
      excerpts: [{
        id: 'ex1',
        label: 'web/src/checkout.ts:42',
        code: 'for (let i = 0; i < 3; i++) {\n  await pay();\n}',
      }],
      fix: 'await payWithBackoff(3);',
      detail: 'Failed requests are retried immediately, which can create a retry storm.',
      status: 'open',
      author: 'Bob Stone',
      created: '2026-12-01T10:05:00Z',
      updated: '2026-12-01T10:05:00Z',
    },
  },
  comments: {
    c1: {
      target: 'finding:f1',
      parent: '',
      body: 'Add jitter as well as exponential backoff.',
      author: 'Alice Martin',
      created: '2026-12-01T10:10:00Z',
      resolved: false,
    },
    c2: {
      target: 'finding:f1',
      parent: 'c1',
      body: 'Will do.',
      author: 'Bob Stone',
      created: '2026-12-01T10:12:00Z',
      resolved: false,
    },
  },
  decisions: {
    d1: {
      review: 'r1',
      finding: 'f1',
      title: 'Add exponential backoff',
      rationale: 'Avoid retry storms when the payment provider is slow.',
      status: 'proposed',
      author: 'Alice Martin',
      created: '2026-12-01T10:20:00Z',
      updated: '2026-12-01T10:20:00Z',
      decided_by: '',
      decided_at: '',
    },
  },
  votes: {
    'v-d1-u-alice': { decision: 'd1', value: 'approve' },
  },
};

test.describe('review', () => {
  test('shows a sample review with code excerpts, findings, comments and decisions when empty', async ({ page }) => {
    const errors = await openTemplate(page, 'review');
    await expect(page.locator('.oa-callout')).toContainText('Sample');
    await expect(page.locator('.rev-doc__title')).toContainText('PR-482');
    await expect(page.locator('.finding')).toHaveCount(3);
    await expect(page.locator('.excerpt')).toHaveCount(4);
    await expect(page.locator('.excerpt__code', { hasText: 'revoked_at' })).toHaveCount(1);
    await expect(page.locator('.finding__code')).toHaveCount(3);
    await expect(page.locator('.finding__code').first()).toContainText('RevokedAt');
    await expect(page.locator('.decision')).toHaveCount(2);
    await expect(page.locator('.cmt')).not.toHaveCount(0);
    await expect(page.locator('.excerpt__thread .cmt__body').first()).toContainText('load the session');
    await expect(page.locator('.rev-discussion .cmt__body').first()).toContainText('Should the redesign land');
    await expect(page.locator('.cmt__body', { hasText: 'Please also note the cookie flags' })).toHaveCount(1);
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('a contributor visits the sample read-only until an editor keeps it', async ({ page }) => {
    const errors = await openTemplate(page, 'review', { role: 'contribute' });
    await expect(page.locator('.oa-callout')).toContainText('Sample');
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toHaveCount(0);
    await expect(page.locator('#rev-detail textarea')).toHaveCount(0);
    await expect(page.locator('#rev-detail button')).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('commenting, ignoring or deleting on the sample saves it on the first action', async ({ page }) => {
    const errors = await openTemplate(page, 'review');
    const card = page.locator('.finding').first();
    const composer = card.locator('.finding__thread .composer:not(.composer--reply)');
    await composer.locator('textarea').fill('Confirmed on the new refresh flow too.');
    await composer.locator('button[type="submit"]').click();
    await expect(page.locator('.oa-callout')).toHaveCount(0);
    await expect(card.locator('.cmt__body')).toContainText(['Confirmed on the new refresh flow too.']);

    await card.getByRole('button', { name: 'Ignore finding' }).click();
    const status = card.getByLabel('Finding status: Revocation list is not checked on refresh');
    await expect(status).toHaveValue('dismissed');
    await expect(card.getByRole('button', { name: 'Ignore finding' })).toHaveCount(0);

    const last = page.locator('.finding').last();
    await last.getByRole('button', { name: 'Delete finding' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.finding')).toHaveCount(2);
    expect(errors).toEqual([]);
  });

  test('a reader sees the review without write controls', async ({ page }) => {
    await openTemplate(page, 'review', { role: 'read', seed: SEED });
    await expect(page.getByText('Read only', { exact: true })).toBeVisible();
    await expect(page.locator('#new-review')).toBeHidden();
    await expect(page.locator('#rev-detail select, #rev-detail textarea')).toHaveCount(0);
    await expect(page.locator('#rev-detail button')).toHaveCount(0);
    await expect(page.locator('.finding')).toHaveCount(1);
    await expect(page.locator('.cmt')).toHaveCount(2);
    await expect(page.locator('.decision')).toHaveCount(1);
  });

  test('a contributor comments on a finding and replies in the thread', async ({ page }) => {
    await openTemplate(page, 'review', { role: 'contribute', seed: SEED });
    const card = page.locator('.finding').first();
    const rootComposer = card.locator('.finding__thread .composer:not(.composer--reply)');
    await rootComposer.locator('textarea').fill('Please add a regression test.');
    await rootComposer.locator('button[type="submit"]').click();
    await expect(card.locator('.finding__thread .cmt__body')).toContainText(['Please add a regression test.']);

    const root = card.locator('.cmt-thread').first();
    const replyBox = root.locator('.composer--reply').first();
    await expect(replyBox).toBeHidden();
    await root.getByRole('button', { name: 'Reply to comment' }).click();
    await expect(replyBox).toBeVisible();
    await replyBox.locator('textarea').fill('Covered by the new retry test.');
    await replyBox.locator('button[type="submit"]').click();
    await expect(card.locator('.cmt--reply')).toHaveCount(2);
    await expect(card.locator('.cmt--reply').last().locator('.cmt__body')).toHaveText('Covered by the new retry test.');
  });

  test('comments can be anchored to a line of a code excerpt', async ({ page }) => {
    await openTemplate(page, 'review', { role: 'contribute', seed: SEED });
    const excerpt = page.locator('.finding .excerpt').first();
    const line2 = excerpt.getByRole('button', { name: 'Comments on line 2 of web/src/checkout.ts:42' });
    await expect(line2).toHaveAttribute('aria-expanded', 'false');
    await line2.click();
    await expect(line2).toHaveAttribute('aria-expanded', 'true');
    const panel = excerpt.locator('.excerpt__thread');
    const composer = panel.locator('.composer:not(.composer--reply)');
    await composer.locator('textarea').fill('Retry this line with jitter.');
    await composer.locator('button[type="submit"]').click();
    await expect(excerpt.locator('.excerpt__count')).toHaveText('1');
    await expect(panel.locator('.cmt__body')).toContainText(['Retry this line with jitter.']);
    await expect(excerpt.locator('.excerpt__thread')).toHaveCount(1);

    await page.getByRole('button', { name: 'Delete finding' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.finding')).toHaveCount(0);
    const remaining = await page.evaluate(() => {
      const db = JSON.parse(localStorage.getItem('__oa_stub_db') || '{}');
      return Object.keys(db.comments || {});
    });
    expect(remaining).toEqual([]);
  });

  test('replies can be nested beyond one level', async ({ page }) => {
    await openTemplate(page, 'review', { role: 'contribute', seed: SEED });
    const card = page.locator('.finding').first();
    const reply = card.locator('.cmt--reply').first();
    await reply.getByRole('button', { name: 'Reply to reply' }).click();
    const box = reply.locator('.composer--reply');
    await expect(box).toBeVisible();
    await box.locator('textarea').fill('Nested follow-up.');
    await box.locator('button[type="submit"]').click();
    await expect(card.locator('.cmt-thread--reply .cmt-children .cmt--reply .cmt__body')).toHaveText('Nested follow-up.');
  });

  test('a contributor adds a finding with excerpts and a suggested fix, and switches their vote', async ({ page }) => {
    await openTemplate(page, 'review', { role: 'contribute', seed: SEED });
    await page.locator('#rev-detail').getByRole('button', { name: 'Add finding' }).click();
    const dlg = page.getByRole('dialog', { name: 'New finding' });
    await dlg.getByLabel('Title').fill('Cache poisoning');
    await dlg.getByLabel('Severity').selectOption('critical');
    await dlg.getByLabel('Location').fill('internal/cache.go:12');
    await dlg.getByLabel('Excerpt label').fill('internal/cache.go:12');
    await dlg.getByLabel('Excerpt code').fill('func cacheKey(r *http.Request) string {\n\treturn r.Host\n}');
    await dlg.getByRole('button', { name: 'Add excerpt' }).click();
    await dlg.getByLabel('Excerpt label').nth(1).fill('internal/cache.go:40');
    await dlg.getByLabel('Excerpt code').nth(1).fill('cache.Set(key, value)');
    await dlg.getByLabel('Suggested fix').fill('func cacheKey(r *http.Request) string {\n\tif !validHost(r.Host) {\n\t\treturn ""\n\t}\n\treturn key\n}');
    await dlg.getByLabel('Details').fill('Validate the host header before caching.');
    await dlg.getByRole('button', { name: 'Add finding' }).click();
    await expect(dlg).toHaveCount(0);
    await expect(page.locator('.finding')).toHaveCount(2);
    const first = page.locator('.finding').first();
    await expect(first).toContainText('Cache poisoning');
    await expect(first.locator('.excerpt')).toHaveCount(2);
    await expect(first.locator('.excerpt__code', { hasText: 'cacheKey' })).toHaveCount(1);
    await expect(first.locator('.excerpt__code', { hasText: 'cache.Set' })).toHaveCount(1);
    await expect(first.locator('.finding__fix .finding__code')).toContainText('validHost');

    const approve = page.getByRole('button', { name: 'Approve: Add exponential backoff' });
    const reject = page.getByRole('button', { name: 'Reject: Add exponential backoff' });
    await expect(approve).toHaveAttribute('aria-pressed', 'true');
    await reject.click();
    await expect(reject).toHaveAttribute('aria-pressed', 'true');
    await expect(reject).toHaveText('Reject 1');
    await expect(approve).toHaveAttribute('aria-pressed', 'false');
    await expect(approve).toHaveText('Approve 0');
  });

  test('an editor creates a review and settles a decision', async ({ page }) => {
    const errors = await openTemplate(page, 'review');
    await page.locator('#new-review').click();
    const dlg = page.getByRole('dialog', { name: 'New review' });
    await dlg.getByLabel('Title').fill('PR-9 — Password reset');
    await dlg.getByLabel('Kind').selectOption('security');
    await dlg.getByLabel('Target').fill('services/auth');
    await dlg.getByLabel('Summary').fill('Review the reset token lifetime.');
    await dlg.getByLabel('Scope').fill('Token generation and email delivery.');
    await dlg.getByRole('button', { name: 'Create review' }).click();
    await expect(dlg).toHaveCount(0);
    await expect(page.locator('.rev-doc__title')).toHaveText('PR-9 — Password reset');
    await expect(page.locator('.rev-item')).toHaveCount(1);
    await expect(page.locator('.oa-callout')).toHaveCount(0);
    expect(errors).toEqual([]);

    await openTemplate(page, 'review', { seed: SEED });
    await page.getByLabel('Decision status: Add exponential backoff').selectOption('accepted');
    await expect(page.getByLabel('Decision status: Add exponential backoff')).toHaveValue('accepted');
    await expect(page.locator('.decision[data-status="accepted"]')).toHaveCount(1);
  });

  test('a failed comment keeps the draft and shows an alert', async ({ page }) => {
    await openTemplate(page, 'review', { seed: SEED });
    const card = page.locator('.finding').first();
    const composer = card.locator('.composer:not(.composer--reply)');
    await composer.locator('textarea').fill('Will fail once');
    await failNextWrite(page, 'comments', 'put', 500, 'INTERNAL');
    await composer.locator('button[type="submit"]').click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(composer.locator('textarea')).toHaveValue('Will fail once');
    await composer.locator('button[type="submit"]').click();
    await expect(card.locator('.cmt__body')).toContainText(['Will fail once']);
  });

  test('deleting a finding asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'review', { seed: SEED });
    await page.getByRole('button', { name: 'Delete finding' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.finding')).toHaveCount(1);
    await page.getByRole('button', { name: 'Delete finding' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.finding')).toHaveCount(0);
    await expect(page.locator('.cmt')).toHaveCount(0);
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const errors = await openTemplate(page, 'review', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(errors).toEqual([]);
  });
});
