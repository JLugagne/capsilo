import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  cells: {
    A1: { v: 'Item' },
    B1: { v: 'Cost' },
    A2: { v: 'Licences' },
    B2: { v: '1200' },
    B3: { v: '=B2*2' },
    B4: { v: '=1/0' },
  },
};

const cell = (page: import('@playwright/test').Page, ref: string) => page.locator(`td[data-ref="${ref}"]`);

test.describe('sheet', () => {
  test('an empty sheet invites the first entry and the callout goes away once filled', async ({ page }) => {
    const errors = await openTemplate(page, 'sheet');
    await expect(page.locator('#empty')).toBeVisible();
    await page.getByRole('button', { name: 'Start in A1' }).click();
    await page.keyboard.type('hello');
    await page.keyboard.press('Enter');
    await expect(cell(page, 'A1')).toHaveText('hello');
    await expect(page.locator('#empty')).toBeHidden();
    expect(errors).toEqual([]);
  });

  test('renders values, formulas and visibly styled errors', async ({ page }) => {
    await openTemplate(page, 'sheet', { seed: SEED });
    await expect(cell(page, 'B3')).toHaveText('2400');
    await expect(cell(page, 'B4')).toHaveText('#DIV/0!');
    await expect(cell(page, 'B4')).toHaveClass(/err/);
    await expect(cell(page, 'B4')).toHaveAttribute('title', /Division by zero/);
    await expect(cell(page, 'B4')).toHaveAttribute('aria-invalid', 'true');
  });

  test('arrow keys move the selection and typing edits the cell in place', async ({ page }) => {
    await openTemplate(page, 'sheet', { seed: SEED });
    await cell(page, 'A1').click();
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowDown');
    await expect(page.locator('#addr')).toHaveText('B2');
    await expect(page.locator('#bar')).toHaveValue('1200');
    await expect(cell(page, 'B2')).toBeFocused();
    await page.keyboard.type('77');
    await expect(page.locator('.cell-editor')).toHaveValue('77');
    await expect(page.locator('#bar')).toHaveValue('77');
    await page.keyboard.press('Enter');
    await expect(cell(page, 'B2')).toHaveText('77');
    await expect(cell(page, 'B3')).toHaveText('154');
    await expect(page.locator('#addr')).toHaveText('B3');
    await expect(cell(page, 'B3')).toBeFocused();
  });

  test('double click edits, Escape cancels and Tab commits to the right', async ({ page }) => {
    await openTemplate(page, 'sheet', { seed: SEED });
    await cell(page, 'A2').dblclick();
    await expect(page.locator('.cell-editor')).toHaveValue('Licences');
    await page.keyboard.press('Control+A');
    await page.keyboard.type('Seats');
    await page.keyboard.press('Escape');
    await expect(cell(page, 'A2')).toHaveText('Licences');
    await cell(page, 'A2').dblclick();
    await page.keyboard.press('Control+A');
    await page.keyboard.type('Seats');
    await page.keyboard.press('Tab');
    await expect(cell(page, 'A2')).toHaveText('Seats');
    await expect(page.locator('#addr')).toHaveText('B2');
  });

  test('the formula bar still edits the selected cell and survives remote updates', async ({ page }) => {
    await openTemplate(page, 'sheet');
    await cell(page, 'C1').dispatchEvent('mousedown');
    await page.locator('#bar').fill('=6*7');
    await page.evaluate(() => (window as unknown as { artefactDB: { put: (c: string, id: string, d: unknown) => Promise<unknown> } }).artefactDB.put('cells', 'A1', { v: '1' }));
    await expect(cell(page, 'A1')).toHaveText('1');
    await expect(page.locator('#bar')).toHaveValue('=6*7');
    await page.locator('#bar').press('Enter');
    await expect(cell(page, 'C1')).toHaveText('42');
  });

  test('Delete clears the selected cell', async ({ page }) => {
    await openTemplate(page, 'sheet', { seed: SEED });
    await cell(page, 'B2').click();
    await page.keyboard.press('Delete');
    await expect(cell(page, 'B2')).toHaveText('');
    await expect(cell(page, 'B3')).toHaveText('0');
  });

  test('a reader sees a read-only grid with no editing', async ({ page }) => {
    await openTemplate(page, 'sheet', { role: 'read', seed: SEED });
    await expect(page.getByText('Read only')).toBeVisible();
    await expect(page.locator('#bar')).toHaveJSProperty('readOnly', true);
    await expect(page.locator('#grid')).toHaveAttribute('aria-readonly', 'true');
    await cell(page, 'B2').dblclick();
    await expect(page.locator('.cell-editor')).toHaveCount(0);
    await cell(page, 'B2').click();
    await page.keyboard.type('9');
    await page.keyboard.press('Delete');
    await expect(cell(page, 'B2')).toHaveText('1200');
    await expect(page.locator('.oa-write-only').first()).toBeHidden();
  });

  test('a failed write shows a toast and the cell goes back to its stored value', async ({ page }) => {
    await openTemplate(page, 'sheet', { seed: SEED });
    await failNextWrite(page, 'cells', 'put', 500, 'INTERNAL');
    await cell(page, 'B2').dblclick();
    await page.keyboard.press('Control+A');
    await page.keyboard.type('5');
    await page.keyboard.press('Enter');
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(cell(page, 'B2')).toHaveText('1200');
    await cell(page, 'B2').dblclick();
    await page.keyboard.press('Control+A');
    await page.keyboard.type('5');
    await page.keyboard.press('Enter');
    await expect(cell(page, 'B2')).toHaveText('5');
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'sheet', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    const box = await cell(page, 'A1').boundingBox();
    expect(box!.height).toBeGreaterThanOrEqual(40);
  });
});
