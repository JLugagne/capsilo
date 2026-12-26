import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  steps: {
    a: { title: 'Install it', text: 'First.', code: 'npm i foo', order: 1 },
    b: { title: 'Run it', text: 'Second.', code: '', order: 2 },
    c: { title: 'Ship it', text: 'Third.', code: 'foo ship', order: 3 },
  },
};

test.describe('tutorial', () => {
  test('shows a sample when empty, and real steps replace it', async ({ page }) => {
    const errors = await openTemplate(page, 'tutorial', { role: 'owner' });
    await expect(page.locator('.tut')).toBeVisible();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await expect(page.locator('.tut-toc button')).toHaveCount(6);
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toBeVisible();
    await page.getByRole('button', { name: 'Add my first step' }).click();
    await page.getByLabel('Step title').fill('Only step');
    await page.locator('dialog button[type="submit"]').click();
    await expect(page.locator('.tut-toc button')).toHaveCount(1);
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test('keep this sample writes six steps with stable ids', async ({ page }) => {
    await openTemplate(page, 'tutorial', { role: 'editor' });
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    await expect(page.locator('.tut-toc button')).toHaveCount(6);
  });

  test('reader sees no write controls and the sample without the callout', async ({ page }) => {
    await openTemplate(page, 'tutorial', { role: 'read' });
    await expect(page.locator('.tut')).toBeVisible();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Keep this sample' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Add step' })).toHaveCount(0);
    await expect(page.locator('.oa-read-only', { hasText: 'Read only' })).toBeVisible();
    await openTemplate(page, 'tutorial', { role: 'read', seed: SEED });
    await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
  });

  test('progress is kept on this device and the focus survives the re-render', async ({ page }) => {
    await openTemplate(page, 'tutorial', { role: 'read', seed: SEED });
    const done = page.locator('#step-done');
    await done.click();
    await expect(done).toHaveText(/Completed/);
    await expect(done).toBeFocused();
    await expect(page.locator('#progress-text')).toHaveText('1 of 3 steps completed');
    await page.reload({ waitUntil: 'networkidle' });
    await expect(page.locator('#progress-text')).toHaveText('1 of 3 steps completed');
    await page.getByRole('button', { name: /Next/ }).click();
    await expect(page.locator('.step h2')).toHaveText('Run it');
    await expect(page.getByRole('button', { name: /Next/ })).toBeFocused();
  });

  test('copy button gives feedback', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
    await openTemplate(page, 'tutorial', { role: 'read', seed: SEED });
    await page.getByRole('button', { name: 'Copy code to clipboard' }).click();
    await expect(page.getByRole('button', { name: 'Copy code to clipboard' })).toHaveText(/Copied|Press Ctrl\+C/);
  });

  test('delete asks for confirmation; a failed write toasts and keeps the UI usable', async ({ page }) => {
    await openTemplate(page, 'tutorial', { role: 'owner', seed: SEED });
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.tut-toc button')).toHaveCount(3);
    await failNextWrite(page, 'steps', 'delete', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete step' }).click();
    await expect(page.locator('.oa-toast')).toBeVisible();
    await expect(page.locator('.tut-toc button')).toHaveCount(3);
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete step' }).click();
    await expect(page.locator('.tut-toc button')).toHaveCount(2);
  });

  test('editor can reorder steps', async ({ page }) => {
    await openTemplate(page, 'tutorial', { role: 'editor', seed: SEED });
    await page.getByRole('button', { name: 'Move down' }).click();
    await expect(page.locator('.tut-toc button').first()).toContainText('Run it');
    await expect(page.locator('.step h2')).toHaveText('Install it');
  });

  test('theme switch changes the background; phone has a picker and no overflow', async ({ page }) => {
    await openTemplate(page, 'tutorial', { theme: 'light', role: 'read', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await page.setViewportSize({ width: 390, height: 800 });
    await expect(page.locator('#tut-picker')).toBeVisible();
    await expect(page.locator('.tut-toc')).toBeHidden();
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
  });
});
