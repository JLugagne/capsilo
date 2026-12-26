import { test, expect, type BrowserContext } from '@playwright/test';
import { APP_URL, CleanupTracker, createArtefactAPI, DevUser, loginContext } from '../helpers/api';

const USER: DevUser = {
  email: `pw-trash-${Date.now()}@corp.io`,
  displayName: 'PW Trash',
  groups: ['engineering'],
};

async function trashedIds(context: BrowserContext): Promise<string[]> {
  const res = await context.request.get(`${APP_URL}/api/v1/trash`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { artefact: { id: string } }[]).map((t) => t.artefact.id);
}

test.describe('29 — emptying the trash', () => {
  const tracker = new CleanupTracker();
  test.afterEach(async ({ context }) => tracker.cleanup(context));

  test('"Empty trash" asks for confirmation, then purges every trashed artefact and keeps live ones', async ({ page, context }) => {
    await loginContext(context, USER);
    const a = await createArtefactAPI(context, tracker, { title: 'PW trash A', files: [{ path: 'index.html', content: '<p>a</p>' }] });
    const b = await createArtefactAPI(context, tracker, { title: 'PW trash B', files: [{ path: 'index.html', content: '<p>b</p>' }] });
    const live = await createArtefactAPI(context, tracker, { title: 'PW trash live', files: [{ path: 'index.html', content: '<p>l</p>' }] });
    for (const id of [a.id, b.id]) {
      expect((await context.request.delete(`${APP_URL}/api/v1/artefacts/${id}`)).status()).toBe(204);
    }

    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.locator('.dash-nav-item', { hasText: 'Trash' }).click();
    await expect(page.getByText('PW trash A')).toBeVisible();

    await page.getByTestId('empty-trash').click();
    const modal = page.getByTestId('empty-trash-modal');
    await expect(modal).toContainText('2 artefacts in the trash');
    await modal.getByRole('button', { name: 'Cancel' }).click();
    await expect(modal).toHaveCount(0);
    expect(await trashedIds(context)).toEqual(expect.arrayContaining([a.id, b.id]));

    await page.getByTestId('empty-trash').click();
    await page.getByTestId('confirm-empty-trash').click();
    await expect(page.getByText(/Trash emptied: 2 artefacts deleted for good/)).toBeVisible();
    await expect(page.getByText('The trash is empty.')).toBeVisible();
    await expect(page.getByTestId('empty-trash')).toHaveCount(0);

    expect(await trashedIds(context)).toEqual([]);
    expect((await context.request.get(`${APP_URL}/api/v1/artefacts/${live.id}`)).status()).toBe(200);
  });
});
