package domain

import "strings"

// Policy is the access rule applied to the documents of one collection. Callers
// with the editor role or above bypass every policy.
type Policy string

const (
	// PolicyOpen lets every contributor create, update and delete any document.
	PolicyOpen Policy = "open"
	// PolicyOwnerWrite lets contributors create documents but only update or
	// delete the ones they created. It applies to collections without a rule.
	PolicyOwnerWrite Policy = "owner_write"
	// PolicyAppendOnly lets contributors create new documents only.
	PolicyAppendOnly Policy = "append_only"
	// PolicyReadOwn is PolicyOwnerWrite where non-editors only see their own documents.
	PolicyReadOwn Policy = "read_own"
	// PolicyEditorOnly reserves writes to editors.
	PolicyEditorOnly Policy = "editor_only"
)

const maxRuleCollections = 64

// ParsePolicy returns ErrInvalidRules for unknown policies.
func ParsePolicy(raw string) (Policy, error) {
	switch p := Policy(strings.TrimSpace(raw)); p {
	case PolicyOpen, PolicyOwnerWrite, PolicyAppendOnly, PolicyReadOwn, PolicyEditorOnly:
		return p, nil
	default:
		return "", ErrInvalidRules
	}
}

// Rules maps collections to their Policy. Default applies to collections
// without an explicit entry; an empty Default means PolicyOwnerWrite.
type Rules struct {
	Default     Policy            `json:"default,omitempty"`
	Collections map[string]Policy `json:"collections,omitempty"`
}

// Validate returns ErrInvalidRules on unknown policies, invalid collection
// names or more than 64 collection entries.
func (r Rules) Validate() error {
	if r.Default != "" {
		if _, err := ParsePolicy(string(r.Default)); err != nil {
			return err
		}
	}
	if len(r.Collections) > maxRuleCollections {
		return ErrInvalidRules
	}
	for name, p := range r.Collections {
		if ValidateCollection(name) != nil {
			return ErrInvalidRules
		}
		if _, err := ParsePolicy(string(p)); err != nil {
			return err
		}
	}
	return nil
}

func (r Rules) PolicyFor(collection string) Policy {
	if p, ok := r.Collections[collection]; ok {
		return p
	}
	if r.Default != "" {
		return r.Default
	}
	return PolicyOwnerWrite
}

// Caller identifies who performs a document operation. Principal is a stable
// user ID or an "anon:" pseudonym; empty means an anonymous caller without
// identity, who can never own documents.
type Caller struct {
	Principal  string
	CanWrite   bool
	Privileged bool
}

// WriteScope is what a caller may write in a collection.
type WriteScope int

const (
	WriteNone WriteScope = iota
	WriteCreateOnly
	WriteOwn
	WriteAny
)

// Access is the resolved permission of a Caller on one collection, enforced by
// the document engine inside its SQL statements.
type Access struct {
	Principal   string
	Write       WriteScope
	ReadOwnOnly bool
}

func (r Rules) AccessFor(collection string, c Caller) Access {
	if c.Privileged {
		return Access{Principal: c.Principal, Write: WriteAny}
	}
	policy := r.PolicyFor(collection)
	a := Access{Principal: c.Principal, ReadOwnOnly: policy == PolicyReadOwn}
	if !c.CanWrite {
		return a
	}
	switch policy {
	case PolicyOpen:
		a.Write = WriteAny
	case PolicyOwnerWrite, PolicyReadOwn:
		a.Write = WriteOwn
	case PolicyAppendOnly:
		a.Write = WriteCreateOnly
	}
	if a.Write == WriteOwn && c.Principal == "" {
		a.Write = WriteCreateOnly
	}
	return a
}
