package domain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	collectionRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)
	docIDRe      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)
	safeIdentRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{3,62}$`)
)

// SchemaInfo describes the provisioned PostgreSQL schema and isolated role for an artefact.
type SchemaInfo struct {
	artefactID        string
	schemaName        string
	roleName          string
	encryptedPassword string
	maxSizeBytes      int64
	rules             Rules
	createdAt         time.Time
	updatedAt         time.Time
}

// DeriveIdentifiers produces safe, deterministic PostgreSQL schema and role names
// from a valid UUID artefact ID.
func DeriveIdentifiers(artefactID string) (schemaName, roleName string, err error) {
	parsed, err := uuid.Parse(artefactID)
	if err != nil {
		return "", "", ErrInvalidArtefactID
	}
	hexID := strings.ReplaceAll(parsed.String(), "-", "")
	schemaName = "art_" + hexID
	roleName = "art_rw_" + hexID
	if !safeIdentRe.MatchString(schemaName) || !safeIdentRe.MatchString(roleName) {
		return "", "", ErrInvalidArtefactID
	}
	return schemaName, roleName, nil
}

func NewSchemaInfo(artefactID, encryptedPassword string, maxSizeBytes, hardMaxBytes int64, now time.Time) (*SchemaInfo, error) {
	if err := ValidateQuota(maxSizeBytes, hardMaxBytes); err != nil {
		return nil, err
	}
	parsed, err := uuid.Parse(artefactID)
	if err != nil {
		return nil, ErrInvalidArtefactID
	}
	canonicalID := parsed.String()
	schemaName, roleName, err := DeriveIdentifiers(canonicalID)
	if err != nil {
		return nil, err
	}
	return &SchemaInfo{
		artefactID:        canonicalID,
		schemaName:        schemaName,
		roleName:          roleName,
		encryptedPassword: encryptedPassword,
		maxSizeBytes:      maxSizeBytes,
		createdAt:         now,
		updatedAt:         now,
	}, nil
}

func ReconstituteSchemaInfo(artefactID, schemaName, roleName, encryptedPassword string, maxSizeBytes int64, rules Rules, createdAt, updatedAt time.Time) *SchemaInfo {
	return &SchemaInfo{
		artefactID:        artefactID,
		schemaName:        schemaName,
		roleName:          roleName,
		encryptedPassword: encryptedPassword,
		maxSizeBytes:      maxSizeBytes,
		rules:             rules,
		createdAt:         createdAt,
		updatedAt:         updatedAt,
	}
}

func (s *SchemaInfo) ArtefactID() string        { return s.artefactID }
func (s *SchemaInfo) SchemaName() string        { return s.schemaName }
func (s *SchemaInfo) RoleName() string          { return s.roleName }
func (s *SchemaInfo) EncryptedPassword() string { return s.encryptedPassword }
func (s *SchemaInfo) MaxSizeBytes() int64       { return s.maxSizeBytes }
func (s *SchemaInfo) Rules() Rules              { return s.rules }
func (s *SchemaInfo) CreatedAt() time.Time      { return s.createdAt }
func (s *SchemaInfo) UpdatedAt() time.Time      { return s.updatedAt }

func (s *SchemaInfo) SetMaxSizeBytes(maxBytes, hardMaxBytes int64, now time.Time) error {
	if err := ValidateQuota(maxBytes, hardMaxBytes); err != nil {
		return err
	}
	s.maxSizeBytes = maxBytes
	s.updatedAt = now
	return nil
}

// SetRules replaces the collection access rules; ErrInvalidRules when invalid.
func (s *SchemaInfo) SetRules(r Rules, now time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	s.rules = r
	s.updatedAt = now
	return nil
}

// ValidateQuota ensures quota is at least 64 KiB and at most hardMaxBytes.
func ValidateQuota(maxBytes, hardMaxBytes int64) error {
	const minQuota = 64 << 10 // 64 KiB minimum (tables + index overhead)
	if maxBytes < minQuota || maxBytes > hardMaxBytes {
		return ErrInvalidQuota
	}
	return nil
}

func ValidateCollection(name string) error {
	if !collectionRe.MatchString(name) {
		return ErrInvalidCollection
	}
	return nil
}

func ValidateDocumentID(id string) error {
	if !docIDRe.MatchString(id) {
		return ErrInvalidDocumentID
	}
	return nil
}

// MaxDocumentBytes caps a single JSONB document to bound GIN index bloat.
const MaxDocumentBytes = 2 << 20

// ValidateJSONObject checks that raw is a valid JSON object ({...}) within MaxDocumentBytes.
func ValidateJSONObject(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || len(trimmed) > MaxDocumentBytes || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return ErrInvalidJSON
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return ErrInvalidJSON
	}
	return nil
}

// Document represents a JSONB document inside an artefact's isolated schema.
type Document struct {
	Collection string
	ID         string
	Data       json.RawMessage
	Version    int
	CreatedBy  string
	// Mine reports whether the calling principal created the document.
	Mine      bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CollectionStat summarizes document count per collection.
type CollectionStat struct {
	Name  string
	Count int64
}

// Stats describes storage usage vs quota for an artefact's DocumentDB.
type Stats struct {
	ArtefactID   string
	SchemaName   string
	UsedBytes    int64
	MaxSizeBytes int64
	Collections  []CollectionStat
}
