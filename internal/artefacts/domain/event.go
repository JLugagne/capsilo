package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// EventAction names a change recorded in an artefact's event log.
type EventAction string

const (
	EventShareSet             EventAction = "share.set"
	EventShareRemove          EventAction = "share.remove"
	EventPublicAccessSet      EventAction = "public_access.set"
	EventPublicPasswordSet    EventAction = "public_password.set"
	EventPublicPasswordRemove EventAction = "public_password.remove"
	EventArtefactTrash        EventAction = "artefact.trash"
	EventArtefactRestore      EventAction = "artefact.restore"
	EventUploadGrantCreate    EventAction = "upload_grant.create"
	EventUploadGrantConsume   EventAction = "upload_grant.consume"
	EventVersionPublish       EventAction = "version.publish"
	EventVersionRestore       EventAction = "version.restore"
	EventVersionLabel         EventAction = "version.label"
	EventSlugSet              EventAction = "slug.set"
	EventSlugRemove           EventAction = "slug.remove"
	EventTemplatePublish      EventAction = "template.publish"
	EventTemplateUnpublish    EventAction = "template.unpublish"
	EventTemplateUpdate       EventAction = "template.update"
	EventTemplateUpgrade      EventAction = "template.upgrade"
	EventRequestClaim         EventAction = "request.claim"
	EventRequestDone          EventAction = "request.done"
	EventRequestDeclined      EventAction = "request.declined"
	EventUploadsEnable        EventAction = "uploads.enable"
	EventUploadsDisable       EventAction = "uploads.disable"
)

const (
	// EventRetention is how long events are kept before the backend purge deletes them.
	EventRetention = 180 * 24 * time.Hour
	// EventStatsWindow is the period the administrator per-action counts cover.
	EventStatsWindow = 30 * 24 * time.Hour
	// EventDefaultLimit and EventMaxLimit bound one page of the event log.
	EventDefaultLimit = 50
	EventMaxLimit     = 200

	eventMaxDetails     = 8
	eventMaxKeyRunes    = 32
	eventMaxValueRunes  = 200
	eventMaxActorRunes  = 120
	eventEllipsis       = "…"
	eventDetailKeyChars = "abcdefghijklmnopqrstuvwxyz0123456789_"
)

type EventID string

func ParseEventID(raw string) (EventID, error) {
	id, err := parseUUID(raw)
	return EventID(id), err
}

// Event is one entry of an artefact's event log, visible to its owner only. ActorID is
// empty for anonymous actors. Details carries small descriptive plain-text values,
// never artefact content, secrets or tokens.
type Event struct {
	ID         EventID
	ArtefactID ArtefactID
	ActorID    UserID
	ActorName  string
	Action     EventAction
	Details    map[string]string
	CreatedAt  time.Time
}

// NewEvent sanitizes the actor name and details: at most 8 details with lowercase
// snake_case keys, control and bidi override characters dropped, values capped at 200
// characters.
func NewEvent(artefactID ArtefactID, actorID UserID, actorName string, action EventAction, details map[string]string, now time.Time) Event {
	clean := make(map[string]string, len(details))
	for k, v := range details {
		if len(clean) == eventMaxDetails {
			break
		}
		if !validDetailKey(k) {
			continue
		}
		clean[k] = SanitizeEventText(v, eventMaxValueRunes)
	}
	return Event{
		ID:         EventID(NewID()),
		ArtefactID: artefactID,
		ActorID:    actorID,
		ActorName:  SanitizeEventText(actorName, eventMaxActorRunes),
		Action:     action,
		Details:    clean,
		CreatedAt:  now,
	}
}

// SanitizeEventText trims s, drops invalid UTF-8, control and bidi override characters
// and truncates it to maxRunes (an ellipsis marks the cut).
func SanitizeEventText(s string, maxRunes int) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r == utf8.RuneError || unicode.IsControl(r) || isBidiControl(r) {
			continue
		}
		if n == maxRunes {
			return strings.TrimSpace(b.String()) + eventEllipsis
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func validDetailKey(k string) bool {
	if k == "" || len(k) > eventMaxKeyRunes {
		return false
	}
	for _, r := range k {
		if !strings.ContainsRune(eventDetailKeyChars, r) {
			return false
		}
	}
	return true
}

// ClampEventLimit maps a requested page size to [1, EventMaxLimit], EventDefaultLimit
// when unset.
func ClampEventLimit(n int) int {
	switch {
	case n <= 0:
		return EventDefaultLimit
	case n > EventMaxLimit:
		return EventMaxLimit
	}
	return n
}
