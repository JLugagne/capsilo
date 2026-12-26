import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme, urlFor } from '../helpers/preview';

const KIT: string = 'oa-ui';

test.describe('oa-ui kit', () => {
  test('tokens follow the user theme, live', async ({ page }) => {
    const errors = await openTemplate(page, 'kit', { theme: 'light' });
    const light = await bodyBackground(page);
    await expect(page.locator('body')).toHaveAttribute('data-theme-seen', 'light');

    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect(page.locator('body')).toHaveAttribute('data-theme-seen', 'dark');
    const series = await page.locator('body').getAttribute('data-series1');
    expect(series).toBe('#7c96ff');
    expect(errors).toEqual([]);
  });

  test('falls back to prefers-color-scheme before the host pushes a theme', async ({ browser }) => {
    const ctx = await browser.newContext({ colorScheme: 'dark' });
    const page = await ctx.newPage();
    await page.goto(urlFor('kit', { theme: 'auto' }));
    expect(await bodyBackground(page)).toBe('rgb(18, 18, 17)');
    await ctx.close();
  });

  test('role gating hides write controls and shows the read-only pill', async ({ page }) => {
    await openTemplate(page, 'kit', { role: 'read' });
    await expect(page.locator('html')).toHaveAttribute('data-oa-role', 'read');
    await expect(page.getByTestId('write-only')).toBeHidden();
    await expect(page.getByTestId('read-pill')).toBeVisible();

    await openTemplate(page, 'kit', { role: 'editor' });
    await expect(page.getByTestId('write-only')).toBeVisible();
    await expect(page.getByTestId('read-pill')).toBeHidden();
  });

  test('confirm() resolves from a modal dialog', async ({ page }) => {
    await openTemplate(page, 'kit');
    await page.getByTestId('ask').click();
    const dialog = page.getByRole('dialog', { name: 'Delete this decision?' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByTestId('answer')).toHaveText('cancelled');

    await page.getByTestId('ask').click();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('answer')).toHaveText('cancelled');

    await page.getByTestId('ask').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByTestId('answer')).toHaveText('confirmed');
    await expect(page.getByRole('dialog')).toHaveCount(0);
  });

  test('toast() announces a message', async ({ page }) => {
    await openTemplate(page, 'kit');
    await page.getByTestId('toast').click();
    await expect(page.locator('.oa-toasts')).toContainText('Saved');
  });

  test('h() sets CSS custom properties from a style object', async ({ page }) => {
    await openTemplate(page, 'kit');
    const value = await page.evaluate(async (kit) => {
      const { h } = await import(kit);
      return h('div', { style: { '--oa-value': 64, color: 'red' } }).style.getPropertyValue('--oa-value');
    }, KIT);
    expect(value).toBe('64');
  });

  test('toast() stays visible above an open modal dialog', async ({ page }) => {
    await openTemplate(page, 'kit');
    const onTop = await page.evaluate(async (kit) => {
      const { h, toast } = await import(kit);
      const dialog = h('dialog', { class: 'oa-dialog' }, h('p', {}, 'A form in a dialog'));
      document.body.append(dialog);
      dialog.showModal();
      const el = toast('Could not save', { tone: 'danger' });
      return (el.parentElement as HTMLElement).matches(':popover-open');
    }, KIT);
    expect(onTop).toBe(true);
  });

  test('fits a phone screen', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'kit');
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
