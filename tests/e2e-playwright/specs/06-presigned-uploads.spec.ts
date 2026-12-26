import { test, expect, request as pwRequest, APIRequestContext } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';
import { artefactOrigin } from '../helpers/domains';

/**
 * Presigned upload URLs (MCP `create_upload_url` -> `curl -F path=@file URL`) through the
 * real gateway: routed to the backend on the app host only, refused for any browser origin,
 * single-use, never echoing contents, never setting cookies.
 */
test.describe('06 — Presigned multipart uploads', () => {
  const tracker = new CleanupTracker();
  let anon: APIRequestContext;

  test.beforeAll(async () => {
    anon = await pwRequest.newContext({ ignoreHTTPSErrors: true });
  });
  test.afterAll(async () => {
    await anon.dispose();
  });
  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  async function mintPAT(ctx: APIRequestContext): Promise<string> {
    const res = await ctx.post(`${APP_URL}/api/v1/pats`, { data: { name: 'e2e-upload' } });
    expect(res.status(), await res.text()).toBe(201);
    return (await res.json()).token;
  }

  async function createUploadURL(pat: string, artefactId: string): Promise<{ isError: boolean; text: string }> {
    const res = await anon.post(`${APP_URL}/mcp`, {
      headers: { Authorization: `Bearer ${pat}` },
      data: {
        jsonrpc: '2.0',
        id: 1,
        method: 'tools/call',
        params: { name: 'create_upload_url', arguments: { artefact_id: artefactId, message: 'via curl' } },
      },
    });
    expect(res.status(), await res.text()).toBe(200);
    const body = await res.json();
    return { isError: !!body.result.isError, text: body.result.content[0].text };
  }

  const files = () => ({
    'index.html': { name: 'index.html', mimeType: 'application/octet-stream', buffer: Buffer.from('<!doctype html><h1>UPLOAD_MARKER</h1>') },
    'css/app.css': { name: 'app.css', mimeType: 'text/css', buffer: Buffer.from('h1{color:red}') },
  });

  test('editor uploads once via the gateway; browsers, replays and strangers are refused', async ({ context, browser }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'UPLOAD_TARGET',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><p>v1</p>' }],
    });

    // A user without access cannot mint a URL (anti-IDOR, surfaced as a tool error).
    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const denied = await createUploadURL(await mintPAT(bobCtx.request), art.id);
    expect(denied.isError).toBeTruthy();
    await bobCtx.close();

    const grant = await createUploadURL(await mintPAT(context.request), art.id);
    expect(grant.isError, grant.text).toBeFalsy();
    const { upload_url: uploadURL } = JSON.parse(grant.text);
    expect(uploadURL.startsWith(`${APP_URL}/api/v1/uploads/`)).toBeTruthy();
    const path = new URL(uploadURL).pathname;

    // The route only exists on the app host: an artefact host never reaches the backend.
    const onArtefactHost = await anon.post(`${artefactOrigin(art.id)}${path}`, { multipart: files() });
    expect(onArtefactHost.status()).toBe(404);

    // Browser-originated requests are refused before the grant is touched.
    for (const origin of ['null', artefactOrigin(art.id), 'https://evil.example.org', APP_URL]) {
      const res = await anon.post(uploadURL, { headers: { Origin: origin }, multipart: files() });
      expect(res.status(), origin).toBe(403);
      expect(res.headers()['cross-origin-resource-policy']).toBe('same-origin');
      expect(res.headers()['cache-control']).toBe('no-store');
    }

    // Sec-Fetch-Site other than "none" is refused before the grant is touched.
    for (const site of ['same-origin', 'same-site', 'cross-site']) {
      const res = await anon.post(uploadURL, { headers: { 'Sec-Fetch-Site': site }, multipart: files() });
      expect(res.status(), site).toBe(403);
      expect(res.headers()['cross-origin-resource-policy']).toBe('same-origin');
      expect(res.headers()['cache-control']).toBe('no-store');
    }

    // A curl-like client succeeds exactly once.
    const ok = await anon.post(uploadURL, { multipart: files() });
    expect(ok.status(), await ok.text()).toBe(201);
    expect(ok.headers()['set-cookie']).toBeUndefined();
    expect(ok.headers()['cross-origin-resource-policy']).toBe('same-origin');
    expect(ok.headers()['cache-control']).toBe('no-store');
    const raw = await ok.text();
    expect(raw).not.toContain('UPLOAD_MARKER');
    const body = JSON.parse(raw);
    expect(body.artefact_id).toBe(art.id);
    expect(body.version).toBe(2);
    expect(body.files.map((f: { path: string }) => f.path).sort()).toEqual(['css/app.css', 'index.html']);
    const index = body.files.find((f: { path: string }) => f.path === 'index.html');
    expect(index.mime_type).toBe('text/html');

    const replay = await anon.post(uploadURL, { multipart: files() });
    expect(replay.status()).toBe(404);
    expect(replay.headers()['cache-control']).toBe('no-store');
    const forged = await anon.post(`${APP_URL}/api/v1/uploads/forged-token`, { multipart: files() });
    expect(forged.status()).toBe(404);
    expect(forged.headers()['cache-control']).toBe('no-store');

    const detail = await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}`);
    expect(detail.status()).toBe(200);
    expect(await detail.text()).toContain('UPLOAD_MARKER');
  });
});
