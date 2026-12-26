// Package domain holds the docdb context's entities, validation rules, errors, and ports.
package domain

// Error is a domain error with a stable Code, Message, and optional category sentinel.
type Error struct {
	Code    string
	Message string
	parent  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.parent }

func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }
func Wrap(category *Error, code, message string) *Error {
	return &Error{Code: code, Message: message, parent: category}
}

var (
	ErrNotFound      = NewError("NOT_FOUND", "resource not found")
	ErrValidation    = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict      = NewError("CONFLICT", "conflicting state")
	ErrForbidden     = NewError("FORBIDDEN", "operation not permitted")
	ErrQuotaExceeded = NewError("QUOTA_EXCEEDED", "document database storage quota exceeded")
)

var (
	ErrSchemaNotFound    = Wrap(ErrNotFound, "DOCDB_NOT_ENABLED", "document database is not enabled for this artefact")
	ErrDocumentNotFound  = Wrap(ErrNotFound, "DOCUMENT_NOT_FOUND", "document not found")
	ErrInvalidArtefactID = Wrap(ErrValidation, "INVALID_ARTEFACT_ID", "invalid artefact identifier")
	ErrInvalidCollection = Wrap(ErrValidation, "INVALID_COLLECTION", "collection name must be 1-100 alphanumeric, underscore, or dash characters")
	ErrInvalidDocumentID = Wrap(ErrValidation, "INVALID_DOCUMENT_ID", "document id must be 1-128 safe characters")
	ErrInvalidJSON       = Wrap(ErrValidation, "INVALID_JSON", "document data must be a valid JSON object")
	ErrInvalidQuery      = Wrap(ErrValidation, "INVALID_QUERY", "invalid document query")
	ErrInvalidQuota      = Wrap(ErrValidation, "INVALID_QUOTA", "quota must be positive and within the server hard maximum")
	ErrReadOnly          = Wrap(ErrForbidden, "DOCDB_READ_ONLY", "write operations require contribute role or higher")
	ErrVersionConflict   = Wrap(ErrConflict, "VERSION_CONFLICT", "document version conflict")
	ErrAdminUnavailable  = Wrap(ErrForbidden, "DOCDB_ADMIN_UNAVAILABLE", "schema provisioning is only available on the backend pod")
	ErrPolicyDenied      = Wrap(ErrForbidden, "DOCDB_POLICY_DENIED", "the collection access rule does not allow this operation")
	ErrInvalidRules      = Wrap(ErrValidation, "INVALID_DOCDB_RULES", "rules must map at most 64 valid collection names to open, owner_write, append_only, read_own or editor_only")
)
