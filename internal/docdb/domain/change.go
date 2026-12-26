package domain

// ChangeChannel is the PostgreSQL NOTIFY channel on which the document engine
// publishes a Change for every committed write, whichever pod performed it.
const ChangeChannel = "docdb_changes"

// Change operations.
const (
	ChangePut    = "put"
	ChangeDelete = "delete"
)

// Change identifies a committed document write without its data, so that it fits
// the 8000-byte NOTIFY payload limit. CreatedBy is a server-side principal used to
// apply read_own visibility; it must never be forwarded to clients.
type Change struct {
	ArtefactID string `json:"artefact_id"`
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Op         string `json:"op"`
	Version    int    `json:"version,omitempty"`
	CreatedBy  string `json:"created_by,omitempty"`
}
