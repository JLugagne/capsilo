import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  cells: {
    'c-1': { kind: 'md', text: '# Title', order: 1 },
    'c-2': { kind: 'calc', text: 'x = 6\nx * 7', order: 2 },
    'c-3': { kind: 'chart', text: 'line map(range(0, 5), v => [v, v * v])', order: 3 },
  },
};

test.describe('notebook', () => {
  test('sample shown when empty; adding a cell keeps it and appends', async ({ page }) => {
    const errors = await openTemplate(page, 'notebook', { role: 'owner' });
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await expect(page.locator('.cell')).toHaveCount(4);
    await expect(page.locator('.out').first()).toContainText('7612.26');
    await page.locator('#add-calc').click();
    await expect(page.locator('.cell')).toHaveCount(5);
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('real cells replace the sample', async ({ page }) => {
    await openTemplate(page, 'notebook', { role: 'owner', seed: SEED });
    await expect(page.locator('.cell')).toHaveCount(3);
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    await expect(page.locator('.out').first()).toContainText('42');
  });

  test('reader sees outputs but no write controls', async ({ page }) => {
    await openTemplate(page, 'notebook', { role: 'read', seed: SEED });
    await expect(page.locator('.cell')).toHaveCount(3);
    await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
    await expect(page.locator('#add')).toBeHidden();
    await expect(page.locator('.oa-read-only', { hasText: 'Read only' })).toBeVisible();
  });

  test('Shift+Enter runs a draft without saving, errors carry text, Save persists', async ({ page }) => {
    await openTemplate(page, 'notebook', { role: 'editor', seed: SEED });
    const cell = page.locator('.cell').nth(1);
    await cell.getByRole('button', { name: 'Edit' }).click();
    await cell.locator('textarea').fill('window');
    await cell.locator('textarea').press('Shift+Enter');
    await expect(cell.locator('.out.err')).toContainText('Error: Unknown name');
    await cell.locator('textarea').fill('1 + 1');
    await cell.getByRole('button', { name: 'Run' }).click();
    await expect(cell.locator('.out')).toContainText('2');
    await cell.getByRole('button', { name: 'Save' }).click();
    await expect(page.locator('.cell').nth(1).locator('.out')).toContainText('2');
    await expect(page.locator('.cell').nth(1).locator('textarea')).toHaveCount(0);
  });

  test('chart is responsive and redrawn with the theme', async ({ page }) => {
    await openTemplate(page, 'notebook', { theme: 'light', role: 'read', seed: SEED });
    const line = page.locator('.stage svg [aria-label="line"] path').first();
    await expect(line).toBeVisible();
    const stroke = () => line.evaluate((e) => getComputedStyle(e).stroke);
    const light = await stroke();
    await setTheme(page, 'dark');
    await expect.poll(stroke).not.toBe(light);
    const width = () => page.locator('.stage svg').first().evaluate((e) => e.getBoundingClientRect().width);
    const wide = await width();
    await page.setViewportSize({ width: 390, height: 800 });
    await expect.poll(width).toBeLessThan(wide);
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
    await expect(page.getByRole('button', { name: 'Zoom in' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Fullscreen' })).toBeVisible();
  });

  test('delete asks for confirmation; a failed write toasts and keeps the UI usable', async ({ page }) => {
    await openTemplate(page, 'notebook', { role: 'owner', seed: SEED });
    const del = () => page.locator('.cell').nth(1).getByRole('button', { name: 'Delete' }).click();
    await del();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.cell')).toHaveCount(3);
    await failNextWrite(page, 'cells', 'delete', 500, 'INTERNAL');
    await del();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete cell' }).click();
    await expect(page.locator('.oa-toast')).toBeVisible();
    await expect(page.locator('.cell')).toHaveCount(3);
    await del();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete cell' }).click();
    await expect(page.locator('.cell')).toHaveCount(2);
  });

  test('theme switch changes the background; no horizontal overflow on a phone', async ({ page }) => {
    await openTemplate(page, 'notebook', { theme: 'light', role: 'owner', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await page.setViewportSize({ width: 390, height: 800 });
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
  });
});
