import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  notes: {
    n1: { text: 'Shipped the billing migration on time', col: 'good' },
    n2: { text: 'Flaky tests blocked two releases', col: 'bad' },
  },
};

test.describe('retro', () => {
  test('shows a helpful empty column and a compact composer per column', async ({ page }) => {
    const errors = await openTemplate(page, 'retro');
    await expect(page.locator('.col')).toHaveCount(3);
    await expect(page.locator('.col').first().locator('.oa-empty')).toBeVisible();
    await expect(page.locator('#votes-left')).toContainText('5 votes left');
    expect(errors).toEqual([]);
  });

  test('adds a note and keeps the order stable when voting', async ({ page }) => {
    await openTemplate(page, 'retro', { seed: { notes: { n1: { text: 'First note', col: 'good' }, n2: { text: 'Second note', col: 'good' } } } });
    const first = page.locator('.col').first();
    await first.locator('textarea').fill('Third note');
    await first.getByRole('button', { name: 'Add' }).click();
    await expect(first.locator('.stk p')).toHaveText(['First note', 'Second note', 'Third note']);
    await first.locator('.stk').nth(2).locator('button[aria-label="Vote"]').click();
    await expect(page.locator('#votes-left')).toContainText('4 votes left');
    await expect(first.locator('.stk p')).toHaveText(['First note', 'Second note', 'Third note']);
  });

  test('reader sees no composer, votes or delete', async ({ page }) => {
    await openTemplate(page, 'retro', { role: 'read', seed: SEED });
    await expect(page.locator('.stk p').first()).toBeVisible();
    await expect(page.locator('.col textarea')).toHaveCount(0);
    await expect(page.locator('button[aria-label="Vote"]')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Delete note' })).toHaveCount(0);
    await expect(page.getByText('Read only')).toBeVisible();
  });

  test('deleting a note asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'retro', { seed: SEED });
    await page.getByRole('button', { name: 'Delete note' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.stk')).toHaveCount(2);
    await page.getByRole('button', { name: 'Delete note' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.stk')).toHaveCount(1);
  });

  test('a failed write shows a toast and keeps the board usable', async ({ page }) => {
    await openTemplate(page, 'retro');
    const first = page.locator('.col').first();
    await first.locator('textarea').fill('Will fail');
    await failNextWrite(page, 'notes', 'put', 500, 'INTERNAL');
    await first.getByRole('button', { name: 'Add' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(first.locator('textarea')).toHaveValue('Will fail');
    await first.getByRole('button', { name: 'Add' }).click();
    await expect(first.locator('.stk p')).toHaveText('Will fail');
  });

  test('follows the theme and stays inside a phone screen', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'retro', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
