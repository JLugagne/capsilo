import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const RESPONSES = {
  responses: {
    r1: { answers: { q1: 'Wednesday', q2: 4, q3: ['Hike'] }, at: 1 },
    r2: { answers: { q1: 'Friday', q2: 5, q3: ['Workshop'] }, at: 2 },
    r3: { answers: { q1: 'Wednesday', q2: 3 }, at: 3 },
  },
};

test.describe('poll', () => {
  test('the default questions can be answered straight away', async ({ page }) => {
    const errors = await openTemplate(page, 'poll');
    await expect(page.locator('.q h3').first()).toBeVisible();
    await page.locator('input[type="radio"]').first().check();
    await page.getByRole('button', { name: 'Submit' }).click();
    await page.locator('#tab-results').click();
    await expect(page.getByText('1 response', { exact: true })).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('results show counts and percentages', async ({ page }) => {
    await openTemplate(page, 'poll', { seed: RESPONSES });
    await page.locator('#tab-results').click();
    await expect(page.getByText('3 responses', { exact: true })).toBeVisible();
    await expect(page.getByText('2 · 67%')).toBeVisible();
    await expect(page.getByText('Average rating')).toBeVisible();
  });

  test('an empty poll explains that there are no results yet', async ({ page }) => {
    await openTemplate(page, 'poll');
    await page.locator('#tab-results').click();
    await expect(page.getByRole('heading', { name: 'No responses yet' })).toBeVisible();
  });

  test('reader can see the poll but not answer or edit it', async ({ page }) => {
    await openTemplate(page, 'poll', { role: 'read' });
    await expect(page.getByText('Read only')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Submit' })).toHaveCount(0);
    await expect(page.locator('#tab-edit')).toBeHidden();
    await expect(page.locator('input[type="radio"]').first()).toBeDisabled();
  });

  test('an editor can change the questions', async ({ page }) => {
    await openTemplate(page, 'poll', { role: 'editor' });
    await page.locator('#tab-edit').click();
    await expect(page.locator('.bq').first()).toBeVisible();
    await page.locator('#bq-label-0').fill('Which weekday suits you?');
    await page.getByRole('button', { name: 'Save questions' }).click();
    await expect(page.locator('.q h3').first()).toHaveText('Which weekday suits you?');
  });

  test('removing a question that has answers asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'poll', { seed: RESPONSES });
    await page.locator('#tab-edit').click();
    await page.getByRole('button', { name: 'Remove' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.bq')).toHaveCount(4);
    await page.getByRole('button', { name: 'Remove' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
    await expect(page.locator('.bq')).toHaveCount(3);
  });

  test('a failed submission shows a toast and the visitor can retry', async ({ page }) => {
    await openTemplate(page, 'poll');
    await page.getByLabel('Friday').check();
    await failNextWrite(page, 'responses', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Submit' }).click();
    await expect(page.getByRole('alert')).toContainText(/could not be saved/i);
    await page.getByRole('button', { name: 'Submit' }).click();
    await expect(page.getByText('Thanks, your answers are saved.')).toBeVisible();
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'poll', { theme: 'light' });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
  });
});
