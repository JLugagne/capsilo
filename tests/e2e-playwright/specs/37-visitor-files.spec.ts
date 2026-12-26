import { test, expect, Page } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext } from '../helpers/api';
import { artefactOrigin } from '../helpers/domains';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const PNG_1X1 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

const wallHTML = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Photo wall</title></head>
<body>
  <button id="upload" type="button">Upload</button>
  <button id="upload-svg" type="button">Upload SVG</button>
  <pre id="out">idle</pre>
  <pre id="svg-out">idle</pre>
  <pre id="list-out">idle</pre>
  <img id="photo" alt="photo">
  <script>
  const ready = async () => {
    for (let i = 0; i < 80 && !window.artefactFiles; i++) await new Promise((r) => setTimeout(r, 50));
  };
  const png = () => Uint8Array.from(atob('${PNG_1X1}'), (c) => c.charCodeAt(0));
  document.getElementById('upload').addEventListener('click', async () => {
    await ready();
    try {
      const f = await window.artefactFiles.upload('photos', new Blob([png()], { type: 'image/png' }), { name: 'pixel.png' });
      const img = document.getElementById('photo');
      img.onload = () => { document.getElementById('out').textContent = 'OK:' + f.id + ':' + img.naturalWidth; };
      img.onerror = () => { document.getElementById('out').textContent = 'IMG_ERR:' + f.id; };
      img.src = window.artefactFiles.url(f.id);
      const list = await window.artefactFiles.list('photos', { mine: true });
      document.getElementById('list-out').textContent = 'LIST:' + list.total + ':' + list.items.map((x) => x.name).join(',');
    } catch (e) {
      document.getElementById('out').textContent = 'ERR:' + (e.code || e.message);
    }
  });
  document.getElementById('upload-svg').addEventListener('click', async () => {
    await ready();
    try {
      const svg = '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><circle r="1"/></svg>';
      await window.artefactFiles.upload('photos', new Blob([svg], { type: 'image/svg+xml' }), { name: 'x.svg' });
      document.getElementById('svg-out').textContent = 'UPLOADED';
    } catch (e) {
      document.getElementById('svg-out').textContent = 'ERR:' + (e.code || e.message);
    }
  });
  </script>
</body>
</html>`;

async function openVisitorFilesUI(page: Page): Promise<void> {
  const toggle = page.getByTestId('visitor-uploads-toggle');
  if (await toggle.isVisible().catch(() => false)) return;
  await page.getByTestId('inspector-tab-files').click();
  await expect(toggle).toBeVisible({ timeout: 10_000 });
}

test.describe('37 — Visitor file storage', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('editors switch uploads on, signed-in visitors upload through window.artefactFiles, editors moderate in the Files panel, anonymous readers never upload', async ({
    page,
    context,
    browser,
  }) => {
    page.on('dialog', (d) => d.accept());
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Visitor files',
      files: [{ path: 'index.html', mime_type: 'text/html', content: wallHTML }],
    });
    const artURL = `${APP_URL}/api/v1/artefacts/${art.id}`;

    // 1. Studio: the switch is off by default and turns uploads on.
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await openVisitorFilesUI(page);
    await page.getByTestId('visitor-uploads-toggle').click();
    await expect
      .poll(async () => (await (await context.request.get(artURL)).json()).artefact.uploads_enabled)
      .toBe(true);

    // 2. Bucket rules set through the API show in the rules editor.
    const rules = await context.request.put(`${artURL}/visitor-files/rules`, { data: { default: 'owner_write', buckets: { photos: 'read_own' } } });
    expect(rules.status(), await rules.text()).toBe(200);

    // 3. The artefact uploads, lists and renders a visitor image from its own origin.
    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator(FRAME);
    await frame.locator('#upload').click();
    await expect(frame.locator('#out')).toHaveText(/^OK:[0-9a-f-]{36}:1$/, { timeout: 15_000 });
    await expect(frame.locator('#list-out')).toHaveText('LIST:1:pixel.png');
    const src = await frame.locator('#photo').evaluate((img: HTMLImageElement) => img.src);
    expect(src.startsWith(`${artefactOrigin(art.id)}/t/`)).toBeTruthy();
    expect(src).toContain('/_files/');

    // SVG (scriptable) is refused by sniffing, whatever the declared type.
    await frame.locator('#upload-svg').click();
    await expect(frame.locator('#svg-out')).toHaveText('ERR:UNSUPPORTED_FILE_TYPE', { timeout: 10_000 });

    // 4. The Files panel lists the upload, shows the rules, and deletes it.
    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await openVisitorFilesUI(page);
    const panel = page.getByTestId('visitor-files-panel');
    await expect(panel).toBeVisible();
    const rulesPanel = page.getByTestId('visitor-file-rules');
    await expect(rulesPanel.locator('input.mono').first()).toHaveValue('photos');
    await expect(rulesPanel.locator('select').nth(1)).toHaveValue('read_own');
    await expect(panel.getByTestId('visitor-file-row')).toHaveCount(1, { timeout: 10_000 });
    await expect(panel.getByTestId('visitor-file-row').first()).toContainText('pixel.png');
    await panel.getByTestId('visitor-file-delete').first().click();
    await expect(panel.getByTestId('visitor-file-row')).toHaveCount(0, { timeout: 10_000 });
    const listed = await (await context.request.get(`${artURL}/visitor-files?bucket=photos`)).json();
    expect(listed.total).toBe(0);

    // 5. Anonymous public readers see the artefact but never upload.
    const pub = await context.request.put(`${artURL}/public-access`, { data: { public_access: 'read', org_access: 'none' } });
    expect(pub.ok(), await pub.text()).toBeTruthy();
    const anon = await browser.newContext();
    try {
      const anonPage = await anon.newPage();
      await anonPage.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
      const anonFrame = anonPage.frameLocator(FRAME);
      await anonFrame.locator('#upload').click();
      await expect(anonFrame.locator('#out')).toHaveText(/^ERR:(SIGN_IN_REQUIRED|FORBIDDEN|UNAUTHORIZED)$/, { timeout: 15_000 });
    } finally {
      await anon.close();
    }
    const after = await (await context.request.get(`${artURL}/visitor-files?bucket=photos`)).json();
    expect(after.total).toBe(0);
  });
});
