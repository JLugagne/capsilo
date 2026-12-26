package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	ErrInvalidTemplateResolution = Wrap(ErrValidation, "INVALID_TEMPLATE_RESOLUTION", "resolutions may only name conflicting files of pages with a template update, each set to 'mine' or 'template'")
	ErrNoTemplateUpdate          = Wrap(ErrConflict, "NO_TEMPLATE_UPDATE", "no template update is available for this artefact")
	ErrExpectedVersionRequired   = Wrap(ErrValidation, "EXPECTED_VERSION_REQUIRED", "expected_version is required: pass the version the template update was checked against")
	ErrBuiltinTemplateFiles      = Wrap(ErrConflict, "BUILTIN_TEMPLATE", "built-in templates change only with the server binary")
)

// TemplateOrigin links the files of one page of an artefact to the template they were
// rendered from, so a later change of that template can be merged into the artefact.
// Page is "" for the root page, else the page slug. BaseFiles maps every authored
// template file (path relative to the page directory) to the SHA-256 of its content
// rendered with TitleUsed; BaseRevision is TemplateRevision(BaseFiles). Origins are
// never readable by the renderer role.
type TemplateOrigin struct {
	ArtefactID   ArtefactID
	Page         string
	TemplateKey  string
	TitleUsed    string
	BaseRevision string
	BaseFiles    map[string]string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewTemplateOrigin records rendered, the files of templateKey rendered with title, as
// the base of a page.
func NewTemplateOrigin(id ArtefactID, page, templateKey, title string, rendered []ArtefactFile, now time.Time) TemplateOrigin {
	hashes := TemplateFileHashes(rendered)
	return TemplateOrigin{
		ArtefactID:   id,
		Page:         page,
		TemplateKey:  templateKey,
		TitleUsed:    title,
		BaseRevision: TemplateRevision(hashes),
		BaseFiles:    hashes,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

// TemplateOriginPage is the origin page key of p: "" for the root page, else its slug.
func TemplateOriginPage(p Page) string {
	if p.IsRoot() {
		return ""
	}
	return p.Slug
}

// FindTemplateOriginPage returns the page an origin page key designates.
func FindTemplateOriginPage(pages []Page, key string) (Page, bool) {
	for _, p := range pages {
		if TemplateOriginPage(p) == key {
			return p, true
		}
	}
	return Page{}, false
}

// ContentSHA256 is the lowercase hex SHA-256 of content.
func ContentSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// TemplateFileHashes hashes the authored files of a rendering by normalised path.
// Build outputs (generated_from or the build banner) and invalid paths are skipped.
func TemplateFileHashes(files []ArtefactFile) map[string]string {
	out := make(map[string]string, len(files))
	for _, f := range files {
		p, err := NormalizeFilePath(f.Path)
		if err != nil || isStaleBuildOutput(f) {
			continue
		}
		out[p] = ContentSHA256(f.Content)
	}
	return out
}

// TemplateRevision is the SHA-256 of the sorted "path:hash" lines of hashes: two
// renderings have the same revision exactly when they hold the same authored files.
func TemplateRevision(hashes map[string]string) string {
	var b strings.Builder
	for _, p := range slices.Sorted(maps.Keys(hashes)) {
		b.WriteString(p)
		b.WriteByte(':')
		b.WriteString(hashes[p])
		b.WriteByte('\n')
	}
	return ContentSHA256([]byte(b.String()))
}

var titleElementRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// ExampleTitleUsed recovers the title an example was rendered with: the HTML-unescaped
// text of the <title> element of its first entry file when the template entry file
// holds <title>{{title}}</title>, else fallback.
func ExampleTitleUsed(templateEntry, versionEntry []byte, fallback string) string {
	if !bytes.Contains(templateEntry, []byte("<title>{{title}}</title>")) {
		return fallback
	}
	m := titleElementRe.FindSubmatch(versionEntry)
	if m == nil {
		return fallback
	}
	return html.UnescapeString(string(m[1]))
}

// TemplateUpdateStatus tells whether a page can take a template change.
type TemplateUpdateStatus string

const (
	TemplateUpToDate        TemplateUpdateStatus = "up_to_date"
	TemplateUpdateAvailable TemplateUpdateStatus = "update_available"
	// TemplateUnavailable: the template was deleted, disabled or is no longer visible
	// to the caller; nothing is offered.
	TemplateUnavailable TemplateUpdateStatus = "template_unavailable"
)

// TemplateConflictKind says why a file cannot be merged on its own.
type TemplateConflictKind string

const (
	// ConflictBothChanged: the artefact and the template both changed the file.
	ConflictBothChanged TemplateConflictKind = "both_changed"
	// ConflictDeletedLocally: the artefact deleted a file the template changed.
	ConflictDeletedLocally TemplateConflictKind = "deleted_locally"
	// ConflictAddedBoth: the template adds a path the artefact already has, differently.
	ConflictAddedBoth TemplateConflictKind = "added_both"
	// ConflictRemovedInTemplate: the template removed a file the artefact changed.
	ConflictRemovedInTemplate TemplateConflictKind = "removed_in_template"
	// ConflictEntryFileRemoved: the template removed or renamed the page entry file.
	// An upgrade never removes an entry file: this conflict can only be kept.
	ConflictEntryFileRemoved TemplateConflictKind = "entry_file_removed"
)

const defaultDocDBPolicy = "owner_write"

// TemplateDefaultRule reports a template whose DocumentDB default policy differs from
// the artefact's. An upgrade never changes the default: it is information only.
type TemplateDefaultRule struct {
	Current  string
	Template string
}

// TemplateResolution settles one conflict: keep the artefact file or take the template's
// (which deletes it when the template removed it).
type TemplateResolution string

const (
	ResolveMine     TemplateResolution = "mine"
	ResolveTemplate TemplateResolution = "template"
)

// TemplateConflict is one conflicting file (bundle path). Diff goes from the artefact
// file to the template rendering; it is filled by DiffTemplateConflicts.
type TemplateConflict struct {
	Path string
	Kind TemplateConflictKind
	Diff FileDiff

	current, next *ArtefactFile
}

type templateOp int

const (
	opAdd templateOp = iota
	opReplace
	opRemove
	opMerge
	opConflict
)

type templateChange struct {
	op      templateOp
	content ArtefactFile
}

// TemplatePagePlan is the outcome of classifying one page against a newer rendering of
// its template. Paths are bundle paths, sorted; RulesAdded are DocumentDB collection
// names as the DocumentDB knows them (page prefix included). NextFiles is the new
// rendering (paths relative to the page directory), to record as the next base.
type TemplatePagePlan struct {
	Page        Page
	Added       []string
	Replaced    []string
	Removed     []string
	RulesAdded  []string
	Conflicts   []TemplateConflict
	DefaultRule *TemplateDefaultRule
	NextFiles   []ArtefactFile

	changes map[string]templateChange
}

func authoredByPath(files []ArtefactFile) map[string]ArtefactFile {
	out := make(map[string]ArtefactFile, len(files))
	for _, f := range files {
		if f.GeneratedFrom == "" {
			out[f.Path] = f
		}
	}
	return out
}

func pagePath(p Page, rel string) string {
	if p.IsRoot() {
		return rel
	}
	return path.Join(p.Dir, rel)
}

// PlanTemplateUpgrade classifies every file of a page that its template ever held (base:
// path relative to the page directory -> SHA-256) or holds now (next: the current
// rendering, relative paths) against current, the files of the artefact's current
// version (bundle paths; build outputs are ignored):
//   - unchanged in the template: left as is;
//   - changed in the template only: replaced; removed from it only: removed;
//   - new in the template: added when absent, ignored when identical, else a conflict;
//   - changed on both sides, deleted locally, or removed from the template after a
//     local change: a conflict (identical results are not conflicts).
//
// The page entry file is never removed: when the template drops or renames it, it is an
// entry_file_removed conflict that can only be kept.
//
// The page artefact.json is merged instead when both sides parse: the collection rules
// new in the template are added, existing rules are never changed or removed, and the
// default policy is never changed (a different template default is reported in
// DefaultRule). A template artefact.json taken as a whole loses its default.
func PlanTemplateUpgrade(page Page, base map[string]string, current, next []ArtefactFile) TemplatePagePlan {
	plan := TemplatePagePlan{Page: page, changes: map[string]templateChange{}}
	mine := authoredByPath(current)
	theirs := make(map[string]ArtefactFile, len(next))
	for _, f := range next {
		rel, err := NormalizeFilePath(f.Path)
		if err != nil || isStaleBuildOutput(f) {
			continue
		}
		f.Path = rel
		f.MIMEType = resolveMIME(rel, f.MIMEType)
		plan.NextFiles = append(plan.NextFiles, f)
		theirs[pagePath(page, rel)] = ArtefactFile{Path: pagePath(page, rel), MIMEType: f.MIMEType, Content: f.Content}
	}
	baseFull := make(map[string]string, len(base))
	for rel, h := range base {
		baseFull[pagePath(page, rel)] = h
	}
	paths := slices.Sorted(maps.Keys(baseFull))
	for p := range theirs {
		if _, ok := baseFull[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	manifest := PageManifestPath(page)
	entry := page.EntryPath()
	for _, p := range paths {
		b, hasB := baseFull[p]
		t, hasT := theirs[p]
		c, hasC := mine[p]
		c.MIMEType = resolveMIME(p, c.MIMEType)
		tHash := ""
		if hasT {
			tHash = ContentSHA256(t.Content)
		}
		if hasB && hasT && tHash == b {
			continue
		}
		if p == manifest && hasT {
			if theirsManifest, ok := parseManifest(t.Content); ok {
				if handled := plan.planManifest(p, theirsManifest, c, hasC, hasB, t); handled {
					continue
				}
				t.Content = withoutDefaultRule(theirsManifest, t.Content)
			}
		}
		cHash := ""
		if hasC {
			cHash = ContentSHA256(c.Content)
		}
		switch {
		case !hasB:
			switch {
			case !hasC:
				plan.add(p, opAdd, t)
			case cHash != tHash:
				plan.conflict(p, ConflictAddedBoth, &c, &t)
			}
		case !hasT:
			switch {
			case !hasC:
			case p == entry:
				plan.conflict(p, ConflictEntryFileRemoved, &c, nil)
			case cHash == b:
				plan.add(p, opRemove, ArtefactFile{Path: p})
			default:
				plan.conflict(p, ConflictRemovedInTemplate, &c, nil)
			}
		default:
			switch {
			case !hasC:
				plan.conflict(p, ConflictDeletedLocally, nil, &t)
			case cHash == b:
				plan.add(p, opReplace, t)
			case cHash != tHash:
				plan.conflict(p, ConflictBothChanged, &c, &t)
			}
		}
	}
	return plan
}

func (p *TemplatePagePlan) add(path string, op templateOp, f ArtefactFile) {
	p.changes[path] = templateChange{op: op, content: f}
	switch op {
	case opAdd:
		p.Added = append(p.Added, path)
	case opReplace:
		p.Replaced = append(p.Replaced, path)
	case opRemove:
		p.Removed = append(p.Removed, path)
	}
}

func (p *TemplatePagePlan) conflict(path string, kind TemplateConflictKind, current, next *ArtefactFile) {
	p.changes[path] = templateChange{op: opConflict}
	p.Conflicts = append(p.Conflicts, TemplateConflict{Path: path, Kind: kind, current: current, next: next})
}

func (p *TemplatePagePlan) planManifest(path string, theirs Manifest, c ArtefactFile, hasC, hasB bool, t ArtefactFile) bool {
	current := []byte("{}")
	if hasC {
		mine, ok := parseManifest(c.Content)
		if !ok {
			return false
		}
		current = c.Content
		p.reportDefaultRule(mine, theirs)
	} else {
		p.reportDefaultRule(Manifest{}, theirs)
	}
	merged, added, ok := mergeManifestRules(current, t.Content)
	if !ok || len(added) == 0 {
		return true
	}
	mime := t.MIMEType
	if hasC {
		mime = c.MIMEType
	}
	content := ArtefactFile{Path: path, MIMEType: mime, Content: merged}
	switch {
	case hasC:
		p.changes[path] = templateChange{op: opMerge, content: content}
	case hasB:
		p.conflict(path, ConflictDeletedLocally, nil, &content)
		return true
	default:
		p.add(path, opAdd, content)
	}
	for _, name := range added {
		p.RulesAdded = append(p.RulesAdded, p.Page.DataPrefix()+name)
	}
	return true
}

func (p *TemplatePagePlan) reportDefaultRule(mine, theirs Manifest) {
	tpl := manifestDefault(theirs)
	if tpl == "" {
		return
	}
	cur := manifestDefault(mine)
	if cur == "" {
		cur = defaultDocDBPolicy
	}
	if cur != tpl {
		p.DefaultRule = &TemplateDefaultRule{Current: cur, Template: tpl}
	}
}

func manifestDefault(m Manifest) string {
	if m.DocDB == nil || m.DocDB.Rules == nil {
		return ""
	}
	return m.DocDB.Rules.Default
}

func withoutDefaultRule(m Manifest, raw []byte) []byte {
	if manifestDefault(m) == "" {
		return raw
	}
	m.DocDB.Rules.Default = ""
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return raw
	}
	return append(out, '\n')
}

// HasChanges reports whether applying the plan changes any file, whatever the
// resolutions (a page whose conflicts are all kept still moves to the new base), or
// carries information to show (a different template default rule).
func (p TemplatePagePlan) HasChanges() bool { return len(p.changes) > 0 || p.DefaultRule != nil }

// ValidateResolutions checks that every resolution names a conflict of the plan and is
// "mine" or "template" ("mine" only for entry_file_removed); ErrInvalidTemplateResolution
// otherwise.
func (p TemplatePagePlan) ValidateResolutions(res map[string]TemplateResolution) error {
	for path, r := range res {
		if r != ResolveMine && r != ResolveTemplate {
			return ErrInvalidTemplateResolution
		}
		i := slices.IndexFunc(p.Conflicts, func(c TemplateConflict) bool { return c.Path == path })
		if i < 0 || (r == ResolveTemplate && !p.Conflicts[i].Resolvable()) {
			return ErrInvalidTemplateResolution
		}
	}
	return nil
}

// Resolvable reports whether the conflict may take the template side; an entry file the
// template removed is always kept.
func (c TemplateConflict) Resolvable() bool { return c.Kind != ConflictEntryFileRemoved }

// Apply returns files (bundle paths, build outputs dropped) with the plan applied.
// Conflicts keep the artefact file unless res resolves them to "template".
func (p TemplatePagePlan) Apply(files []ArtefactFile, res map[string]TemplateResolution) []ArtefactFile {
	byPath := authoredByPath(files)
	for _, c := range p.Conflicts {
		if res[c.Path] != ResolveTemplate || !c.Resolvable() {
			continue
		}
		if c.next == nil {
			delete(byPath, c.Path)
			continue
		}
		byPath[c.Path] = *c.next
	}
	for path, ch := range p.changes {
		switch ch.op {
		case opAdd, opReplace, opMerge:
			byPath[path] = ch.content
		case opRemove:
			delete(byPath, path)
		}
	}
	out := make([]ArtefactFile, 0, len(byPath))
	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		f := byPath[path]
		out = append(out, ArtefactFile{Path: f.Path, MIMEType: f.MIMEType, Content: f.Content})
	}
	return out
}

// Kept counts the conflicts res keeps as "mine".
func (p TemplatePagePlan) Kept(res map[string]TemplateResolution) int {
	n := 0
	for _, c := range p.Conflicts {
		if res[c.Path] != ResolveTemplate {
			n++
		}
	}
	return n
}

// DiffTemplateConflicts fills the diff of every conflict, from the artefact file to the
// template rendering, within one shared DiffMaxLines / DiffMaxBytes budget, and reports
// whether a cap was hit.
func DiffTemplateConflicts(plans []*TemplatePagePlan) bool {
	budget := diffBudget{lines: DiffMaxLines, bytes: DiffMaxBytes}
	truncated := false
	for _, plan := range plans {
		for i := range plan.Conflicts {
			c := &plan.Conflicts[i]
			var oldF, newF ArtefactFile
			if c.current != nil {
				oldF = *c.current
			}
			if c.next != nil {
				newF = *c.next
			}
			c.Diff = diffFile(c.Path, oldF, c.current != nil, newF, c.next != nil, &budget)
			truncated = truncated || c.Diff.Truncated
		}
	}
	return truncated
}

func mergeManifestRules(current, next []byte) ([]byte, []string, bool) {
	mine, ok := parseManifest(current)
	if !ok {
		return nil, nil, false
	}
	theirs, ok := parseManifest(next)
	if !ok {
		return nil, nil, false
	}
	if theirs.DocDB == nil || theirs.DocDB.Rules == nil {
		return nil, nil, true
	}
	var added []string
	for name, policy := range theirs.DocDB.Rules.Collections {
		if mine.DocDB != nil && mine.DocDB.Rules != nil {
			if _, exists := mine.DocDB.Rules.Collections[name]; exists {
				continue
			}
		}
		if mine.DocDB == nil {
			mine.DocDB = &ManifestDocDB{}
		}
		if mine.DocDB.Rules == nil {
			mine.DocDB.Rules = &ManifestRules{}
		}
		if mine.DocDB.Rules.Collections == nil {
			mine.DocDB.Rules.Collections = map[string]string{}
		}
		mine.DocDB.Rules.Collections[name] = policy
		added = append(added, name)
	}
	if len(added) == 0 {
		return nil, nil, true
	}
	slices.Sort(added)
	out, err := json.MarshalIndent(mine, "", "  ")
	if err != nil {
		return nil, nil, false
	}
	return append(out, '\n'), added, true
}

func parseManifest(content []byte) (Manifest, bool) {
	m, _, err := FindManifestAt([]ArtefactFile{{Path: ManifestPath, Content: content}}, ManifestPath)
	return m, err == nil
}

// TemplatePageUpdate reports one page of an artefact created from a template.
// TemplateLabel is empty when the template is unavailable. DefaultRule and DBExpected
// are information only: an upgrade never changes the default DocumentDB policy nor
// enables the DocumentDB (DBExpected: the template enables it by default and this
// artefact's DocumentDB is off).
type TemplatePageUpdate struct {
	Page          string
	TemplateKey   string
	TemplateLabel string
	Status        TemplateUpdateStatus
	Added         []string
	Replaced      []string
	Removed       []string
	RulesAdded    []string
	Conflicts     []TemplateConflict
	DefaultRule   *TemplateDefaultRule
	DBExpected    bool
}

// TemplateUpdateReport lists the pages of the current version that came from a
// template. Available is true when at least one page has an update.
type TemplateUpdateReport struct {
	Available bool
	Version   int
	Pages     []TemplatePageUpdate
	Truncated bool
}
