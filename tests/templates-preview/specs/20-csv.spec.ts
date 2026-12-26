import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const big = (n: number) => 'id,group,amount\n' + Array.from({ length: n }, (_, i) => `r${i},g${i},${i * 3}`).join('\n');

test.describe('csv', () => {
  test('starts with sample data, right-aligned numbers and a summary', async ({ page }) => {
    const errors = await openTemplate(page, 'csv');
    await expect(page.locator('#status')).toHaveText('10 rows · 4 columns · 2 numeric');
    await expect(page.locator('table.data tbody tr')).toHaveCount(10);
    await expect(page.locator('table.data thead th').nth(2)).toHaveClass(/num/);
    await expect(page.locator('table.data thead th').nth(0)).not.toHaveClass(/num/);
    await expect(page.locator('#chart rect.bar').first()).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('sorting is exposed through aria-sort and a keyboard reachable button', async ({ page }) => {
    await openTemplate(page, 'csv');
    const th = page.locator('table.data thead th').nth(2);
    await expect(th).toHaveAttribute('aria-sort', 'none');
    await th.getByRole('button', { name: 'units' }).click();
    await expect(th).toHaveAttribute('aria-sort', 'ascending');
    await expect(page.locator('table.data tbody tr').first().locator('td').nth(2)).toHaveText('90');
    await th.getByRole('button', { name: 'units' }).click();
    await expect(th).toHaveAttribute('aria-sort', 'descending');
    await expect(page.locator('table.data tbody tr').first().locator('td').nth(2)).toHaveText('210');
  });

  test('large data is announced as truncated and can be expanded', async ({ page }) => {
    await openTemplate(page, 'csv');
    await page.getByRole('button', { name: 'Paste text' }).click();
    await page.getByLabel('CSV or tab-separated text').fill(big(450));
    await page.getByRole('button', { name: 'Use pasted data' }).click();
    await expect(page.locator('#shown')).toHaveText('Showing 200 of 450 rows');
    await page.locator('#cx').selectOption('group');
    await expect(page.locator('#chart-note')).toContainText('first 40 of 450 categories');
    await page.getByRole('button', { name: 'Show 200 more rows' }).click();
    await expect(page.locator('#shown')).toHaveText('Showing 400 of 450 rows');
    await page.getByRole('button', { name: 'Show 50 more rows' }).click();
    await expect(page.locator('#shown')).toHaveText('450 rows');
    await expect(page.locator('#more')).toBeHidden();
  });

  test('unusable data shows an inline error and keeps the previous data', async ({ page }) => {
    await openTemplate(page, 'csv');
    await page.getByRole('button', { name: 'Paste text' }).click();
    await page.getByLabel('CSV or tab-separated text').fill('only a header');
    await page.getByRole('button', { name: 'Use pasted data' }).click();
    await expect(page.locator('#error')).toContainText('header row');
    await expect(page.locator('table.data tbody tr')).toHaveCount(10);
  });

  test('loads a dropped or chosen file', async ({ page }) => {
    await openTemplate(page, 'csv');
    await page.locator('#file').setInputFiles({ name: 'people.csv', mimeType: 'text/csv', buffer: Buffer.from('name,age\nAda,36\nLin,29\n') });
    await expect(page.locator('#status')).toHaveText('2 rows · 2 columns · 1 numeric');
    await expect(page.getByRole('alert').or(page.getByText('Loaded people.csv'))).toBeVisible();
  });

  test('the chart zooms and toggles fullscreen', async ({ page }) => {
    await openTemplate(page, 'csv');
    await page.locator('#zin').click();
    await expect(page.locator('#chart g.plot')).toHaveAttribute('transform', /scale\(1\.25\)/);
    await page.locator('#zfull').click();
    await expect(page.locator('#zfull')).toHaveAttribute('aria-pressed', 'true');
    await page.locator('#zfull').click();
    await expect(page.locator('#zfull')).toHaveAttribute('aria-pressed', 'false');
  });

  test('hides SQL when DuckDB is missing, follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'csv', { theme: 'light' });
    await expect(page.locator('#sql-card')).toBeHidden();
    const light = await bodyBackground(page);
    const fillLight = await page.locator('#chart rect.bar').first().getAttribute('fill');
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect.poll(() => page.locator('#chart rect.bar').first().getAttribute('fill')).not.toBe(fillLight);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
