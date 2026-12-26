package domain

import (
	stdhtml "html"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	xhtml "golang.org/x/net/html"
)

// FileWarning is a non-blocking problem found in a published bundle.
type FileWarning struct {
	Path    string `json:"path"`    // file containing the reference
	Code    string `json:"code"`    // ABSOLUTE_PATH | MISSING_FILE | EXTERNAL_RESOURCE | FRAME_BLOCKED
	Ref     string `json:"ref"`     // the reference as written
	Message string `json:"message"` // short actionable English explanation
}

// MaxFileWarnings caps the number of warnings returned for a single bundle.
const MaxFileWarnings = 50

// Warning codes.
const (
	warnCodeAbsolutePath     = "ABSOLUTE_PATH"
	warnCodeMissingFile      = "MISSING_FILE"
	warnCodeExternalResource = "EXTERNAL_RESOURCE"
	warnCodeFrameBlocked     = "FRAME_BLOCKED"
)

// Warning messages.
const (
	warnMsgAbsolutePath     = `root-relative paths are only rewritten in HTML src/href attributes; here it drops the /t/<token>/ prefix and 404s: use a relative path like "style.css"`
	warnMsgMissingFile      = "not found in this version"
	warnMsgExternalResource = "external resources are blocked by the artefact CSP unless this instance allows that origin: bundle the file, use /_runtime/libs or the platform libraries (bare imports such as \"preact\", or __artefact.lib())"
	warnMsgFrameBlocked     = "iframes are blocked by the artefact CSP: render the content inline instead"
)

// fileKind is the subset of bundle files the linter understands.
type fileKind int

const (
	kindNone fileKind = iota
	kindHTML
	kindCSS
	kindJS
)

// refContext describes how a reference is consumed, which drives classification.
type refContext int

const (
	refFetch refContext = iota
	refNavigation
	refFrame
)

// rootRewritten marks HTML src/href attributes: the renderer rewrites their
// root-relative values (/x -> /t/<token>/x), so "/style.css" works there.
type rootRewrite bool

const (
	notRewritten rootRewrite = false
	rewritten    rootRewrite = true
)

// LintFiles reports non-blocking CSP and bundle-consistency problems in a
// published version's files. It never fails: files that are not HTML, CSS or
// JavaScript are ignored and the report is capped at MaxFileWarnings.
func LintFiles(files []ArtefactFile) []FileWarning {
	l := &linter{
		files: make(map[string]struct{}, len(files)),
		seen:  make(map[string]struct{}),
	}
	for _, f := range files {
		l.files[f.Path] = struct{}{}
	}

	sorted := make([]ArtefactFile, len(files))
	copy(sorted, files)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	for _, f := range sorted {
		if len(l.warnings) >= MaxFileWarnings {
			break
		}
		if f.GeneratedFrom != "" {
			continue
		}
		switch classifyFile(f) {
		case kindHTML:
			l.lintHTML(f)
		case kindCSS:
			l.scanCSS(f, string(f.Content))
		case kindJS:
			l.lintJS(f)
		case kindNone:
		}
	}
	return l.warnings
}

type linter struct {
	files    map[string]struct{}
	warnings []FileWarning
	seen     map[string]struct{}
}

func (l *linter) emit(filePath, code, ref, message string) {
	if len(l.warnings) >= MaxFileWarnings {
		return
	}
	key := filePath + "\x00" + code + "\x00" + ref
	if _, dup := l.seen[key]; dup {
		return
	}
	l.seen[key] = struct{}{}
	l.warnings = append(l.warnings, FileWarning{Path: filePath, Code: code, Ref: ref, Message: message})
}

func classifyFile(f ArtefactFile) fileKind {
	mimeType := strings.ToLower(strings.TrimSpace(f.MIMEType))
	if i := strings.IndexByte(mimeType, ';'); i >= 0 {
		mimeType = strings.TrimSpace(mimeType[:i])
	}
	switch mimeType {
	case "text/html":
		return kindHTML
	case "text/css":
		return kindCSS
	case "application/javascript", "text/javascript":
		return kindJS
	}
	switch strings.ToLower(path.Ext(f.Path)) {
	case ".html", ".htm":
		return kindHTML
	case ".css":
		return kindCSS
	case ".js", ".mjs":
		return kindJS
	}
	return kindNone
}

// checkRef classifies one reference written in file and records a warning when
// it would break under the artefact CSP.
func (l *linter) checkRef(file ArtefactFile, raw string, ctx refContext, rw rootRewrite) {
	ref := strings.TrimSpace(raw)
	if ref == "" || strings.HasPrefix(ref, "#") {
		return
	}
	if strings.Contains(ref, "${") || strings.Contains(ref, "{{") {
		return
	}
	lower := strings.ToLower(ref)

	if ctx == refFrame {
		if lower == "about:blank" {
			return
		}
		l.emit(file.Path, warnCodeFrameBlocked, ref, warnMsgFrameBlocked)
		return
	}

	if strings.HasPrefix(lower, "//") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		if ctx == refFetch {
			l.emit(file.Path, warnCodeExternalResource, ref, warnMsgExternalResource)
		}
		return
	}

	if scheme, ok := urlScheme(ref); ok {
		switch scheme {
		case "data", "blob", "mailto", "tel", "javascript", "about", "sms":
			return
		}
		// Any other scheme is not a bundle path; leave it alone.
		return
	}

	if strings.HasPrefix(ref, "/_runtime/") {
		return
	}
	if strings.HasPrefix(ref, "/") {
		if rw == rewritten {
			// Rewritten to /t/<token>/<rest>: it only has to exist in the bundle.
			l.checkBundlePath(file, ref, strings.TrimLeft(ref, "/"), "")
			return
		}
		l.emit(file.Path, warnCodeAbsolutePath, ref, warnMsgAbsolutePath)
		return
	}

	l.checkRelativeRef(file, ref)
}

func (l *linter) checkRelativeRef(file ArtefactFile, ref string) {
	l.checkBundlePath(file, ref, ref, path.Dir(file.Path))
}

// checkBundlePath resolves refPath against dir and reports MISSING_FILE when it is
// not part of the bundle (a directory resolves to its index.html).
func (l *linter) checkBundlePath(file ArtefactFile, ref, refPath, dir string) {
	if i := strings.IndexAny(refPath, "?#"); i >= 0 {
		refPath = refPath[:i]
	}
	if unescaped, err := url.PathUnescape(refPath); err == nil {
		refPath = unescaped
	}
	if refPath == "" {
		return
	}

	isDir := strings.HasSuffix(refPath, "/")
	resolved := path.Join(dir, refPath)
	if resolved == "." {
		isDir = true
	}
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		l.emit(file.Path, warnCodeMissingFile, ref, warnMsgMissingFile)
		return
	}
	if isDir {
		if _, ok := l.files[path.Join(resolved, "index.html")]; ok {
			return
		}
		l.emit(file.Path, warnCodeMissingFile, ref, warnMsgMissingFile)
		return
	}
	if _, ok := l.files[resolved]; ok {
		return
	}
	l.emit(file.Path, warnCodeMissingFile, ref, warnMsgMissingFile)
}

// urlScheme returns the lowercased URI scheme of ref, if it starts with one.
func urlScheme(ref string) (string, bool) {
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c == ':' {
			if i == 0 {
				return "", false
			}
			return strings.ToLower(ref[:i]), true
		}
		if isSchemeChar(c, i == 0) {
			continue
		}
		return "", false
	}
	return "", false
}

func isSchemeChar(c byte, first bool) bool {
	if first {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'
}

// lintHTML walks an HTML file with the tokenizer and checks every reference
// that fetches a subresource, navigates, or embeds a frame.
func (l *linter) lintHTML(f ArtefactFile) {
	z := xhtml.NewTokenizer(strings.NewReader(string(f.Content)))
	inStyle := false
	for len(l.warnings) < MaxFileWarnings {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			return
		case xhtml.TextToken:
			if inStyle {
				l.scanCSS(f, string(z.Text()))
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			tag := strings.ToLower(tok.Data)
			if tt == xhtml.StartTagToken && tag == "style" {
				inStyle = true
			}
			l.lintHTMLTag(f, tag, tok.Attr)
		case xhtml.EndTagToken:
			if strings.EqualFold(z.Token().Data, "style") {
				inStyle = false
			}
		case xhtml.CommentToken, xhtml.DoctypeToken:
		}
	}
}

var (
	fetchSrcTags = map[string]bool{
		"script": true, "img": true, "source": true, "video": true,
		"audio": true, "track": true, "embed": true,
	}
	srcsetTags = map[string]bool{"img": true, "source": true}
)

func (l *linter) lintHTMLTag(f ArtefactFile, tag string, attrs []xhtml.Attribute) {
	inputImage := false
	if tag == "input" {
		if typ, ok := attrValue(attrs, "type"); ok && strings.EqualFold(strings.TrimSpace(typ), "image") {
			inputImage = true
		}
	}
	rel := ""
	if tag == "link" {
		rel, _ = attrValue(attrs, "rel")
	}

	for _, a := range attrs {
		key := strings.ToLower(a.Key)
		val := stdhtml.UnescapeString(a.Val)
		switch {
		case key == "style":
			l.scanCSS(f, val)
		case key == "srcset" && srcsetTags[tag]:
			l.lintSrcset(f, val)
		case key == "src" && (tag == "iframe" || tag == "frame"):
			l.checkRef(f, val, refFrame, notRewritten)
		case key == "src" && (fetchSrcTags[tag] || (tag == "input" && inputImage)):
			l.checkRef(f, val, refFetch, rewritten)
		case key == "poster" && tag == "video":
			l.checkRef(f, val, refFetch, notRewritten)
		case key == "data" && tag == "object":
			l.checkRef(f, val, refFetch, notRewritten)
		case key == "href" && tag == "link":
			ctx := refFetch
			if isNavigationRel(rel) {
				ctx = refNavigation
			}
			l.checkRef(f, val, ctx, rewritten)
		case key == "href" && (tag == "a" || tag == "area"):
			l.checkRef(f, val, refNavigation, rewritten)
		case key == "action" && tag == "form":
			l.checkRef(f, val, refNavigation, notRewritten)
		}
	}
}

func attrValue(attrs []xhtml.Attribute, key string) (string, bool) {
	for _, a := range attrs {
		if strings.EqualFold(a.Key, key) {
			return stdhtml.UnescapeString(a.Val), true
		}
	}
	return "", false
}

var navigationLinkRels = map[string]bool{
	"canonical": true, "alternate": true, "next": true, "prev": true,
	"author": true, "license": true, "help": true, "search": true,
}

// isNavigationRel reports whether every rel token names a navigation-style link
// rather than a fetched subresource.
func isNavigationRel(rel string) bool {
	fields := strings.Fields(strings.ToLower(rel))
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		if !navigationLinkRels[f] {
			return false
		}
	}
	return true
}

// lintSrcset splits a srcset value on commas and checks each candidate's URL.
func (l *linter) lintSrcset(f ArtefactFile, val string) {
	for _, candidate := range strings.Split(val, ",") {
		fields := strings.Fields(candidate)
		if len(fields) == 0 {
			continue
		}
		l.checkRef(f, fields[0], refFetch, notRewritten)
	}
}

var (
	cssURLRefRe    = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^'")\s]+))\s*\)`)
	cssImportRefRe = regexp.MustCompile(`(?i)@import\s+(?:"([^"]*)"|'([^']*)')`)
)

// scanCSS checks url(...) references and @import "..." strings in a CSS
// fragment (a stylesheet, a <style> element or a style attribute).
func (l *linter) scanCSS(f ArtefactFile, css string) {
	type hit struct {
		pos int
		ref string
	}
	var hits []hit
	for _, m := range cssURLRefRe.FindAllStringSubmatchIndex(css, -1) {
		hits = append(hits, hit{pos: m[0], ref: firstSubmatch(css, m, 1, 2, 3)})
	}
	for _, m := range cssImportRefRe.FindAllStringSubmatchIndex(css, -1) {
		hits = append(hits, hit{pos: m[0], ref: firstSubmatch(css, m, 1, 2)})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	for _, h := range hits {
		l.checkRef(f, h.ref, refFetch, notRewritten)
	}
}

func firstSubmatch(s string, idx []int, groups ...int) string {
	for _, g := range groups {
		if 2*g+1 < len(idx) && idx[2*g] >= 0 {
			return s[idx[2*g]:idx[2*g+1]]
		}
	}
	return ""
}

var jsModuleRefRes = []*regexp.Regexp{
	// import x from './x.js' / import {a} from "./x.js"
	regexp.MustCompile(`(?m)\bimport\s+(?:[^'";]*?\s+from\s+)?['"]([^'"]+)['"]`),
	// export {x} from './x.js'
	regexp.MustCompile(`(?m)\bexport\s+[^'";]*?\s+from\s+['"]([^'"]+)['"]`),
	// import('./x.js')
	regexp.MustCompile(`\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)`),
}

// lintJS checks only static module specifiers; anything that is not a relative
// or root-absolute path is a bare specifier and is ignored.
func (l *linter) lintJS(f ArtefactFile) {
	code := string(f.Content)
	type hit struct {
		pos int
		ref string
	}
	var hits []hit
	for _, re := range jsModuleRefRes {
		for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
			hits = append(hits, hit{pos: m[0], ref: code[m[2]:m[3]]})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	for _, h := range hits {
		ref := strings.TrimSpace(h.ref)
		if !strings.HasPrefix(ref, "./") && !strings.HasPrefix(ref, "../") && !strings.HasPrefix(ref, "/") {
			continue
		}
		l.checkRef(f, ref, refFetch, notRewritten)
	}
}
