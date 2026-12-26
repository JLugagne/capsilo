// Package crdtrepo declares the persistence port of the shared CRDT documents.
package crdtrepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// CRDTRepository stores opaque CRDT update logs and snapshots, enforcing every
// domain.MaxCRDT* limit atomically. Implementations publish each committed append on
// domain.CRDTChannel in the same transaction.
type CRDTRepository interface {
	// Load returns the snapshot when since is older than it, then the updates after
	// max(since, snapshot). An unknown document is an empty state.
	Load(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error)
	// Append creates the document on first write. It returns ErrCRDTTooManyDocs,
	// ErrCRDTCompaction when the log is full and ErrCRDTQuotaExceeded past the artefact quota.
	Append(ctx context.Context, artefactID domain.ArtefactID, name string, update []byte) (domain.CRDTState, error)
	// Compact replaces the updates up to uptoSeq with snapshot. It returns
	// ErrCRDTStaleSnapshot unless snapshot_seq < uptoSeq <= head_seq.
	Compact(ctx context.Context, artefactID domain.ArtefactID, name string, snapshot []byte, uptoSeq int64) error
	// GetUpdate returns ErrCRDTUpdateNotFound once the update was compacted away.
	GetUpdate(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error)
}
