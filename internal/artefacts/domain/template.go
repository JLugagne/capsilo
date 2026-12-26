package domain

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"html/template"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// TemplateScope says who may use a template. Built-in templates have no scope.
type TemplateScope string

const (
	// TemplateScopeAdmin marks templates added by administrators: every user sees them.
	TemplateScopeAdmin TemplateScope = "admin"
	// TemplateScopeOrg marks user templates published to the whole organisation.
	TemplateScopeOrg TemplateScope = "org"
	// TemplateScopeGroup marks user templates published to one group: only its current
	// members see and use them.
	TemplateScopeGroup TemplateScope = "group"
)

// UserTemplateKeyPrefix starts every generated user template key.
const UserTemplateKeyPrefix = "u-"

// MaxPublishedTemplatesPerOwner bounds the published templates of one owner (every
// template is a full copy of an artefact version).
const MaxPublishedTemplatesPerOwner = 50

// UserTemplateOrder sorts user templates after built-in and administrator ones.
const UserTemplateOrder = 10000

// Template is a starter bundle offered when creating an artefact. Rendering substitutes
// {{title}} with the HTML-escaped title and {{title_json}} with the title as a JSON
// string literal, in valid UTF-8 files only.
type Template struct {
	Key         string
	Label       string
	Description string
	Badge       string
	Placeholder string
	Kind        ArtefactKind
	EntryFile   string
	DBEnabled   bool
	Order       int
	Files       []ArtefactFile
	// Scope is empty for built-ins; GroupName is set for TemplateScopeGroup only.
	Scope     TemplateScope
	GroupName string
}

// IsUserTemplate reports whether an artefact owner published t (org or group scope).
func (t Template) IsUserTemplate() bool {
	return t.Scope == TemplateScopeOrg || t.Scope == TemplateScopeGroup
}

// VisibleTo reports whether actor may list and use t: built-in, administrator and
// organisation templates for every signed-in user, group templates only for the
// group's members at the time of the call.
func (t Template) VisibleTo(actor *Actor) bool {
	if actor == nil || actor.UserID == "" {
		return false
	}
	switch t.Scope {
	case "", TemplateScopeAdmin, TemplateScopeOrg:
		return true
	case TemplateScopeGroup:
		return t.GroupName != "" && slices.Contains(actor.Groups, t.GroupName)
	}
	return false
}

var (
	titlePlaceholder     = []byte("{{title}}")
	titleJSONPlaceholder = []byte("{{title_json}}")
)

// Render returns fresh copies of the template files with the title substituted.
func (t Template) Render(title string) []ArtefactFile {
	html := []byte(template.HTMLEscapeString(title))
	js, _ := json.Marshal(title)
	out := make([]ArtefactFile, len(t.Files))
	for i, f := range t.Files {
		content := bytes.Clone(f.Content)
		if utf8.Valid(content) {
			content = bytes.ReplaceAll(content, titleJSONPlaceholder, js)
			content = bytes.ReplaceAll(content, titlePlaceholder, html)
		}
		out[i] = ArtefactFile{Path: f.Path, MIMEType: f.MIMEType, Content: content}
	}
	return out
}

var templateKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

const (
	MaxTemplateLabel       = 80
	MaxTemplateDescription = 300
	maxTemplateShortText   = 120
)

// TemplatePublication records who published a user template from which artefact.
// SourceArtefactID is never exposed to administrators.
type TemplatePublication struct {
	OwnerID          UserID
	SourceArtefactID ArtefactID
	PublishedAt      time.Time
}

// TemplateEntry is a catalogue entry. Files of custom entries carry paths, MIME types
// and sizes but no content; CreatedAt is zero for built-ins.
type TemplateEntry struct {
	Template
	Builtin   bool
	Enabled   bool
	SizeBytes int64
	CreatedAt time.Time
	// UpdatedAt is the last replacement of the files; zero when never replaced.
	UpdatedAt time.Time
}

// ValidateTemplateKey returns ErrInvalidTemplateKey unless key is 1 to 64 lowercase
// letters, digits or '-', not starting with '-'.
func ValidateTemplateKey(key string) error {
	if !templateKeyPattern.MatchString(key) {
		return ErrInvalidTemplateKey
	}
	return nil
}

// NewCustomTemplate validates an administrator-provided template: key, label (1 to 80
// characters), description (at most 300), badge and placeholder (at most 120), files
// against limits, and that the entry file is part of the bundle. The returned
// template carries normalised files.
func NewCustomTemplate(t Template, limits FileLimits) (Template, error) {
	t.Key = strings.TrimSpace(t.Key)
	t.Label = strings.TrimSpace(t.Label)
	t.Description = strings.TrimSpace(t.Description)
	t.Badge = strings.TrimSpace(t.Badge)
	t.Placeholder = strings.TrimSpace(t.Placeholder)
	if err := ValidateTemplateKey(t.Key); err != nil {
		return Template{}, err
	}
	if n := utf8.RuneCountInString(t.Label); n == 0 || n > MaxTemplateLabel ||
		utf8.RuneCountInString(t.Description) > MaxTemplateDescription ||
		utf8.RuneCountInString(t.Badge) > maxTemplateShortText ||
		utf8.RuneCountInString(t.Placeholder) > maxTemplateShortText {
		return Template{}, ErrInvalidTemplate
	}
	kind, err := ParseArtefactKind(string(t.Kind))
	if err != nil {
		return Template{}, err
	}
	t.Kind = kind
	files, err := ValidateFiles(t.Files, limits)
	if err != nil {
		return Template{}, err
	}
	t.Files = files
	if t.EntryFile == "" {
		t.EntryFile = "index.html"
	}
	entry, err := NormalizeFilePath(t.EntryFile)
	if err != nil {
		return Template{}, err
	}
	t.EntryFile = entry
	for _, f := range files {
		if f.Path == entry {
			return t, nil
		}
	}
	return Template{}, ErrTemplateEntryMissing
}

// CompareTemplates orders templates for display: by Order, then by Key.
func CompareTemplates(a, b Template) int {
	if c := cmp.Compare(a.Order, b.Order); c != 0 {
		return c
	}
	return cmp.Compare(a.Key, b.Key)
}

// NewUserTemplateKey mints a random "u-" key (12 lowercase base32 characters).
func NewUserTemplateKey() string {
	return UserTemplateKeyPrefix + strings.ToLower(rand.Text()[:12])
}

// NewUserTemplate validates a template an artefact owner publishes: scope org (no
// group) or group (a group the actor belongs to now), a generated "u-" key, then the
// same checks as NewCustomTemplate. Errors: ErrInvalidTemplateScope,
// ErrTemplateGroupNotMember and those of NewCustomTemplate.
func NewUserTemplate(t Template, actor *Actor, limits FileLimits) (Template, error) {
	t.GroupName = strings.TrimSpace(t.GroupName)
	switch t.Scope {
	case TemplateScopeOrg:
		if t.GroupName != "" {
			return Template{}, ErrInvalidTemplateScope
		}
	case TemplateScopeGroup:
		if t.GroupName == "" {
			return Template{}, ErrInvalidTemplateScope
		}
		if actor == nil || !slices.Contains(actor.Groups, t.GroupName) {
			return Template{}, ErrTemplateGroupNotMember
		}
	default:
		return Template{}, ErrInvalidTemplateScope
	}
	if !strings.HasPrefix(t.Key, UserTemplateKeyPrefix) {
		return Template{}, ErrInvalidTemplateKey
	}
	scope, group := t.Scope, t.GroupName
	out, err := NewCustomTemplate(t, limits)
	if err != nil {
		return Template{}, err
	}
	out.Scope, out.GroupName = scope, group
	return out, nil
}

// TruncateRunes cuts s to at most n runes, after trimming spaces.
func TruncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}
