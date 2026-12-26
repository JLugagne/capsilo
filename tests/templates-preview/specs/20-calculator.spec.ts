import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('calculator', () => {
  test('shows headline and detail results with proper plurals', async ({ page }) => {
    const errors = await openTemplate(page, 'calculator');
    await expect(page.locator('.kpi')).toHaveCount(7);
    await expect(page.locator('.kpi', { hasText: 'Payback' })).toContainText('1 month');
    await expect(page.locator('body')).not.toContainText('1 months');
    await expect(page.locator('#chart polyline.net')).toBeVisible();
    await expect(page.locator('#legend li')).toHaveCount(3);
    expect(errors).toEqual([]);
  });

  test('inputs and sliders stay in sync and move the results', async ({ page }) => {
    await openTemplate(page, 'calculator');
    const before = await page.locator('.kpi', { hasText: 'Monthly cost' }).innerText();
    await page.getByLabel('Seats', { exact: true }).fill('200');
    await expect(page.getByLabel('Seats slider')).toHaveValue('200');
    await expect(page.locator('.kpi', { hasText: 'Monthly cost' })).not.toHaveText(before);
  });

  test('an unprofitable case says so in words, not only in colour', async ({ page }) => {
    await openTemplate(page, 'calculator');
    await page.getByLabel('Hours saved per seat per week', { exact: true }).fill('0');
    await page.getByLabel('Tooling replaced per month', { exact: true }).fill('0');
    await expect(page.locator('.kpi', { hasText: 'Payback' })).toContainText('Beyond 24 months');
    await expect(page.locator('.kpi', { hasText: 'Net benefit' })).toContainText('Loss');
    await expect(page.locator('.kpi--bad').first()).toBeVisible();
  });

  test('currency switch reformats the amounts', async ({ page }) => {
    await openTemplate(page, 'calculator');
    await page.locator('#currency').selectOption('EUR');
    await expect(page.locator('.kpi', { hasText: 'Monthly cost' })).toContainText('€');
  });

  test('resetting asks for confirmation first', async ({ page }) => {
    await openTemplate(page, 'calculator');
    await page.getByLabel('Seats', { exact: true }).fill('120');
    await page.getByRole('button', { name: 'Reset assumptions' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByLabel('Seats', { exact: true })).toHaveValue('120');
    await page.getByRole('button', { name: 'Reset assumptions' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Reset' }).click();
    await expect(page.getByLabel('Seats', { exact: true })).toHaveValue('50');
  });

  test('tiers can be added and removed', async ({ page }) => {
    await openTemplate(page, 'calculator');
    await page.locator('.tiers-box summary').click();
    await expect(page.locator('#tiers tr')).toHaveCount(4);
    await page.getByRole('button', { name: 'Add tier' }).click();
    await expect(page.locator('#tiers tr')).toHaveCount(5);
    await page.getByRole('button', { name: 'Remove tier 5' }).click();
    await expect(page.locator('#tiers tr')).toHaveCount(4);
  });

  test('chart zooms, shows a tooltip on hover and toggles fullscreen', async ({ page }) => {
    await openTemplate(page, 'calculator');
    await page.locator('#chart').hover({ position: { x: 300, y: 150 } });
    await expect(page.locator('#tip')).toContainText('Month');
    await page.locator('#zin').click();
    await expect(page.locator('#chart g.plot')).toHaveAttribute('transform', /scale\(1\.25\)/);
    await page.locator('#zfull').click();
    await expect(page.locator('#zfull')).toHaveAttribute('aria-pressed', 'true');
    await page.locator('#zfull').click();
    await expect(page.locator('#zfull')).toHaveAttribute('aria-pressed', 'false');
  });

  test('the chart is redrawn with the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'calculator', { theme: 'light' });
    const light = await bodyBackground(page);
    const stroke = await page.locator('#chart polyline.net').getAttribute('stroke');
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect.poll(() => page.locator('#chart polyline.net').getAttribute('stroke')).not.toBe(stroke);
    expect(await horizontalOverflow(page)).toBe(0);
    const w = await page.locator('#chart').evaluate((e) => e.getBoundingClientRect().width);
    const vb = await page.locator('#chart').getAttribute('viewBox');
    expect(Number(vb!.split(' ')[2])).toBeGreaterThan(w - 2);
  });
});
