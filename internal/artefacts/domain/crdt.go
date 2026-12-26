package domain

import "regexp"

// CRDTChannel is the PostgreSQL NOTIFY channel announcing every appended CRDT update
// (artefact ID, document name and sequence only).
const CRDTChannel = "artefact_crdt"

// Limits of the shared CRDT documents of an artefact. The server never parses the
// updates: it stores and relays opaque Yjs binaries, bounded per update, per log and
// per artefact, and clients compact the log into a snapshot past the hint thresholds.
const (
	MaxCRDTDocsPerArtefact = 8
	MaxCRDTUpdateBytes     = 1 << 20
	MaxCRDTSnapshotBytes   = 8 << 20
	MaxCRDTLogUpdates      = 2000
	MaxCRDTLogBytes        = 8 << 20
	MaxCRDTArtefactBytes   = 32 << 20
	CRDTCompactAfterCount  = 200
	CRDTCompactAfterBytes  = 512 << 10
)

var crdtNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)

// ValidateCRDTDocName returns ErrInvalidCRDTDoc for names outside [a-zA-Z0-9_-]{1,100}.
func ValidateCRDTDocName(name string) error {
	if !crdtNameRe.MatchString(name) {
		return ErrInvalidCRDTDoc
	}
	return nil
}

// CRDTUpdate is one opaque update of a document log, numbered from 1.
type CRDTUpdate struct {
	Seq  int64
	Data []byte
}

// CRDTState is what a client needs to rebuild a document: the snapshot (nil when the
// caller already has it or none exists) and the updates after it, in order.
type CRDTState struct {
	Snapshot    []byte
	SnapshotSeq int64
	HeadSeq     int64
	Updates     []CRDTUpdate
	LogCount    int
	LogBytes    int64
}

// NeedsCompaction reports whether a client should upload a merged snapshot.
func (s CRDTState) NeedsCompaction() bool {
	return s.LogCount >= CRDTCompactAfterCount || s.LogBytes >= CRDTCompactAfterBytes
}

// CRDTAppend is the outcome of appending an update.
type CRDTAppend struct {
	Seq     int64
	Compact bool
}
