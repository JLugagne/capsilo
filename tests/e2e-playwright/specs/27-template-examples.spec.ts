import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { APP_URL, DevUser, loginContext, loginViaUI } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

// A fresh user per run: the automatic seeding happens only once per user, ever.
const FRESH: DevUser = {
  email: `pw-examples-${Date.now()}@corp.io`,
  displayName: 'PW Examples',
  groups: ['engineering'],
};

interface Folder {
  id: string;
  name: string;
  parent_id?: string | null;
}

interface Summary {
  id: string;
  title: string;
  description: string;
  public_access: string;
  org_access: string;
}

async function exampleTemplateCount(context: BrowserContext): Promise<number> {
  const res = await context.request.get(`${APP_URL}/api/v1/templates`);
  expect(res.status()).toBe(200);
  const list = (await res.json()) as { scope: string }[];
  return list.filter((t) => t.scope === 'builtin' || t.scope === 'admin').length;
}

async function examplesFolder(context: BrowserContext): Promise<Folder | undefined> {
  const res = await context.request.get(`${APP_URL}/api/v1/folders`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as Folder[]).find((f) => f.name === 'Examples' && !f.parent_id);
}

async function examplesIn(context: BrowserContext, folderId: string): Promise<Summary[]> {
  const res = await context.request.get(`${APP_URL}/api/v1/artefacts?folder_id=${encodeURIComponent(folderId)}`);
  expect(res.status()).toBe(200);
  return (await res.json()) as Summary[];
}

function folderButton(page: Page) {
  return page.locator('.dash-folder-row').getByRole('button', { name: 'Examples', exact: true });
}

function waitForEnsure(page: Page) {
  return page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/v1/examples/ensure'));
}

test.describe.serial('27 — template examples folder', () => {
  test('a fresh user gets an Examples folder with one artefact per template, and an example opens in the viewer', async ({
    page,
    context,
  }) => {
    const ensured = waitForEnsure(page);
    await loginViaUI(page, FRESH);
    const ensure = await ensured;
    expect(ensure.status()).toBe(200);
    expect(ensure.headers()['cache-control']).toBe('no-store');
    const seeded = (await ensure.json()) as { seeded: boolean; added: number; failed: string[] };
    expect(seeded.seeded).toBe(true);
    expect(seeded.failed).toEqual([]);

    const expected = await exampleTemplateCount(context);
    expect(expected).toBeGreaterThan(0);
    expect(seeded.added).toBe(expected);

    await expect(folderButton(page)).toBeVisible({ timeout: 15_000 });
    await folderButton(page).click();
    await expect(page.locator('h1.dash-title')).toHaveText('Examples');
    await expect(page.locator('article.dash-card')).toHaveCount(expected, { timeout: 15_000 });

    const folder = await examplesFolder(context);
    expect(folder).toBeTruthy();
    const examples = await examplesIn(context, folder!.id);
    expect(examples).toHaveLength(expected);
    for (const a of examples) {
      expect(a.description).toBe(`Example created from the ${a.title} template`);
      expect(a.public_access).toBe('none');
      expect(a.org_access).toBe('none');
    }

    await page.goto(`${APP_URL}/a/${examples[0].id}`, { waitUntil: 'networkidle' });
    await expect(page.locator(FRAME)).toBeVisible({ timeout: 15_000 });
    await expect(page.frameLocator(FRAME).locator('body')).toBeAttached({ timeout: 15_000 });
  });

  test('deleting the folder and reloading does not bring it back', async ({ page, context }) => {
    await loginContext(context, FRESH);
    expect(await examplesFolder(context)).toBeTruthy();

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    const row = page.locator('.dash-folder-row', { has: page.getByRole('button', { name: 'Examples', exact: true }) });
    await expect(row).toBeVisible({ timeout: 15_000 });
    await row.getByRole('button', { name: 'Delete folder' }).click();
    const modal = page.getByTestId('delete-folder-modal');
    await expect(modal.getByTestId('folder-keep-contents')).toBeChecked();
    await modal.getByTestId('confirm-delete-folder').click();
    await expect(modal).toHaveCount(0);
    await expect(folderButton(page)).toHaveCount(0);

    const ensured = waitForEnsure(page);
    await page.reload({ waitUntil: 'networkidle' });
    const ensure = await ensured;
    expect(ensure.status()).toBe(200);
    expect(((await ensure.json()) as { seeded: boolean }).seeded).toBe(false);
    await expect(page.getByRole('button', { name: /New artefact/i })).toBeVisible();
    await expect(folderButton(page)).toHaveCount(0);
    expect(await examplesFolder(context)).toBeUndefined();

    const res = await context.request.get(`${APP_URL}/api/v1/artefacts`);
    expect(res.status()).toBe(200);
    const atRoot = ((await res.json()) as Summary[]).filter((a) => a.description === `Example created from the ${a.title} template`);
    expect(atRoot).toHaveLength(await exampleTemplateCount(context));
  });

  test('"Add examples" restores the folder and its examples', async ({ page, context }) => {
    await loginContext(context, FRESH);
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await expect(folderButton(page)).toHaveCount(0);
    const expected = await exampleTemplateCount(context);

    const added = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/v1/examples'));
    await page.getByTestId('add-examples').click();
    const res = await added;
    expect(res.status()).toBe(200);
    const restored = (await res.json()) as { added: number; restored: number };
    expect(restored.added).toBe(0);
    expect(restored.restored).toBe(expected);

    await expect(folderButton(page)).toBeVisible({ timeout: 15_000 });
    await folderButton(page).click();
    await expect(page.locator('article.dash-card')).toHaveCount(expected, { timeout: 15_000 });

    const again = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/v1/examples'));
    await page.getByTestId('add-examples').click();
    const second = (await (await again).json()) as { added: number; restored: number };
    expect(second.added).toBe(0);
    expect(second.restored).toBe(0);
    await expect(page.locator('article.dash-card')).toHaveCount(expected);

    const folder = await examplesFolder(context);
    expect(folder).toBeTruthy();
    for (const a of await examplesIn(context, folder!.id)) {
      await context.request.delete(`${APP_URL}/api/v1/artefacts/${a.id}`).catch(() => {});
    }
    await context.request.delete(`${APP_URL}/api/v1/folders/${folder!.id}`).catch(() => {});
  });
});

test.describe('27 — template examples seeding feedback', () => {
  test('a seeding run that adds nothing still refreshes the dashboard and reports the failed examples', async ({ page }) => {
    const user: DevUser = {
      email: `pw-examples-failed-${Date.now()}@corp.io`,
      displayName: 'PW Examples Failed',
      groups: ['engineering'],
    };
    let markInitialLoad: () => void = () => {};
    const initialLoad = new Promise<void>((resolve) => {
      markInitialLoad = resolve;
    });
    page.on('response', (r) => {
      if (r.request().method() === 'GET' && r.url().endsWith('/api/v1/folders')) markInitialLoad();
    });
    let ensureAnswered = false;
    await page.route('**/api/v1/examples/ensure', async (route) => {
      await initialLoad;
      ensureAnswered = true;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ seeded: true, folder_id: '00000000-0000-4000-8000-000000000000', added: 0, failed: ['kanban'] }),
      });
    });
    const refreshed = page.waitForRequest(
      (r) => ensureAnswered && r.method() === 'GET' && r.url().endsWith('/api/v1/folders'),
      { timeout: 15_000 },
    );

    await loginViaUI(page, user);

    await refreshed;
    await expect(page.locator('.toast-error', { hasText: /could not be created/ })).toBeVisible({ timeout: 10_000 });
  });
});
