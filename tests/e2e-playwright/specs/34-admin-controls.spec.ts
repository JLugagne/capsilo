import { test, expect, APIRequestContext, Browser, BrowserContext } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, DevUser, createArtefactAPI, loginContext } from '../helpers/api';

const ADMIN = `${APP_URL}/api/v1/admin`;
const ANON_KEY = 'pwAdminControlsAnonKey0123456789abcdefABCDEF';
const PAGE = '<!doctype html><h1 id="m">ADMIN-CONTROLS</h1>';

interface UserRow {
  id: string;
  email: string;
  usage_bytes: number;
  quota_bytes: number;
  override: unknown;
}

function uniqueUser(label: string): DevUser {
  return {
    email: `pw-${label}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@corp.io`,
    displayName: `PW ${label}`,
    groups: ['engineering'],
  };
}

async function newUserContext(browser: Browser, user: DevUser): Promise<BrowserContext> {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true });
  await loginContext(ctx, user);
  return ctx;
}

async function setPolicy(admin: APIRequestContext, mode: string, groups: string[] = []): Promise<void> {
  const res = await admin.put(`${ADMIN}/public-access`, { data: { mode, groups } });
  expect(res.status(), `set policy ${mode}: ${await res.text()}`).toBe(200);
  expect(await res.json()).toEqual({ mode, groups });
}

async function findUser(admin: APIRequestContext, email: string): Promise<UserRow> {
  const res = await admin.get(`${ADMIN}/users?q=${encodeURIComponent(email)}&limit=50`);
  expect(res.status(), await res.text()).toBe(200);
  const body = (await res.json()) as { items: UserRow[] };
  const row = body.items.find((u) => u.email === email);
  expect(row, `user ${email} not listed`).toBeTruthy();
  return row as UserRow;
}

function exchange(ctx: APIRequestContext, id: string, data: Record<string, string> = {}) {
  return ctx.post(`${APP_URL}/_r/${id}/_auth/exchange`, { data, headers: { Origin: APP_URL } });
}

function anonPut(ctx: APIRequestContext, id: string, doc: string) {
  return ctx.put(`${APP_URL}/_r/${id}/_db/collections/votes/documents/${doc}`, {
    data: { data: { choice: 'yes' } },
    headers: { Origin: APP_URL, 'X-OA-Anon-Key': ANON_KEY },
  });
}

function anonList(ctx: APIRequestContext, id: string) {
  return ctx.get(`${APP_URL}/_r/${id}/_db/collections/votes/documents`, { headers: { 'X-OA-Anon-Key': ANON_KEY } });
}

test.describe('34 — Admin controls: public access policy and storage quotas', () => {
  test.describe.configure({ mode: 'serial' });

  let adminCtx: BrowserContext;
  let admin: APIRequestContext;
  const overridden: string[] = [];
  const tracker = new CleanupTracker();

  test.beforeAll(async ({ browser }) => {
    adminCtx = await newUserContext(browser, ALICE);
    admin = adminCtx.request;
  });

  test.afterEach(async () => {
    await admin.put(`${ADMIN}/public-access`, { data: { mode: 'all', groups: [] } }).catch(() => {});
    for (const id of overridden.splice(0)) {
      await admin.delete(`${ADMIN}/users/${id}/quota`).catch(() => {});
    }
  });

  test.afterAll(async () => {
    await admin.put(`${ADMIN}/public-access`, { data: { mode: 'all', groups: [] } }).catch(() => {});
    await adminCtx.close();
  });

  test('non-admins and tokens are refused on every admin control endpoint', async ({ browser }) => {
    const bobCtx = await newUserContext(browser, BOB);
    try {
      const bob = bobCtx.request;
      const target = await findUser(admin, BOB.email);
      const calls = [
        () => bob.get(`${ADMIN}/public-access`),
        () => bob.put(`${ADMIN}/public-access`, { data: { mode: 'off', groups: [] } }),
        () => bob.get(`${ADMIN}/public-access/impact?mode=off`),
        () => bob.get(`${ADMIN}/users`),
        () => bob.put(`${ADMIN}/users/${target.id}/quota`, { data: { max_bytes: 1 } }),
        () => bob.delete(`${ADMIN}/users/${target.id}/quota`),
      ];
      for (const call of calls) {
        const res = await call();
        expect(res.status()).toBe(403);
        expect(await res.text()).toContain('ADMIN_REQUIRED');
      }
      expect((await admin.get(`${ADMIN}/public-access`)).status()).toBe(200);
    } finally {
      await bobCtx.close();
    }

    const pat = await admin.post(`${APP_URL}/api/v1/pats`, { data: { name: 'pw-admin-controls' } });
    expect(pat.ok()).toBeTruthy();
    const { token } = await pat.json();
    const headers = { Authorization: `Bearer ${token}` };
    const viaToken = [
      await adminCtx.request.fetch(`${ADMIN}/public-access`, { method: 'GET', headers }),
      await adminCtx.request.fetch(`${ADMIN}/public-access`, { method: 'PUT', headers, data: { mode: 'off', groups: [] } }),
      await adminCtx.request.fetch(`${ADMIN}/users`, { method: 'GET', headers }),
      await adminCtx.request.fetch(`${ADMIN}/public-access/impact?mode=off`, { method: 'GET', headers }),
    ];
    for (const res of viaToken) {
      expect(res.status()).toBe(403);
      expect(await res.text()).toContain('ADMIN_SESSION_REQUIRED');
    }
    expect((await admin.get(`${ADMIN}/public-access`)).status()).toBe(200);
    expect(((await (await admin.get(`${ADMIN}/public-access`)).json()) as { mode: string }).mode).toBe('all');
  });

  test('mode off disables every public link without losing the owner levels', async ({ browser }) => {
    const owner = uniqueUser('off-owner');
    const ownerCtx = await newUserContext(browser, owner);
    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const art = await createArtefactAPI(ownerCtx, tracker, {
        kind: 'code',
        title: `PW admin off ${Date.now()}`,
        files: [{ path: 'index.html', mime_type: 'text/html', content: PAGE }],
      });
      const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
      expect((await ownerCtx.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
      expect((await exchange(anonCtx.request, art.id)).status()).toBe(200);

      await setPolicy(admin, 'off');
      const refused = await exchange(anonCtx.request, art.id);
      expect(refused.status()).toBe(401);
      expect((await refused.json()).code).toBe('UNAUTHORIZED');
      expect(refused.headers()['set-cookie']).toBeUndefined();

      const ticket = await ownerCtx.request.post(`${base}/render-ticket`);
      expect(ticket.status()).toBe(200);
      const { ticket: value } = await ticket.json();
      const ownerExchange = await exchange(ownerCtx.request, art.id, { ticket: value });
      expect(ownerExchange.status()).toBe(200);
      expect((await ownerCtx.request.get(base)).status()).toBe(200);

      await setPolicy(admin, 'all');
      expect((await exchange(anonCtx.request, art.id)).status()).toBe(200);
      const summary = await (await ownerCtx.request.get(base)).json();
      expect(summary.artefact.public_access).toBe('read');

      const audit = await admin.get(`${ADMIN}/audit`);
      expect(audit.status()).toBe(200);
      expect(await audit.text()).toContain('public_access.policy.set');
    } finally {
      await tracker.cleanup(ownerCtx);
      await anonCtx.close();
      await ownerCtx.close();
    }
  });

  test('mode read_only caps public links at read and refuses higher levels', async ({ browser }) => {
    const owner = uniqueUser('ro-owner');
    const ownerCtx = await newUserContext(browser, owner);
    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const mk = async (title: string) =>
        createArtefactAPI(ownerCtx, tracker, {
          kind: 'code',
          title: `${title} ${Date.now()}`,
          db_enabled: true,
          files: [{ path: 'index.html', mime_type: 'text/html', content: PAGE }],
        });
      const art = await mk('PW admin ro contribute');
      const baseline = await mk('PW admin ro baseline');
      const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
      expect(
        (await ownerCtx.request.put(`${base}/public-access`, { data: { public_access: 'contribute', org_access: 'none', confirm_anonymous_write: true } })).status(),
      ).toBe(200);
      expect(
        (await ownerCtx.request.put(`${APP_URL}/api/v1/artefacts/${baseline.id}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status(),
      ).toBe(200);

      expect((await anonPut(anonCtx.request, art.id, 'before')).status()).toBe(200);
      const readOnlyRefusal = await anonPut(anonCtx.request, baseline.id, 'nope');
      expect(readOnlyRefusal.ok()).toBeFalsy();

      await setPolicy(admin, 'read_only');
      const capped = await anonPut(anonCtx.request, art.id, 'after');
      expect(capped.status()).toBe(readOnlyRefusal.status());
      expect((await capped.json()).code).toBe((await readOnlyRefusal.json()).code);
      expect((await anonList(anonCtx.request, art.id)).status()).toBe(200);
      expect((await exchange(anonCtx.request, art.id)).status()).toBe(200);
      const cappedSummary = (await (await ownerCtx.request.get(base)).json()).artefact;
      expect(cappedSummary.public_access).toBe('read');
      expect(cappedSummary.public_access_configured).toBe('contribute');

      const impact = await admin.get(`${ADMIN}/public-access/impact?mode=off`);
      expect(impact.status()).toBe(200);
      const counts = await impact.json();
      expect(Object.keys(counts).sort()).toEqual(['capped', 'cut']);
      expect(counts.cut).toBeGreaterThanOrEqual(2);
      expect(counts.capped).toBe(0);

      const keep = await ownerCtx.request.put(`${base}/public-access`, {
        data: { public_access: 'contribute', org_access: 'read' },
      });
      expect(keep.status()).toBe(200);
      expect((await keep.json()).public_access_configured).toBe('contribute');

      const raise = await ownerCtx.request.put(`${base}/public-access`, {
        data: {
          public_access: 'contribute',
          org_access: 'none',
          confirm_anonymous_write: true,
          public_access_expires_at: new Date(Date.now() + 48 * 3600_000).toISOString(),
        },
      });
      expect(raise.status()).toBe(400);
      expect(await raise.text()).toContain('PUBLIC_ACCESS_DISABLED');

      const mine = await ownerCtx.request.get(`${APP_URL}/api/v1/me/public-access`);
      expect(mine.status()).toBe(200);
      expect((await mine.json()).mode).toBe('read_only');

      await setPolicy(admin, 'all');
      expect((await anonPut(anonCtx.request, art.id, 'restored')).status()).toBe(200);
      expect((await (await ownerCtx.request.get(base)).json()).artefact.public_access).toBe('contribute');
    } finally {
      await tracker.cleanup(ownerCtx);
      await anonCtx.close();
      await ownerCtx.close();
    }
  });

  test('a group restriction stops owners outside the listed groups from opening public links', async ({ browser }) => {
    const owner = uniqueUser('groups-owner');
    const ownerCtx = await newUserContext(browser, owner);
    try {
      const art = await createArtefactAPI(ownerCtx, tracker, {
        kind: 'code',
        title: `PW admin groups ${Date.now()}`,
        files: [{ path: 'index.html', mime_type: 'text/html', content: PAGE }],
      });
      const base = `${APP_URL}/api/v1/artefacts/${art.id}`;

      await setPolicy(admin, 'all', ['no-such-group-e2e']);
      const denied = await ownerCtx.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } });
      expect(denied.status()).toBe(403);
      expect(await denied.text()).toContain('PUBLIC_ACCESS_NOT_ALLOWED');
      expect((await (await ownerCtx.request.get(base)).json()).artefact.public_access).toBe('none');

      const mine = await ownerCtx.request.get(`${APP_URL}/api/v1/me/public-access`);
      expect(mine.status()).toBe(200);
      expect((await mine.json()).may_grant).toBe(false);

      await setPolicy(admin, 'all', []);
      expect((await ownerCtx.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
      expect((await (await ownerCtx.request.get(`${APP_URL}/api/v1/me/public-access`)).json()).may_grant).toBe(true);
    } finally {
      await tracker.cleanup(ownerCtx);
      await ownerCtx.close();
    }
  });

  test('per-user storage quota overrides block writes past the limit with QUOTA_EXCEEDED', async ({ browser }) => {
    const owner = uniqueUser('quota-owner');
    const ownerCtx = await newUserContext(browser, owner);
    let ownerId = '';
    try {
      const art = await createArtefactAPI(ownerCtx, tracker, {
        kind: 'code',
        title: `PW admin quota ${Date.now()}`,
        files: [{ path: 'index.html', mime_type: 'text/html', content: PAGE }],
      });
      const versions = `${APP_URL}/api/v1/artefacts/${art.id}/versions`;

      const before = await findUser(admin, owner.email);
      ownerId = before.id;
      const margin = 1024;
      const limit = before.usage_bytes + margin;
      const set = await admin.put(`${ADMIN}/users/${ownerId}/quota`, { data: { max_bytes: limit } });
      expect(set.status(), await set.text()).toBe(200);
      overridden.push(ownerId);
      const row = (await set.json()) as UserRow;
      expect(row.id).toBe(ownerId);
      expect(row.override).not.toBeNull();
      expect(row.quota_bytes).toBe(limit);

      const usage = await ownerCtx.request.get(`${APP_URL}/api/v1/me/usage`);
      expect(usage.status()).toBe(200);
      const u = await usage.json();
      expect(u.quota_bytes).toBe(limit);
      expect(u.usage_bytes).toBe(before.usage_bytes);
      expect(u.usage_bytes).toBe(u.files_bytes + u.docdb_bytes);

      const big = 'x'.repeat(64 * 1024) + `-${Date.now()}`;
      const bigPublish = () =>
        ownerCtx.request.post(versions, {
          data: { mode: 'patch', message: 'big', files: [{ path: 'big.txt', mime_type: 'text/plain', content: big }] },
        });
      const blocked = await bigPublish();
      expect(blocked.status()).toBe(409);
      expect(await blocked.text()).toContain('QUOTA_EXCEEDED');

      const same = await ownerCtx.request.post(versions, {
        data: { mode: 'replace', message: 'same', files: [{ path: 'index.html', mime_type: 'text/html', content: PAGE }] },
      });
      expect(same.status(), await same.text()).toBe(201);

      const reset = await admin.delete(`${ADMIN}/users/${ownerId}/quota`);
      expect(reset.status()).toBe(200);
      expect(((await reset.json()) as UserRow).override).toBeNull();
      expect((await (await ownerCtx.request.get(`${APP_URL}/api/v1/me/usage`)).json()).quota_bytes).not.toBe(limit);
      const ok = await bigPublish();
      expect(ok.status(), await ok.text()).toBe(201);

      const audit = await (await admin.get(`${ADMIN}/audit`)).text();
      expect(audit).toContain('user_quota.set');
      expect(audit).toContain('user_quota.delete');
    } finally {
      if (ownerId) await admin.delete(`${ADMIN}/users/${ownerId}/quota`).catch(() => {});
      await tracker.cleanup(ownerCtx);
      await ownerCtx.close();
    }
  });
});
