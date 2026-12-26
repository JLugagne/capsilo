import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = { metrics: { m1: { label: 'Sprint 1', value: 24 }, m2: { label: 'Sprint 2', value: 38 } } };

test.describe('app-db', () => {
  test('shows an empty state, then the first metric', async ({ page }) => {
    await openTemplate(page, 'app-db');
    await expect(page.getByText('No metrics yet')).toBeVisible();
    await page.getByRole('button', { name: 'New metric' }).click();
    await page.locator('#label-in').fill('Signups');
    await page.locator('#val-in').fill('12');
    await page.getByRole('button', { name: 'Add' }).click();
    await expect(page.locator('td.name', { hasText: 'Signups' })).toBeVisible();
    await expect(page.getByText('No metrics yet')).toHaveCount(0);
    await expect(page.locator('#stat-count')).toHaveText('1');
  });

  test('edits and filters', async ({ page }) => {
    await openTemplate(page, 'app-db', { seed: SEED });
    await page.getByRole('button', { name: 'Edit' }).first().click();
    await page.locator('#val-in').fill('30');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('cell', { name: '30', exact: true })).toBeVisible();
    await page.getByLabel('Filter').fill('sprint 2');
    await expect(page.locator('td.name', { hasText: 'Sprint 1' })).toHaveCount(0);
    await expect(page.locator('td.name', { hasText: 'Sprint 2' })).toBeVisible();
  });

  test('readers see no write controls', async ({ page }) => {
    await openTemplate(page, 'app-db', { role: 'read', seed: SEED });
    await expect(page.getByRole('button', { name: 'New metric' })).toBeHidden();
    await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await expect(page.getByText('Read only')).toBeVisible();
  });

  test('delete asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'app-db', { seed: SEED });
    await page.getByRole('button', { name: 'Delete Sprint 1' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('td.name', { hasText: 'Sprint 1' })).toBeVisible();
    await page.getByRole('button', { name: 'Delete Sprint 1' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('td.name', { hasText: 'Sprint 1' })).toHaveCount(0);
  });

  test('a failed write toasts and keeps the dialog usable', async ({ page }) => {
    await openTemplate(page, 'app-db', { seed: SEED });
    await failNextWrite(page, 'metrics', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'New metric' }).click();
    await page.locator('#label-in').fill('X');
    await page.getByRole('button', { name: 'Add' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await page.getByRole('button', { name: 'Add' }).click();
    await expect(page.locator('td.name', { hasText: 'X' })).toBeVisible();
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await openTemplate(page, 'app-db', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
