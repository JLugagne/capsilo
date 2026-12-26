import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  objectives: {
    o1: { title: 'Delight customers', status: 'ok', owner: 'Alice Martin', krs: [{ title: 'NPS above 50', start: 30, target: 50, current: 40 }] },
  },
};

test.describe('okr', () => {
  test('shows a sample when empty and replaces it with the first real objective', async ({ page }) => {
    const errors = await openTemplate(page, 'okr');
    await expect(page.locator('#list .oa-card')).toHaveCount(3);
    await expect(page.getByText('Sample', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toBeVisible();
    await page.locator('#obj-title').fill('Grow');
    await page.getByRole('button', { name: 'Add objective' }).click();
    await expect(page.locator('#list .oa-card')).toHaveCount(1);
    await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('keeping the sample saves it as real objectives', async ({ page }) => {
    await openTemplate(page, 'okr');
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
    await expect(page.locator('#list .oa-card')).toHaveCount(3);
    await expect(page.getByLabel('Status').first()).toBeVisible();
  });

  test('adds a key result and updates its progress', async ({ page }) => {
    await openTemplate(page, 'okr', { seed: SEED });
    await expect(page.locator('.kr .pct')).toHaveText('50%');
    await page.getByRole('button', { name: 'Add key result', exact: true }).click();
    await page.getByLabel('Key result', { exact: true }).fill('Support tickets answered');
    await page.getByRole('button', { name: 'Save key result' }).click();
    await expect(page.locator('.kr')).toHaveCount(2);
    const input = page.locator('.kr input[type="number"]').first();
    await input.fill('50');
    await input.blur();
    await expect(page.locator('.kr .pct').first()).toHaveText('100%');
  });

  test('reader sees progress without write controls', async ({ page }) => {
    await openTemplate(page, 'okr', { seed: SEED, role: 'read' });
    await expect(page.getByText('Read only', { exact: true })).toBeVisible();
    await expect(page.locator('#new-obj')).toBeHidden();
    await expect(page.locator('select')).toHaveCount(0);
    await expect(page.locator('.kr input')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /delete|remove|add key result/i })).toHaveCount(0);
    await expect(page.locator('.kr .pct')).toHaveText('50%');
  });

  test('deleting an objective asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'okr', { seed: SEED });
    await page.getByRole('button', { name: 'Delete objective' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('#list .oa-card')).toHaveCount(1);
    await page.getByRole('button', { name: 'Delete objective' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('#list .oa-card')).toHaveCount(3);
    await expect(page.getByText('Sample', { exact: true })).toBeVisible();
  });

  test('a failed write shows a toast and keeps the page usable', async ({ page }) => {
    await openTemplate(page, 'okr');
    await failNextWrite(page, 'objectives', 'put', 500, 'INTERNAL');
    await page.locator('#obj-title').fill('Grow');
    await page.getByRole('button', { name: 'Add objective' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.locator('#obj-title')).toHaveValue('Grow');
    await page.getByRole('button', { name: 'Add objective' }).click();
    await expect(page.locator('#list .oa-card')).toHaveCount(1);
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    const errors = await openTemplate(page, 'okr', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(errors).toEqual([]);
  });
});
