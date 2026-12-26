import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  decisions: {
    'adr-001': { number: 1, title: 'Use PostgreSQL', status: 'accepted', date: '2026-03-01', context: 'Relational data.', decision: 'Use PostgreSQL 16.', consequences: 'We operate it.' },
    'adr-002': { number: 2, title: 'Adopt a monorepo', status: 'proposed', date: '2026-05-01', context: 'Drift.', decision: 'One repository.', consequences: '' },
  },
};

test.describe('adr', () => {
  test('sample shown when empty; the first real decision is ADR-001 and replaces it', async ({ page }) => {
    const errors = await openTemplate(page, 'adr', { role: 'owner' });
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await expect(page.locator('.adr-item')).toHaveCount(3);
    await page.getByRole('button', { name: 'New decision' }).click();
    await page.locator('input[aria-label="Decision title"]').fill('First real one');
    await expect(page.locator('button[type="submit"]:visible')).toHaveCount(1);
    await page.locator('button[type="submit"]').click();
    await expect(page.locator('.adr h2')).toContainText('ADR-001');
    await expect(page.locator('.adr-item')).toHaveCount(1);
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('numbering skips a taken slot instead of overwriting it', async ({ page }) => {
    await openTemplate(page, 'adr', {
      role: 'owner',
      seed: { decisions: { 'adr-002': { number: 1, title: 'Occupies slot 2', status: 'accepted', date: '2026-01-01' } } },
    });
    await page.getByRole('button', { name: 'New decision' }).click();
    await page.getByLabel('Decision title').fill('Next one');
    await page.locator('button[type="submit"]').click();
    await expect(page.locator('.adr h2')).toContainText('ADR-003');
    await expect(page.locator('.adr-item')).toHaveCount(2);
    await expect(page.locator('.adr-item', { hasText: 'Occupies slot 2' })).toBeVisible();
  });

  test('keep this sample saves three numbered decisions', async ({ page }) => {
    await openTemplate(page, 'adr', { role: 'editor' });
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    await expect(page.locator('.adr-item')).toHaveCount(3);
  });

  test('reader sees no write controls', async ({ page }) => {
    await openTemplate(page, 'adr', { role: 'read', seed: SEED });
    await expect(page.locator('.adr h2')).toContainText('ADR-002');
    await expect(page.getByRole('button', { name: 'New decision' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
    await expect(page.locator('.oa-read-only', { hasText: 'Read only' })).toBeVisible();
  });

  test('filter by status, search and select', async ({ page }) => {
    await openTemplate(page, 'adr', { role: 'read', seed: SEED });
    await page.getByRole('tab', { name: /^Accepted/ }).click();
    await expect(page.locator('.adr-item')).toHaveCount(1);
    await expect(page.locator('.adr h2')).toContainText('Use PostgreSQL');
    await page.getByRole('tab', { name: /^All/ }).click();
    await page.locator('#search').fill('monorepo');
    await expect(page.locator('.adr-item')).toHaveCount(1);
    await expect(page.locator('#search')).toBeFocused();
  });

  test('editor edits in place and changes the status', async ({ page }) => {
    await openTemplate(page, 'adr', { role: 'editor', seed: SEED });
    await page.getByRole('button', { name: 'Edit' }).click();
    await page.getByLabel('Decision title').fill('Adopt a monorepo, again');
    await page.getByLabel('Status', { exact: true }).selectOption('accepted');
    await page.getByRole('button', { name: 'Save changes' }).click();
    await expect(page.locator('.adr h2')).toContainText('Adopt a monorepo, again');
    await expect(page.locator('.adr .oa-badge')).toHaveText('Accepted');
  });

  test('delete asks for confirmation; a failed write toasts and keeps the UI usable', async ({ page }) => {
    await openTemplate(page, 'adr', { role: 'owner', seed: SEED });
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.adr-item')).toHaveCount(2);
    await failNextWrite(page, 'decisions', 'delete', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete decision' }).click();
    await expect(page.locator('.oa-toast')).toBeVisible();
    await expect(page.locator('.adr-item')).toHaveCount(2);
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete decision' }).click();
    await expect(page.locator('.adr-item')).toHaveCount(1);
  });

  test('theme switch changes the background; phone stacks without overflow', async ({ page }) => {
    await openTemplate(page, 'adr', { theme: 'light', role: 'read', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await page.setViewportSize({ width: 390, height: 800 });
    await expect(page.locator('.adr-pane')).toBeHidden();
    await page.locator('.adr-item').first().click();
    await expect(page.locator('.adr-pane')).toBeVisible();
    await page.getByRole('button', { name: '← All decisions' }).click();
    await expect(page.locator('.adr-list')).toBeVisible();
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
  });
});
