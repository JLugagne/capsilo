import { test, expect, type Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS = '<img src=x onerror=alert(1)>';

test.describe('23 — narrative templates (postmortem, ADR, roadmap, scrollytelling, quiz, tutorial)', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  async function open(page: Page, context: import('@playwright/test').BrowserContext, template: string, title: string) {
    const catalogue = await context.request.get(`${APP_URL}/api/v1/templates`);
    expect(catalogue.status()).toBe(200);
    const entry = ((await catalogue.json()) as { key: string; db_enabled: boolean }[]).find((t) => t.key === template);
    expect(entry, `template ${template} is in the catalogue`).toBeTruthy();
    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, { data: { template, title, db_enabled: entry!.db_enabled } });
    expect(res.status(), await res.text()).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);
    await page.goto(`${APP_URL}/a/${body.artefact.id}`, { waitUntil: 'networkidle' });
    return page.frameLocator(FRAME);
  }

  test('every template renders without page errors and hostile titles stay inert', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const checks: Record<string, string> = {
      postmortem: '.timeline',
      adr: '#search',
      roadmap: 'svg#gantt',
      scrolly: '.step',
      quiz: '#tab-cards',
      tutorial: '.tut',
    };
    for (const [tpl, selector] of Object.entries(checks)) {
      const frame = await open(page, context, tpl, `PW ${tpl} ${XSS}`);
      await expect(frame.locator(selector).first()).toBeVisible({ timeout: 20_000 });
      expect(await frame.locator('img[src="x"]').count()).toBe(0);
    }
    expect(dialogs).toEqual([]);
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });

  test('ADR keeps hostile text inert and numbers decisions', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'adr', 'PW adr');
    await frame.getByRole('button', { name: 'New decision' }).click();
    await frame.locator('input[aria-label="Decision title"]').fill(XSS);
    await frame.locator('button[type="submit"]').click();
    await expect(frame.locator('.adr h2')).toContainText('ADR-001');
    expect(await frame.locator('img[src="x"]').count()).toBe(0);
    expect(await frame.locator('#view').innerText()).not.toContain('[object ');
  });

  test('quiz scores a multiple-choice question', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'quiz', 'PW quiz');
    await frame.locator('#tab-edit').click();
    await frame.locator('input[aria-label="Question"]').fill('2+2?');
    await frame.locator('textarea[aria-label="Choices"]').fill('3\n4');
    await frame.locator('input[aria-label="Correct choice number"]').fill('2');
    await frame.getByRole('button', { name: 'Add question' }).click();
    await frame.locator('#tab-quiz').click();
    await frame.locator('.choice').nth(1).click();
    await frame.getByRole('button', { name: 'Finish' }).click();
    await expect(frame.locator('#result')).toHaveText('Score: 1 / 1');
  });
});
