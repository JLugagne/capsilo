// Package templatecatalog declares the outbound port serving starter templates.
package templatecatalog

import "github.com/JLugagne/capsilo/internal/artefacts/domain"

// Catalog serves the starter templates. Implementations are read-only and safe for
// concurrent use; returned templates must not be mutated (use Template.Render).
type Catalog interface {
	// List returns every template in display order.
	List() []domain.Template
	// Get returns domain.ErrTemplateNotFound for an unknown key.
	Get(key string) (domain.Template, error)
}
