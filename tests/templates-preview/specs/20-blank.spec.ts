import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('blank', () => {
  test('is a themed starter with a working example', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    const errors = await openTemplate(page, 'blank', { theme: 'light' });
    await expect(page.getByRole('heading', { name: 'Start here' })).toBeVisible();
    await page.getByLabel('Try it').fill('Ada');
    await expect(page.getByText('Hello, Ada!')).toBeVisible();
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(errors).toEqual([]);
  });
});
