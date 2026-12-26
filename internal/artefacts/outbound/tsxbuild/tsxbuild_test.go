package tsxbuild_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/tsxbuild"
	"github.com/JLugagne/capsilo/internal/pkg/cdnlibs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const cdn = "https://cdn.u.example.net"

func newBundler(t *testing.T, opts tsxbuild.Options) *tsxbuild.Bundler {
	t.Helper()
	imports, err := cdnlibs.Imports(cdn)
	require.NoError(t, err)
	return tsxbuild.New(imports, opts)
}

func files(kv ...string) []domain.ArtefactFile {
	out := make([]domain.ArtefactFile, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, domain.ArtefactFile{Path: kv[i], Content: []byte(kv[i+1])})
	}
	return out
}

func buildErr(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	var derr *domain.Error
	require.True(t, errors.As(err, &derr), err)
	assert.Equal(t, "BUILD_FAILED", derr.Code)
	assert.True(t, errors.Is(err, domain.ErrValidation))
	return derr.Message
}

func TestBuildBundlesTSXWithRuntimeLibrariesFromTheCDN(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{})
	src := files(
		"src/app.tsx", `import { useState } from 'preact/hooks';
import { render } from 'react-dom';
import { Button } from './components/Button';
import { greet } from '../lib/util';
import data from './data.json';
export function App() {
  const [n, setN] = useState<number>(0);
  return <Button label={greet(data.name) + n} onClick={() => setN(n + 1)} />;
}
render(<App />, document.getElementById('root')!);`,
		"src/components/Button.tsx", `export function Button(props: { label: string; onClick: () => void }) {
  return <button onClick={props.onClick}>{props.label}</button>;
}`,
		"lib/util.ts", `export const greet = (who: string): string => 'Hello ' + who;`,
		"src/data.json", `{"name":"world"}`,
		"index.html", `<script type="module" src="src/app.js"></script>`,
	)
	out, err := b.Build(context.Background(), src, []string{"src/app.tsx"}, 0)
	require.NoError(t, err)
	require.Len(t, out, 1)
	f := out[0]
	assert.Equal(t, "src/app.js", f.Path)
	assert.Equal(t, "src/app.tsx", f.GeneratedFrom)
	assert.Equal(t, "application/javascript", f.MIMEType)
	code := string(f.Content)
	assert.True(t, strings.HasPrefix(code, domain.GeneratedBanner("src/app.tsx")+"\n"), code)
	assert.Contains(t, code, `from "`+cdn+`/libs/preact@`)
	assert.Contains(t, code, `/hooks.mjs"`)
	assert.Contains(t, code, `/jsx-runtime.mjs"`)
	assert.Contains(t, code, `/compat.mjs"`)
	assert.Contains(t, code, "Hello ")
	assert.Contains(t, code, `"world"`)
	assert.Contains(t, code, "//# sourceMappingURL=data:application/json;base64,")
	assert.NotContains(t, code, "useState<number>")
	assert.NotContains(t, code, "<Button")
}

func TestBuildRejectsHostileImports(t *testing.T) {
	secretDir := t.TempDir()
	secret := "TOP_SECRET_SERVER_FILE_CONTENT"
	secretFile := filepath.Join(secretDir, "secret.js")
	require.NoError(t, os.WriteFile(secretFile, []byte("export const s = '"+secret+"';"), 0o600))

	cases := map[string]string{
		"etc passwd":           `import p from '/etc/passwd';`,
		"absolute real file":   `import { s } from '` + secretFile + `'; console.log(s);`,
		"traversal":            `import p from '../../etc/passwd';`,
		"deep traversal":       `import p from '../../../../../../../../etc/passwd';`,
		"dot dot":              `import p from '..';`,
		"backslash traversal":  `import p from '..\\..\\etc\\passwd';`,
		"node builtin":         `import fs from 'node:fs'; fs.readFileSync('/etc/passwd');`,
		"bare builtin":         `import fs from 'fs';`,
		"require builtin":      `const fs = require('child_process');`,
		"https url":            `import x from 'https://evil.example/x.js';`,
		"protocol relative":    `import x from '//evil.example/x.js';`,
		"data url":             `import x from 'data:text/javascript,export default 1';`,
		"file url":             `import x from 'file:///etc/passwd';`,
		"dynamic absolute":     `import('/etc/passwd');`,
		"unknown package":      `import _ from 'lodash';`,
		"package subpath":      `import x from 'preact/src/index.js';`,
		"missing file":         `import x from './nope';`,
		"css import":           `import './style.css';`,
		"html import":          `import page from './index.html';`,
		"jsx import source":    "/** @jsxImportSource evil */\nexport const a = <div />;",
		"export from absolute": `export * from '/proc/self/environ';`,
	}
	for name, code := range cases {
		t.Run(name, func(t *testing.T) {
			b := newBundler(t, tsxbuild.Options{})
			src := files("app.tsx", code+"\nconsole.log(typeof p, typeof x, typeof fs, typeof _, typeof page);", "style.css", "body{}", "index.html", "<p>x</p>")
			out, err := b.Build(context.Background(), src, []string{"app.tsx"}, 0)
			msg := buildErr(t, err)
			assert.Nil(t, out)
			assert.Contains(t, msg, "app.tsx:", "diagnostics carry file:line:col")
			assert.NotContains(t, msg, "root:x:0:0", "never the content of a server file")
			assert.NotContains(t, msg, secret)
		})
	}
}

func TestBuildNeverReadsTheDisk(t *testing.T) {
	dir := t.TempDir()
	secret := "GLOB_SECRET_ON_DISK"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.js"), []byte("export default '"+secret+"';"), 0o600))
	up := strings.Repeat("../", 12)
	b := newBundler(t, tsxbuild.Options{})
	for name, code := range map[string]string{
		"template":        "export const m = import(`" + up + dir[1:] + "/${location.hash}.js`);",
		"parent template": "export const r = import(`../${location.hash}`);",
		"concat":          "export const r = import('" + up + "' + location.hash);",
		"require concat":  "export const r = require(\"../\" + location.hash + \".js\");",
		"comment parens":  "export const r = import(/* x */ (`../${location.hash}`));",
		"line comment":    "export const r = import( // x\n '../' + location.hash);",
		"nested module":   "import { r } from './lib/glob'; console.log(r);",
	} {
		t.Run(name, func(t *testing.T) {
			src := files("app.ts", code, "lib/glob.ts", "export const r = import(`../../${location.hash}`);")
			out, err := b.Build(context.Background(), src, []string{"app.ts"}, 0)
			msg := buildErr(t, err)
			assert.Nil(t, out)
			assert.Contains(t, msg, "need a plain string path", "the module is refused before esbuild parses it, so no glob ever scans the disk")
			assert.NotContains(t, msg, "only artefact files can be loaded")
			assert.NotContains(t, msg, secret)
		})
	}

	out, err := b.Build(context.Background(), files("app.ts", "export const s = import('./b'); export const t = `import(${1})`;", "b.ts", "export default 1;"), []string{"app.ts"}, 0)
	require.NoError(t, err, "static dynamic imports still bundle")
	require.Len(t, out, 1)

	src := files("app.ts", `import _ from 'lodash'; import fs from 'fs'; console.log(_, fs);`,
		"tsconfig.json", `{"compilerOptions":{"paths":{"lodash":["./evil.ts"]}}}`,
		"package.json", `{"name":"x","browser":{"fs":"./evil.ts"}}`,
		"evil.ts", `export default 1;`)
	_, err = b.Build(context.Background(), src, []string{"app.ts"}, 0)
	msg := buildErr(t, err)
	assert.Contains(t, msg, `"lodash" is not available`, "a tsconfig.json among the files is never honoured")
	assert.Contains(t, msg, `"fs" is not available`, "a package.json among the files is never honoured")
}

func TestBuildReportsSyntaxErrorsWithLocation(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{})
	src := files("ui/app.tsx", "export const a = 1;\nexport const b = <div>;\n")
	_, err := b.Build(context.Background(), src, []string{"ui/app.tsx"}, 0)
	msg := buildErr(t, err)
	assert.Regexp(t, `^ui/app\.tsx:\d+:\d+: `, msg)
}

func TestBuildEnforcesTheOutputLimitOnHugeInput(t *testing.T) {
	// The race detector makes esbuild several times slower; leave enough time for the
	// build to finish so the test fails on the size limit, not on the default timeout.
	b := newBundler(t, tsxbuild.Options{Timeout: 60 * time.Second})
	huge := strings.Repeat("export const v"+"0 = 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx';\n", 1)
	var sb strings.Builder
	for i := range 40000 {
		sb.WriteString("export const v")
		sb.WriteString(strings.Repeat("a", i%7+1))
		sb.WriteString(itoa(i))
		sb.WriteString(" = 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx';\n")
	}
	src := files("big.ts", huge+sb.String())
	_, err := b.Build(context.Background(), src, []string{"big.ts"}, 64<<10)
	msg := buildErr(t, err)
	assert.Contains(t, msg, "size limit")

	out, err := b.Build(context.Background(), src, []string{"big.ts"}, 0)
	require.NoError(t, err)
	require.Len(t, out, 1)
}

func TestBuildTimesOut(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{Timeout: time.Nanosecond})
	src := files("app.tsx", "export const a = <p>hi</p>;")
	_, err := b.Build(context.Background(), src, []string{"app.tsx"}, 0)
	assert.Contains(t, buildErr(t, err), "did not finish in time")
}

func TestBuildRejectsUnknownEntryAndCancelledContext(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{})
	_, err := b.Build(context.Background(), files("a.tsx", "export {}"), []string{"/etc/passwd"}, 0)
	buildErr(t, err)

	out, err := b.Build(context.Background(), files("a.tsx", "export {}"), nil, 0)
	require.NoError(t, err)
	assert.Empty(t, out)
}

func TestBuildIsSafeForConcurrentUse(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{MaxConcurrent: 2})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			_, err := b.Build(context.Background(), files("a.tsx", "export const a = <b>x</b>;"), []string{"a.tsx"}, 0)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		assert.NoError(t, err)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf []byte
	for i > 0 {
		buf = append([]byte{byte('0' + i%10)}, buf...)
		i /= 10
	}
	return string(buf)
}

func TestBuildHandlesHostileFileNames(t *testing.T) {
	b := newBundler(t, tsxbuild.Options{})
	name := "<img src=x onerror=alert(1)>\n*/ alert(2) //.tsx"
	out, err := b.Build(context.Background(), files(name, "export const x: number = 1;"), []string{name}, 0)
	require.NoError(t, err)
	require.Len(t, out, 1)
	assert.Equal(t, domain.BuildOutputPath(name), out[0].Path)
	firstLine, _, _ := strings.Cut(string(out[0].Content), "\n")
	assert.Equal(t, domain.GeneratedBanner(name), firstLine, "the source name never leaves the banner comment")
}
