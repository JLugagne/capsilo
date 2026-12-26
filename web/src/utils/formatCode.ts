/**
 * Prettier is loaded with dynamic imports only when the user clicks "Format", so it
 * never weighs on the studio's initial bundle.
 */

type Parser = 'babel' | 'babel-ts' | 'typescript' | 'css' | 'html' | 'json' | 'markdown';

export function formatParserFor(path: string): Parser | null {
  const lower = path.toLowerCase();
  if (/\.(m?js|jsx)$/.test(lower)) return 'babel';
  if (/\.tsx?$/.test(lower)) return 'typescript';
  if (lower.endsWith('.css')) return 'css';
  if (/\.html?$/.test(lower)) return 'html';
  if (/\.(json|webmanifest)$/.test(lower)) return 'json';
  if (lower.endsWith('.md')) return 'markdown';
  return null;
}

export async function formatSource(path: string, source: string): Promise<string> {
  const parser = formatParserFor(path);
  if (!parser) throw new Error('Formatting is not available for this file type.');
  const [prettier, estree, babel, typescript, postcss, html, markdown] = await Promise.all([
    import('prettier/standalone'),
    import('prettier/plugins/estree'),
    import('prettier/plugins/babel'),
    import('prettier/plugins/typescript'),
    import('prettier/plugins/postcss'),
    import('prettier/plugins/html'),
    import('prettier/plugins/markdown'),
  ]);
  return prettier.format(source, {
    parser,
    plugins: [estree, babel, typescript, postcss, html, markdown],
    tabWidth: 2,
    printWidth: 100,
  });
}
