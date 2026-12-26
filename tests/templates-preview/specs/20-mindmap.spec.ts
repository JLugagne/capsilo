import { test, expect } from '@playwright/test';
import { bodyBackground, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

test.describe('mindmap', () => {
  test('shows a sample map to everyone, marked as sample', async ({ page }) => {
    const errors = await openTemplate(page, 'mindmap', { role: 'read' });
    await expect(page.locator('#svg .node')).toHaveCount(15);
    await expect(page.locator('#sample-badge')).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('editors see the sample callout and can keep it', async ({ page }) => {
    await openTemplate(page, 'mindmap', { role: 'editor' });
    await expect(page.locator('#sample-note')).toBeVisible();
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.locator('#sample-note')).toBeHidden();
    await expect(page.locator('#sample-badge')).toBeHidden();
    await expect(page.locator('#svg .node')).toHaveCount(15);
  });

  test('adding a child with the keyboard replaces the sample with a real map', async ({ page }) => {
    await openTemplate(page, 'mindmap', { role: 'owner' });
    await page.locator('#svg .node[data-id="sample-1"]').click();
    await page.locator('#canvas').focus();
    await page.keyboard.press('Tab');
    await page.locator('#label').fill('Security review');
    await page.keyboard.press('Enter');
    await expect(page.locator('#svg .node')).toHaveCount(16);
    await expect(page.locator('#sample-badge')).toBeHidden();
    await expect(page.locator('#svg .node title').last()).toHaveText('Security review');
  });

  test('double-click renames and delete asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'mindmap', { role: 'owner' });
    await page.locator('#svg .node[data-id="sample-2"]').dblclick();
    await expect(page.locator('#label')).toBeFocused();
    await page.locator('#label').fill('Beta feedback loop');
    await page.keyboard.press('Enter');
    await expect(page.locator('#svg .node[data-id="sample-2"] title')).toHaveText('Beta feedback loop');
    await page.locator('#svg .node[data-id="sample-1"]').click();
    await page.getByRole('button', { name: /^Delete/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('#svg .node')).toHaveCount(15);
    await page.getByRole('button', { name: /^Delete/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('#svg .node')).toHaveCount(11);
  });

  test('zoom and layout controls work', async ({ page }) => {
    await openTemplate(page, 'mindmap', { role: 'owner' });
    const before = await page.locator('#svg > g').getAttribute('transform');
    await page.getByRole('button', { name: 'Zoom in' }).click();
    expect(await page.locator('#svg > g').getAttribute('transform')).not.toBe(before);
    await page.locator('#layout').click();
    await expect(page.locator('#layout')).toHaveText('Mind map');
    await page.locator('#fullscreen').click();
    await expect(page.locator('#stage.max')).toBeVisible();
  });

  test('reader sees no editing controls', async ({ page }) => {
    await openTemplate(page, 'mindmap', { role: 'read' });
    await expect(page.locator('#add-child, #add-sibling, #del, #rename')).toHaveCount(0);
    await expect(page.locator('#label')).toBeHidden();
    await expect(page.locator('#sample-note')).toBeHidden();
    await expect(page.getByText('Read only')).toBeVisible();
    await expect(page.locator('#zoom-in')).toBeVisible();
  });

  test('follows the theme and fits a phone without page overflow', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'mindmap', { theme: 'light', role: 'owner' });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
