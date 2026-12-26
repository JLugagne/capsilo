package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// DefaultVisitorFileMaxBytes is the per-file upload cap when the instance sets none.
	DefaultVisitorFileMaxBytes int64 = 10 << 20
	// MaxVisitorFileNameRunes bounds the display name of a visitor file.
	MaxVisitorFileNameRunes = 255
	// VisitorFileDefaultLimit and VisitorFileMaxLimit bound one page of a bucket listing.
	VisitorFileDefaultLimit = 50
	VisitorFileMaxLimit     = 200
	maxFileRuleBuckets      = 64
	visitorFileUploaderRune = 120
)

var (
	ErrUploadsDisabled     = Wrap(ErrConflict, "UPLOADS_DISABLED", "visitor uploads are turned off for this artefact")
	ErrInvalidBucket       = Wrap(ErrValidation, "INVALID_BUCKET", "bucket names are 1 to 100 letters, digits, '_' or '-', starting with a letter or digit")
	ErrEmptyVisitorFile    = Wrap(ErrValidation, "EMPTY_FILE", "the uploaded file is empty")
	ErrUnsupportedFileType = Wrap(ErrValidation, "UNSUPPORTED_FILE_TYPE",
		"only PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, plain text, CSV and JSON files are accepted")
	ErrVisitorFileTooLarge = Wrap(ErrQuotaExceeded, "FILE_TOO_LARGE", "the file exceeds the maximum upload size")
	// ErrDataQuotaExceeded keeps the DocumentDB quota code: the artefact data quota
	// (db_max_size_bytes) covers its DocumentDB and its visitor files together.
	ErrDataQuotaExceeded = Wrap(ErrQuotaExceeded, "QUOTA_EXCEEDED", "the artefact data quota (DocumentDB plus visitor files) is full")
	ErrSignInRequired    = Wrap(ErrUnauthorized, "SIGN_IN_REQUIRED", "sign in to upload files")
	ErrFilePolicyDenied  = Wrap(ErrForbidden, "FILES_POLICY_DENIED", "the bucket access rule does not allow this operation")
	ErrInvalidDataQuota  = Wrap(ErrValidation, "INVALID_QUOTA", "the data quota must be at least 64 KiB and within the server hard maximum")
	ErrInvalidFileRules  = Wrap(ErrValidation, "INVALID_FILE_RULES",
		"file rules map at most 64 valid bucket names to open, owner_write, append_only, read_own or editor_only")
)

var bucketRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)

// ValidateBucket accepts the DocumentDB collection name syntax, page prefixes included.
func ValidateBucket(name string) error {
	if !bucketRe.MatchString(name) {
		return ErrInvalidBucket
	}
	return nil
}

// BucketPage is the page slug of a "<slug>--<name>" bucket, empty for root page buckets.
func BucketPage(bucket string) string {
	slug, _, found := strings.Cut(bucket, PageDataSeparator)
	if !found || !pageSlugRe.MatchString(slug) {
		return ""
	}
	return slug
}

// FilePolicy is the access rule of one bucket; the values are the DocumentDB ones.
type FilePolicy string

const (
	FilePolicyOpen       FilePolicy = "open"
	FilePolicyOwnerWrite FilePolicy = "owner_write"
	FilePolicyAppendOnly FilePolicy = "append_only"
	FilePolicyReadOwn    FilePolicy = "read_own"
	FilePolicyEditorOnly FilePolicy = "editor_only"
)

func validFilePolicy(p FilePolicy) bool {
	switch p {
	case FilePolicyOpen, FilePolicyOwnerWrite, FilePolicyAppendOnly, FilePolicyReadOwn, FilePolicyEditorOnly:
		return true
	}
	return false
}

// FileRules maps buckets to their policy. Default applies to buckets without an entry;
// empty means owner_write.
type FileRules struct {
	Default FilePolicy            `json:"default,omitempty"`
	Buckets map[string]FilePolicy `json:"buckets,omitempty"`
}

// Validate answers ErrInvalidFileRules on unknown policies, invalid bucket names or
// more than 64 entries.
func (r FileRules) Validate() error {
	if r.Default != "" && !validFilePolicy(r.Default) {
		return ErrInvalidFileRules
	}
	if len(r.Buckets) > maxFileRuleBuckets {
		return ErrInvalidFileRules
	}
	for name, p := range r.Buckets {
		if ValidateBucket(name) != nil || !validFilePolicy(p) {
			return ErrInvalidFileRules
		}
	}
	return nil
}

func (r FileRules) PolicyFor(bucket string) FilePolicy {
	if p, ok := r.Buckets[bucket]; ok {
		return p
	}
	if r.Default != "" {
		return r.Default
	}
	return FilePolicyOwnerWrite
}

// FileAccess is what one caller may do in one bucket. Principal is a signed-in user
// ID, empty for anonymous visitors, who never upload, delete or own a file.
type FileAccess struct {
	Principal   UserID
	Upload      bool
	DeleteAny   bool
	DeleteOwn   bool
	ReadOwnOnly bool
}

// AccessFor resolves the bucket policy for role: editors and owners bypass every rule,
// readers and anonymous visitors only read (their own files only under read_own).
func (r FileRules) AccessFor(bucket string, role Role, principal UserID) FileAccess {
	if role.AtLeast(RoleEditor) && principal != "" {
		return FileAccess{Principal: principal, Upload: true, DeleteAny: true}
	}
	policy := r.PolicyFor(bucket)
	a := FileAccess{Principal: principal, ReadOwnOnly: policy == FilePolicyReadOwn}
	if principal == "" || !role.AtLeast(RoleContribute) {
		return a
	}
	switch policy {
	case FilePolicyOpen:
		a.Upload, a.DeleteAny = true, true
	case FilePolicyOwnerWrite, FilePolicyReadOwn:
		a.Upload, a.DeleteOwn = true, true
	case FilePolicyAppendOnly:
		a.Upload = true
	}
	return a
}

func (a FileAccess) owns(f VisitorFile) bool {
	return a.Principal != "" && f.CreatedBy == a.Principal
}

func (a FileAccess) CanSee(f VisitorFile) bool { return !a.ReadOwnOnly || a.owns(f) }

func (a FileAccess) CanDelete(f VisitorFile) bool {
	return a.DeleteAny || (a.DeleteOwn && a.owns(f))
}

// VisitorFile is a file uploaded by a signed-in visitor into a bucket of an artefact.
// Name is a sanitized display name, never used in a path; ContentType is the server's
// verdict on the bytes. Content is only loaded to serve the file.
type VisitorFile struct {
	ID            string
	ArtefactID    ArtefactID
	Page          string
	Bucket        string
	CreatedBy     UserID
	CreatedByName string
	Name          string
	ContentType   string
	Size          int64
	SHA256        string
	CreatedAt     time.Time
	Content       []byte
}

// Inline reports whether the file is displayed in place (images, audio, video) rather
// than downloaded as an attachment.
func (f VisitorFile) Inline() bool {
	return strings.HasPrefix(f.ContentType, "image/") || strings.HasPrefix(f.ContentType, "audio/") ||
		strings.HasPrefix(f.ContentType, "video/")
}

// NewVisitorFile validates an upload: bucket syntax, 0 < size <= maxBytes
// (ErrEmptyVisitorFile, ErrVisitorFileTooLarge), an allowed sniffed type
// (ErrUnsupportedFileType). The client name only picks between text types.
func NewVisitorFile(artefactID ArtefactID, bucket, rawName string, by UserID, byName string, data []byte, maxBytes int64, now time.Time) (VisitorFile, error) {
	if err := ValidateBucket(bucket); err != nil {
		return VisitorFile{}, err
	}
	if maxBytes <= 0 {
		maxBytes = DefaultVisitorFileMaxBytes
	}
	if len(data) == 0 {
		return VisitorFile{}, ErrEmptyVisitorFile
	}
	if int64(len(data)) > maxBytes {
		return VisitorFile{}, ErrVisitorFileTooLarge
	}
	name := SanitizeVisitorFileName(rawName)
	ct, err := SniffVisitorFile(data, name)
	if err != nil {
		return VisitorFile{}, err
	}
	sum := sha256.Sum256(data)
	return VisitorFile{
		ID:            NewID(),
		ArtefactID:    artefactID,
		Page:          BucketPage(bucket),
		Bucket:        bucket,
		CreatedBy:     by,
		CreatedByName: SanitizeEventText(byName, visitorFileUploaderRune),
		Name:          name,
		ContentType:   ct,
		Size:          int64(len(data)),
		SHA256:        hex.EncodeToString(sum[:]),
		CreatedAt:     now,
		Content:       data,
	}, nil
}

func dropFromFileName(r rune) bool {
	return r == utf8.RuneError || unicode.IsControl(r) || isBidiControl(r) ||
		r == 0x200B || r == 0x2060 || r == 0xFEFF || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
}

// SanitizeVisitorFileName returns a display name: invalid UTF-8, control, bidi and
// invisible characters dropped, path separators replaced, at most 255 characters with
// the extension kept, "file" when nothing is left.
func SanitizeVisitorFileName(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case dropFromFileName(r):
		case r == '/' || r == '\\':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	runes := []rune(name)
	if len(runes) > MaxVisitorFileNameRunes {
		ext := []rune(fileExt(name))
		if len(ext) > 16 {
			ext = nil
		}
		keep := MaxVisitorFileNameRunes - len(ext)
		name = strings.TrimSpace(string(runes[:keep])) + string(ext)
	}
	if name == "" || strings.Trim(name, ".") == "" {
		return "file"
	}
	return name
}

func fileExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return name[i:]
}

// ParseVisitorFileID canonicalizes a file UUID; anything else is ErrFileNotFound.
func ParseVisitorFileID(raw string) (string, error) {
	id, err := parseUUID(raw)
	if err != nil {
		return "", ErrFileNotFound
	}
	return id, nil
}

// ClampVisitorFileLimit maps a requested page size to [1, VisitorFileMaxLimit].
func ClampVisitorFileLimit(n int) int {
	switch {
	case n <= 0:
		return VisitorFileDefaultLimit
	case n > VisitorFileMaxLimit:
		return VisitorFileMaxLimit
	}
	return n
}
