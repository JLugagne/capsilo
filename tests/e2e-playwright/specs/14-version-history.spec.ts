import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, BOB, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS_LABEL = `<img src=x onerror="window.__pwned=1;alert(1)">`;
const XSS_LINE = `<img src=y onerror="window.__pwned=2;alert(2)"><script>window.__pwned=3</script>`;

function page(marker: string, extra = ''): string {
  return `<!doctype html>
<html><head><meta charset="utf-8"><title>Versions</title></head>
<body>
<h1 id="m">${marker}</h1>
<button id="write" type="button">Write</button>
<pre id="w">idle</pre>
${extra}
<script>
document.getElementById('write').addEventListener('click', async () => {
  try {
    await window.artefactDB.put('notes', 'n1', { x: 1 });
    document.getElementById('w').textContent = 'WRITE_OK';
  } catch (e) {
    document.getElementById('w').textContent = 'WRITE_DENIED ' + (e && (e.code || e.status));
  }
});
</script>
</body></html>
`;
}

test.describe('14 — Version history: diff, labels, pinned links, restore', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('versions panel renders hostile labels and diffs as text, pins read-only versions and restores as a new version', async ({
    page: p,
    context,
    browser,
  }) => {
    const getErrors = watchPageErrors(p);
    const dialogs: string[] = [];
    p.on('dialog', async (d) => {
      if (d.type() === 'confirm' && d.message().startsWith('Restore v1?')) {
        await d.accept();
        return;
      }
      dialogs.push(`${d.type()}: ${d.message()}`);
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW versions',
      db_enabled: true,
      files: [{ path: 'index.html', mime_type: 'text/html', content: page('V1_MARKER') }],
    });
    const publish = await context.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/versions`, {
      data: { mode: 'replace', message: 'second', files: [{ path: 'index.html', content: page('V2_MARKER', `<!-- ${XSS_LINE} -->`) }] },
    });
    expect(publish.status()).toBe(201);
    const label = await context.request.patch(`${APP_URL}/api/v1/artefacts/${art.id}/versions/1`, { data: { label: XSS_LABEL } });
    expect(label.status()).toBe(200);

    await p.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await expect(p).toHaveTitle('PW versions · Capsilo');
    await expect(p.frameLocator(FRAME).locator('#m')).toHaveText('V2_MARKER', { timeout: 15_000 });

    await p.getByTestId('viewer-more-button').click();
    await p.getByTestId('versions-toggle').click();
    const panel = p.getByTestId('versions-panel');
    await expect(panel).toBeVisible();
    await expect(panel.getByTestId('version-row')).toHaveCount(2);
    const v1Row = panel.locator('[data-testid="version-row"][data-version="1"]');
    await expect(v1Row.getByTestId('version-label')).toHaveText(XSS_LABEL);
    await expect(v1Row.getByTestId('version-open')).toHaveAttribute('href', `/a/${art.id}?v=1`);

    await panel.getByTestId('diff-from').selectOption('1');
    await panel.getByTestId('diff-to').selectOption('2');
    await panel.getByTestId('diff-compare').click();
    const diff = p.getByTestId('diff-view');
    await expect(diff).toBeVisible();
    await expect(diff.getByTestId('diff-line').filter({ hasText: XSS_LINE })).toHaveCount(1);
    await expect(diff.getByTestId('diff-line').filter({ hasText: 'V1_MARKER' })).toHaveClass(/vdiff-delete/);
    await expect(p.locator('img[src="x"], img[src="y"]')).toHaveCount(0);
    expect(await diff.locator('.vdiff-text *').count()).toBe(0);

    await v1Row.getByTestId('version-label-edit').click();
    await v1Row.getByTestId('version-label-input').fill('Approved v1');
    await v1Row.getByRole('button', { name: 'Save label' }).click();
    await expect(v1Row.getByTestId('version-label')).toHaveText('Approved v1');

    await v1Row.getByTestId('version-open').click();
    await expect(p).toHaveURL(new RegExp(`/a/${art.id}\\?v=1$`));
    await expect(p.getByTestId('pinned-banner')).toContainText('Read-only view of v1');
    await expect(p.getByTestId('pinned-banner')).toContainText('Approved v1');
    const frame = p.frameLocator(FRAME);
    await expect(frame.locator('#m')).toHaveText('V1_MARKER', { timeout: 15_000 });
    await frame.locator('#write').click();
    await expect(frame.locator('#w')).toHaveText(/^WRITE_DENIED/, { timeout: 10_000 });

    await p.getByTestId('pinned-open-latest').click();
    await expect(p).toHaveURL(new RegExp(`/a/${art.id}$`));
    await expect(p.frameLocator(FRAME).locator('#m')).toHaveText('V2_MARKER', { timeout: 15_000 });

    await p.getByTestId('viewer-more-button').click();
    await p.getByTestId('versions-toggle').click();
    await p.locator('[data-testid="version-row"][data-version="1"]').getByTestId('version-restore').click();
    await expect(p.getByTestId('version-row')).toHaveCount(3, { timeout: 10_000 });
    await expect(p.locator('[data-testid="version-row"][data-version="3"]')).toContainText('Restored from v1');
    await expect(p.frameLocator(FRAME).locator('#m')).toHaveText('V1_MARKER', { timeout: 15_000 });

    const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    await loginContext(bobCtx, BOB);
    const bobPage = await bobCtx.newPage();
    await bobPage.goto(`${APP_URL}/a/${art.id}?v=1`, { waitUntil: 'networkidle' });
    await expect(bobPage.locator(FRAME)).toHaveCount(0);
    await expect(bobPage.getByTestId('versions-toggle')).toHaveCount(0);
    const stranger = await bobCtx.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/versions/1/diff/2`);
    expect(stranger.status()).toBe(404);
    await bobCtx.close();

    expect(await p.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined();
    expect(dialogs).toEqual([]);
    expect(getErrors()).toEqual([]);
  });
});
