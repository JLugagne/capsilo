import { test, expect, BrowserContext } from '@playwright/test';
import { APP_URL, CleanupTracker, createArtefactAPI, DevUser, loginContext } from '../helpers/api';

/**
 * 09 — Viewer sharing autocomplete.
 *
 * The owner of an artefact opens the sharing modal from the viewer top bar and grants access
 * through the principal autocomplete (`GET /api/v1/artefacts/{id}/share-candidates?q=`).
 * Group suggestions come exclusively from the current user's own groups; anonymous names are
 * suffixed with the run timestamp so reruns never collide.
 */
test.describe('09 — Viewer sharing autocomplete', () => {
  const RUN = `${Date.now()}`;
  const teamGroup = `team-${RUN}`;
  const otherGroup = `other-${RUN}`;

  const owner: DevUser = {
    email: `pw-viewer-owner-${RUN}@corp.io`,
    displayName: `PW Viewer Owner ${RUN}`,
    groups: [teamGroup],
  };
  const viewer: DevUser = {
    email: `pw-viewer-guest-${RUN}@corp.io`,
    displayName: `PW Viewer Guest ${RUN}`,
    groups: [otherGroup],
  };

  const tracker = new CleanupTracker();

  test.beforeEach(async ({ context, request }) => {
    await loginContext(context, owner);
    // Register the second user in the identity directory: the autocomplete only suggests
    // users that have already logged in at least once.
    const res = await request.post(`${APP_URL}/auth/dev/login`, {
      data: { email: viewer.email, display_name: viewer.displayName, groups: viewer.groups },
    });
    expect(res.ok(), `viewer dev login failed: ${res.status()} ${await res.text()}`).toBeTruthy();
  });

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  async function newArtefact(context: BrowserContext) {
    return createArtefactAPI(context, tracker, {
      kind: 'code',
      title: `PW Viewer Sharing ${RUN}`,
      files: [
        {
          path: 'index.html',
          mime_type: 'text/html',
          content: '<!doctype html><html><head><meta charset="utf-8"><title>Viewer Sharing</title></head><body><h1 id="title">Viewer Sharing</h1></body></html>',
        },
      ],
    });
  }

  test('owner grants read access to a user through the viewer autocomplete', async ({ context, page }) => {
    const art = await newArtefact(context);

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const shareButton = page.getByTestId('viewer-share-button');
    await expect(shareButton).toBeVisible();
    await shareButton.click();

    const form = page.locator('form.panel.row');
    const input = page.getByTestId('share-principal-input');

    // Type 2+ characters of the second user's email -> the directory suggestion appears.
    // The local part carries the run suffix, so it uniquely identifies this run's user even
    // after many reruns have added other directory entries.
    const candidateQuery = viewer.email.slice(0, viewer.email.indexOf('@'));
    await input.fill(candidateQuery);
    const candidate = page.getByTestId('share-candidate').filter({ hasText: viewer.email });
    await expect(candidate).toBeVisible();
    await candidate.click();

    // Picking a user suggestion fills the principal and switches the principal type to "user".
    await expect(input).toHaveValue(viewer.email);
    await form.locator('select').last().selectOption('read');
    await form.getByRole('button', { name: /Grant access/i }).click();

    // The new grant shows up in the Active access list.
    await expect(page.getByText(viewer.email, { exact: true })).toBeVisible();

    // ...and is persisted server-side with the expected role.
    const sharesRes = await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/shares`);
    expect(sharesRes.ok()).toBeTruthy();
    const shares = (await sharesRes.json()) as Array<{
      principal_type: string;
      principal_label: string;
      role: string;
    }>;
    expect(
      shares.some((s) => s.principal_type === 'user' && s.principal_label === viewer.email && s.role === 'read'),
    ).toBeTruthy();
  });

  test("group suggestions only expose the owner's own groups", async ({ context, page }) => {
    const art = await newArtefact(context);
    const groupQuery = teamGroup.slice(0, 8);

    // API: the owner sees their own group, never a group they do not belong to.
    const candRes = await context.request.get(
      `${APP_URL}/api/v1/artefacts/${art.id}/share-candidates?q=${encodeURIComponent(groupQuery)}`,
    );
    expect(candRes.ok()).toBeTruthy();
    const candidates = (await candRes.json()) as Array<{ principal_type: string; principal: string }>;
    const groups = candidates.filter((c) => c.principal_type === 'group').map((c) => c.principal);
    expect(groups).toEqual([teamGroup]);
    expect(candidates.some((c) => c.principal === otherGroup)).toBeFalsy();

    // UI: the same list in the autocomplete.
    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByTestId('viewer-share-button').click();
    const input = page.getByTestId('share-principal-input');
    await input.fill(groupQuery);

    await expect(page.getByTestId('share-candidate').filter({ hasText: teamGroup })).toBeVisible();
    await expect(page.getByTestId('share-candidate').filter({ hasText: otherGroup })).toHaveCount(0);
  });

  test('API rejects foreign-group shares, ignores 1-char queries and hides candidates from non-owners', async ({
    context,
    browser,
  }) => {
    const art = await newArtefact(context);

    // Sharing with a group the owner does not belong to is forbidden.
    const forbidden = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'group', principal: otherGroup, role: 'read' },
    });
    expect(forbidden.status()).toBe(403);

    // A query shorter than 2 characters returns an empty list without a directory lookup.
    const shortRes = await context.request.get(
      `${APP_URL}/api/v1/artefacts/${art.id}/share-candidates?q=${encodeURIComponent(teamGroup.slice(0, 1))}`,
    );
    expect(shortRes.status()).toBe(200);
    expect(await shortRes.json()).toEqual([]);

    // A non-owner gets the strict anti-IDOR 404 on the owner-only candidates endpoint.
    const viewerCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(viewerCtx, viewer);
      const denied = await viewerCtx.request.get(
        `${APP_URL}/api/v1/artefacts/${art.id}/share-candidates?q=${encodeURIComponent(teamGroup.slice(0, 8))}`,
      );
      expect(denied.status()).toBe(404);
    } finally {
      await viewerCtx.close();
    }
  });

  test('a user granted read access does not see the viewer share button', async ({ context, browser }) => {
    const art = await newArtefact(context);

    const grant = await context.request.put(`${APP_URL}/api/v1/artefacts/${art.id}/shares`, {
      data: { principal_type: 'user', principal: viewer.email, role: 'read' },
    });
    expect(grant.ok()).toBeTruthy();

    const viewerCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(viewerCtx, viewer);
      const viewerPage = await viewerCtx.newPage();
      await viewerPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });

      // The Studio button only renders once the owner-scoped summary has loaded for a signed-in
      // non-owner, so it proves the viewer page is fully ready.
      await expect(viewerPage.getByRole('button', { name: /Studio/i })).toBeVisible();
      await expect(viewerPage.getByTestId('viewer-share-button')).toHaveCount(0);
    } finally {
      await viewerCtx.close();
    }
  });
});
