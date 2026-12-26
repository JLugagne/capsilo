import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  CleanupTracker,
  createArtefactAPI,
  loginViaUI,
  watchPageErrors,
} from '../helpers/api';

test.describe('01 — Auth, Folders & Single-Domain /a/<uuid> + /edit/a/<uuid> Routing', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('dev login, folder CRUD, /a/<uuid> viewer and /edit/a/<uuid> studio all stay on the single dashboard domain', async ({
    page,
    context,
  }) => {
    await loginViaUI(page, ALICE);
    const getErrors = watchPageErrors(page);
    await expect(page.getByText('My artefacts').first()).toBeVisible();
    await expect(page.getByText('Public links').first()).toBeVisible();
    await expect(page.getByText('Shared with me').first()).toBeVisible();

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Open Links Check',
      description: 'Single-domain URL check for /a/<uuid> and /edit/a/<uuid>',
      files: [
        {
          path: 'index.html',
          mime_type: 'text/html',
          content:
            '<!doctype html><html><head><title>Open Check</title></head><body><h1 id="ok">SINGLE_DOMAIN_OK</h1></body></html>',
        },
      ],
    });
    expect(art.render_url).toBe(`${APP_URL}/a/${art.id}`);
    expect(art.render_url).not.toContain('render.');

    // Reload dashboard so card appears
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    const card = page.locator('article', { hasText: 'PW Open Links Check' });
    await expect(card).toBeVisible();

    // 1. Clicking the grid card opens the isolated viewer /a/<uuid> in a new tab on the SAME domain (inside opaque sandboxed iframe!)
    const [gridPopup] = await Promise.all([
      page.waitForEvent('popup'),
      card.click(),
    ]);
    await gridPopup.waitForLoadState('networkidle');
    expect(gridPopup.url()).toBe(`${APP_URL}/a/${art.id}`);
    await expect(
      gridPopup.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#ok'),
    ).toHaveText('SINGLE_DOMAIN_OK', { timeout: 10_000 });

    // Clicking "Edit" in the /a/<uuid> viewer switches cleanly to /edit/a/<uuid>
    await gridPopup.getByRole('button', { name: /^Edit$/i }).click();
    await expect(gridPopup).toHaveURL(`${APP_URL}/edit/a/${art.id}`);
    await expect(gridPopup.locator('.cm-editor')).toBeVisible({ timeout: 10_000 });
    await gridPopup.close();

    // 2. Switch to list view: default row click also opens the isolated viewer in a new tab
    await page.locator('header .segmented').last().locator('button').nth(1).click();
    const row = page.locator('table.list-table tbody tr', { hasText: 'PW Open Links Check' });
    await expect(row).toBeVisible();

    const [listPopup] = await Promise.all([
      page.waitForEvent('popup'),
      row.click(),
    ]);
    await listPopup.waitForLoadState('networkidle');
    expect(listPopup.url()).toBe(`${APP_URL}/a/${art.id}`);
    await expect(
      listPopup.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#ok'),
    ).toHaveText('SINGLE_DOMAIN_OK', { timeout: 10_000 });
    await listPopup.close();

    // 3. Row "Edit" opens Studio -> verify URL is /edit/a/<uuid>, URL pill shows /a/<uuid>, and "Open isolated" opens /a/<uuid>
    await row.getByRole('button', { name: /^Edit$/i }).click();
    await expect(page).toHaveURL(`${APP_URL}/edit/a/${art.id}`);
    await expect(page.locator('.url-pill')).toContainText(`${APP_URL}/a/${art.id}`);

    const [studioPopup] = await Promise.all([
      page.waitForEvent('popup'),
      page.getByRole('button', { name: /Open isolated/i }).click(),
    ]);
    await studioPopup.waitForLoadState('networkidle');
    expect(studioPopup.url()).toBe(`${APP_URL}/a/${art.id}`);
    await expect(
      studioPopup.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#ok'),
    ).toHaveText('SINGLE_DOMAIN_OK', { timeout: 10_000 });
    await studioPopup.close();

    // 4. Folder creation via sidebar UI
    await page.getByRole('button', { name: /My artefacts/i }).click();
    const folderName = `PW-Folder-${Date.now()}`;
    await page.getByTitle('New folder').click();
    await page.getByPlaceholder('Folder name…').fill(folderName);
    await page.getByPlaceholder('Folder name…').press('Enter');
    const folderItem = page.locator('.nav-item', { hasText: folderName });
    await expect(folderItem).toBeVisible();

    const foldersRes = await context.request.get(`${APP_URL}/api/v1/folders`);
    const folders = await foldersRes.json();
    const createdFolder = folders.find((f: { name: string }) => f.name === folderName);
    if (createdFolder) tracker.trackFolder(createdFolder.id);

    expect(getErrors()).toEqual([]);
  });
});
