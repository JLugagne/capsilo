package domain

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// PagesDir holds the directory of every page but the root one: pages/<slug>/.
const PagesDir = "pages"

// DefaultPageSlug names the root page of an artefact that never declared pages.
const DefaultPageSlug = "main"

// MaxPages bounds the pages of one artefact version.
const MaxPages = 50

// PageDataSeparator joins a page slug and a DocumentDB collection or shared document
// name. Slugs never contain it, so a prefixed name always splits unambiguously.
const PageDataSeparator = "--"

var (
	ErrInvalidPage      = Wrap(ErrValidation, "INVALID_PAGE", "page slugs are 1 to 32 lowercase letters, digits or single '-', titles 1 to 120 characters")
	ErrPageNotFound     = Wrap(ErrNotFound, "PAGE_NOT_FOUND", "page not found")
	ErrPageExists       = Wrap(ErrConflict, "PAGE_EXISTS", "a page with this slug already exists")
	ErrLastPage         = Wrap(ErrConflict, "LAST_PAGE", "an artefact keeps at least one page")
	ErrTooManyPages     = Wrap(ErrValidation, "TOO_MANY_PAGES", "an artefact has at most 50 pages")
	ErrPageEntryMissing = Wrap(ErrValidation, "PAGE_ENTRY_MISSING", "the page entry file is not part of the published files")
	ErrInvalidPageOrder = Wrap(ErrValidation, "INVALID_PAGE_ORDER", "the page order must list every page slug exactly once")
)

var pageSlugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,31}$`)

// Page is one screen of an artefact version, rendered from its own directory with its
// own entry file and kind. The root page (empty Dir) serves files outside pages/; every
// other page lives under pages/<slug>/ and prefixes its DocumentDB collections and
// shared documents with "<slug>--", so pages built from the same template never share
// data. Template is informational: the key the page was created from.
type Page struct {
	Slug      string       `json:"slug"`
	Title     string       `json:"title"`
	Kind      ArtefactKind `json:"kind"`
	Dir       string       `json:"dir"`
	EntryFile string       `json:"entry_file"`
	Template  string       `json:"template,omitempty"`
}

// EntryPath is the bundle path of the page entry file.
func (p Page) EntryPath() string {
	if p.Dir == "" {
		return p.EntryFile
	}
	return p.Dir + "/" + p.EntryFile
}

// IsRoot reports whether the page serves the bundle root.
func (p Page) IsRoot() bool { return p.Dir == "" }

// DataPrefix is prepended to the page's DocumentDB collection and shared document
// names: empty for the root page, so single-page artefacts keep their data.
func (p Page) DataPrefix() string {
	if p.IsRoot() {
		return ""
	}
	return p.Slug + PageDataSeparator
}

// Contains reports whether a bundle path belongs to the page directory. The root page
// contains nothing on its own: see PageForPath.
func (p Page) Contains(filePath string) bool {
	return !p.IsRoot() && strings.HasPrefix(filePath, p.Dir+"/")
}

// PageDir is the directory of a non-root page.
func PageDir(slug string) string { return PagesDir + "/" + slug }

// NormalizePageSlug lowercases and validates a page slug.
func NormalizePageSlug(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !pageSlugRe.MatchString(s) {
		return "", ErrInvalidPage
	}
	return s, nil
}

// SlugifyPageTitle derives a valid slug from a title ("Design B" -> "design-b"),
// falling back to "page" when nothing usable remains.
func SlugifyPageTitle(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 32 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	if s == "" {
		return "page"
	}
	return s
}

// UniquePageSlug returns base, or base-2, base-3... when another page already uses it.
func UniquePageSlug(pages []Page, base string) string {
	taken := func(s string) bool {
		return slices.ContainsFunc(pages, func(p Page) bool { return p.Slug == s })
	}
	if !taken(base) {
		return base
	}
	for i := 2; ; i++ {
		suffix := "-" + strconv.Itoa(i)
		cand := base
		if len(cand)+len(suffix) > 32 {
			cand = strings.Trim(cand[:32-len(suffix)], "-")
		}
		cand += suffix
		if !taken(cand) {
			return cand
		}
	}
}

func normalizePageTitle(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" || len(t) > 120 {
		return "", ErrInvalidPage
	}
	return t, nil
}

// NewPage validates a non-root page stored under pages/<slug>/. An empty entry file
// defaults to index.html.
func NewPage(slug, title string, kind ArtefactKind, entryFile, template string) (Page, error) {
	s, err := NormalizePageSlug(slug)
	if err != nil {
		return Page{}, err
	}
	t, err := normalizePageTitle(title)
	if err != nil {
		return Page{}, err
	}
	k, err := ParseArtefactKind(string(kind))
	if err != nil {
		return Page{}, err
	}
	entry := "index.html"
	if strings.TrimSpace(entryFile) != "" {
		if entry, err = NormalizeFilePath(entryFile); err != nil {
			return Page{}, err
		}
	}
	return Page{Slug: s, Title: t, Kind: k, Dir: PageDir(s), EntryFile: entry, Template: strings.TrimSpace(template)}, nil
}

// RootPage is the implicit page of an artefact version without a page manifest: the
// whole bundle, rendered from the artefact entry file.
func RootPage(a *Artefact) Page {
	return Page{Slug: DefaultPageSlug, Title: a.Title(), Kind: a.Kind(), EntryFile: a.EntryFile()}
}

// ResolvePages returns the pages of a version: its stored manifest, or the implicit root
// page. A stored root page always takes its kind and entry file from the artefact.
func ResolvePages(a *Artefact, stored []Page) []Page {
	if len(stored) == 0 {
		return []Page{RootPage(a)}
	}
	out := slices.Clone(stored)
	for i := range out {
		if out[i].IsRoot() {
			out[i].Kind = a.Kind()
			out[i].EntryFile = a.EntryFile()
		}
	}
	return out
}

// FindPage returns the page with slug.
func FindPage(pages []Page, slug string) (Page, bool) {
	i := slices.IndexFunc(pages, func(p Page) bool { return p.Slug == slug })
	if i < 0 {
		return Page{}, false
	}
	return pages[i], true
}

// PageForPath returns the page owning a bundle path: the page whose directory contains
// it, else the root page. ok is false when no root page exists and no directory matches,
// i.e. a file shared by every page.
func PageForPath(pages []Page, filePath string) (Page, bool) {
	for _, p := range pages {
		if p.Contains(filePath) {
			return p, true
		}
	}
	for _, p := range pages {
		if p.IsRoot() {
			return p, true
		}
	}
	return Page{}, false
}

// PageForDir returns the page whose directory is exactly dir ("pages/<slug>").
func PageForDir(pages []Page, dir string) (Page, bool) {
	for _, p := range pages {
		if !p.IsRoot() && p.Dir == dir {
			return p, true
		}
	}
	return Page{}, false
}

// ValidatePages checks a page manifest against the files of its version: unique slugs,
// at most one root page, canonical directories and existing entry files.
func ValidatePages(pages []Page, files []ArtefactFile) error {
	if len(pages) > MaxPages {
		return ErrTooManyPages
	}
	seen := make(map[string]bool, len(pages))
	roots := 0
	for _, p := range pages {
		if _, err := NormalizePageSlug(p.Slug); err != nil || p.Slug != strings.ToLower(p.Slug) {
			return ErrInvalidPage
		}
		if _, err := normalizePageTitle(p.Title); err != nil {
			return err
		}
		if seen[p.Slug] {
			return ErrPageExists
		}
		seen[p.Slug] = true
		if p.IsRoot() {
			roots++
			continue
		}
		if p.Dir != PageDir(p.Slug) {
			return ErrInvalidPage
		}
		if _, err := ParseArtefactKind(string(p.Kind)); err != nil {
			return err
		}
		if !slices.ContainsFunc(files, func(f ArtefactFile) bool { return f.Path == p.EntryPath() }) {
			return ErrPageEntryMissing
		}
	}
	if roots > 1 {
		return ErrInvalidPage
	}
	return nil
}

// PrefixPageFiles moves rendered template files into a page directory.
func PrefixPageFiles(dir string, files []ArtefactFile) []ArtefactFile {
	out := make([]ArtefactFile, len(files))
	for i, f := range files {
		f.Path = path.Join(dir, f.Path)
		if f.GeneratedFrom != "" {
			f.GeneratedFrom = path.Join(dir, f.GeneratedFrom)
		}
		out[i] = f
	}
	return out
}

// DropPageFiles removes every file of a non-root page directory.
func DropPageFiles(p Page, files []ArtefactFile) []ArtefactFile {
	return slices.DeleteFunc(slices.Clone(files), func(f ArtefactFile) bool { return p.Contains(f.Path) })
}

// PageManifestPath is the artefact.json of a page: the root manifest for the root page.
func PageManifestPath(p Page) string {
	if p.IsRoot() {
		return ManifestPath
	}
	return p.Dir + "/" + ManifestPath
}

// MergePageRules combines the DocumentDB rules declared by the root artefact.json and by
// every page's own artefact.json, prefixing page collections with their data prefix.
// found is false when no manifest declares rules. The root default wins, else the first
// page default.
func MergePageRules(pages []Page, files []ArtefactFile) (ManifestRules, bool, error) {
	merged := ManifestRules{Collections: map[string]string{}}
	found := false
	scopes := pages
	if !slices.ContainsFunc(pages, Page.IsRoot) {
		scopes = append([]Page{{Slug: DefaultPageSlug}}, pages...)
	}
	for _, p := range scopes {
		m, ok, err := FindManifestAt(files, PageManifestPath(p))
		if err != nil {
			return ManifestRules{}, true, err
		}
		if !ok || m.DocDB == nil || m.DocDB.Rules == nil {
			continue
		}
		found = true
		if merged.Default == "" || p.IsRoot() {
			if m.DocDB.Rules.Default != "" {
				merged.Default = m.DocDB.Rules.Default
			}
		}
		for name, policy := range m.DocDB.Rules.Collections {
			merged.Collections[p.DataPrefix()+name] = policy
		}
	}
	return merged, found, nil
}

// MergePageFileRules combines the visitor file bucket rules ("files") of the root
// artefact.json and of every page's own artefact.json, prefixing page buckets with their
// data prefix. found is false when no manifest declares a files key.
func MergePageFileRules(pages []Page, files []ArtefactFile) (map[string]FilePolicy, bool, error) {
	merged := map[string]FilePolicy{}
	found := false
	scopes := pages
	if !slices.ContainsFunc(pages, Page.IsRoot) {
		scopes = append([]Page{{Slug: DefaultPageSlug}}, pages...)
	}
	for _, p := range scopes {
		m, ok, err := FindManifestAt(files, PageManifestPath(p))
		if err != nil {
			return nil, true, err
		}
		if !ok || m.Files == nil {
			continue
		}
		found = true
		for name, policy := range m.Files {
			merged[p.DataPrefix()+name] = FilePolicy(policy)
		}
	}
	return merged, found, nil
}

// PagesEqual reports whether two manifests describe the same pages in the same order.
func PagesEqual(a, b []Page) bool { return slices.Equal(a, b) }

// EnsurePagesRenderedFiles regenerates the index.html of every non-root document or
// presentation page from its document.html or slides.json, unless the caller sent that
// index.html explicitly. Code pages and pages without a source file are left as is.
func EnsurePagesRenderedFiles(pages []Page, files []ArtefactFile, explicit func(path string) bool) []ArtefactFile {
	out := files
	for _, p := range pages {
		if p.IsRoot() || p.Kind == KindCode || p.Kind == "" {
			continue
		}
		index := p.Dir + "/index.html"
		if explicit(index) {
			continue
		}
		source := p.Dir + "/document.html"
		if p.Kind == KindPresentation {
			source = p.Dir + "/slides.json"
		}
		if !slices.ContainsFunc(out, func(f ArtefactFile) bool { return f.Path == source }) {
			continue
		}
		var sub, rest []ArtefactFile
		for _, f := range out {
			switch {
			case f.Path == index:
			case p.Contains(f.Path):
				f.Path = strings.TrimPrefix(f.Path, p.Dir+"/")
				sub = append(sub, f)
			default:
				rest = append(rest, f)
			}
		}
		out = append(rest, PrefixPageFiles(p.Dir, EnsureKindRenderedFiles(p.Kind, p.Title, sub))...)
	}
	return out
}
