// Package renderuc declares the inbound use-case ports for the renderer context.
package renderuc

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
)

// TabAuth carries the Host Shell credentials of a DocumentDB request: the tab token of
// a signed-in viewer, or the per-tab anonymous key of an anonymous visitor.
type TabAuth struct {
	Token   string
	AnonKey string
}

type RenderService interface {
	ExchangeTicket(ctx context.Context, rawTicket, artefactID string) (identityport.ExchangedTokens, error)
	// ExchangeAnonymous admits an anonymous visitor through the public link. An open link
	// gives the public role without tokens (served under the "public" asset token); a
	// password-protected link needs the password and opens an anonymous render session.
	// Errors: domain.ErrPasswordRequired / domain.ErrPasswordInvalid for an active
	// protected link only, domain.ErrUnauthorized for anything else (private, unknown).
	// A correct password also returns the unlock token that remembers it (capped at
	// domain.PublicUnlockMaxAge and at the link's expiry), zero when unlocking is off.
	ExchangeAnonymous(ctx context.Context, artefactID, password string) (identityport.ExchangedTokens, domain.PublicUnlock, error)
	// ExchangeUnlock opens the same anonymous session as the password from the unlock
	// cookie of an earlier correct password, without counting a password try. It needs
	// the link still open with the very password the token was signed for. Errors:
	// domain.ErrUnlockInvalid when the token must be dropped (tampered, expired, other
	// artefact, password changed or removed, link lowered to none, closed, expired,
	// private or unknown), domain.ErrUnauthorized on a transient lookup failure.
	ExchangeUnlock(ctx context.Context, artefactID, rawUnlock string) (identityport.ExchangedTokens, error)
	ValidateCookie(ctx context.Context, rawCookie, artefactID string) (identityport.Session, error)
	ValidateTabToken(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error)

	ServeFile(ctx context.Context, rawCookie, artefactID, filePath string) (artefactport.File, error)
	// SessionPages lists the pages of the version a verified render session sees. The
	// caller MUST have authenticated the session for artefactID first.
	SessionPages(ctx context.Context, sess identityport.Session, artefactID string) ([]artefactport.Page, error)
	// SessionTitle returns the title of the version a verified render session sees. The
	// caller MUST have authenticated the session for artefactID first.
	SessionTitle(ctx context.Context, sess identityport.Session, artefactID string) (string, error)

	DocDBStats(ctx context.Context, rawTabToken, artefactID string) (artefactport.DocDBStats, error)
	ListDocuments(ctx context.Context, auth TabAuth, artefactID, collection string, opts artefactport.ListOptions) ([]artefactport.Document, error)
	QueryDocuments(ctx context.Context, auth TabAuth, artefactID, collection string, spec artefactport.QuerySpec) (artefactport.QueryResult, error)
	GetDocument(ctx context.Context, auth TabAuth, artefactID, collection, docID string) (artefactport.Document, error)
	PutDocument(ctx context.Context, auth TabAuth, artefactID, collection, docID string, data json.RawMessage, expectedVersion *int) (artefactport.Document, error)
	DeleteDocument(ctx context.Context, auth TabAuth, artefactID, collection, docID string) error

	// ResolveViewer authenticates a Host Shell connection: a valid tab token, else the
	// artefact's public access (domain.ErrUnauthorized when there is none).
	ResolveViewer(ctx context.Context, auth TabAuth, artefactID string) (domain.Viewer, error)
	// AuthorizeWrite ensures the caller holds contribute+ before decoding write payloads.
	AuthorizeWrite(ctx context.Context, auth TabAuth, artefactID string) error
	// DocumentChange resolves a committed DocumentDB change for the change feed.
	DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error)

	// LoadCRDT returns a shared document after since for any viewer.
	LoadCRDT(ctx context.Context, auth TabAuth, artefactID, name string, since int64) (artefactport.CRDTState, error)
	// AppendCRDT and CompactCRDT require contribute+ (domain.ErrForbidden otherwise).
	AppendCRDT(ctx context.Context, auth TabAuth, artefactID, name string, update []byte) (artefactport.CRDTAppend, error)
	CompactCRDT(ctx context.Context, auth TabAuth, artefactID, name string, snapshot []byte, uptoSeq int64) error
	// CRDTUpdate loads an appended update for the live relay.
	CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error)

	// UploadVisitorFile needs a signed-in session at contribute+
	// (domain.ErrSignInRequired for anonymous visitors, even on a public contribute link).
	UploadVisitorFile(ctx context.Context, auth TabAuth, artefactID, bucket, name string, data []byte) (artefactport.VisitorFile, error)
	// ListVisitorFiles, GetVisitorFile and DeleteVisitorFile resolve the caller exactly
	// like DocumentDB requests (tab token, else the open public link).
	ListVisitorFiles(ctx context.Context, auth TabAuth, artefactID, bucket string, opts artefactport.FileListOptions) (artefactport.FileList, error)
	GetVisitorFile(ctx context.Context, auth TabAuth, artefactID, bucket, fileID string) (artefactport.VisitorFile, error)
	DeleteVisitorFile(ctx context.Context, auth TabAuth, artefactID, bucket, fileID string) error
	// ServeVisitorFile authenticates the asset token like ServeFile (empty: the open
	// public link) and applies the bucket rules before returning the bytes.
	ServeVisitorFile(ctx context.Context, rawAssetToken, artefactID, fileID string) (artefactport.VisitorFile, error)
	// StatVisitorFile returns metadata without loading file bytes.
	StatVisitorFile(ctx context.Context, rawAssetToken, artefactID, fileID string) (artefactport.VisitorFile, error)
	// OpenVisitorFileRange returns metadata and the [start, start+length) bytes of a file.
	OpenVisitorFileRange(ctx context.Context, rawAssetToken, artefactID, fileID string, start, length int64) (artefactport.VisitorFile, error)
}
