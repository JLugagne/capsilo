package domain

import "regexp"

var collectionRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)

// MaxSubscriptions caps the DocumentDB collections one WebSocket may subscribe to.
const MaxSubscriptions = 32

// ValidCollection mirrors the DocumentDB collection name rule.
func ValidCollection(name string) bool {
	return collectionRe.MatchString(name)
}

// ChangeVisibility decides whether a subscriber holding role and principal may see
// a document written by createdBy, and whether it is theirs. Editors and owners see
// everything; read_own collections only show their own documents to everyone else.
func ChangeVisibility(readOwn bool, createdBy, role, principal string) (visible, mine bool) {
	mine = principal != "" && createdBy == principal
	if !readOwn || role == "editor" || role == "owner" {
		return true, mine
	}
	return mine, mine
}
