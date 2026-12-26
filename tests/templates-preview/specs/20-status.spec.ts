import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  components: { c1: { name: 'API', status: 'outage', order: 1 }, c2: { name: 'Dashboard', status: 'operational', order: 2 } },
  incidents: { i1: { title: 'API unavailable', phase: 'identified', created_at: Date.now() - 3600000, updates: [{ phase: 'investigating', text: 'Looking into it', ts: Date.now() - 3600000 }] } },
  changelog: { e1: { version: '1.2.0', title: 'Faster search', body: 'Search is quicker.', kind: 'improvement', ts: Date.now() } },
};

test.describe('status', () => {
  test('shows a sample when empty and replaces it with real content', async ({ page }) => {
    const errors = await openTemplate(page, 'status');
    await expect(page.locator('.banner')).toBeVisible();
    await expect(page.locator('.comp')).toHaveCount(5);
    await expect(page.getByText('Sample', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Add component' }).click();
    await page.getByLabel('Component name').fill('Search');
    await page.getByRole('dialog').getByRole('button', { name: 'Add component' }).click();
    await expect(page.locator('.comp')).toHaveCount(1);
    await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
    await expect(page.locator('.banner')).toContainText('All systems operational');
    expect(errors).toEqual([]);
  });

  test('an outage looks different from operational, in the banner and the editor select', async ({ page }) => {
    await openTemplate(page, 'status', { seed: SEED });
    await expect(page.locator('.banner')).toContainText('Major outage');
    await expect(page.locator('.banner.outage')).toBeVisible();
    await expect(page.getByLabel('Status of API')).toHaveClass(/lv-outage/);
    await expect(page.getByLabel('Status of Dashboard')).toHaveClass(/lv-operational/);
    await page.getByLabel('Status of API').selectOption('operational');
    await expect(page.locator('.banner')).toContainText(/degraded/i);
  });

  test('an editor reports an incident, posts an update and publishes a release note', async ({ page }) => {
    await openTemplate(page, 'status', { seed: SEED });
    await page.getByRole('button', { name: 'Report incident' }).click();
    await page.getByLabel('Incident title').fill('Slow search');
    await page.getByRole('dialog').getByRole('button', { name: 'Open incident' }).click();
    await expect(page.locator('.inc h3', { hasText: 'Slow search' })).toBeVisible();
    await page.locator('.inc', { hasText: 'Slow search' }).getByRole('button', { name: 'Post update' }).click();
    await page.getByLabel('New phase').selectOption('resolved');
    await page.getByLabel('Message').fill('Fixed.');
    await page.getByRole('dialog').getByRole('button', { name: 'Post update' }).click();
    await expect(page.locator('.inc', { hasText: 'Slow search' }).getByText('Resolved').first()).toBeVisible();
    await page.locator('#tab-log').click();
    await page.getByRole('button', { name: 'New entry' }).click();
    await page.getByLabel('Entry title').fill('Dark mode');
    await page.getByRole('dialog').getByRole('button', { name: 'Publish entry' }).click();
    await expect(page.locator('.entry h3').first()).toHaveText('Dark mode');
  });

  test('a reader gets the public page without editor tools', async ({ page }) => {
    await openTemplate(page, 'status', { seed: SEED, role: 'read' });
    await expect(page.locator('.banner')).toBeVisible();
    await expect(page.locator('#tools')).toBeHidden();
    await expect(page.locator('select')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /remove|delete|post update/i })).toHaveCount(0);
    await page.locator('#tab-log').click();
    await expect(page.locator('.entry h3')).toHaveText('Faster search');
  });

  test('removing a component asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'status', { seed: SEED });
    await page.getByRole('button', { name: 'Remove Dashboard' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.comp')).toHaveCount(2);
    await page.getByRole('button', { name: 'Remove Dashboard' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.comp')).toHaveCount(1);
  });

  test('a failed write shows a toast and keeps the page usable', async ({ page }) => {
    await openTemplate(page, 'status', { seed: SEED });
    await failNextWrite(page, 'components', 'put', 500, 'INTERNAL');
    await page.getByLabel('Status of Dashboard').selectOption('degraded');
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.getByLabel('Status of Dashboard')).toHaveValue('operational');
    await expect(page.locator('.comp')).toHaveCount(2);
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    const errors = await openTemplate(page, 'status', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(errors).toEqual([]);
  });
});
