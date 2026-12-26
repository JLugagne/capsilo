import { test, expect } from '@playwright/test';
import { bodyBackground, exportCalls, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('document', () => {
  test('follows the theme and redraws the diagram', async ({ page }) => {
    const errors = await openTemplate(page, 'document', { theme: 'light' });
    const light = await bodyBackground(page);
    const svg = page.locator('.mermaid svg');
    await expect(svg).toBeVisible();
    await expect(page.locator('.katex').first()).toBeVisible();
    const before = await svg.evaluate((el) => getComputedStyle(el.querySelector('rect') as Element).fill);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await expect.poll(() => svg.evaluate((el) => getComputedStyle(el.querySelector('rect') as Element).fill)).not.toBe(before);
    expect(errors).toEqual([]);
  });

  test('diagram text is legible and the diagram can be enlarged', async ({ page }) => {
    await openTemplate(page, 'document');
    const size = await page.locator('.mermaid svg text').first().evaluate((t) => {
      const svg = (t as SVGTextElement).ownerSVGElement as SVGSVGElement;
      return parseFloat(getComputedStyle(t).fontSize) * (svg.getBoundingClientRect().width / svg.viewBox.baseVal.width);
    });
    expect(size).toBeGreaterThanOrEqual(11);
    await page.locator('[data-zoom]').click();
    await expect(page.locator('#zoom[open] svg')).toBeVisible();
    await page.locator('#zoom-close').click();
  });

  test('table of contents lists the sections and collapses on phones', async ({ page }) => {
    await openTemplate(page, 'document');
    await expect(page.locator('#toc-nav a')).toHaveCount(4);
    await expect(page.locator('#toc')).toHaveJSProperty('open', true);
    await page.setViewportSize({ width: 390, height: 800 });
    await expect(page.locator('#toc')).toHaveJSProperty('open', false);
    await page.locator('#toc summary').click();
    await page.locator('#toc-nav a').nth(2).click();
    await expect(page.locator('#toc')).toHaveJSProperty('open', false);
    expect(await horizontalOverflow(page)).toBe(0);
  });

  test('the PDF button exports through the platform instead of window.print()', async ({ page }) => {
    const errors = await openTemplate(page, 'document', { exportMode: 'hold' });
    await page.evaluate(() => {
      (window as unknown as { __printed: boolean }).__printed = false;
      window.print = () => { (window as unknown as { __printed: boolean }).__printed = true; };
    });
    const button = page.locator('#print');
    await expect(button).toHaveText('Download PDF');
    await button.click();
    await expect(button).toBeDisabled();
    await expect(button).toHaveText('Exporting…');
    expect(await exportCalls(page)).toEqual(['pdf']);
    await page.evaluate(() => (window as unknown as { __oaHoldExport: () => void }).__oaHoldExport());
    await expect(button).toBeEnabled();
    await expect(button).toHaveText('Download PDF');
    expect(await page.evaluate(() => (window as unknown as { __printed: boolean }).__printed)).toBe(false);
    expect(errors).toEqual([]);
  });

  test('anonymous visitors are told to sign in to export', async ({ page }) => {
    const errors = await openTemplate(page, 'document', { anon: true });
    const button = page.locator('#print');
    await button.click();
    await expect(button).toHaveText('Sign in to export');
    expect(await exportCalls(page)).toEqual(['pdf']);
    await expect(button).toHaveText('Download PDF', { timeout: 6000 });
    expect(errors).toEqual([]);
  });
});
