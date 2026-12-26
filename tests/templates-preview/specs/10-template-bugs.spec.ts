import { test, expect } from '@playwright/test';
import { failNextWrite, horizontalOverflow, openTemplate } from '../helpers/preview';

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

const ROADMAP = {
  items: {
    r1: { title: 'Design system', lane: 'Design', start: day(-30), end: day(5), progress: 100 },
    r2: { title: 'Auth revamp', lane: 'Platform', start: day(-20), end: day(25), progress: 70 },
    r3: { title: 'Mobile app beta', lane: 'Mobile', start: day(-5), end: day(60), progress: 40 },
    r4: { title: 'Public API v2', lane: 'Platform', start: day(10), end: day(70), progress: 15 },
    r5: { title: 'Analytics dashboard with a long name that is far too long', lane: 'Data', start: day(20), end: day(90), progress: 0 },
  },
};

test.describe('poll', () => {
  test('keeps the confirmation visible after a submission', async ({ page }) => {
    await openTemplate(page, 'poll');
    await page.getByLabel('Wednesday').check();
    await page.getByRole('button', { name: 'Submit' }).click();
    await expect(page.getByText('Thanks, your answers are saved.')).toBeVisible();
    await page.waitForTimeout(300);
    await expect(page.getByText('Thanks, your answers are saved.')).toBeVisible();
  });

  test('reports a failed submission and lets the visitor retry', async ({ page }) => {
    await openTemplate(page, 'poll');
    await page.getByLabel('Friday').check();
    await failNextWrite(page, 'responses', 'put', 500, 'INTERNAL');
    const submit = page.getByRole('button', { name: 'Submit' });
    await submit.click();
    await expect(page.getByRole('alert')).toContainText(/could not|failed|try again/i);
    await expect(submit).toBeEnabled();
  });
});

test.describe('scrolly', () => {
  test('the meter fill tracks the active step value', async ({ page }) => {
    await openTemplate(page, 'scrolly');
    const ratio = await page.locator('#fill').evaluate((el) => el.getBoundingClientRect().width / (el.parentElement as HTMLElement).getBoundingClientRect().width);
    const value = Number((await page.locator('#value').textContent())?.replace('%', ''));
    expect(value).toBeLessThan(100);
    expect(Math.round(ratio * 100)).toBe(value);
  });
});

test.describe('roadmap', () => {
  test('stays readable on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openTemplate(page, 'roadmap', { seed: ROADMAP });
    expect(await horizontalOverflow(page)).toBe(0);
    const tallest = await page.locator('.ev').evaluateAll((rows) => Math.max(...rows.map((r) => r.getBoundingClientRect().height)));
    expect(tallest).toBeLessThan(120);
  });

  test('draws each lane label once', async ({ page }) => {
    await openTemplate(page, 'roadmap', { seed: ROADMAP });
    await expect(page.locator('#gantt text', { hasText: /^Platform$/ })).toHaveCount(1);
  });

  test('never clips a bar label', async ({ page }) => {
    await openTemplate(page, 'roadmap', { seed: ROADMAP });
    const clipped = await page.locator('#gantt').evaluate((svgEl) => {
      const width = (svgEl as SVGSVGElement).width.baseVal.value;
      return Array.from(svgEl.querySelectorAll('text'))
        .filter((t) => { const b = (t as SVGTextElement).getBBox(); return b.x + b.width > width; })
        .map((t) => t.textContent);
    });
    expect(clipped).toEqual([]);
  });
});

test.describe('app-db', () => {
  test('offers no write controls to readers', async ({ page }) => {
    await openTemplate(page, 'app-db', { role: 'read', seed: { metrics: { m1: { label: 'Sprint 1', value: 24 } } } });
    await expect(page.getByText('Sprint 1')).toBeVisible();
    await expect(page.locator('#entry-form')).toBeHidden();
    await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
  });

  test('reports a failed write', async ({ page }) => {
    await openTemplate(page, 'app-db');
    await failNextWrite(page, 'metrics', 'put', 500, 'INTERNAL');
    await page.getByRole('button', { name: 'New metric' }).click();
    await page.locator('#label-in').fill('Sprint 9');
    await page.getByRole('button', { name: 'Add' }).click();
    await expect(page.getByRole('alert')).toContainText(/could not|failed|try again/i);
  });
});

test.describe('okr', () => {
  test('tells the user when a concurrent edit wins', async ({ page }) => {
    await openTemplate(page, 'okr', {
      seed: { objectives: { o1: { title: 'Delight customers', status: 'ok', krs: [{ title: 'NPS above 50', start: 30, target: 50, current: 40 }] } } },
    });
    await failNextWrite(page, 'objectives', 'put', 409, 'CONFLICT');
    await page.getByLabel('Status').selectOption({ index: 1 });
    await expect(page.getByRole('alert')).toContainText(/someone else|changed/i);
  });
});

test.describe('status', () => {
  test('spaces the sections of the status page', async ({ page }) => {
    await openTemplate(page, 'status', {
      seed: {
        components: { c1: { name: 'API', status: 'operational', order: 1 }, c2: { name: 'Dashboard', status: 'degraded', order: 2 } },
        incidents: { i1: { title: 'Slow dashboard', phase: 'monitoring', created_at: Date.now(), updates: [] } },
      },
    });
    const gaps = await page.locator('#view').evaluate((view) => {
      const kids = Array.from(view.children).map((c) => c.getBoundingClientRect()).filter((r) => r.height > 0);
      return kids.slice(1).map((r, i) => r.top - kids[i].bottom);
    });
    expect(gaps.length).toBeGreaterThan(1);
    expect(Math.min(...gaps)).toBeGreaterThanOrEqual(8);
  });
});

test.describe('presentation', () => {
  test('going back hides the last revealed step, re-entering a slide starts fresh', async ({ page }) => {
    await openTemplate(page, 'presentation');
    const revealed = () => page.locator('.slide.active [data-step].revealed').count();
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
    expect(await revealed()).toBe(2);
    await page.keyboard.press('ArrowLeft');
    expect(await revealed()).toBe(1);
    await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('ArrowLeft');
    await expect(page.locator('#counter')).toHaveText(/^1 \//);
    await page.keyboard.press('ArrowRight');
    await expect(page.locator('#counter')).toHaveText(/^2 \//);
    expect(await revealed()).toBe(0);
  });

  test('prints one page per slide', async ({ page }) => {
    await openTemplate(page, 'presentation');
    const slides = await page.locator('.slide').count();
    await page.emulateMedia({ media: 'print' });
    const pdf = await page.pdf({ landscape: true, printBackground: true });
    const pages = (pdf.toString('latin1').match(/\/Type\s*\/Page[^s]/g) || []).length;
    expect(pages).toBe(slides);
  });
});

test.describe('document', () => {
  test('does not describe the retired null-origin sandbox', async ({ page }) => {
    await openTemplate(page, 'document');
    await expect(page.locator('body')).not.toContainText(/origin\s*=?\s*null|without allow-same-origin/i);
  });
});

test.describe('csv', () => {
  test('collapses the SQL panel when DuckDB is not installed', async ({ page }) => {
    await openTemplate(page, 'csv');
    await expect(page.locator('#duck')).toContainText(/not available/i);
    await expect(page.locator('#sql')).toBeHidden();
    await expect(page.locator('#run')).toBeHidden();
  });
});

test.describe('sheet', () => {
  test('a remote change never wipes what the user is typing in the formula bar', async ({ page }) => {
    await openTemplate(page, 'sheet');
    await page.locator('td[data-ref="C1"]').dispatchEvent('mousedown');
    const bar = page.locator('#bar');
    await bar.fill('=40+2');
    await page.evaluate(() => (window as unknown as { artefactDB: { put: (c: string, id: string, d: unknown) => Promise<unknown> } }).artefactDB.put('cells', 'A1', { v: '7' }));
    await expect(page.locator('td[data-ref="A1"]')).toHaveText('7');
    await expect(bar).toHaveValue('=40+2');
    await bar.press('Enter');
    await expect(page.locator('td[data-ref="C1"]')).toHaveText('42');
  });
});
