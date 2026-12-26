package domain

// Shared document (Yjs) limits mirrored from the artefacts context so the renderer can
// reject oversized bodies before decoding them.
const (
	MaxCRDTSubscriptions = 8
	MaxCRDTUpdateBytes   = 1 << 20
	MaxCRDTSnapshotBytes = 8 << 20
)

// ValidCRDTDoc mirrors the shared document name rule (same as collection names).
func ValidCRDTDoc(name string) bool {
	return collectionRe.MatchString(name)
}
