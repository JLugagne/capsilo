import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';
import { artefactOrigin } from '../helpers/domains';

const XSS_TITLE = `<img src=x onerror="window.__pwned=1;alert(1)">`;

function trapDialogs(p: Page): string[] {
  const dialogs: string[] = [];
  p.on('dialog', async (d) => {
    dialogs.push(`${d.type()}: ${d.message()}`);
    await d.dismiss();
  });
  return dialogs;
}

function pageErrors(p: Page): string[] {
  const errors: string[] = [];
  p.on('pageerror', (e) => errors.push(e.message));
  return errors;
}

function uniqueSlug(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.floor(Math.random() * 1e6).toString(36)}`;
}

test.describe('17 — Vanity slugs', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('the owner sets a slug in the sharing panel and /a/<slug> renders the artefact on its uuid origin', async ({ page: p, context }) => {
    const getErrors = watchPageErrors(p);
    const dialogs = trapDialogs(p);
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: XSS_TITLE,
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">SLUG-CONTENT</h1>' }],
    });
    const slug = uniqueSlug('pw-slug');

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await p.getByTestId('viewer-share-button').click();
    const control = p.getByTestId('slug-control');
    await expect(control.getByTestId('slug-status')).toHaveText('none');
    await control.getByTestId('slug-edit').click();
    const input = control.getByTestId('slug-input');
    await input.fill('<script>alert(1)</script>');
    await expect(control.getByTestId('slug-problem')).toBeVisible();
    await expect(control.getByTestId('slug-save')).toBeDisabled();
    await input.fill(art.id);
    await expect(control.getByTestId('slug-save')).toBeDisabled();
    await input.fill(slug.toUpperCase());
    await control.getByTestId('slug-save').click();
    await expect(control.getByTestId('slug-status')).toHaveText(slug);
    await expect(control.getByTestId('slug-url')).toHaveText(`${APP_URL}/a/${slug}`);
    expect(await control.getByTestId('slug-open').getAttribute('href')).toBe(`/a/${slug}`);

    await p.goto(`${APP_URL}/a/${slug}`, { waitUntil: 'networkidle' });
    const frame = p.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(frame.locator('#m')).toHaveText('SLUG-CONTENT', { timeout: 10_000 });
    expect(new URL(p.url()).pathname).toBe(`/a/${slug}`);
    const src = (await p.getByTestId('sandboxed-artefact-frame').getAttribute('src')) || '';
    expect(new URL(src).origin).toBe(artefactOrigin(art.id));
    expect(src).not.toContain(slug);

    await expect(p.locator('img[src="x"]')).toHaveCount(0);
    expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });

  test('a private slug looks exactly like an unknown one; a public link opens anonymously', async ({ context, browser }) => {
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW slug private',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><h1 id="m">PUBLIC-SLUG</h1>' }],
    });
    const slug = uniqueSlug('pw-private');
    const base = `${APP_URL}/api/v1/artefacts/${art.id}`;
    expect((await context.request.put(`${base}/slug`, { data: { slug } })).status()).toBe(200);
    expect((await context.request.get(`${APP_URL}/api/v1/slugs/${slug}`)).status()).toBe(200);

    const eveCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(eveCtx, EVE);
      const taken = await eveCtx.request.get(`${APP_URL}/api/v1/slugs/${slug}`);
      const free = await eveCtx.request.get(`${APP_URL}/api/v1/slugs/${uniqueSlug('pw-free')}`);
      expect(taken.status()).toBe(404);
      expect(free.status()).toBe(404);
      expect(await taken.text()).toBe(await free.text());
      expect((await eveCtx.request.put(`${base}/slug`, { data: { slug: uniqueSlug('pw-eve') } })).status()).toBe(404);
    } finally {
      await eveCtx.close();
    }

    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const anon = await anonCtx.newPage();
      const errors = pageErrors(anon);
      const dialogs = trapDialogs(anon);
      await anon.goto(`${APP_URL}/a/${slug}`, { waitUntil: 'networkidle' });
      await expect(anon.getByTestId('slug-unavailable')).toBeVisible();
      await expect(anon.getByTestId('sandboxed-artefact-frame')).toHaveCount(0);

      expect((await context.request.put(`${base}/public-access`, { data: { public_access: 'read', org_access: 'none' } })).status()).toBe(200);
      await anon.goto(`${APP_URL}/a/${slug}`, { waitUntil: 'networkidle' });
      await expect(anon.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#m')).toHaveText('PUBLIC-SLUG', { timeout: 10_000 });
      const res = await anonCtx.request.get(`${APP_URL}/api/v1/slugs/${slug}`);
      expect(res.status()).toBe(200);
      expect(res.headers()['set-cookie']).toBeUndefined();
      expect(res.headers()['cross-origin-resource-policy']).toBe('same-origin');
      expect(res.headers()['x-robots-tag']).toContain('noindex');
      expect(dialogs).toEqual([]);
      expect(errors).toEqual([]);
    } finally {
      await anonCtx.close();
    }
  });

  test('hostile slugs and hostile artefacts get nothing', async ({ page: p, context, browser }) => {
    await loginContext(context, ALICE);
    const errors = pageErrors(p);
    const dialogs = trapDialogs(p);
    const slug = uniqueSlug('pw-target');
    const victim = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW slug victim',
      files: [{ path: 'index.html', mime_type: 'text/html', content: '<!doctype html><p>victim</p>' }],
    });
    expect((await context.request.put(`${APP_URL}/api/v1/artefacts/${victim.id}/slug`, { data: { slug } })).status()).toBe(200);

    for (const bad of [XSS_TITLE, 'javascript:alert(1)', 'admin', 'api', victim.id]) {
      const res = await context.request.put(`${APP_URL}/api/v1/artefacts/${victim.id}/slug`, { data: { slug: bad } });
      expect(res.status(), bad).toBe(400);
    }

    const attacker = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW slug attacker',
      files: [
        {
          path: 'index.html',
          mime_type: 'text/html',
          content: `<!doctype html><p id="out">pending</p><script>
            fetch(${JSON.stringify(`${APP_URL}/api/v1/slugs/${slug}`)}, { credentials: 'include' })
              .then((r) => r.text().then((t) => { document.getElementById('out').textContent = 'LEAK ' + r.status + ' ' + t; }))
              .catch(() => { document.getElementById('out').textContent = 'BLOCKED'; });
          </script>`,
        },
      ],
    });
    await p.goto(`${APP_URL}/a/${attacker.id}`, { waitUntil: 'networkidle' });
    await expect(p.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]').locator('#out')).toHaveText('BLOCKED', { timeout: 10_000 });

    for (const origin of ['null', artefactOrigin(attacker.id), 'https://evil.example.org']) {
      const res = await context.request.get(`${APP_URL}/api/v1/slugs/${slug}`, { headers: { Origin: origin } });
      expect(res.status(), origin).toBe(403);
    }

    for (const path of [
      `/a/${encodeURIComponent('<img src=x onerror=alert(1)>')}`,
      `/a/javascript:alert(1)`,
      `/a/${encodeURIComponent('"><svg onload=alert(1)>')}`,
    ]) {
      await p.goto(`${APP_URL}${path}`, { waitUntil: 'networkidle' });
      await expect(p.locator('img[src="x"], svg[onload]')).toHaveCount(0);
    }
    await p.goto(`${APP_URL}/a/pw-no-such-slug-${Date.now().toString(36)}`, { waitUntil: 'networkidle' });
    await expect(p.getByTestId('slug-unavailable')).toBeVisible();

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      await loginContext(bobCtx, BOB);
      expect((await bobCtx.request.get(`${APP_URL}/api/v1/slugs/${slug}`)).status()).toBe(404);
    } finally {
      await bobCtx.close();
    }
    expect(dialogs).toEqual([]);
    expect(errors).toEqual([]);
  });
});
