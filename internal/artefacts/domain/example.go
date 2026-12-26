package domain

// ExamplesFolderName names the root folder holding a user's example artefacts. An
// existing root folder with exactly this name is reused instead of creating another.
const ExamplesFolderName = "Examples"

// ErrExamplesInProgress answers a request to add examples while another one of the
// same user is still running.
var ErrExamplesInProgress = Wrap(ErrConflict, "EXAMPLES_IN_PROGRESS", "examples are already being added: retry in a moment")

// ErrExampleExists refuses to record a second live example of the same template for a
// user, typically because another pod created it concurrently. The example is then
// skipped: it is neither added nor failed.
var ErrExampleExists = Wrap(ErrConflict, "EXAMPLE_EXISTS", "an example of this template already exists")

// ExamplesResult reports one run adding examples. Seeded is true only for the run that
// performed the once-only automatic seeding. FolderID is empty when nothing was
// attempted. Restored counts the live examples moved from the root back into the
// folder. Failed lists the keys of the templates whose example could not be created,
// in catalogue order.
type ExamplesResult struct {
	Seeded   bool
	FolderID FolderID
	Added    int
	Restored int
	Failed   []string
}

// ExampleTemplates keeps the entries that get an example artefact: enabled built-in
// and administrator templates, in the given (catalogue) order. Templates published by
// users and disabled ones never do.
func ExampleTemplates(entries []TemplateEntry) []Template {
	out := make([]Template, 0, len(entries))
	for _, e := range entries {
		if e.Enabled && (e.Builtin || e.Scope == TemplateScopeAdmin) {
			out = append(out, e.Template)
		}
	}
	return out
}

// ExampleDescription is the description of the example artefact of a template.
func ExampleDescription(label string) string {
	return "Example created from the " + label + " template"
}

// FindExamplesFolder returns the owner's root folder named ExamplesFolderName, or nil.
func FindExamplesFolder(folders []*Folder) *Folder {
	for _, f := range folders {
		if f.ParentID() == nil && f.Name() == ExamplesFolderName {
			return f
		}
	}
	return nil
}
