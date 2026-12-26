package domain

import (
	"strings"
	"time"
)

// UploadGrantTTL bounds how long a presigned upload URL stays usable.
const UploadGrantTTL = 5 * time.Minute

// Upload modes accepted by an upload grant (same semantics as PublishVersion).
const (
	UploadModePatch   = "patch"
	UploadModeReplace = "replace"
)

var (
	ErrInvalidUploadMode    = Wrap(ErrValidation, "INVALID_UPLOAD_MODE", "upload mode must be patch or replace")
	ErrUploadGrantNotFound  = Wrap(ErrNotFound, "UPLOAD_GRANT_NOT_FOUND", "upload URL is invalid, expired, or already used")
	ErrInvalidUploadMessage = Wrap(ErrValidation, "INVALID_UPLOAD_MESSAGE", "upload message must be at most 500 characters")
)

// UploadCreateSpec describes the artefact an upload grant creates when it is not bound
// to an existing artefact ("upsert": the uploaded files become version 1).
type UploadCreateSpec struct {
	Kind        ArtefactKind `json:"kind"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	FolderID    *FolderID    `json:"folder_id,omitempty"`
	EntryFile   string       `json:"entry_file,omitempty"`
	DBEnabled   bool         `json:"db_enabled,omitempty"`
}

// UploadGrant is a single-use, short-lived capability to publish ONE new version
// of ONE artefact (or to create ONE new artefact) on behalf of ONE user. Only the SHA-256 of the raw token is stored.
// Holding the token never grants more than the issuing user had: the editor role is
// re-checked when the grant is consumed.
type UploadGrant struct {
	tokenHash  string
	artefactID ArtefactID
	userID     UserID
	mode       string
	message    string
	create     *UploadCreateSpec
	expiresAt  time.Time
	createdAt  time.Time
}

// NewUploadGrant validates and builds a grant expiring UploadGrantTTL after now.
func NewUploadGrant(tokenHash string, artefactID ArtefactID, userID UserID, mode, message string, now time.Time) (*UploadGrant, error) {
	if strings.TrimSpace(tokenHash) == "" || artefactID == "" || userID == "" {
		return nil, ErrInvalidID
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = UploadModePatch
	}
	if mode != UploadModePatch && mode != UploadModeReplace {
		return nil, ErrInvalidUploadMode
	}
	message = strings.TrimSpace(message)
	if len(message) > 500 {
		return nil, ErrInvalidUploadMessage
	}
	return &UploadGrant{
		tokenHash:  tokenHash,
		artefactID: artefactID,
		userID:     userID,
		mode:       mode,
		message:    message,
		expiresAt:  now.Add(UploadGrantTTL),
		createdAt:  now,
	}, nil
}

// NewCreateUploadGrant builds a grant that creates a new artefact from the uploaded files.
// Title and kind are validated now so the agent learns about mistakes before uploading.
func NewCreateUploadGrant(tokenHash string, userID UserID, spec UploadCreateSpec, message string, now time.Time) (*UploadGrant, error) {
	if strings.TrimSpace(tokenHash) == "" || userID == "" {
		return nil, ErrInvalidID
	}
	kind, err := ParseArtefactKind(string(spec.Kind))
	if err != nil {
		return nil, err
	}
	spec.Kind = kind
	if _, err := NewArtefact(userID, spec.FolderID, spec.Title, spec.Description, spec.EntryFile, false, 0, now); err != nil {
		return nil, err
	}
	message = strings.TrimSpace(message)
	if len(message) > 500 {
		return nil, ErrInvalidUploadMessage
	}
	return &UploadGrant{
		tokenHash: tokenHash,
		userID:    userID,
		mode:      UploadModeReplace,
		message:   message,
		create:    &spec,
		expiresAt: now.Add(UploadGrantTTL),
		createdAt: now,
	}, nil
}

// ReconstituteUploadGrant rebuilds a persisted grant (artefactID is empty and create is
// set for a creating grant).
func ReconstituteUploadGrant(tokenHash string, artefactID ArtefactID, userID UserID, mode, message string, create *UploadCreateSpec, expiresAt, createdAt time.Time) *UploadGrant {
	return &UploadGrant{tokenHash: tokenHash, artefactID: artefactID, userID: userID, mode: mode, message: message, create: create, expiresAt: expiresAt, createdAt: createdAt}
}

// CreateSpec is non-nil when the grant creates a new artefact.
func (g *UploadGrant) CreateSpec() *UploadCreateSpec { return g.create }

func (g *UploadGrant) TokenHash() string      { return g.tokenHash }
func (g *UploadGrant) ArtefactID() ArtefactID { return g.artefactID }
func (g *UploadGrant) UserID() UserID         { return g.userID }
func (g *UploadGrant) Mode() string           { return g.mode }
func (g *UploadGrant) Message() string        { return g.message }
func (g *UploadGrant) ExpiresAt() time.Time   { return g.expiresAt }
func (g *UploadGrant) CreatedAt() time.Time   { return g.createdAt }
