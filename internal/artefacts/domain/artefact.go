package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Folder organizes a user's owned artefacts hierarchically.
type Folder struct {
	id        FolderID
	ownerID   UserID
	parentID  *FolderID
	name      string
	createdAt time.Time
	updatedAt time.Time
}

func NewFolder(ownerID UserID, parentID *FolderID, name string, now time.Time) (*Folder, error) {
	f := &Folder{
		id:        FolderID(NewID()),
		ownerID:   ownerID,
		parentID:  parentID,
		createdAt: now,
	}
	if err := f.Rename(name, now); err != nil {
		return nil, err
	}
	return f, nil
}

func ReconstituteFolder(id FolderID, ownerID UserID, parentID *FolderID, name string, createdAt, updatedAt time.Time) *Folder {
	return &Folder{id: id, ownerID: ownerID, parentID: parentID, name: name, createdAt: createdAt, updatedAt: updatedAt}
}

func (f *Folder) ID() FolderID         { return f.id }
func (f *Folder) OwnerID() UserID      { return f.ownerID }
func (f *Folder) ParentID() *FolderID  { return f.parentID }
func (f *Folder) Name() string         { return f.name }
func (f *Folder) CreatedAt() time.Time { return f.createdAt }
func (f *Folder) UpdatedAt() time.Time { return f.updatedAt }

func (f *Folder) Rename(name string, now time.Time) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 || strings.ContainsAny(name, "/\\\x00") {
		return ErrInvalidFolder
	}
	f.name = name
	f.updatedAt = now
	return nil
}

func (f *Folder) Move(parentID *FolderID, now time.Time) error {
	if parentID != nil && *parentID == f.id {
		return ErrFolderCycle
	}
	f.parentID = parentID
	f.updatedAt = now
	return nil
}

// ArtefactKind identifies the studio editing & rendering mode for an artefact.
type ArtefactKind string

const (
	KindCode         ArtefactKind = "code"
	KindDocument     ArtefactKind = "document"
	KindPresentation ArtefactKind = "presentation"
)

func ParseArtefactKind(raw string) (ArtefactKind, error) {
	switch ArtefactKind(strings.ToLower(strings.TrimSpace(raw))) {
	case "", KindCode:
		return KindCode, nil
	case KindDocument:
		return KindDocument, nil
	case KindPresentation:
		return KindPresentation, nil
	default:
		return "", ErrInvalidKind
	}
}

// Artefact is the aggregate root for an interactive HTML/JS/CSS/document/presentation artefact.
type Artefact struct {
	id             ArtefactID
	ownerID        UserID
	folderID       *FolderID
	kind           ArtefactKind
	title          string
	description    string
	entryFile      string
	currentVersion int
	dbEnabled      bool
	dbMaxSizeBytes int64
	publicAccess   AccessLevel
	publicExpires  *time.Time
	publicPassword bool
	publicMode     PublicAccessMode
	slug           string
	orgAccess      AccessLevel
	lockVersion    int
	createdAt      time.Time
	updatedAt      time.Time
	deletedAt      *time.Time
	allowRemix     bool
	forkedFrom     *ArtefactID
	uploadsEnabled bool
	fileRules      FileRules
}

func NewArtefact(ownerID UserID, folderID *FolderID, title, description, entryFile string, dbEnabled bool, dbMaxSizeBytes int64, now time.Time) (*Artefact, error) {
	a := &Artefact{
		id:             NewArtefactID(),
		ownerID:        ownerID,
		folderID:       folderID,
		kind:           KindCode,
		entryFile:      "index.html",
		currentVersion: 1,
		dbEnabled:      dbEnabled,
		dbMaxSizeBytes: dbMaxSizeBytes,
		publicAccess:   AccessNone,
		orgAccess:      AccessNone,
		lockVersion:    1,
		createdAt:      now,
	}
	if err := a.UpdateMetadata(title, description, folderID, entryFile, now); err != nil {
		return nil, err
	}
	return a, nil
}

func ReconstituteArtefact(
	id ArtefactID, ownerID UserID, folderID *FolderID,
	title, description, entryFile string,
	currentVersion int, dbEnabled bool, dbMaxSizeBytes int64,
	publicAccess, orgAccess AccessLevel,
	lockVersion int,
	createdAt, updatedAt time.Time,
) *Artefact {
	if publicAccess == "" {
		publicAccess = AccessNone
	}
	if orgAccess == "" {
		orgAccess = AccessNone
	}
	return &Artefact{
		id: id, ownerID: ownerID, folderID: folderID, kind: KindCode,
		title: title, description: description, entryFile: entryFile,
		currentVersion: currentVersion, dbEnabled: dbEnabled, dbMaxSizeBytes: dbMaxSizeBytes,
		publicAccess: publicAccess, orgAccess: orgAccess,
		lockVersion: lockVersion, createdAt: createdAt, updatedAt: updatedAt,
	}
}

func (a *Artefact) ID() ArtefactID        { return a.id }
func (a *Artefact) OwnerID() UserID       { return a.ownerID }
func (a *Artefact) FolderID() *FolderID   { return a.folderID }
func (a *Artefact) Kind() ArtefactKind    { return a.kind }
func (a *Artefact) Title() string         { return a.title }
func (a *Artefact) Description() string   { return a.description }
func (a *Artefact) EntryFile() string     { return a.entryFile }
func (a *Artefact) CurrentVersion() int   { return a.currentVersion }
func (a *Artefact) DBEnabled() bool       { return a.dbEnabled }
func (a *Artefact) DBMaxSizeBytes() int64 { return a.dbMaxSizeBytes }

// PublicAccess is the CONFIGURED anonymous access; use PublicAccessAt to enforce it.
func (a *Artefact) PublicAccess() AccessLevel { return a.publicAccess }
func (a *Artefact) OrgAccess() AccessLevel    { return a.orgAccess }
func (a *Artefact) LockVersion() int          { return a.lockVersion }
func (a *Artefact) CreatedAt() time.Time      { return a.createdAt }
func (a *Artefact) UpdatedAt() time.Time      { return a.updatedAt }

func (a *Artefact) SetKind(kind ArtefactKind) error {
	parsed, err := ParseArtefactKind(string(kind))
	if err != nil {
		return err
	}
	a.kind = parsed
	return nil
}

// SetPublicAccess applies a public/org access change. Anonymous WRITE access
// (public contribute) must be explicitly confirmed and always expires: by default
// DefaultPublicContributeTTL after now, at most MaxPublicContributeTTL. Public read
// never expires unless an expiry is given (at most MaxPublicReadTTL).
// Levels compare to the configured level (ConfiguredPublicAccessAt), not the capped
// one: re-sending it without an expiry keeps the stored level and expiry, even above
// the instance mode, so a capped link comes back whole when the mode is raised; any
// other level above the mode answers ErrPublicAccessDisabled, and choosing the capped
// level explicitly stores it. When c.GrantRestricted is set, raising the configured
// level or pushing its expiry later answers ErrPublicAccessNotAllowed; keeping,
// lowering or removing it is allowed.
func (a *Artefact) SetPublicAccess(c PublicAccessChange, now time.Time) error {
	pub, err := ParseAccessLevel(string(c.Public))
	if err != nil {
		return err
	}
	org, err := ParseAccessLevel(string(c.Org))
	if err != nil {
		return err
	}
	configured := a.ConfiguredPublicAccessAt(now)
	unchanged := pub != AccessNone && pub == configured
	if pub.ToRole().Rank() > a.publicMode.MaxLevel().ToRole().Rank() && (!unchanged || c.ExpiresAt != nil) {
		return ErrPublicAccessDisabled
	}
	if c.GrantRestricted && pub.ToRole().Rank() > configured.ToRole().Rank() {
		return ErrPublicAccessNotAllowed
	}
	if c.GrantRestricted && !unchanged && pub != AccessNone && c.ExpiresAt == nil {
		c.ExpiresAt = a.publicExpires
	}
	stored := pub
	var expires *time.Time
	switch pub {
	case AccessContribute:
		if unchanged && c.ExpiresAt == nil {
			stored, expires = a.publicAccess, a.publicExpires
			break
		}
		if !c.ConfirmAnonymousWrite {
			return ErrAnonymousWriteNotConfirmed
		}
		exp := now.Add(DefaultPublicContributeTTL)
		if c.ExpiresAt != nil {
			exp = c.ExpiresAt.UTC()
		}
		if !exp.After(now) || exp.After(now.Add(MaxPublicContributeTTL)) {
			return ErrInvalidAccessExpiry
		}
		expires = &exp
	case AccessRead:
		if unchanged && c.ExpiresAt == nil {
			stored, expires = a.publicAccess, a.publicExpires
		}
		if c.ExpiresAt != nil {
			exp := c.ExpiresAt.UTC()
			if !exp.After(now) || exp.After(now.Add(MaxPublicReadTTL)) {
				return ErrInvalidAccessExpiry
			}
			expires = &exp
		}
	}
	if c.GrantRestricted && pub != AccessNone && configured.IsActive() && a.publicExpires != nil &&
		(expires == nil || expires.After(*a.publicExpires)) {
		return ErrPublicAccessNotAllowed
	}
	a.publicAccess = stored
	a.publicExpires = expires
	a.orgAccess = org
	a.updatedAt = now
	return nil
}

// PublicAccessExpiresAt is when anonymous access lapses (nil: never).
func (a *Artefact) PublicAccessExpiresAt() *time.Time { return a.publicExpires }

// PublicAccessAt is the anonymous access in force at now: AccessNone once expired, and
// never above the instance public access mode the artefact was loaded with.
func (a *Artefact) PublicAccessAt(now time.Time) AccessLevel {
	if a.publicExpires != nil && !now.Before(*a.publicExpires) {
		return AccessNone
	}
	return a.publicMode.Cap(a.publicAccess)
}

// ConfiguredPublicAccessAt is the level the owner set, still in force at now (AccessNone
// once expired), before the instance mode caps it. Only owners may be shown it.
func (a *Artefact) ConfiguredPublicAccessAt(now time.Time) AccessLevel {
	if a.publicExpires != nil && !now.Before(*a.publicExpires) {
		return AccessNone
	}
	return a.publicAccess
}

// PublicAccessMode is the instance mode loaded with the artefact (empty: all).
func (a *Artefact) PublicAccessMode() PublicAccessMode { return a.publicMode }

// RestorePublicAccessMode sets the instance public access mode read in the same query
// as the artefact, so the cap is enforced without any cache.
func (a *Artefact) RestorePublicAccessMode(m PublicAccessMode) { a.publicMode = m }

// RestorePublicAccessExpiry sets the persisted expiry when rehydrating an artefact.
func (a *Artefact) RestorePublicAccessExpiry(t *time.Time) { a.publicExpires = t }

// HasPublicPassword reports whether anonymous access requires the public link password.
// The hash itself never leaves the repository through the aggregate.
func (a *Artefact) HasPublicPassword() bool { return a.publicPassword }

// RestorePublicPassword sets the persisted password flag when rehydrating an artefact.
func (a *Artefact) RestorePublicPassword(set bool) { a.publicPassword = set }

// OpenPublicAccessAt is the public access granted WITHOUT the link password: AccessNone
// when a password protects the link, so neither anonymous tabless requests nor signed-in
// users without their own access ever get in through public access alone.
func (a *Artefact) OpenPublicAccessAt(now time.Time) AccessLevel {
	if a.publicPassword {
		return AccessNone
	}
	return a.PublicAccessAt(now)
}

// Slug is the vanity name resolving to the artefact, empty when none is set. It is
// cleared when the artefact is trashed.
func (a *Artefact) Slug() string { return a.slug }

// RestoreSlug sets the persisted slug when rehydrating an artefact.
func (a *Artefact) RestoreSlug(slug string) { a.slug = slug }

// AllowRemix lets every caller with read access fork the artefact, which hands them its
// sources. Editors and owners can always fork.
func (a *Artefact) AllowRemix() bool { return a.allowRemix }

// ForkedFrom is the artefact this one was forked from (nil: original, or source purged).
func (a *Artefact) ForkedFrom() *ArtefactID { return a.forkedFrom }

func (a *Artefact) SetAllowRemix(allow bool, now time.Time) {
	a.allowRemix = allow
	a.updatedAt = now
}

// MarkForkedFrom records the source of a fork; only meaningful before the first save.
func (a *Artefact) MarkForkedFrom(src ArtefactID) { a.forkedFrom = &src }

// RestoreRemix sets the persisted remix state when rehydrating an artefact.
func (a *Artefact) RestoreRemix(allow bool, forkedFrom *ArtefactID) {
	a.allowRemix = allow
	a.forkedFrom = forkedFrom
}

// CanFork reports whether a caller holding role may copy the artefact's current files.
func (a *Artefact) CanFork(role Role) bool {
	return role.AtLeast(RoleEditor) || (a.allowRemix && role.AtLeast(RoleRead))
}

// DeletedAt is when the artefact was moved to the trash (nil: not trashed).
func (a *Artefact) DeletedAt() *time.Time { return a.deletedAt }

// RestoreDeletedAt sets the persisted trash timestamp when rehydrating an artefact.
func (a *Artefact) RestoreDeletedAt(t *time.Time) { a.deletedAt = t }

func (a *Artefact) UpdateMetadata(title, description string, folderID *FolderID, entryFile string, now time.Time) error {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 {
		return ErrInvalidTitle
	}
	if strings.TrimSpace(entryFile) != "" {
		norm, err := NormalizeFilePath(entryFile)
		if err != nil {
			return err
		}
		a.entryFile = norm
	}
	a.title = title
	a.description = strings.TrimSpace(description)
	a.folderID = folderID
	a.updatedAt = now
	return nil
}

func (a *Artefact) BumpVersion(now time.Time) int {
	a.currentVersion++
	a.updatedAt = now
	return a.currentVersion
}

// UploadsEnabled reports whether signed-in visitors may upload files. Existing files
// stay readable and deletable when it is off.
func (a *Artefact) UploadsEnabled() bool { return a.uploadsEnabled }

func (a *Artefact) SetUploadsEnabled(enabled bool, now time.Time) {
	a.uploadsEnabled = enabled
	a.updatedAt = now
}

func (a *Artefact) RestoreUploadsEnabled(enabled bool) { a.uploadsEnabled = enabled }

func (a *Artefact) FileRules() FileRules { return a.fileRules }

// SetFileRules answers ErrInvalidFileRules for invalid rules.
func (a *Artefact) SetFileRules(r FileRules, now time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	a.fileRules = r
	a.updatedAt = now
	return nil
}

func (a *Artefact) RestoreFileRules(r FileRules) { a.fileRules = r }

// DataQuotaBytes is the artefact data quota shared by its DocumentDB and visitor files:
// db_max_size_bytes when set, defaultBytes otherwise.
func (a *Artefact) DataQuotaBytes(defaultBytes int64) int64 {
	if a.dbMaxSizeBytes > 0 {
		return a.dbMaxSizeBytes
	}
	return defaultBytes
}

// MinDataQuotaBytes is the smallest data quota an owner may set (the DocumentDB minimum).
const MinDataQuotaBytes int64 = 64 << 10

// ValidateDataQuota checks that maxBytes lies within [MinDataQuotaBytes, hardMaxBytes].
func ValidateDataQuota(maxBytes, hardMaxBytes int64) error {
	if maxBytes < MinDataQuotaBytes || (hardMaxBytes > 0 && maxBytes > hardMaxBytes) {
		return ErrInvalidDataQuota
	}
	return nil
}

// SetDataQuotaBytes sets db_max_size_bytes, the data quota of the DocumentDB and the
// visitor files, whether or not the DocumentDB is on. It answers ErrInvalidDataQuota
// outside [MinDataQuotaBytes, hardMaxBytes].
func (a *Artefact) SetDataQuotaBytes(maxBytes, hardMaxBytes int64, now time.Time) error {
	if err := ValidateDataQuota(maxBytes, hardMaxBytes); err != nil {
		return err
	}
	a.dbMaxSizeBytes = maxBytes
	a.updatedAt = now
	return nil
}

func (a *Artefact) EnableDB(maxSizeBytes int64, now time.Time) {
	a.dbEnabled = true
	a.dbMaxSizeBytes = maxSizeBytes
	a.updatedAt = now
}

// ArtefactVersion records an immutable snapshot of files for an artefact.
type ArtefactVersion struct {
	id             VersionID
	artefactID     ArtefactID
	versionNum     int
	message        string
	createdBy      UserID
	totalSizeBytes int64
	fileCount      int
	label          string
	createdAt      time.Time
	pages          []Page
	origin         *Origin
}

func NewArtefactVersion(artefactID ArtefactID, versionNum int, message string, createdBy UserID, files []ArtefactFile, now time.Time) *ArtefactVersion {
	var total int64
	for _, f := range files {
		total += f.SizeBytes
	}
	return &ArtefactVersion{
		id:             VersionID(NewID()),
		artefactID:     artefactID,
		versionNum:     versionNum,
		message:        strings.TrimSpace(message),
		createdBy:      createdBy,
		totalSizeBytes: total,
		fileCount:      len(files),
		createdAt:      now,
	}
}

func ReconstituteArtefactVersion(id VersionID, artefactID ArtefactID, versionNum int, message string, createdBy UserID, totalSizeBytes int64, fileCount int, createdAt time.Time) *ArtefactVersion {
	return &ArtefactVersion{
		id: id, artefactID: artefactID, versionNum: versionNum, message: message,
		createdBy: createdBy, totalSizeBytes: totalSizeBytes, fileCount: fileCount, createdAt: createdAt,
	}
}

func (v *ArtefactVersion) ID() VersionID          { return v.id }
func (v *ArtefactVersion) ArtefactID() ArtefactID { return v.artefactID }
func (v *ArtefactVersion) VersionNum() int        { return v.versionNum }
func (v *ArtefactVersion) Message() string        { return v.message }
func (v *ArtefactVersion) CreatedBy() UserID      { return v.createdBy }
func (v *ArtefactVersion) TotalSizeBytes() int64  { return v.totalSizeBytes }
func (v *ArtefactVersion) FileCount() int         { return v.fileCount }
func (v *ArtefactVersion) CreatedAt() time.Time   { return v.createdAt }
func (v *ArtefactVersion) Label() string          { return v.label }

// Pages is the stored page manifest; nil for a single-page version. Use ResolvePages
// to get the effective pages.
func (v *ArtefactVersion) Pages() []Page { return v.pages }

// WithPages attaches a page manifest. Callers validate it with ValidatePages first.
func (v *ArtefactVersion) WithPages(pages []Page) *ArtefactVersion {
	v.pages = pages
	return v
}

// Origin is where the version came from; nil when unknown or not loaded (only owners and
// editors get it).
func (v *ArtefactVersion) Origin() *Origin { return v.origin }

// WithOrigin attaches the version origin.
func (v *ArtefactVersion) WithOrigin(o *Origin) *ArtefactVersion {
	v.origin = o
	return v
}

// WithLabel sets a stored label without validation: for repositories reconstituting a
// version. Use NormalizeVersionLabel for user input.
func (v *ArtefactVersion) WithLabel(label string) *ArtefactVersion {
	v.label = label
	return v
}

// FileLimits caps per-file and per-version storage sizes.
type FileLimits struct {
	MaxFileSizeBytes    int64
	MaxVersionSizeBytes int64
}

// VersionBytes is the effective per-version size cap (20 MiB when unset).
func (l FileLimits) VersionBytes() int64 {
	if l.MaxVersionSizeBytes <= 0 {
		return 20 << 20
	}
	return l.MaxVersionSizeBytes
}

// ArtefactFile is a validated file inside an artefact version.
type ArtefactFile struct {
	Path      string
	MIMEType  string
	Content   []byte
	SizeBytes int64
	SHA256    string
	// GeneratedFrom is the source path a publish build derived this file from (empty
	// for authored files). Derived files are read-only and rebuilt on every publish.
	GeneratedFrom string
}

var allowedMIMEs = map[string]bool{
	"text/html":                 true,
	"text/css":                  true,
	"text/javascript":           true,
	"application/javascript":    true,
	"application/json":          true,
	"application/manifest+json": true,
	"application/wasm":          true,
	"application/xml":           true,
	"text/xml":                  true,
	"text/csv":                  true,
	"text/markdown":             true,
	"text/plain":                true,
	"text/typescript":           true,
	"text/tsx":                  true,
	"text/jsx":                  true,
	"image/png":                 true,
	"image/jpeg":                true,
	"image/webp":                true,
	"image/avif":                true,
	"image/gif":                 true,
	"image/svg+xml":             true,
	"image/x-icon":              true,
	"font/woff":                 true,
	"font/woff2":                true,
	"font/ttf":                  true,
	"font/otf":                  true,
}

var extMIMEs = map[string]string{
	".html":        "text/html",
	".htm":         "text/html",
	".css":         "text/css",
	".js":          "application/javascript",
	".mjs":         "application/javascript",
	".json":        "application/json",
	".map":         "application/json",
	".webmanifest": "application/manifest+json",
	".wasm":        "application/wasm",
	".xml":         "application/xml",
	".csv":         "text/csv",
	".md":          "text/markdown",
	".txt":         "text/plain",
	".ts":          "text/typescript",
	".tsx":         "text/tsx",
	".jsx":         "text/jsx",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".gif":         "image/gif",
	".svg":         "image/svg+xml",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
}

// NormalizeFilePath validates against path traversal, null bytes, and reserved /_ prefixes.
func NormalizeFilePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") {
		return "", ErrInvalidFilePath
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", ErrInvalidFilePath
		}
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "_") {
		return "", ErrInvalidFilePath
	}
	if len(cleaned) > 255 {
		return "", ErrInvalidFilePath
	}
	return cleaned, nil
}

// ValidateFiles normalizes and validates a complete file bundle against MIME and size policies.
func ValidateFiles(raw []ArtefactFile, limits FileLimits) ([]ArtefactFile, error) {
	if len(raw) == 0 {
		return nil, ErrEmptyFiles
	}
	if limits.MaxFileSizeBytes <= 0 {
		limits.MaxFileSizeBytes = 5 << 20
	}
	limits.MaxVersionSizeBytes = limits.VersionBytes()
	seen := make(map[string]struct{}, len(raw))
	out := make([]ArtefactFile, 0, len(raw))
	var total int64
	for _, f := range raw {
		normPath, err := NormalizeFilePath(f.Path)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[normPath]; dup {
			return nil, ErrInvalidFilePath
		}
		seen[normPath] = struct{}{}

		mimeType := resolveMIME(normPath, f.MIMEType)
		if !allowedMIMEs[mimeType] {
			return nil, ErrUnsupportedMIME
		}

		size := int64(len(f.Content))
		if size > limits.MaxFileSizeBytes {
			return nil, ErrFileTooLarge
		}
		total += size
		if total > limits.MaxVersionSizeBytes {
			return nil, ErrVersionTooLarge
		}

		sum := sha256.Sum256(f.Content)
		out = append(out, ArtefactFile{
			Path:          normPath,
			MIMEType:      mimeType,
			Content:       f.Content,
			SizeBytes:     size,
			SHA256:        hex.EncodeToString(sum[:]),
			GeneratedFrom: f.GeneratedFrom,
		})
	}
	return out, nil
}

func resolveMIME(p, provided string) string {
	if provided != "" {
		mt, _, err := mime.ParseMediaType(provided)
		if err == nil && mt != "" {
			return strings.ToLower(mt)
		}
	}
	ext := strings.ToLower(filepath.Ext(p))
	if mt, ok := extMIMEs[ext]; ok {
		return mt
	}
	return ""
}

// Public access guardrails.
const (
	DefaultPublicContributeTTL = 24 * time.Hour
	MaxPublicContributeTTL     = 30 * 24 * time.Hour
	MaxPublicReadTTL           = 365 * 24 * time.Hour
)

var (
	ErrAnonymousWriteNotConfirmed = Wrap(ErrValidation, "ANONYMOUS_WRITE_NOT_CONFIRMED",
		"public contribute lets ANYONE with the link write to the artefact's DocumentDB without signing in: confirm it explicitly (confirm_anonymous_write)")
	ErrInvalidAccessExpiry = Wrap(ErrValidation, "INVALID_ACCESS_EXPIRY",
		"public access expiry must be in the future, at most 30 days ahead for contribute and 365 days for read")
)

// PublicAccessChange is a requested public/org access change.
type PublicAccessChange struct {
	Public                AccessLevel
	Org                   AccessLevel
	ExpiresAt             *time.Time // optional; contribute defaults to now+24h
	ConfirmAnonymousWrite bool       // required for public contribute
	// GrantRestricted is set for owners outside the groups allowed to grant public links.
	GrantRestricted bool
}

// PublicExposureWarnings explains what anonymous visitors can do with the artefact's
// data right now. Empty when nothing is exposed beyond the published files.
func PublicExposureWarnings(a *Artefact, now time.Time) []string {
	pub := a.PublicAccessAt(now)
	if pub == AccessNone || !a.DBEnabled() {
		return nil
	}
	w := []string{"Anyone with the link can READ the whole DocumentDB of this artefact (every collection and document): do not store personal or confidential data in it while it is public."}
	if pub == AccessContribute {
		w = append(w, "Anyone with the link can WRITE to the DocumentDB without signing in (unattributed, rate-limited): expect spam or vandalism until access expires.")
	}
	return w
}

// FolderSubtree returns root and every folder below it, parents before children.
// Folders whose parent is missing from folders are ignored, and a cycle in the
// parent links never makes it loop.
func FolderSubtree(folders []*Folder, root FolderID) []FolderID {
	children := make(map[FolderID][]FolderID, len(folders))
	for _, f := range folders {
		if p := f.ParentID(); p != nil {
			children[*p] = append(children[*p], f.ID())
		}
	}
	seen := map[FolderID]bool{root: true}
	out := []FolderID{root}
	for i := 0; i < len(out); i++ {
		for _, c := range children[out[i]] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}
