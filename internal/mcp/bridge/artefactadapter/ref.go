package artefactadapter

import (
	"net/url"
	"strings"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
)

var errArtefactRef = validationErr("invalid parameter artefact_id: expected an artefact UUID or a link to it (/a/<id>, /edit/a/<id> or its own origin)")

// parseArtefactRef accepts a bare artefact UUID or any link to it: the viewer
// (<app>/a/<id>), the studio (<app>/edit/a/<id>) or the artefact's own origin
// (<id>.<artefact domain>). Access is still enforced by the use cases; this only
// extracts the identifier.
func parseArtefactRef(raw string) (adom.ArtefactID, error) {
	id, err := extractArtefactRef(raw)
	if err != nil {
		return "", errArtefactRef
	}
	return id, nil
}

func extractArtefactRef(raw string) (adom.ArtefactID, error) {
	raw = strings.TrimSpace(raw)
	if id, err := adom.ParseArtefactID(strings.ToLower(raw)); err == nil {
		return id, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return adom.ParseArtefactID(raw)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case len(segs) >= 2 && segs[0] == "a":
		return adom.ParseArtefactID(strings.ToLower(segs[1]))
	case len(segs) >= 3 && segs[0] == "edit" && segs[1] == "a":
		return adom.ParseArtefactID(strings.ToLower(segs[2]))
	}
	label, _, _ := strings.Cut(u.Hostname(), ".")
	return adom.ParseArtefactID(strings.ToLower(label))
}
