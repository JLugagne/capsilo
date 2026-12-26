// Package templatefs loads the starter template catalogue from a filesystem laid out
// as <key>/manifest.json plus the template files.
package templatefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"sort"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/templatecatalog"
)

const manifestName = "manifest.json"

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type manifest struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Badge       string `json:"badge"`
	Placeholder string `json:"placeholder"`
	Kind        string `json:"kind"`
	EntryFile   string `json:"entry_file"`
	DBEnabled   bool   `json:"db_enabled"`
	Order       int    `json:"order"`
}

// Catalog is an immutable, in-memory template catalogue.
type Catalog struct {
	list  []domain.Template
	byKey map[string]domain.Template
}

var _ templatecatalog.Catalog = (*Catalog)(nil)

// Load reads every top-level directory of fsys as a template; top-level files are
// ignored. It fails on any malformed template so a broken catalogue never ships.
func Load(fsys fs.FS) (*Catalog, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, errors.Join(errors.New("read template catalogue"), err)
	}
	c := &Catalog{byKey: map[string]domain.Template{}}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		tpl, err := loadTemplate(fsys, e.Name())
		if err != nil {
			return nil, errors.Join(errors.New("template "+e.Name()), err)
		}
		c.list = append(c.list, tpl)
		c.byKey[tpl.Key] = tpl
	}
	sort.SliceStable(c.list, func(i, j int) bool {
		if c.list[i].Order != c.list[j].Order {
			return c.list[i].Order < c.list[j].Order
		}
		return c.list[i].Key < c.list[j].Key
	})
	return c, nil
}

func loadTemplate(fsys fs.FS, key string) (domain.Template, error) {
	if !keyPattern.MatchString(key) {
		return domain.Template{}, errors.New("invalid template key")
	}
	raw, err := fs.ReadFile(fsys, path.Join(key, manifestName))
	if err != nil {
		return domain.Template{}, err
	}
	var m manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return domain.Template{}, errors.Join(errors.New("invalid manifest"), err)
	}
	if m.Label == "" {
		return domain.Template{}, errors.New("manifest needs a label")
	}
	kind, err := domain.ParseArtefactKind(m.Kind)
	if err != nil {
		return domain.Template{}, err
	}
	if m.EntryFile == "" {
		m.EntryFile = "index.html"
	}
	tpl := domain.Template{
		Key: key, Label: m.Label, Description: m.Description, Badge: m.Badge,
		Placeholder: m.Placeholder, Kind: kind, EntryFile: m.EntryFile, DBEnabled: m.DBEnabled, Order: m.Order,
	}
	hasEntry := false
	err = fs.WalkDir(fsys, key, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := p[len(key)+1:]
		if rel == manifestName {
			return nil
		}
		content, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		hasEntry = hasEntry || rel == m.EntryFile
		tpl.Files = append(tpl.Files, domain.ArtefactFile{Path: rel, Content: content})
		return nil
	})
	if err != nil {
		return domain.Template{}, err
	}
	if !hasEntry {
		return domain.Template{}, errors.New("entry file " + m.EntryFile + " is missing")
	}
	return tpl, nil
}

func (c *Catalog) List() []domain.Template {
	return append([]domain.Template(nil), c.list...)
}

func (c *Catalog) Get(key string) (domain.Template, error) {
	tpl, ok := c.byKey[key]
	if !ok {
		return domain.Template{}, domain.ErrTemplateNotFound
	}
	return tpl, nil
}
