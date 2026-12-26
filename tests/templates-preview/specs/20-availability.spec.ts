import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const DAY = (() => {
  const d = new Date();
  while ([0, 6].includes(d.getDay())) d.setDate(d.getDate() + 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
})();

const SEED = {
  availability: {
    'a-u-alice': { name: 'Alice Martin', cells: { [`${DAY}-10`]: 1, [`${DAY}-11`]: 2 } },
    'a-sam': { name: 'Sam Rivera', cells: { [`${DAY}-10`]: 1 } },
    'a-mei': { name: 'Mei Tanaka', cells: { [`${DAY}-10`]: 2, [`${DAY}-11`]: 1 } },
  },
};

test.describe('availability', () => {
  test('is usable with the default settings and shows no fake responses', async ({ page }) => {
    const errors = await openTemplate(page, 'availability');
    await expect(page.locator('.hd')).toHaveCount(5);
    await expect(page.locator('.cell')).toHaveCount(40);
    await page.getByRole('tab', { name: 'Group' }).click();
    await expect(page.getByText('No availability yet')).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('paints with pointer events, saves, and the group view highlights the best slot', async ({ page }) => {
    await openTemplate(page, 'availability');
    const cells = page.locator('.cell');
    const a = await cells.nth(0).boundingBox();
    const b = await cells.nth(5).boundingBox();
    await page.mouse.move(a!.x + 8, a!.y + 8);
    await page.mouse.down();
    await page.mouse.move(b!.x + 8, b!.y + 8, { steps: 6 });
    await page.mouse.up();
    await expect(page.locator('.cell.y')).toHaveCount(2);
    await page.getByRole('button', { name: 'Save my availability' }).click();
    await page.getByRole('tab', { name: 'Group' }).click();
    await expect(page.getByText(/^Best: .* · 1 of 1 people$/)).toBeVisible();
    await expect(page.locator('.cell.best').first()).toBeVisible();
  });

  test('group view ranks slots and the per-person toggle recomputes them', async ({ page }) => {
    await openTemplate(page, 'availability', { seed: SEED });
    await page.getByRole('tab', { name: 'Group' }).click();
    await expect(page.getByText(/Best: .*10:00 · 2 of 3 people/)).toBeVisible();
    await page.getByLabel('Sam Rivera').uncheck();
    await expect(page.getByText(/Best: .* · 1 of 2 people/)).toBeVisible();
  });

  test('clearing my availability asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'availability', { seed: SEED });
    await expect(page.locator('.cell.y')).toHaveCount(1);
    await page.getByRole('button', { name: 'Clear mine' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.cell.y')).toHaveCount(1);
    await page.getByRole('button', { name: 'Clear mine' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Clear' }).click();
    await expect(page.locator('.cell.y')).toHaveCount(0);
  });

  test('editors change the grid in the settings dialog', async ({ page }) => {
    await openTemplate(page, 'availability', { role: 'editor' });
    await page.getByRole('button', { name: 'Settings' }).click();
    await page.getByLabel('Number of days').fill('3');
    await page.getByRole('button', { name: 'Save settings' }).click();
    await expect(page.locator('.hd')).toHaveCount(3);
  });

  test('contributors cannot see the settings, readers only see the group', async ({ page }) => {
    await openTemplate(page, 'availability', { role: 'contribute' });
    await expect(page.getByRole('button', { name: 'Settings' })).toBeHidden();
    await openTemplate(page, 'availability', { role: 'read', seed: SEED });
    await expect(page.getByRole('button', { name: 'Settings' })).toBeHidden();
    await expect(page.getByRole('tab', { name: 'My availability' })).toBeHidden();
    await expect(page.getByRole('button', { name: 'Save my availability' })).toHaveCount(0);
    await expect(page.getByText('Read only')).toBeVisible();
    await expect(page.locator('.cell.best').first()).toBeVisible();
  });

  test('a failed save shows a toast and keeps the painted cells', async ({ page }) => {
    await openTemplate(page, 'availability');
    await page.locator('.cell').first().click();
    await failNextWrite(page, 'availability', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Save my availability' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.locator('.cell.y')).toHaveCount(1);
  });

  test('follows the theme and has no horizontal overflow on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'availability', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
