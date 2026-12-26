import { test, expect, type Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, loginContext, watchPageErrors } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS = '<img src=x onerror=alert(1)>';

test.describe('22 — data templates (CSV explorer, spreadsheet, calculator, OpenAPI, notebook, status page)', () => {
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
      csv: 'table.data',
      sheet: 'table.grid td[data-ref="A1"]',
      calculator: '.kpi',
      openapi: '.op',
      notebook: '.cell',
      status: '.banner',
    };
    for (const [tpl, selector] of Object.entries(checks)) {
      const frame = await open(page, context, tpl, `PW ${tpl} ${XSS}`);
      await expect(frame.locator(selector).first()).toBeVisible({ timeout: 20_000 });
      expect(await frame.locator('img[src="x"]').count()).toBe(0);
    }
    expect(dialogs).toEqual([]);
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });

  test('spreadsheet evaluates formulas, cycles and errors', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'sheet', 'PW sheet');
    const bar = frame.locator('#bar');
    const set = async (ref: string, value: string) => {
      await frame.locator(`td[data-ref="${ref}"]`).dispatchEvent('mousedown');
      await bar.fill(value);
      await bar.press('Enter');
    };
    await set('A1', '10');
    await set('A2', '32');
    await set('A3', '=SUM(A1:A2)*2');
    await set('B1', '=B1+1');
    await set('B2', '=1/0');
    await expect(frame.locator('td[data-ref="A3"]')).toHaveText('84');
    await expect(frame.locator('td[data-ref="B1"]')).toHaveText('#CYCLE!');
    await expect(frame.locator('td[data-ref="B2"]')).toHaveText('#DIV/0!');
    await set('C1', XSS);
    await expect(frame.locator('td[data-ref="C1"]')).toHaveText(XSS);
    expect(await frame.locator('img[src="x"]').count()).toBe(0);
  });

  test('notebook runs the safe expression language and never reaches JavaScript globals', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'notebook', 'PW notebook');
    await expect(frame.locator('.cell')).toHaveCount(4, { timeout: 20_000 });
    await expect(frame.locator('.out').first()).toContainText('7612.26');
    await frame.locator('#add-calc').click();
    await expect(frame.locator('.cell')).toHaveCount(5);
    const last = frame.locator('.cell').last();
    await last.getByRole('button', { name: 'Edit' }).click();
    await last.locator('textarea').fill('window');
    await last.getByRole('button', { name: 'Save' }).click();
    await expect(frame.locator('.cell').last().locator('.out.err')).toContainText('Unknown name');
  });

  test('notebook chart draws its line and axes in a colour that contrasts with the chart background', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'notebook', 'PW notebook chart');
    const svg = frame.locator('.stage svg').first();
    const line = svg.locator('[aria-label="line"] path').first();
    await expect(line).toBeVisible({ timeout: 20_000 });
    const colours = await svg.evaluate((el) => {
      const path = el.querySelector('[aria-label="line"] path') as SVGPathElement;
      const tick = el.querySelector('[aria-label="y-axis tick label"] text, [aria-label="y-axis tick label"]') as SVGElement;
      return {
        background: getComputedStyle(el).backgroundColor,
        stroke: getComputedStyle(path).stroke,
        label: getComputedStyle(tick).fill,
      };
    });
    expect(colours.stroke).not.toBe(colours.background);
    expect(colours.label).not.toBe(colours.background);
  });

  test('calculator has chart zoom controls and fullscreen', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'calculator', 'PW calculator');
    await expect(frame.locator('#chart polyline.net')).toBeVisible({ timeout: 20_000 });
    await frame.locator('#zin').click();
    await expect(frame.locator('#chart g.plot')).toHaveAttribute('transform', /scale\(1\.25\)/);
    await expect(frame.locator('#zfull')).toBeVisible();
  });

  test('status page lets an editor open incidents and publish release notes', async ({ page, context }) => {
    await loginContext(context, ALICE);
    const frame = await open(page, context, 'status', 'PW status');
    await frame.getByRole('button', { name: 'Report incident' }).click();
    await frame.getByLabel('Incident title').fill(XSS);
    await frame.getByRole('button', { name: 'Open incident' }).click();
    await expect(frame.locator('.inc h3').first()).toContainText(XSS);
    expect(await frame.locator('img[src="x"]').count()).toBe(0);
    expect(await frame.locator('#view').innerText()).not.toContain('[object ');
    await frame.locator('#tab-log').click();
    await frame.getByRole('button', { name: 'New entry' }).click();
    await frame.getByLabel('Entry title').fill('Faster search');
    await frame.getByRole('button', { name: 'Publish entry' }).click();
    await expect(frame.locator('.entry h3').first()).toContainText('Faster search');
  });
});
