import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';
import { E2E_CDN_ORIGIN } from '../helpers/domains';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';
const XSS_NAME = '<img src=x onerror=alert(1)>';

const INDEX = `<!doctype html>
<html><head><meta charset="utf-8"></head>
<body><div id="root">LOADING</div><script type="module" src="app.js"></script></body></html>`;

const APP_TSX = `import { useState } from 'preact/hooks';
import { render } from 'react-dom';
import { Counter } from './components/Counter';

function App() {
  const [n, setN] = useState<number>(0);
  return <Counter value={n} onInc={() => setN(n + 1)} />;
}
render(<App />, document.getElementById('root')!);
`;

const COUNTER_TSX = `export function Counter(props: { value: number; onInc: () => void }) {
  return <button id="inc" onClick={props.onInc}>TSX count {props.value}</button>;
}
`;

test.describe('20 — TSX/JSX build on publish', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('a TSX artefact is bundled on publish and renders in the sandboxed frame', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    await loginContext(context, ALICE);
    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, {
      data: {
        kind: 'code',
        title: 'PW TSX',
        files: [
          { path: 'index.html', content: INDEX },
          { path: 'app.tsx', content: APP_TSX },
          { path: 'components/Counter.tsx', content: COUNTER_TSX },
        ],
      },
    });
    expect(res.status(), await res.text()).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);
    const built = body.files.find((f: { path: string }) => f.path === 'app.js');
    expect(built.generated_from).toBe('app.tsx');
    expect(built.content).toContain(`${E2E_CDN_ORIGIN}/libs/preact@`);

    await page.goto(`${APP_URL}/a/${body.artefact.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator(FRAME);
    await expect(frame.locator('#inc')).toHaveText('TSX count 0', { timeout: 20_000 });
    await frame.locator('#inc').click();
    await expect(frame.locator('#inc')).toHaveText('TSX count 1');
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });

  test('derived files are read-only in the studio and hostile file names stay inert text', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW TSX studio',
      files: [
        { path: 'index.html', content: INDEX },
        { path: 'app.tsx', content: APP_TSX },
        { path: 'components/Counter.tsx', content: COUNTER_TSX },
        { path: `${XSS_NAME}.tsx`, content: 'export const x: number = 1;' },
      ],
    });

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await expect(page.locator('.cm-editor')).toBeVisible();

    const derivedTab = page.locator('.studio-ftab', { hasText: 'app.js' }).first();
    await expect(derivedTab.locator('.studio-ftab-generated')).toHaveText('built');
    await expect(derivedTab.locator('.studio-ftab-x')).toHaveCount(0);
    await derivedTab.locator('.studio-ftab-btn').click();
    await expect(page.getByTestId('generated-note')).toContainText('Generated from app.tsx');
    await expect(page.locator('.cm-content')).toHaveAttribute('contenteditable', 'false');

    const hostileTab = page.locator('.studio-ftab', { hasText: `${XSS_NAME}.js` }).first();
    await expect(hostileTab).toBeVisible();
    await hostileTab.locator('.studio-ftab-btn').click();
    await expect(page.getByTestId('generated-note')).toContainText(`Generated from ${XSS_NAME}.tsx`);
    expect(await page.locator('img[src="x"]').count()).toBe(0);

    // Publishing from the studio leaves the derived files out and rebuilds them.
    const [pub] = await Promise.all([
      page.waitForRequest((r) => r.url().endsWith(`/api/v1/artefacts/${art.id}/versions`) && r.method() === 'POST'),
      page.getByRole('button', { name: /Publish v2/ }).click(),
    ]);
    const sent = (pub.postDataJSON() as { files: { path: string }[] }).files.map((f) => f.path);
    expect(sent).toContain('app.tsx');
    expect(sent).not.toContain('app.js');
    await expect(page.getByRole('button', { name: /Publish v3/ })).toBeVisible({ timeout: 15_000 });

    expect(dialogs).toEqual([]);
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });

  test('a hostile import is refused with BUILD_FAILED and the message is shown as text', async ({ page, context }) => {
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'PW TSX hostile',
      files: [{ path: 'index.html', content: INDEX }, { path: 'app.tsx', content: APP_TSX }, { path: 'components/Counter.tsx', content: COUNTER_TSX }],
    });

    for (const spec of ['/etc/passwd', '../../../etc/passwd', 'node:fs', 'https://evil.example/x.js', XSS_NAME]) {
      const res = await context.request.post(`${APP_URL}/api/v1/artefacts/${art.id}/versions`, {
        data: { mode: 'patch', files: [{ path: 'app.tsx', content: `import x from '${spec}'; console.log(x);` }] },
      });
      expect(res.status(), spec).toBe(400);
      const err = await res.json();
      expect(err.code, spec).toBe('BUILD_FAILED');
      expect(err.message, spec).toContain('app.tsx:1:');
      expect(err.message, spec).not.toContain('root:x:0');
    }

    await page.goto(`${APP_URL}/edit/a/${art.id}`, { waitUntil: 'networkidle' });
    await page.locator('.studio-ftab', { hasText: 'app.tsx' }).first().locator('.studio-ftab-btn').click();
    await page.locator('.cm-content').click();
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.insertText(`import x from '${XSS_NAME}'; console.log(x);`);
    await page.getByRole('button', { name: /Publish v2/ }).click();
    await expect(page.getByText(/is not available/).first()).toBeVisible({ timeout: 15_000 });
    expect(await page.locator('img[src="x"]').count()).toBe(0);
    expect(dialogs).toEqual([]);
  });
});
