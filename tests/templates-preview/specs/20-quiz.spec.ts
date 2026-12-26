import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  questions: {
    'q-1': { question: 'Capital of France?', choices: ['Paris', 'Rome'], answer: 0, order: 1 },
    'q-2': { question: '2 + 2?', choices: ['3', '4'], answer: 1, order: 2 },
  },
  cards: { 'c-1': { front: 'Front text', back: 'Back text', order: 1 } },
  checklist: { 'k-1': { text: 'Read the handbook', order: 1 } },
};

test.describe('quiz', () => {
  test('sample shown when empty; a real question replaces it and is the only one scored', async ({ page }) => {
    const errors = await openTemplate(page, 'quiz', { role: 'owner' });
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toBeVisible();
    await page.locator('#tab-quiz').click();
    await expect(page.getByText('Question 1 of 3')).toBeVisible();
    await page.locator('#tab-edit').click();
    await page.locator('input[aria-label="Question"]').fill('2+2?');
    await page.locator('textarea[aria-label="Choices"]').fill('3\n4');
    await page.locator('input[aria-label="Correct choice number"]').fill('2');
    await page.getByRole('button', { name: 'Add question' }).click();
    await page.locator('#tab-quiz').click();
    await expect(page.getByText('Question 1 of 1')).toBeVisible();
    await page.locator('.choice').nth(1).click();
    await page.getByRole('button', { name: 'Finish' }).click();
    await expect(page.locator('#result')).toHaveText('Score: 1 / 1');
    expect(errors).toEqual([]);
  });

  test('keep this sample saves the questions', async ({ page }) => {
    await openTemplate(page, 'quiz', { role: 'editor' });
    await page.locator('#tab-quiz').click();
    await page.getByRole('button', { name: 'Keep this sample' }).click();
    await expect(page.locator('.oa-badge', { hasText: 'Sample' })).toHaveCount(0);
    await expect(page.getByText('Question 1 of 3')).toBeVisible();
  });

  test('reader has no Edit tab and no write controls but can take the quiz', async ({ page }) => {
    await openTemplate(page, 'quiz', { role: 'read', seed: SEED });
    await expect(page.locator('#tab-edit')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /Remove/ })).toHaveCount(0);
    await page.locator('#tab-quiz').click();
    await page.locator('.choice').nth(1).click();
    await expect(page.locator('.choice.bad')).toContainText('Your answer');
    await expect(page.locator('.choice.good')).toContainText('Correct');
    await page.getByRole('button', { name: 'Next question' }).click();
    await page.locator('.choice').nth(1).click();
    await page.getByRole('button', { name: 'Finish' }).click();
    await expect(page.locator('#result')).toHaveText('Score: 1 / 2');
  });

  test('flashcards flip and onboarding progress is kept', async ({ page }) => {
    await openTemplate(page, 'quiz', { role: 'read', seed: SEED });
    await page.locator('#card').click();
    await expect(page.locator('#card')).toContainText('Back text');
    await page.locator('#tab-onboarding').click();
    await page.getByLabel('Read the handbook').check();
    await expect(page.getByText('All done!')).toBeVisible();
  });

  test('delete asks for confirmation; a failed write toasts and keeps the UI usable', async ({ page }) => {
    await openTemplate(page, 'quiz', { role: 'owner', seed: SEED });
    await page.locator('#tab-quiz').click();
    await page.getByRole('button', { name: 'Remove question' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.choice')).toHaveCount(2);
    await failNextWrite(page, 'questions', 'delete', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Remove question' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(page.locator('.oa-toast')).toBeVisible();
    await expect(page.getByText('Question 1 of 2')).toBeVisible();
    await page.getByRole('button', { name: 'Remove question' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(page.getByText('Question 1 of 1')).toBeVisible();
  });

  test('theme switch changes the background; no horizontal overflow on a phone', async ({ page }) => {
    await openTemplate(page, 'quiz', { theme: 'light', role: 'read', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    await page.setViewportSize({ width: 390, height: 800 });
    await page.locator('#tab-quiz').click();
    expect(await horizontalOverflow(page)).toBeLessThanOrEqual(0);
  });
});
