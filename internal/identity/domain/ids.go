package domain

import "github.com/google/uuid"

type (
	UserID          string
	SessionID       string
	PATID           string
	TicketID        string
	RenderSessionID string
)

// NewID mints a time-ordered UUIDv7 string.
func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

func parseUUID(raw string) (string, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", ErrInvalidID
	}
	return id.String(), nil
}

func ParseUserID(raw string) (UserID, error) {
	id, err := parseUUID(raw)
	return UserID(id), err
}

func ParsePATID(raw string) (PATID, error) {
	id, err := parseUUID(raw)
	return PATID(id), err
}
