package domain

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// ExtraCSP holds optional operator-configured CSP extensions.
type ExtraCSP struct {
	ScriptSrc  string
	StyleSrc   string
	ImgSrc     string
	ConnectSrc string
	FontSrc    string
}

// ParseArtefactID validates that raw is a canonical UUID artefact identifier.
func ParseArtefactID(raw string) (string, bool) {
	u, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return u.String(), true
}

// FrameAncestors returns the CSP frame-ancestors value: ONLY the app (the trusted Host Shell)
// may embed an artefact (plus the plain localhost equivalent of *.localhost in local dev).
// 'self' is deliberately absent: an artefact must not be able to frame itself or another artefact.
func FrameAncestors(appOrigin string) string {
	origin := strings.TrimRight(strings.TrimSpace(appOrigin), "/")
	ancestors := []string{origin}
	if u, err := parseOrigin(origin); err == nil {
		if strings.HasSuffix(strings.ToLower(u.Hostname()), ".localhost") {
			alt := u.Scheme + "://localhost"
			if p := u.Port(); p != "" {
				alt += ":" + p
			}
			if alt != origin {
				ancestors = append(ancestors, alt)
			}
		}
	}
	return strings.Join(ancestors, " ")
}

func parseOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid origin")
	}
	return u, nil
}

// BuildArtefactCSP returns the Content-Security-Policy of a file served from an artefact's
// DEDICATED origin (renderOrigin = scheme://<artefact-uuid>.<artefact domain>).
//
// The sandbox keeps allow-same-origin so the artefact owns a real origin (localStorage,
// IndexedDB). This is safe ONLY because that origin is unique to the artefact and lives on a
// different site than the app: it can never reach the app's cookies, storage or DOM. The
// handler MUST only emit this CSP for requests whose Host is that artefact's own host.
//
// Every fetch directive stays locked to the artefact's capability prefix
// (<renderOrigin>/t/<assetToken>/), its runtime prefix and the shared static-library origin
// cdnOrigin (cdn.<artefact domain>, GET-only platform libraries), so the artefact cannot call
// the app (/api, /auth, /mcp…), other artefacts, or arbitrary third parties (unless the
// operator adds ExtraCSP sources). 'wasm-unsafe-eval' lets WebAssembly libraries compile;
// 'unsafe-eval' is never allowed. No top-navigation, no nested frames, no plugins, no form
// posts.
func BuildArtefactCSP(renderOrigin, assetToken, appOrigin, cdnOrigin string, extra ExtraCSP) string {
	join := func(base, add string) string {
		add = strings.TrimSpace(add)
		if add == "" {
			return base
		}
		return base + " " + add
	}
	o := strings.TrimRight(strings.TrimSpace(renderOrigin), "/")
	prefix := fmt.Sprintf("%s/t/%s/", o, assetToken)
	runtimePrefix := o + "/_runtime/"
	cdn := strings.TrimRight(strings.TrimSpace(cdnOrigin), "/")

	directives := []string{
		"sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin",
		"default-src " + prefix,
		"script-src " + join(prefix+" "+runtimePrefix+" "+cdn+" 'unsafe-inline' 'wasm-unsafe-eval' blob:", extra.ScriptSrc),
		"worker-src " + prefix + " blob:",
		"style-src " + join(prefix+" "+runtimePrefix+" "+cdn+" 'unsafe-inline'", extra.StyleSrc),
		"img-src " + join(prefix+" "+cdn+" data: blob:", extra.ImgSrc),
		"font-src " + join(prefix+" "+runtimePrefix+" "+cdn+" data:", extra.FontSrc),
		"connect-src " + join(prefix+" "+cdn, extra.ConnectSrc),
		"frame-src 'none'",
		"object-src 'none'",
		"base-uri " + prefix,
		"form-action 'none'",
		"frame-ancestors " + FrameAncestors(appOrigin),
	}
	return strings.Join(directives, "; ")
}

// rootRelAttrRe matches root-relative asset attributes like src="/app.js" or href="/style.css"
// (protocol-relative "//..." URLs are left intact).
var rootRelAttrRe = regexp.MustCompile(`(?i)\b(src|href)=(["'])/([^/"'\s>][^"']*)`)

var importMapRe = regexp.MustCompile(`type\s*=\s*["']?importmap`)

// headOpenTagRe matches an opening <head> or <head ...> tag (case-insensitive when matched against ASCII-lowercased HTML).
var headOpenTagRe = regexp.MustCompile(`<head(?:\s[^>]*)?>`)

// RuntimeInjection is what InjectRuntimeScript adds to an artefact HTML document.
// ImportMap is a server-built JSON import map of the CDN libraries (never user data); it is
// only injected when the document has no import map of its own.
type RuntimeInjection struct {
	ArtefactID string
	AssetToken string
	Version    int
	AppOrigin  string
	CDNOrigin  string
	ImportMap  []byte
	// PageDir ("pages/<slug>", empty for the root page) becomes the document base, so a
	// page renders its own root-relative and relative URLs from its directory. PageSlug
	// and DataPrefix scope the page's runtime data. All three come from the validated
	// page manifest, never from the request.
	PageDir    string
	PageSlug   string
	DataPrefix string
}

var pageDirRe = regexp.MustCompile(`^pages/[a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,31}$`)

// InjectRuntimeScript injects <base href="/t/<token>/[<page dir>/]">, rewrites root-relative
// asset attributes (/app.js -> /t/<token>/[<page dir>/]app.js; /_runtime/... and /t/... are
// kept), and injects
// the CDN import map and the runtime SDK, without modifying stored artefact source code.
// All paths are relative to the artefact's own origin.
func InjectRuntimeScript(html []byte, in RuntimeInjection) []byte {
	safeToken := stdhtml.EscapeString(in.AssetToken)
	tokenBase := "/t/" + safeToken
	assetBase := tokenBase
	if pageDirRe.MatchString(in.PageDir) {
		assetBase += "/" + stdhtml.EscapeString(in.PageDir)
	}
	rewritten := rootRelAttrRe.ReplaceAllFunc(html, func(match []byte) []byte {
		sub := rootRelAttrRe.FindSubmatch(match)
		if len(sub) != 4 {
			return match
		}
		pathPart := string(sub[3])
		if strings.HasPrefix(pathPart, "t/") || strings.HasPrefix(pathPart, "_runtime/") {
			return match
		}
		return []byte(fmt.Sprintf(`%s=%s%s/%s`, string(sub[1]), string(sub[2]), assetBase, pathPart))
	})

	baseTag := []byte(fmt.Sprintf(`<base href="%s/">`, assetBase))
	pageAttrs := ""
	if in.PageSlug != "" {
		pageAttrs = fmt.Sprintf(` data-oa-page="%s" data-oa-data-prefix="%s"`, stdhtml.EscapeString(in.PageSlug), stdhtml.EscapeString(in.DataPrefix))
	}
	runtimeTag := []byte(fmt.Sprintf(
		`<script src="/_runtime/artefact.js" data-oa-version="%d" data-oa-artefact="%s" data-oa-base="%s"%s data-oa-app-origin="%s" data-oa-cdn="%s"></script>`,
		in.Version, stdhtml.EscapeString(in.ArtefactID), tokenBase, pageAttrs,
		stdhtml.EscapeString(strings.TrimRight(strings.TrimSpace(in.AppOrigin), "/")),
		stdhtml.EscapeString(strings.TrimRight(strings.TrimSpace(in.CDNOrigin), "/")+"/libs/"),
	))

	lower := asciiToLower(rewritten)
	var prefixBlock []byte
	if !bytes.Contains(lower, []byte("<base ")) {
		prefixBlock = append(prefixBlock, baseTag...)
	}
	if len(in.ImportMap) > 0 && !importMapRe.Match(lower) {
		prefixBlock = append(prefixBlock, `<script type="importmap" data-oa-importmap>`...)
		prefixBlock = append(prefixBlock, in.ImportMap...)
		prefixBlock = append(prefixBlock, `</script>`...)
	}
	prefixBlock = append(prefixBlock, runtimeTag...)

	if loc := headOpenTagRe.FindIndex(lower); loc != nil {
		pos := loc[1]
		out := make([]byte, 0, len(rewritten)+len(prefixBlock))
		out = append(out, rewritten[:pos]...)
		out = append(out, prefixBlock...)
		out = append(out, rewritten[pos:]...)
		return out
	}
	// If no <head> tag exists (e.g. minimal HTML fragment), prepend runtimeTag so shims and
	// window.artefactDB are ready before any inline artefact <script> runs.
	out := make([]byte, 0, len(rewritten)+len(prefixBlock))
	out = append(out, prefixBlock...)
	out = append(out, rewritten...)
	return out
}

// asciiToLower lowercases ASCII A-Z in place on a copy without changing UTF-8 byte
// lengths, so byte offsets match the original slice 1-to-1 even when the HTML contains
// Unicode case-expanding characters like İ (U+0130).
func asciiToLower(src []byte) []byte {
	dst := make([]byte, len(src))
	for i, b := range src {
		if b >= 'A' && b <= 'Z' {
			dst[i] = b + ('a' - 'A')
		} else {
			dst[i] = b
		}
	}
	return dst
}
