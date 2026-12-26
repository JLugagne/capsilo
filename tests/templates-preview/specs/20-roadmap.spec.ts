import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);
const SEED = {
  items: {
    r1: { title: 'Search revamp', lane: 'Platform', start: day(-10), end: day(30), progress: 40 },
    r2: { title: 'Dark mode', lane: 'Design', start: day(5), end: day(50), progress: 0 },
  },
};

test('shows a labelled sample when empty and replaces it with real data', async ({ page }) => {
  await openTemplate(page, 'roadmap');
  await expect(page.locator('svg#gantt')).toBeVisible();
  await expect(page.getByText('Sample', { exact: true })).toBeVisible();
  await expect(page.locator('#sample-callout')).toBeVisible();
  await page.getByRole('button', { name: 'New item' }).click();
  await page.getByLabel('Title').fill('First real item');
  await page.getByRole('button', { name: 'Add item' }).click();
  await expect(page.locator('#gantt text', { hasText: 'First real item' })).toHaveCount(1);
  await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
  await expect(page.locator('#gantt text', { hasText: 'Billing service migration' })).toHaveCount(0);
});

test('keep this sample writes it with stable ids', async ({ page }) => {
  await openTemplate(page, 'roadmap');
  await page.getByRole('button', { name: 'Keep this sample' }).click();
  await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
  await expect(page.locator('#gantt text', { hasText: 'Public API v2' })).toHaveCount(1);
});

test('readers see the sample but no write controls', async ({ page }) => {
  await openTemplate(page, 'roadmap', { role: 'read' });
  await expect(page.getByText('Sample', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'New item' })).toBeHidden();
  await expect(page.locator('#sample-callout')).toHaveCount(0);
  await expect(page.getByText('Read only')).toBeVisible();
});

test('contributors cannot edit items', async ({ page }) => {
  await openTemplate(page, 'roadmap', { role: 'contribute', seed: SEED });
  await expect(page.getByRole('button', { name: 'New item' })).toBeHidden();
  await expect(page.locator('#gantt .bar.editable')).toHaveCount(0);
});

test('switching the theme changes the page background and the chart colours', async ({ page }) => {
  await openTemplate(page, 'roadmap', { theme: 'light', seed: SEED });
  const bg = await bodyBackground(page);
  const fill = await page.locator('#gantt text').first().getAttribute('fill');
  await setTheme(page, 'dark');
  await expect.poll(() => bodyBackground(page)).not.toBe(bg);
  await expect.poll(() => page.locator('#gantt text').first().getAttribute('fill')).not.toBe(fill);
});

test('does not overflow on a 390px phone and offers a list view', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await openTemplate(page, 'roadmap', { seed: SEED });
  expect(await horizontalOverflow(page)).toBe(0);
  await expect(page.locator('.ev')).toHaveCount(2);
});

test('editing an item saves it and delete asks for confirmation', async ({ page }) => {
  await openTemplate(page, 'roadmap', { seed: SEED });
  await page.locator('#gantt .bar.editable').first().click();
  await page.getByLabel('Progress (%)').fill('75');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Item saved')).toBeVisible();
  await page.locator('#gantt .bar.editable').first().click();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Cancel' }).last().click();
  await expect(page.locator('#gantt .bar.editable')).toHaveCount(2);
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Delete', exact: true }).last().click();
  await expect(page.locator('#gantt .bar.editable')).toHaveCount(1);
});

test('rejects an end date before the start and reports a failed write', async ({ page }) => {
  await openTemplate(page, 'roadmap', { seed: SEED });
  await page.getByRole('button', { name: 'New item' }).click();
  await page.getByLabel('Title').fill('Backwards');
  await page.getByLabel('Start').fill(day(10));
  await page.getByLabel('End').fill(day(2));
  await page.getByRole('button', { name: 'Add item' }).click();
  await expect(page.locator('.oa-error')).toContainText(/end date/i);
  await page.getByLabel('End').fill(day(20));
  await failNextWrite(page, 'items', 'put', 500, 'INTERNAL');
  await page.getByRole('button', { name: 'Add item' }).click();
  await expect(page.locator('.oa-error')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Add item' })).toBeEnabled();
});
