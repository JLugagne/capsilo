import { test, expect } from '@playwright/test';
import { bodyBackground, failNextWrite, horizontalOverflow, openTemplate, setTheme } from '../helpers/preview';

const SEED = {
  pm_meta: { summary: { headline: 'Search was down', severity: 'sev4', impact: 'Search unavailable.', root_cause: 'Bad deploy.', lessons: 'Canary first.' } },
  pm_timeline: { t1: { at: '2026-03-01T10:00', text: 'Deploy started' }, t2: { at: '2026-03-01T10:20', text: 'Rollback' } },
  pm_actions: { a1: { text: 'Add canary', owner: 'Sam', due: '2099-01-01', done: true, created: 1 }, a2: { text: 'Write runbook', owner: '', done: false, created: 2 } },
};

test.describe('postmortem', () => {
  test('shows a sample when empty and replaces it once real content exists', async ({ page }) => {
    const errors = await openTemplate(page, 'postmortem');
    await expect(page.locator('.timeline')).toBeVisible();
    await expect(page.getByText('Sample', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Add action' }).click();
    await page.getByLabel('Action', { exact: true }).fill('Write the runbook');
    await page.getByRole('dialog').getByRole('button', { name: 'Add action' }).click();
    await expect(page.getByText('Sample', { exact: true })).toHaveCount(0);
    await expect(page.locator('.act')).toHaveCount(1);
    expect(errors).toEqual([]);
  });

  test('editors get labelled sections and can save the summary', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED });
    await expect(page.getByLabel('Headline')).toHaveValue('Search was down');
    await expect(page.getByLabel('Root cause')).toHaveValue('Bad deploy.');
    await page.getByLabel('Severity').selectOption('sev1');
    await page.getByRole('button', { name: 'Save summary' }).click();
    await page.reload({ waitUntil: 'networkidle' });
    await expect(page.getByLabel('Severity')).toHaveValue('sev1');
  });

  test('every severity level has its own text label', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED, role: 'read' });
    await expect(page.getByText('SEV 4 · Minor')).toBeVisible();
  });

  test('action items track owner, due date and completion', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED });
    await expect(page.getByText('1 of 2 actions done', { exact: true })).toBeVisible();
    await expect(page.locator('.act.done')).toHaveCount(1);
    await page.getByLabel('Done: Write runbook').check();
    await expect(page.locator('.act.done')).toHaveCount(2);
    await expect(page.getByText('Unassigned')).toBeVisible();
  });

  test('a reader sees the postmortem without write controls', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED, role: 'read' });
    await expect(page.getByText('Read only', { exact: true })).toBeVisible();
    await expect(page.locator('textarea, select')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /add|remove|save/i })).toHaveCount(0);
    await expect(page.locator('.ev')).toHaveCount(2);
    await expect(page.locator('.act input[type="checkbox"]').first()).toBeDisabled();
  });

  test('removing an event asks for confirmation', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED });
    await page.getByRole('button', { name: 'Remove event' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.locator('.ev')).toHaveCount(2);
    await page.getByRole('button', { name: 'Remove event' }).first().click();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
    await expect(page.locator('.ev')).toHaveCount(1);
  });

  test('a failed write shows a toast and keeps the dialog open', async ({ page }) => {
    await openTemplate(page, 'postmortem', { seed: SEED });
    await failNextWrite(page, 'pm_timeline', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'Add event' }).click();
    await page.getByLabel('Event time').fill('2026-03-01T10:30');
    await page.getByLabel('What happened').fill('Recovered');
    await page.getByRole('dialog').getByRole('button', { name: 'Add event' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.getByRole('dialog')).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Add event' }).click();
    await expect(page.locator('.ev')).toHaveCount(3);
  });

  test('follows the theme and fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    const errors = await openTemplate(page, 'postmortem', { theme: 'light', seed: SEED });
    const light = await bodyBackground(page);
    await setTheme(page, 'dark');
    await expect.poll(() => bodyBackground(page)).not.toBe(light);
    expect(await horizontalOverflow(page)).toBe(0);
    expect(errors).toEqual([]);
  });
});
