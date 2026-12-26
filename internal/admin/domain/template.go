package domain

import "time"

// Template is a catalogue entry as administrators see it: metadata and file paths,
// never file content. Scope is "builtin", "admin", "org" or "group"; group templates
// carry only Key, Scope, GroupName, Enabled, SizeBytes, CreatedAt and UpdatedAt, because
// administrators are not a content role.
type Template struct {
	Key         string
	Label       string
	Description string
	Badge       string
	Placeholder string
	Kind        string
	EntryFile   string
	DBEnabled   bool
	Order       int
	Builtin     bool
	Enabled     bool
	Files       []string
	SizeBytes   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Scope       string
	GroupName   string
}

// TemplateInput describes a new custom template. Kind, EntryFile and DBEnabled are
// taken from the artefact when promoting one.
type TemplateInput struct {
	Key         string
	Label       string
	Description string
	Badge       string
	Placeholder string
	Kind        string
	EntryFile   string
	DBEnabled   bool
	Order       int
}
