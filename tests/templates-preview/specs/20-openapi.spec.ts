import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SPEC = {
  openapi: '3.0.3',
  info: { title: 'Orders API', version: '2.1.0' },
  paths: { '/orders': { get: { tags: ['orders'], summary: 'List orders', responses: { 200: { description: 'OK' } } } } },
};
const SEED = { spec: { main: { text: JSON.stringify(SPEC) } } };

test.describe('openapi', () => {
  test('sample shown when empty and replaced by a saved spec', async ({ page }) => {
    const errors = await openTemplate(page, 'openapi', { role: 'owner' });
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await expect(page.locator('h1')).toHaveCount(1);
    await expect(page.locator('.op')).toHaveCount(4);
    await page.getByRole('button', { name: 'Edit spec' }).click();
    await page.locator('#spec').fill(JSON.stringify(SPEC));
    await page.getByRole('button', { name: 'Save spec' }).click();
    await expect(page.locator('.op')).toHaveCount(1);
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('keep this sample saves it', async ({ page }) => {
    await openTemplate(page, 'openapi', { role: 'editor' });
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    await expect(page.locator('.op')).toHaveCount(4);
  });

  test('operations expand to parameters and a readable schema tree', async ({ page }) => {
    await openTemplate(page, 'openapi', { role: 'read' });
    await page.locator('.op', { hasText: 'Create a task' }).locator('summary').click();
    await expect(page.locator('.op[open] .schema').first()).toContainText('title');
    await expect(page.locator('.op[open] .schema .oa-badge', { hasText: 'required' }).first()).toBeVisible();
    await expect(page.locator('.op[open] pre')).toHaveCount(0);
    await page.locator('#filter').fill('zzz');
    await expect(page.getByText('No operation matches')).toBeVisible();
  });

  test('reader sees no write controls', async ({ page }) => {
    await openTemplate(page, 'openapi', { role: 'read', seed: SEED });
    await expect(page.getByRole('button', { name: 'Edit spec' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toHaveCount(0);
    await expect(page.locator('.op')).toHaveCount(1);
  });

  test('invalid JSON is explained; a failed write toasts and keeps the editor open', async ({ page }) => {
    await openTemplate(page, 'openapi', { role: 'owner', seed: SEED });
    await page.getByRole('button', { name: 'Edit spec' }).click();
    await page.locator('#spec').fill('{nope');
    await page.getByRole('button', { name: 'Save spec' }).click();
    await expect(page.locator('#msg')).toContainText('Invalid JSON');
    await page.locator('#spec').fill(JSON.stringify(SPEC));
    await failNextWrite(page, 'spec', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Save spec' }).click();
    await expect(page.locator('.oa-toast')).toBeVisible();
    await expect(page.locator('#spec')).toBeVisible();
    await page.getByRole('button', { name: 'Save spec' }).click();
    await expect(page.locator('#spec')).toBeHidden();
  });

  test('theme switch changes the background; no horizontal overflow on a phone', async ({ page }) => {
    await openTemplate(page, 'openapi', { theme: 'light', role: 'read' });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await page.setViewportSize({ width: 390, height: 800 });
    await page.locator('.op').nth(1).locator('summary').click();
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
  });
});
