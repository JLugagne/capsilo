// Package changepub declares the outbound notification port that tells connected
// dashboards their artefact lists may have changed. Events carry only the affected
// audience (recipient user ids and share groups) and a static reason, never artefact
// content or titles.
package changepub

import "context"

// KindArtefacts identifies a dashboard artefact-list invalidation.
const KindArtefacts = "artefacts"

// Change is an invalidation event addressed to an audience. It is stored in the
// PostgreSQL NOTIFY channel between backend pods; SSE handlers strip Users and Groups
// and forward only Kind and Reason to authenticated clients.
type Change struct {
	Kind   string   `json:"kind"`
	Reason string   `json:"reason,omitempty"`
	Users  []string `json:"users,omitempty"`
	Groups []string `json:"groups,omitempty"`
}

// Publisher sends change events across pods (e.g. via PostgreSQL LISTEN/NOTIFY).
type Publisher interface {
	PublishChange(ctx context.Context, evt Change) error
}

// Handler receives a change event decoded from the transport.
type Handler func(Change)

// Subscriber listens for change events until ctx is cancelled, calling handle for
// each valid event in publication order.
type Subscriber interface {
	Listen(ctx context.Context, handle Handler) error
}
