import { test, expect } from '@playwright/test';
import {
  ALICE,
  APP_URL,
  CleanupTracker,
  createArtefactAPI,
  loginContext,
  watchPageErrors,
} from '../helpers/api';

test.describe('04 — Spatial Click-Anywhere Comments, Inline Popover, Text/HTML Anchors & Built-in Creative Libs', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('code artefact: comment anywhere on page (pin), on selected word/phrase, and on an HTML tag with inline Shadow-DOM popover', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW Spatial & Localized Comments',
      files: [
        {
          path: 'index.html',
          mime_type: 'text/html',
          content: `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Review Page</title><style>body{font-family:sans-serif;padding:40px;background:#fff;color:#111;min-height:600px;}#canvas-zone{width:420px;height:180px;background:#f1f5f9;border:1px solid #cbd5e1;border-radius:12px;margin-top:20px;}</style></head>
<body>
  <h2 id="finance-title">Budget Q4 2026 Report</h2>
  <p id="intro">The forecast figure is 420k€ for the platform.</p>
  <button id="cta-submit" type="button">Approve budget</button>
  <div id="canvas-zone">Free zone / Canvas / Diagram</div>
</body>
</html>`,
        },
      ],
    });

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /Preview/i }).click();

    const iframeEl = page.locator('iframe.preview-iframe');
    await expect(iframeEl).toBeVisible();
    const frame = page.frameLocator('iframe.preview-iframe');
    await expect(frame.locator('#finance-title')).toBeVisible({ timeout: 10_000 });

    // 1. Click-anywhere "Pin" mode: click directly on the free canvas zone!
    await page.getByTestId('studio-annotate-button').click();
    await page.getByTestId('annotate-pin').click();
    await page.waitForTimeout(250);
    await frame.locator('#canvas-zone').click({ position: { x: 180, y: 80 } });

    const drawer = page.locator('aside').last();
    await expect(drawer.getByText(/Pin on the page/i)).toBeVisible({ timeout: 5_000 });
    await drawer.locator('textarea').fill('Move this block to the right');
    await drawer.getByRole('button', { name: /^Post$/i }).click();

    await expect(drawer.getByText('Move this block to the right')).toBeVisible();
    const pin1 = frame.locator('.oa-pin', { hasText: '1' });
    await expect(pin1).toBeVisible({ timeout: 5_000 });

    // Clicking pin 1 directly on the page opens the inline Shadow-DOM comment popover!
    await pin1.click();
    const popover = frame.locator('[data-oa-popover="1"]');
    await expect(popover).toBeVisible({ timeout: 5_000 });
    await expect(popover).toContainText('Move this block to the right');
    await expect(popover).toContainText('PW Alice');

    // 2. Enable "Text" mode, select "Budget Q4" inside the iframe, click Shadow-DOM "Comment on selection"
    await page.getByTestId('studio-annotate-button').click();
    await page.getByTestId('annotate-text').click();
    await page.waitForTimeout(250);

    const iframeHandle = await iframeEl.elementHandle();
    const contentFrame = await iframeHandle!.contentFrame();
    expect(contentFrame).not.toBeNull();

    await contentFrame!.evaluate(() => {
      const el = document.getElementById('finance-title')!;
      const textNode = el.firstChild!;
      const txt = textNode.textContent || '';
      const start = txt.indexOf('Budget Q4');
      const range = document.createRange();
      range.setStart(textNode, start);
      range.setEnd(textNode, start + 'Budget Q4'.length);
      const sel = window.getSelection()!;
      sel.removeAllRanges();
      sel.addRange(range);
      el.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }));
    });

    const selBtn = frame.getByRole('button', { name: 'Comment on selection' });
    await expect(selBtn).toBeVisible({ timeout: 5_000 });
    await selBtn.click();

    await expect(drawer.getByText('“Budget Q4”')).toBeVisible({ timeout: 5_000 });
    await drawer.locator('textarea').fill('Verify this amount with finance');
    await drawer.getByRole('button', { name: /^Post$/i }).click();

    await expect(drawer.getByText('Verify this amount with finance')).toBeVisible();
    await expect(frame.locator('.oa-pin', { hasText: '2' })).toBeVisible({ timeout: 5_000 });

    // 3. Enable "HTML tag" inspector mode and click <button id="cta-submit">
    await page.getByTestId('studio-annotate-button').click();
    await page.getByTestId('annotate-element').click();
    await page.waitForTimeout(250);
    await frame.locator('#cta-submit').hover();
    await frame.locator('#cta-submit').click();

    await expect(drawer.getByText('Tag <button>')).toBeVisible({ timeout: 5_000 });
    await expect(drawer.getByText('#cta-submit')).toBeVisible();
    await drawer.locator('textarea').fill('Make this button green');
    await drawer.getByRole('button', { name: /^Post$/i }).click();

    await expect(drawer.getByText('Make this button green')).toBeVisible();
    await expect(frame.locator('.oa-pin', { hasText: '3' })).toBeVisible({ timeout: 5_000 });

    // Verify backend persisted all 3 anchor_data kinds (point, text, element)
    const cRes = await context.request.get(`${APP_URL}/api/v1/artefacts/${art.id}/comments`);
    const savedComments = await cRes.json();
    expect(savedComments).toHaveLength(3);
    expect(savedComments[0].anchor_data.kind).toBe('point');
    expect(savedComments[0].anchor_data.x_pct).toBeGreaterThan(0);
    expect(savedComments[1].anchor_data.kind).toBe('text');
    expect(savedComments[1].anchor_data.quote).toBe('Budget Q4');
    expect(savedComments[2].anchor_data.kind).toBe('element');
    expect(savedComments[2].anchor_data.tag).toBe('button');
    expect(savedComments[2].anchor_data.selector).toBe('#cta-submit');

    // Resolve first comment via UI
    await drawer.getByTitle('Mark as resolved').first().click();
    await expect(drawer.getByText(/Open \(2\)/i)).toBeVisible();

    expect(getErrors()).toEqual([]);
  });

  test('creative templates & self-hosted /_runtime/libs/ (Mermaid, KaTeX, Excalidraw Whiteboard, OAMotion) render offline inside opaque sandbox', async ({
    page,
    context,
  }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);

    // 1. Create Document / RFC from CreateModal -> renders Mermaid SVG + KaTeX formula cleanly!
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /New artefact/i }).click();
    await page.locator('[data-testid="template-card"][data-key="document"]').click();
    await page.getByPlaceholder(/RFC-042/i).fill('PW RFC Mermaid & KaTeX');
    await page.getByRole('button', { name: /Create artefact/i }).click();

    await expect(page).toHaveURL(/\/edit\/a\/[0-9a-f-]{36}/, { timeout: 10_000 });
    const docId = page.url().split('/').pop()!;
    tracker.trackArtefact(docId);

    const docFrame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(docFrame.locator('.mermaid svg')).toBeVisible({ timeout: 15_000 });
    await expect(docFrame.locator('.katex')).toBeVisible({ timeout: 10_000 });

    // 2. Create Whiteboard from CreateModal -> real Excalidraw editor (pinned CDN library)!
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /New artefact/i }).click();
    await page.locator('[data-testid="template-card"][data-key="whiteboard"]').click();
    await page.getByPlaceholder(/Microservices Architecture/i).fill('PW Excalidraw Whiteboard');
    await page.getByRole('button', { name: /Create artefact/i }).click();

    await expect(page).toHaveURL(/\/edit\/a\/[0-9a-f-]{36}/, { timeout: 10_000 });
    const wbId = page.url().split('/').pop()!;
    tracker.trackArtefact(wbId);

    const wbFrame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(wbFrame.locator('#board')).toBeVisible({ timeout: 10_000 });
    await expect(wbFrame.locator('[data-testid="whiteboard-ready"]')).toBeVisible({ timeout: 15_000 });
    await expect(wbFrame.locator('#board .excalidraw')).toBeVisible({ timeout: 15_000 });

    // 3. Create Motion / Video (Remotion style) from CreateModal -> OAMotion player controls & Export WebM!
    await page.goto(APP_URL, { waitUntil: 'networkidle' });
    await page.getByRole('button', { name: /New artefact/i }).click();
    await page.locator('[data-testid="template-card"][data-key="motion"]').click();
    await page.getByPlaceholder(/Release Teaser/i).fill('PW Remotion Explainer');
    await page.getByRole('button', { name: /Create artefact/i }).click();

    await expect(page).toHaveURL(/\/edit\/a\/[0-9a-f-]{36}/, { timeout: 10_000 });
    const motionId = page.url().split('/').pop()!;
    tracker.trackArtefact(motionId);

    const motionFrame = page.frameLocator('iframe[data-testid="sandboxed-artefact-frame"]');
    await expect(motionFrame.locator('#video')).toBeVisible({ timeout: 10_000 });
    await expect(motionFrame.getByRole('button', { name: /Export WebM/i })).toBeVisible({ timeout: 10_000 });

    expect(getErrors()).toEqual([]);
  });
});
