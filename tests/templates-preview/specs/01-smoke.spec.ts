import { test, expect } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { openTemplate } from '../helpers/preview';

const templatesDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../templates');
const TEMPLATES = fs.readdirSync(templatesDir).filter((d) => fs.existsSync(path.join(templatesDir, d, 'manifest.json')));

test('every template directory is covered', () => {
  expect(TEMPLATES.length).toBeGreaterThanOrEqual(24);
});

for (const name of TEMPLATES) {
  test.describe(name, () => {
    for (const [theme, role] of [['light', 'owner'], ['dark', 'read']] as const) {
      test(`loads without errors (${theme}, ${role})`, async ({ page }) => {
        const errors = await openTemplate(page, name, { theme, role });
        await page.waitForTimeout(300);
        await expect(page.locator('body')).not.toBeEmpty();
        expect(errors).toEqual([]);
      });
    }
  });
}
