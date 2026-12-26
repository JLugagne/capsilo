import { test, expect, type Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS = '<img src=x onerror=alert(1)>';

test.describe('21 — collaborative templates (kanban, poll, retro, availability, OKR, mind map)', () => {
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
      kanban: '.col[data-col="todo"]',
      poll: '.q h3',
      retro: '.col h2',
      availability: '.cell',
      okr: '#list',
      mindmap: '#svg .node.root',
    };
    for (const [tpl, selector] of Object.entries(checks)) {
      const frame = await open(page, context, tpl, `PW ${tpl} ${XSS}`);
      await expect(frame.locator(selector).first()).toBeVisible({ timeout: 20_000 });
      expect(await frame.locator('img[src="x"]').count()).toBe(0);
    }
    expect(dialogs).toEqual([]);
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });

  test('kanban cards persist and moved cards change column; hostile text is inert', async ({ page, context }) => {
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'kanban', 'PW kanban');
    const todo = frame.locator('.col[data-col="todo"]');
    await todo.locator('input').fill(XSS);
    await todo.locator('button[type="submit"]').click();
    await expect(todo.locator('.card p')).toHaveText(XSS);
    expect(await frame.locator('img[src="x"]').count()).toBe(0);
    await todo.locator('.card button[aria-label="Move right"]').click();
    await expect(frame.locator('.col[data-col="doing"] .card p')).toHaveText(XSS);
    expect(dialogs).toEqual([]);
  });

  test('poll answers show up in the results and the questions can be edited by the owner', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'poll', 'PW poll');
    await frame.locator('input[type="radio"]').first().check();
    await frame.getByRole('button', { name: 'Submit' }).click();
    await frame.locator('#tab-results').click();
    await expect(frame.getByText('1 response', { exact: true })).toBeVisible({ timeout: 15_000 });
    await frame.locator('#tab-edit').click();
    await expect(frame.locator('.bq').first()).toBeVisible();
  });

  test('retro notes, votes and the OKR progress update live', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const retro = await open(page, context, 'retro', 'PW retro');
    const first = retro.locator('.col').first();
    await first.locator('textarea').fill('Shipped on time');
    await first.getByRole('button', { name: 'Add' }).click();
    await expect(first.locator('.stk p')).toHaveText('Shipped on time');
    await first.locator('.stk button[aria-label="Vote"]').click();
    await expect(first.locator('.stk button[aria-label="Vote"]')).toContainText('1');
    await expect(retro.locator('#votes-left')).toContainText('4');

    const okr = await open(page, context, 'okr', 'PW okr');
    await okr.locator('#obj-title').fill('Grow');
    await okr.getByRole('button', { name: 'Add objective' }).click();
    await okr.getByRole('button', { name: 'Add key result', exact: true }).click();
    await okr.getByLabel('Key result', { exact: true }).fill('Signups');
    await okr.getByRole('button', { name: 'Save key result' }).click();
    const input = okr.locator('.kr input[type="number"]').first();
    await input.fill('50');
    await input.blur();
    await expect(okr.locator('.kr .pct')).toHaveText('50%');
  });

  test('mind map grows, switches to the org chart and has fullscreen', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'mindmap', 'PW mindmap');
    await frame.locator('#svg .node.root').click();
    const before = await frame.locator('#svg .node').count();
    await frame.locator('#add-child').click();
    await expect(frame.locator('#svg .node')).toHaveCount(before + 1);
    await frame.locator('#label').fill(XSS);
    await expect(frame.locator('#svg .node title').last()).toHaveText(XSS);
    expect(await frame.locator('img[src="x"]').count()).toBe(0);
    await frame.locator('#layout').click();
    await expect(frame.locator('#layout')).toHaveText('Mind map');
    await frame.locator('#fullscreen').click();
    await expect(frame.locator('#stage.max')).toBeVisible();
  });

  test('availability painting is saved and shown in the group view', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'availability', 'PW availability');
    await frame.locator('.cell').first().dispatchEvent('pointerdown', { pointerType: 'mouse', button: 0 });
    await frame.getByRole('button', { name: 'Save my availability' }).click();
    await frame.locator('#tab-group').click();
    await expect(frame.locator('.cell.best').first()).toBeVisible({ timeout: 15_000 });
  });
});
