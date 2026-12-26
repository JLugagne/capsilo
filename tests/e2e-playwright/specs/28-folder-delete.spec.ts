import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { APP_URL, CleanupTracker, createArtefactAPI, DevUser, loginContext } from '../helpers/api';

const USER: DevUser = {
  email: `pw-folders-${Date.now()}@corp.io`,
  displayName: 'PW Folders',
  groups: ['engineering', 'platform'],
};

async function mkFolder(context: BrowserContext, tracker: CleanupTracker, name: string, parentId?: string): Promise<string> {
  const res = await context.request.post(`${APP_URL}/api/v1/folders`, { data: { name, parent_id: parentId } });
  expect(res.status(), await res.text()).toBe(201);
  return tracker.trackFolder(((await res.json()) as { id: string }).id);
}

async function artefactStatus(context: BrowserContext, id: string): Promise<number> {
  return (await context.request.get(`${APP_URL}/api/v1/artefacts/${id}`)).status();
}

async function trashedIds(context: BrowserContext): Promise<string[]> {
  const res = await context.request.get(`${APP_URL}/api/v1/trash`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { artefact: { id: string } }[]).map((t) => t.artefact.id);
}

async function openDeleteModal(page: Page, name: string) {
  await page.goto(APP_URL, { waitUntil: 'networkidle' });
  const row = page.locator('.dash-folder-row', { has: page.getByRole('button', { name, exact: true }) });
  await expect(row).toBeVisible({ timeout: 15_000 });
  await row.getByRole('button', { name: 'Delete folder' }).click();
  const modal = page.getByTestId('delete-folder-modal');
  await expect(modal).toBeVisible();
  return modal;
}

test.describe('28 — deleting a folder asks what happens to its artefacts', () => {
  const tracker = new CleanupTracker();
  test.afterEach(async ({ context }) => tracker.cleanup(context));

  test('the sidebar no longer lists the SSO groups as chips', async ({ page, context }) => {
    await loginContext(context, USER);
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await expect(page.locator('.dash-user-name')).toHaveText(USER.displayName);
    await expect(page.locator('.dash-group')).toHaveCount(0);
    await expect(page.locator('.dash-user-text')).toHaveAttribute('title', 'Groups: engineering, platform');
  });

  test('cancel keeps everything; "Delete the artefacts too" trashes the folder tree contents', async ({ page, context }) => {
    await loginContext(context, USER);
    const name = `PW doomed ${Date.now()}`;
    const doomed = await mkFolder(context, tracker, name);
    const child = await mkFolder(context, tracker, `${name} child`, doomed);
    const a = await createArtefactAPI(context, tracker, { title: 'PW in folder', folder_id: doomed, files: [{ path: 'index.html', content: '<p>a</p>' }] });
    const b = await createArtefactAPI(context, tracker, { title: 'PW in child', folder_id: child, files: [{ path: 'index.html', content: '<p>b</p>' }] });

    let modal = await openDeleteModal(page, name);
    await expect(modal).toContainText('2 artefacts and 1 subfolder');
    await modal.getByRole('button', { name: 'Cancel' }).click();
    await expect(modal).toHaveCount(0);
    expect(await artefactStatus(context, a.id)).toBe(200);

    modal = await openDeleteModal(page, name);
    await expect(modal.getByTestId('folder-keep-contents')).toBeChecked();
    await modal.getByTestId('folder-delete-contents').check();
    await expect(modal.getByTestId('confirm-delete-folder')).toHaveText(/Delete folder and artefacts/);
    await modal.getByTestId('confirm-delete-folder').click();
    await expect(modal).toHaveCount(0);
    await expect(page.getByText(/2 artefacts moved to the trash/)).toBeVisible();
    await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0);

    expect(await artefactStatus(context, a.id)).toBe(404);
    expect(await artefactStatus(context, b.id)).toBe(404);
    const trashed = await trashedIds(context);
    expect(trashed).toEqual(expect.arrayContaining([a.id, b.id]));
  });

  test('the default keeps the artefacts at the root', async ({ page, context }) => {
    await loginContext(context, USER);
    const name = `PW keep ${Date.now()}`;
    const folder = await mkFolder(context, tracker, name);
    const a = await createArtefactAPI(context, tracker, { title: 'PW kept', folder_id: folder, files: [{ path: 'index.html', content: '<p>k</p>' }] });

    const modal = await openDeleteModal(page, name);
    await expect(modal).toContainText('1 artefact.');
    await modal.getByTestId('confirm-delete-folder').click();
    await expect(modal).toHaveCount(0);

    const res = await context.request.get(`${APP_URL}/api/v1/artefacts/${a.id}`);
    expect(res.status()).toBe(200);
    expect(((await res.json()) as { artefact: { folder_id?: string | null } }).artefact.folder_id ?? null).toBeNull();
    expect(await trashedIds(context)).not.toContain(a.id);
  });
});
