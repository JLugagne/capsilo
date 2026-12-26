import { BrowserContext, Page, expect } from '@playwright/test';
import { E2E_APP_HOST, E2E_GATEWAY_PORT, E2E_SCHEME, installLoopbackResolver } from './domains';

// Safety net: Node-side requests must never resolve the e2e names through public DNS, even if
// a runner forgets to load playwright.config.ts.
installLoopbackResolver();

export const APP_URL = process.env.E2E_APP_URL || `${E2E_SCHEME}://${E2E_APP_HOST}:${E2E_GATEWAY_PORT}`;

export interface DevUser {
  email: string;
  displayName: string;
  groups: string[];
}

export const ALICE: DevUser = {
  email: 'pw-alice@corp.io',
  displayName: 'PW Alice',
  groups: ['engineering', 'admins'],
};

export const BOB: DevUser = {
  email: 'pw-bob@corp.io',
  displayName: 'PW Bob',
  groups: ['engineering'],
};

export const EVE: DevUser = {
  email: 'pw-eve@corp.io',
  displayName: 'PW Eve',
  groups: ['external'],
};

/**
 * Logs in via the UI dev-login form on the given Page and waits for the dashboard shell.
 */
export async function loginViaUI(page: Page, user: DevUser): Promise<void> {
  await page.goto(APP_URL, { waitUntil: 'networkidle' });
  const devBtn = page.getByRole('button', { name: /Enter workspace/i });
  if (await devBtn.isVisible().catch(() => false)) {
    const inputs = page.locator('form input');
    await inputs.nth(0).fill(user.email);
    await inputs.nth(1).fill(user.displayName);
    await inputs.nth(2).fill(user.groups.join(', '));
    await devBtn.click();
  }
  await expect(page.getByRole('button', { name: /New artefact/i })).toBeVisible({ timeout: 15_000 });
}

/**
 * Authenticates a BrowserContext directly via POST /auth/dev/login so cookies are populated cleanly.
 */
export async function loginContext(context: BrowserContext, user: DevUser): Promise<void> {
  const res = await context.request.post(`${APP_URL}/auth/dev/login`, {
    data: {
      email: user.email,
      display_name: user.displayName,
      groups: user.groups,
    },
  });
  expect(res.ok(), `dev login failed: ${res.status()} ${await res.text()}`).toBeTruthy();
}

export class CleanupTracker {
  private artefactIds: string[] = [];
  private folderIds: string[] = [];

  trackArtefact(id: string): string {
    if (id && !this.artefactIds.includes(id)) this.artefactIds.push(id);
    return id;
  }

  trackFolder(id: string): string {
    if (id && !this.folderIds.includes(id)) this.folderIds.push(id);
    return id;
  }

  async cleanup(context: BrowserContext): Promise<void> {
    for (const id of [...this.artefactIds].reverse()) {
      await context.request.delete(`${APP_URL}/api/v1/artefacts/${id}`).catch(() => {});
      await context.request.delete(`${APP_URL}/api/v1/trash/${id}`).catch(() => {});
    }
    for (const id of [...this.folderIds].reverse()) {
      await context.request.delete(`${APP_URL}/api/v1/folders/${id}`).catch(() => {});
    }
    this.artefactIds = [];
    this.folderIds = [];
  }
}

/**
 * Helper to create an artefact via backend API using an authenticated context.
 */
export async function createArtefactAPI(
  context: BrowserContext,
  tracker: CleanupTracker,
  payload: {
    kind?: 'code' | 'document' | 'presentation';
    title: string;
    description?: string;
    folder_id?: string | null;
    db_enabled?: boolean;
    files: { path: string; mime_type?: string; content: string }[];
  },
): Promise<{ id: string; render_url: string; title: string }> {
  const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, { data: payload });
  expect(res.status(), `createArtefact failed: ${await res.text()}`).toBe(201);
  const body = await res.json();
  tracker.trackArtefact(body.artefact.id);
  return {
    id: body.artefact.id,
    render_url: body.artefact.render_url,
    title: body.artefact.title,
  };
}

/**
 * Attaches console/pageerror collectors and fails if unexpected runtime errors occurred.
 */
export function watchPageErrors(page: Page): () => string[] {
  const errors: string[] = [];
  page.on('pageerror', (err) => errors.push(`pageerror: ${err.message}`));
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      const txt = msg.text();
      // Ignore expected intentional CSP / 401 / 403 / 404 test probes when tagged
      errors.push(`console.error: ${txt}`);
    }
  });
  return () => errors;
}
