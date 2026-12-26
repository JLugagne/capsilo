import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  cards: {
    c1: { title: 'Draft release notes', col: 'todo', by: 'Alice', ts: 1 },
    c2: { title: 'Review onboarding', col: 'doing', by: 'Sam', ts: 2 },
  },
};

test.describe('kanban', () => {
  test('empty columns invite the first card and show counts', async ({ page }) => {
    const errors = await openTemplate(page, 'kanban');
    await expect(page.locator('.col')).toHaveCount(3);
    await expect(page.locator('.col[data-col="todo"] .oa-empty')).toBeVisible();
    await expect(page.locator('.col[data-col="todo"] .col-head .oa-badge')).toHaveText('0');
    expect(errors).toEqual([]);
  });

  test('adds a card and moves it right', async ({ page }) => {
    await openTemplate(page, 'kanban');
    const todo = page.locator('.col[data-col="todo"]');
    await todo.locator('input').fill('Write the spec');
    await todo.locator('button[type="submit"]').click();
    await expect(todo.locator('.card p')).toHaveText('Write the spec');
    await todo.locator('.card button[aria-label="Move right"]').click();
    await expect(page.locator('.col[data-col="doing"] .card p')).toHaveText('Write the spec');
    await expect(page.locator('.col[data-col="doing"] .col-head .oa-badge')).toHaveText('1');
  });

  test('edits a card in a dialog', async ({ page }) => {
    await openTemplate(page, 'kanban', { seed: SEED });
    await page.locator('.col[data-col="todo"] .card').getByRole('button', { name: 'Edit card' }).click();
    await page.getByLabel('Title').fill('Draft the release notes');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.locator('.col[data-col="todo"] .card p')).toHaveText('Draft the release notes');
  });

  test('deleting a card asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'kanban', { seed: SEED });
    await page.locator('.col[data-col="todo"] .card').getByRole('button', { name: 'Edit card' }).click();
    await page.getByRole('dialog', { name: 'Edit card' }).getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog', { name: 'Delete this card?' }).or(page.getByRole('dialog').last()).getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.card')).toHaveCount(2);
    await page.getByRole('dialog', { name: 'Edit card' }).getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').last().getByRole('button', { name: 'Delete' }).click();
    await expect(page.locator('.card')).toHaveCount(1);
  });

  test('reader sees the board without write controls', async ({ page }) => {
    await openTemplate(page, 'kanban', { role: 'read', seed: SEED });
    await expect(page.locator('.card')).toHaveCount(2);
    await expect(page.locator('.col input')).toHaveCount(0);
    await expect(page.locator('.card button')).toHaveCount(0);
    await expect(page.locator('.card[draggable="true"]')).toHaveCount(0);
    await expect(page.getByText('Read only')).toBeVisible();
  });

  test('a failed move shows a toast and keeps the card in place', async ({ page }) => {
    await openTemplate(page, 'kanban', { seed: SEED });
    await failNextWrite(page, 'cards', 'put', 500, 'INTERNAL');
    await page.locator('.col[data-col="todo"] .card button[aria-label="Move right"]').click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.locator('.col[data-col="todo"] .card')).toHaveCount(1);
  });

  test('follows the theme and scrolls columns on a phone without page overflow', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'kanban', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(await page.locator('#board').evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
  });
});
