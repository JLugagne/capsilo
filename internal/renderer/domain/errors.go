package domain

// Error represents a structured domain error for the renderer bounded context.
type Error struct {
	Code    string
	Message string
	parent  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.parent }

// NewError creates a root renderer domain error category.
func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }

// Wrap creates a specific domain error that matches category with errors.Is.
func Wrap(category *Error, code, message string) *Error {
	return &Error{Code: code, Message: message, parent: category}
}

var (
	ErrNotFound      = NewError("NOT_FOUND", "resource not found")
	ErrValidation    = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict      = NewError("CONFLICT", "conflicting state")
	ErrForbidden     = NewError("FORBIDDEN", "operation not permitted")
	ErrUnauthorized  = NewError("UNAUTHORIZED", "authentication required")
	ErrQuotaExceeded = NewError("QUOTA_EXCEEDED", "document database quota exceeded")
)

var (
	ErrInvalidHost   = Wrap(ErrValidation, "INVALID_HOST", "invalid artefact render host")
	ErrInvalidOrigin = Wrap(ErrForbidden, "INVALID_ORIGIN", "cross-origin request blocked")
	ErrPolicyDenied  = Wrap(ErrForbidden, "DOCDB_POLICY_DENIED", "the collection access rule does not allow this operation")

	// ErrPasswordRequired and ErrPasswordInvalid only ever answer an anonymous exchange on
	// an active, password-protected public link; private and unknown artefacts get the
	// generic ErrUnauthorized so the exchange is no existence oracle.
	ErrPasswordRequired = Wrap(ErrUnauthorized, "PASSWORD_REQUIRED", "this public link is protected by a password")
	ErrPasswordInvalid  = Wrap(ErrUnauthorized, "PASSWORD_INVALID", "wrong password")
	// ErrUnlockInvalid refuses an unlock cookie (tampered, expired, other artefact, older
	// password, link no longer protected or open). It answers the generic UNAUTHORIZED
	// code so it reveals nothing more than an anonymous exchange would.
	ErrUnlockInvalid = Wrap(ErrUnauthorized, "UNAUTHORIZED", "authentication required")

	ErrUploadsDisabled     = Wrap(ErrConflict, "UPLOADS_DISABLED", "visitor uploads are turned off for this artefact")
	ErrSignInRequired      = Wrap(ErrUnauthorized, "SIGN_IN_REQUIRED", "sign in to upload files")
	ErrFilePolicyDenied    = Wrap(ErrForbidden, "FILES_POLICY_DENIED", "the bucket access rule does not allow this operation")
	ErrFileNotFound        = Wrap(ErrNotFound, "FILE_NOT_FOUND", "file not found")
	ErrInvalidBucket       = Wrap(ErrValidation, "INVALID_BUCKET", "bucket names are 1 to 100 letters, digits, '_' or '-', starting with a letter or digit")
	ErrEmptyFile           = Wrap(ErrValidation, "EMPTY_FILE", "the uploaded file is empty")
	ErrFileTooLarge        = Wrap(ErrQuotaExceeded, "FILE_TOO_LARGE", "the file exceeds the maximum upload size")
	ErrDataQuotaExceeded   = Wrap(ErrQuotaExceeded, "QUOTA_EXCEEDED", "the artefact data quota (DocumentDB plus visitor files) is full")
	ErrInvalidFileName     = Wrap(ErrValidation, "INVALID_FILE_NAME", "X-OA-File-Name must be a percent-encoded UTF-8 name of at most 1024 bytes")
	ErrUnsupportedFileType = NewError("UNSUPPORTED_FILE_TYPE",
		"only PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, plain text, CSV and JSON files are accepted")

	ErrCRDTCompaction  = Wrap(ErrConflict, "CRDT_COMPACTION_REQUIRED", "the shared document log is full: upload a snapshot first")
	ErrCRDTStale       = Wrap(ErrConflict, "CRDT_SNAPSHOT_STALE", "the snapshot does not cover newer updates than the current one")
	ErrCRDTTooLarge    = Wrap(ErrValidation, "CRDT_TOO_LARGE", "shared document update or snapshot exceeds the size limit")
	ErrCRDTInvalidDoc  = Wrap(ErrValidation, "INVALID_CRDT_DOC", "shared document names are 1 to 100 letters, digits, '_' or '-'")
	ErrCRDTTooManyDocs = Wrap(ErrQuotaExceeded, "CRDT_TOO_MANY_DOCS", "this artefact already has the maximum number of shared documents")
)
