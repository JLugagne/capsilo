import { test, expect } from '@playwright/test';
import { bodyBackground, exportCalls, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('presentation', () => {
  test('follows the theme and redraws the diagram on change', async ({ page }) => {
    const errors = await openTemplate(page, 'presentation', { theme: 'light' });
    const light = await bodyBackground(page);
    for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowRight');
    const svg = page.locator('.slide.active #diagram svg');
    await expect(svg).toBeVisible();
    const before = await svg.evaluate((el) => el.outerHTML.length + getComputedStyle(el.querySelector('rect, path') as Element).fill);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect.poll(() => svg.evaluate((el) => el.outerHTML.length + getComputedStyle(el.querySelector('rect, path') as Element).fill)).not.toBe(before);
    expect(errors).toEqual([]);
  });

  test('diagram text is readable and can be enlarged', async ({ page }) => {
    await openTemplate(page, 'presentation');
    for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowRight');
    const box = await page.locator('.slide.active #diagram svg').boundingBox();
    expect(box!.width).toBeGreaterThan(600);
    await page.locator('[data-zoom]').click();
    await expect(page.locator('#zoom[open] svg')).toBeVisible();
    await page.locator('#zoom-in').click();
    await page.locator('#zoom-close').click();
    await expect(page.locator('#zoom')).not.toHaveAttribute('open', '');
  });

  test('on a phone every card can be reached and nothing overflows', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 780 });
    await openTemplate(page, 'presentation');
    for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowRight');
    const third = page.locator('.slide.active .card').nth(2);
    await expect(third).toHaveClass(/revealed/);
    await expect.poll(async () => {
      const [c, hud] = await Promise.all([third.boundingBox(), page.locator('.hud').boundingBox()]);
      return c!.y + c!.height <= hud!.y + 1;
    }).toBe(true);
    expect(await horizontalOverflow(page)).toBe(0);
  });

  test('the notes panel toggles with N', async ({ page }) => {
    await openTemplate(page, 'presentation');
    await page.keyboard.press('n');
    await expect(page.locator('#notes')).toBeVisible();
    await expect(page.locator('#notes')).toContainText('Notes:');
  });

  test('the PDF button exports the deck through the platform', async ({ page }) => {
    const errors = await openTemplate(page, 'presentation');
    await page.evaluate(() => {
      (window as unknown as { __printed: boolean }).__printed = false;
      window.print = () => { (window as unknown as { __printed: boolean }).__printed = true; };
    });
    await page.locator('#print-pdf').click();
    await expect.poll(() => exportCalls(page)).toEqual(['pdf']);
    await expect(page.locator('#print-pdf')).toHaveText('PDF');
    expect(await page.evaluate(() => (window as unknown as { __printed: boolean }).__printed)).toBe(false);
    expect(errors).toEqual([]);
  });

  test('every slide carries its speaker notes for the PowerPoint export', async ({ page }) => {
    await openTemplate(page, 'presentation');
    const slides = page.locator('section.slide');
    const count = await slides.count();
    expect(count).toBeGreaterThan(1);
    for (let i = 0; i < count; i++) await expect(slides.nth(i)).toHaveAttribute('data-notes', /\S/);
  });
});
