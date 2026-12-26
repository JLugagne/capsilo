import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  steps: {
    a: { title: 'Alpha', text: 'First', value: 30, order: 1 },
    b: { title: 'Bravo', text: 'Second', value: 70, order: 2 },
  },
};

test('shows a labelled sample when empty and replaces it with real data', async ({ page }) => {
  await openTemplate(page, 'scrolly');
  await expect(page.locator('.step')).toHaveCount(4);
  await expect(page.locator('#sample-badge')).toBeVisible();
  await expect(page.locator('#sample-callout')).toBeVisible();
  await page.getByRole('button', { name: 'New step' }).click();
  await page.getByLabel('Step title').fill('My first step');
  await page.getByRole('button', { name: 'Add step' }).click();
  await expect(page.locator('.step')).toHaveCount(1);
  await expect(page.locator('#sample-badge')).toBeHidden();
});

test('keep this sample writes the steps', async ({ page }) => {
  await openTemplate(page, 'scrolly');
  await page.getByRole('button', { name: 'Keep this sample' }).click();
  await expect(page.locator('#sample-badge')).toBeHidden();
  await expect(page.locator('.step')).toHaveCount(4);
  await expect(page.getByRole('button', { name: 'Edit step 1' })).toBeVisible();
});

test('readers see no write controls', async ({ page }) => {
  await openTemplate(page, 'scrolly', { role: 'read', seed: SEED });
  await expect(page.getByRole('button', { name: 'New step' })).toBeHidden();
  await expect(page.getByRole('button', { name: /Edit step/ })).toHaveCount(0);
  await expect(page.getByText('Read only')).toBeVisible();
});

test('theme switch changes the background', async ({ page }) => {
  await openTemplate(page, 'scrolly', { theme: 'light' });
  const bg = await bodyBackground(page);
  await setTheme(page, 'dark');
  await expect.poll(() => bodyBackground(page)).not.toBe(bg);
});

test('the figure follows the scroll and stays in view on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await openTemplate(page, 'scrolly', { seed: SEED });
  expect(await horizontalOverflow(page)).toBe(0);
  await page.locator('.step').nth(1).scrollIntoViewIfNeeded();
  await page.mouse.wheel(0, 200);
  await expect(page.locator('#value')).toHaveText('70%');
  const top = await page.locator('figure').evaluate((el) => el.getBoundingClientRect().top);
  expect(top).toBeGreaterThanOrEqual(0);
  expect(top).toBeLessThan(40);
});

test('delete asks for confirmation; a failed write shows a toast', async ({ page }) => {
  await openTemplate(page, 'scrolly', { seed: SEED });
  await page.getByRole('button', { name: 'Edit step 1' }).click();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Cancel' }).last().click();
  await expect(page.locator('.step')).toHaveCount(2);
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Delete', exact: true }).last().click();
  await expect(page.locator('.step')).toHaveCount(1);
  await page.getByRole('button', { name: 'Edit step 1' }).click();
  await failNextWrite(page, 'steps', 'put', 500, 'INTERNAL');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.locator('.oa-toast--danger')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save' })).toBeEnabled();
});
