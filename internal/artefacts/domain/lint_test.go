package domain

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testFile(p, mimeType, body string) ArtefactFile {
	return ArtefactFile{Path: p, MIMEType: mimeType, Content: []byte(body), SizeBytes: int64(len(body))}
}

func TestLintFiles(t *testing.T) {
	tests := []struct {
		name  string
		files []ArtefactFile
		want  []FileWarning
	}{
		{
			name: "clean bundle produces no warnings",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<!doctype html>
<html><head>
<link rel="stylesheet" href="css/app.css">
<script src="js/app.js"></script>
</head><body>
<img src="img/logo.png" srcset="img/logo.png 1x, img/logo@2x.png 2x">
<a href="about.html">About</a>
<style>.hero{background:url("img/logo.png")}</style>
</body></html>`),
				testFile("about.html", "text/html", `<p>About</p>`),
				testFile("css/app.css", "text/css", `.a{background-image:url(../img/logo.png)} @import "../css/base.css";`),
				testFile("css/base.css", "text/css", `body{margin:0}`),
				testFile("js/app.js", "application/javascript", `import init from './dep.js';
import('./lazy.js');
export { x } from './dep.js';
import 'bare';
`),
				testFile("js/dep.js", "application/javascript", `export default 1;`),
				testFile("js/lazy.js", "application/javascript", `export const lazy = 1;`),
				testFile("img/logo.png", "image/png", ""),
				testFile("img/logo@2x.png", "image/png", ""),
			},
			want: nil,
		},
		{
			name: "root-relative html src/href are rewritten by the renderer: only existence matters",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<link rel="stylesheet" href="/style.css"><script src="/nope.js"></script><a href="/docs/">docs</a>`),
				testFile("style.css", "text/css", ""),
				testFile("docs/index.html", "text/html", ""),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "/nope.js"},
			},
		},
		{
			name: "root-relative paths outside html src/href are not rewritten",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<img srcset="/a.png 1x"><video poster="/p.png"></video><div style="background:url(/a.png)"></div>`),
				testFile("css/app.css", "text/css", `body{background:url(/a.png)}`),
				testFile("a.png", "image/png", ""),
				testFile("p.png", "image/png", ""),
			},
			want: []FileWarning{
				{Path: "css/app.css", Code: "ABSOLUTE_PATH", Ref: "/a.png"},
				{Path: "index.html", Code: "ABSOLUTE_PATH", Ref: "/a.png"},
				{Path: "index.html", Code: "ABSOLUTE_PATH", Ref: "/p.png"},
			},
		},
		{
			name: "missing relative file",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<script src="missing.js"></script>`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "missing.js"},
			},
		},
		{
			name: "external resources in fetching context",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<script src="https://cdn.example.com/lib.js"></script>
<img src="//cdn.example.com/a.png">`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "EXTERNAL_RESOURCE", Ref: "https://cdn.example.com/lib.js"},
				{Path: "index.html", Code: "EXTERNAL_RESOURCE", Ref: "//cdn.example.com/a.png"},
			},
		},
		{
			name: "frames are always blocked except about:blank",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<iframe src="https://example.com/widget"></iframe>
<iframe src="about:blank"></iframe>
<iframe src="embedded.html"></iframe>`),
				testFile("embedded.html", "text/html", ""),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "FRAME_BLOCKED", Ref: "https://example.com/widget"},
				{Path: "index.html", Code: "FRAME_BLOCKED", Ref: "embedded.html"},
			},
		},
		{
			name: "skips anchors, non-http schemes, runtime libs and templates",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<a href="#top">top</a>
<a href="mailto:hi@example.com">mail</a>
<a href="tel:+10000000">call</a>
<img src="data:image/png;base64,AAAA">
<script src="/_runtime/libs/chart.js"></script>
<img src="blob:https://example.com/x">
<script src="javascript:void(0)"></script>
<img src="${dynamic}">
<img src="{{ template }}">
<link rel="canonical" href="https://example.com/page">`),
			},
			want: nil,
		},
		{
			name: "srcset candidates are resolved individually",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<img srcset="img/a.png 1x, img/b.png 2x">`),
				testFile("img/a.png", "image/png", ""),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "img/b.png"},
			},
		},
		{
			name: "nested directory resolution succeeds",
			files: []ArtefactFile{
				testFile("css/app.css", "text/css", `@import "../css/base.css";
.hero{background:url("../img/a.png")}`),
				testFile("css/base.css", "text/css", ""),
				testFile("img/a.png", "image/png", ""),
			},
		},
		{
			name: "nested directory resolution reports missing target",
			files: []ArtefactFile{
				testFile("css/app.css", "text/css", `body{background:url('../img/missing.png')}`),
			},
			want: []FileWarning{
				{Path: "css/app.css", Code: "MISSING_FILE", Ref: "../img/missing.png"},
			},
		},
		{
			name: "style attribute urls",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<div style="background:url(https://cdn.example.com/x.png)"></div>
<div style="background-image:url('img/a.png')"></div>`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "EXTERNAL_RESOURCE", Ref: "https://cdn.example.com/x.png"},
				{Path: "index.html", Code: "MISSING_FILE", Ref: "img/a.png"},
			},
		},
		{
			name: "style element imports and urls",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<style>@import "theme.css";@import url(other.css);.a{background:url(./bg.png)}</style>`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "theme.css"},
				{Path: "index.html", Code: "MISSING_FILE", Ref: "other.css"},
				{Path: "index.html", Code: "MISSING_FILE", Ref: "./bg.png"},
			},
		},
		{
			name: "javascript static and dynamic module specifiers",
			files: []ArtefactFile{
				testFile("app.js", "application/javascript", `import x from './dep.js';
import './side.js';
export { y } from '../shared.js';
import('./lazy.js');
import z from 'https://cdn.example.com/z.js';
import '/abs.js';
`),
				testFile("dep.js", "application/javascript", ""),
				testFile("side.js", "application/javascript", ""),
			},
			want: []FileWarning{
				{Path: "app.js", Code: "MISSING_FILE", Ref: "../shared.js"},
				{Path: "app.js", Code: "MISSING_FILE", Ref: "./lazy.js"},
				{Path: "app.js", Code: "ABSOLUTE_PATH", Ref: "/abs.js"},
			},
		},
		{
			name: "query and fragment are stripped for resolution but kept in ref",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<link rel="stylesheet" href="css/app.css?v=3#main">
<img src="img/missing.png?x=1#y">`),
				testFile("css/app.css", "text/css", ""),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "img/missing.png?x=1#y"},
			},
		},
		{
			name: "dedupe by path code and ref",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<img src="a.png"><img src="a.png">
<script src="https://cdn/x.js"></script><script src="https://cdn/x.js"></script>`),
				testFile("page.html", "text/html", `<img src="a.png">`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "a.png"},
				{Path: "index.html", Code: "EXTERNAL_RESOURCE", Ref: "https://cdn/x.js"},
				{Path: "page.html", Code: "MISSING_FILE", Ref: "a.png"},
			},
		},
		{
			name: "files are linted in path order",
			files: []ArtefactFile{
				testFile("z.html", "text/html", `<img src="missing.png">`),
				testFile("a.css", "text/css", `body{background:url(missing.png)}`),
			},
			want: []FileWarning{
				{Path: "a.css", Code: "MISSING_FILE", Ref: "missing.png"},
				{Path: "z.html", Code: "MISSING_FILE", Ref: "missing.png"},
			},
		},
		{
			name: "directory references use index.html",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<a href="docs/">Docs</a><a href="./">Home</a><img src="img/">`),
				testFile("docs/index.html", "text/html", ""),
				testFile("img/logo.png", "image/png", ""),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "img/"},
			},
		},
		{
			name: "navigation links never report external resources",
			files: []ArtefactFile{
				testFile("index.html", "text/html", `<a href="https://example.com">external</a>
<a href="//example.com/path">protocol relative</a>
<area href="missing.html">
<form action="https://example.com/submit"></form>
<form action="/submit"></form>`),
			},
			want: []FileWarning{
				{Path: "index.html", Code: "MISSING_FILE", Ref: "missing.html"},
				{Path: "index.html", Code: "ABSOLUTE_PATH", Ref: "/submit"},
			},
		},
		{
			name: "file kind is detected by mime type or extension",
			files: []ArtefactFile{
				testFile("mod.mjs", "", `import './missing.js'`),
				testFile("page.html", "text/plain", `<img src="m.png">`),
				testFile("styles.css", "text/css", `body{background:url(m.png)}`),
				testFile("data.txt", "text/plain", `url(missing.png)`),
			},
			want: []FileWarning{
				{Path: "mod.mjs", Code: "MISSING_FILE", Ref: "./missing.js"},
				{Path: "page.html", Code: "MISSING_FILE", Ref: "m.png"},
				{Path: "styles.css", Code: "MISSING_FILE", Ref: "m.png"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := LintFiles(tc.files)
			require.Len(t, got, len(tc.want))
			for i, want := range tc.want {
				assert.Equal(t, want.Path, got[i].Path, "warning %d path", i)
				assert.Equal(t, want.Code, got[i].Code, "warning %d code", i)
				assert.Equal(t, want.Ref, got[i].Ref, "warning %d ref", i)
				assert.NotEmpty(t, got[i].Message, "warning %d message", i)
			}
		})
	}
}

func TestLintFilesCapsWarnings(t *testing.T) {
	var body strings.Builder
	for i := 0; i < MaxFileWarnings+10; i++ {
		fmt.Fprintf(&body, `<img src="img/%d.png">`, i)
	}

	got := LintFiles([]ArtefactFile{testFile("index.html", "text/html", body.String())})

	require.Len(t, got, MaxFileWarnings)
	assert.Equal(t, "img/0.png", got[0].Ref)
	assert.Equal(t, fmt.Sprintf("img/%d.png", MaxFileWarnings-1), got[MaxFileWarnings-1].Ref)
}

func TestLintFileWarningMessages(t *testing.T) {
	tests := []struct {
		name string
		file ArtefactFile
		code string
		msg  string
	}{
		{
			name: "absolute path",
			file: testFile("app.css", "text/css", `body{background:url(/bg.png)}`),
			code: "ABSOLUTE_PATH",
			msg:  `root-relative paths are only rewritten in HTML src/href attributes; here it drops the /t/<token>/ prefix and 404s: use a relative path like "style.css"`,
		},
		{
			name: "missing file",
			file: testFile("index.html", "text/html", `<script src="app.js"></script>`),
			code: "MISSING_FILE",
			msg:  "not found in this version",
		},
		{
			name: "external resource",
			file: testFile("index.html", "text/html", `<script src="https://cdn.example.com/app.js"></script>`),
			code: "EXTERNAL_RESOURCE",
			msg:  "external resources are blocked by the artefact CSP unless this instance allows that origin: bundle the file, use /_runtime/libs or the platform libraries (bare imports such as \"preact\", or __artefact.lib())",
		},
		{
			name: "frame blocked",
			file: testFile("index.html", "text/html", `<iframe src="widget.html"></iframe>`),
			code: "FRAME_BLOCKED",
			msg:  "iframes are blocked by the artefact CSP: render the content inline instead",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := LintFiles([]ArtefactFile{tc.file})
			require.Len(t, got, 1)
			assert.Equal(t, tc.code, got[0].Code)
			assert.Equal(t, tc.msg, got[0].Message)
		})
	}
}
