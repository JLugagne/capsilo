import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('motion', () => {
  test('player controls pause, scrub and jump between scenes', async ({ page }) => {
    const errors = await openTemplate(page, 'motion', { theme: 'light' });
    const play = page.locator('#play');
    await expect(play).toHaveText('Pause');
    await play.click();
    await expect(play).toHaveText('Play');
    await page.locator('#scrub').fill('120');
    await expect(page.locator('#time')).toContainText('00:04.00');
    await page.getByRole('button', { name: 'Intro' }).click();
    await expect(page.locator('#scrub')).toHaveJSProperty('valueAsNumber', 30);
    await expect(page.getByRole('button', { name: 'Intro' })).toHaveAttribute('aria-pressed', 'true');
    expect(errors).toEqual([]);
  });

  test('follows the theme, repainting the canvas', async ({ page }) => {
    await openTemplate(page, 'motion', { theme: 'light' });
    await page.locator('#play').click();
    const light = await bodyBackground(page);
    const px = () => page.locator('#video').evaluate((c: HTMLCanvasElement) => Array.from(c.getContext('2d')!.getImageData(4, 4, 1, 1).data).join(','));
    const before = await px();
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect.poll(px).not.toBe(before);
  });

  test('respects reduced motion by starting paused', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await openTemplate(page, 'motion');
    await expect(page.locator('#play')).toHaveText('Play');
  });

  test('uses a portrait canvas on phones without overflow', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await openTemplate(page, 'motion');
    const dims = await page.locator('#video').evaluate((c: HTMLCanvasElement) => [c.width, c.height]);
    expect(dims[1]).toBeGreaterThan(dims[0]);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
