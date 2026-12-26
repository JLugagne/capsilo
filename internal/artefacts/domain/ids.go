package domain

import "github.com/google/uuid"

type (
	ArtefactID string
	FolderID   string
	VersionID  string
	ShareID    string
	CommentID  string
	UserID     string
)

// NewID mints a UUIDv7 for sortable internal entities.
func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

// NewArtefactID mints a random UUIDv4 so artefact URLs do not leak creation timestamps.
func NewArtefactID() ArtefactID {
	return ArtefactID(uuid.NewString())
}

func parseUUID(raw string) (string, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", ErrInvalidID
	}
	return id.String(), nil
}

func ParseArtefactID(raw string) (ArtefactID, error) {
	id, err := parseUUID(raw)
	return ArtefactID(id), err
}

func ParseFolderID(raw string) (FolderID, error) {
	id, err := parseUUID(raw)
	return FolderID(id), err
}

func ParseShareID(raw string) (ShareID, error) {
	id, err := parseUUID(raw)
	return ShareID(id), err
}

func ParseCommentID(raw string) (CommentID, error) {
	id, err := parseUUID(raw)
	return CommentID(id), err
}

func ParseNotificationID(raw string) (NotificationID, error) {
	id, err := parseUUID(raw)
	return NotificationID(id), err
}

func ParseUserID(raw string) (UserID, error) {
	id, err := parseUUID(raw)
	return UserID(id), err
}

// Actor represents the authenticated caller with their SSO/SAML profile & groups.
type Actor struct {
	UserID      UserID
	Email       string
	DisplayName string
	Groups      []string
}
