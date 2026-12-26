import { test, expect, type Page } from '@playwright/test';
import { openTemplate, setTheme } from '../helpers/preview';

const KIT_BUTTON_WEIGHT = '550';

async function excalidrawButtonsWithKitStyle(page: Page): Promise<string[]> {
  return page.evaluate((weight) => Array.from(document.querySelectorAll<HTMLButtonElement>('.excalidraw button'))
    .filter((b) => getComputedStyle(b).fontWeight === weight)
    .map((b) => b.className || b.getAttribute('aria-label') || b.textContent || 'button'), KIT_BUTTON_WEIGHT);
}

test.describe('whiteboard', () => {
  test('the status pill uses the kit and follows the theme', async ({ page }) => {
    const errors = await openTemplate(page, 'whiteboard', { theme: 'light' });
    const pill = page.locator('#oa-wb-status');
    await expect(pill).toHaveClass(/oa-pill/);
    const light = await pill.evaluate((el) => getComputedStyle(el).backgroundColor);
    await setTheme(page, 'dark');
    await expect.poll(() => pill.evaluate((el) => getComputedStyle(el).backgroundColor)).not.toBe(light);
    expect(errors).toEqual([]);
  });

  test('kit element defaults never restyle Excalidraw, including its portalled dialogs', async ({ page }) => {
    await openTemplate(page, 'whiteboard', { theme: 'light' });
    await expect(page.locator('#board .excalidraw button:visible').first()).toBeVisible({ timeout: 15_000 });
    expect(await excalidrawButtonsWithKitStyle(page)).toEqual([]);

    await page.locator('#board .excalidraw canvas').last().click({ position: { x: 600, y: 400 } });
    await page.keyboard.press('Shift+?');
    await expect(page.locator('.excalidraw-modal-container .HelpDialog')).toBeVisible();
    expect(await excalidrawButtonsWithKitStyle(page)).toEqual([]);
  });
});
