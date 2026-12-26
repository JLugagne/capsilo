// Package v1 holds the public JSON types of the admin API (/api/v1/admin/*). They carry
// aggregates and instance settings only, never artefact titles, ids or content.
package v1

type Stats struct {
	GeneratedAt string        `json:"generated_at"`
	Users       UserStats     `json:"users"`
	Artefacts   ArtefactStats `json:"artefacts"`
	Exposure    ExposureStats `json:"exposure"`
	DocDB       DocDBStats    `json:"docdb"`
	Realtime    RealtimeStats `json:"realtime"`
	Events      EventStats    `json:"events"`
}

// EventStats counts events per action over the last WindowDays days: action names and
// numbers only, never ids, titles, actors or details.
type EventStats struct {
	WindowDays int              `json:"window_days"`
	Artefacts  map[string]int64 `json:"artefacts"`
	Security   map[string]int64 `json:"security"`
}

type UserStats struct {
	Total int64 `json:"total"`
	// Active30d counts users who signed in, opened a session or used a token in the
	// last 30 days.
	Active30d int64 `json:"active_30d"`
}

type ArtefactStats struct {
	Total     int64            `json:"total"`
	Trashed   int64            `json:"trashed"`
	ByKind    map[string]int64 `json:"by_kind"`
	DBEnabled int64            `json:"db_enabled"`
	Versions  int64            `json:"versions"`
	// LogicalBytes sums every version; StoredBytes is what the deduplicated blob store
	// actually holds.
	LogicalBytes  int64 `json:"logical_bytes"`
	StoredBlobs   int64 `json:"stored_blobs"`
	StoredBytes   int64 `json:"stored_bytes"`
	Shares        int64 `json:"shares"`
	Comments      int64 `json:"comments"`
	Webhooks      int64 `json:"webhooks"`
	Notifications int64 `json:"notifications"`
	// VisitorFiles and VisitorFileBytes count the files visitors uploaded to artefacts.
	VisitorFiles     int64 `json:"visitor_files"`
	VisitorFileBytes int64 `json:"visitor_file_bytes"`
}

type ExposureStats struct {
	PublicRead  int64 `json:"public_read"`
	PublicWrite int64 `json:"public_write"`
	Org         int64 `json:"org"`
}

// DocDBStats.UsageBuckets counts databases below 50 %, 50-80 %, 80-95 % and from 95 % of
// their quota.
type DocDBStats struct {
	Databases       int64    `json:"databases"`
	UsedBytes       int64    `json:"used_bytes"`
	QuotaBytes      int64    `json:"quota_bytes"`
	UsageBuckets    [4]int64 `json:"usage_buckets"`
	MaxUsagePercent float64  `json:"max_usage_percent"`
}

type RealtimeStats struct {
	CRDTDocs  int64 `json:"crdt_docs"`
	CRDTBytes int64 `json:"crdt_bytes"`
}

type Setting struct {
	Section string `json:"section"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	Env     string `json:"env"`
}

type Settings struct {
	Version  string    `json:"version"`
	Settings []Setting `json:"settings"`
}

type AuditEntry struct {
	ID        string            `json:"id"`
	ActorID   string            `json:"actor_id"`
	ActorName string            `json:"actor_name"`
	Action    string            `json:"action"`
	Target    string            `json:"target"`
	Details   map[string]string `json:"details"`
	CreatedAt string            `json:"created_at"`
}

type AuditLog struct {
	Items []AuditEntry `json:"items"`
}

// Template is a catalogue entry: metadata and file paths, never file content.
// CreatedAt is empty for built-in templates; UpdatedAt is the last replacement of the
// files, empty when never replaced. Scope is "builtin", "admin", "org" or "group"; group
// templates carry only key, scope, group_name, enabled, size_bytes, created_at and
// updated_at (administrators are not a content role).
type Template struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Badge       string   `json:"badge,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Kind        string   `json:"kind"`
	EntryFile   string   `json:"entry_file"`
	DBEnabled   bool     `json:"db_enabled"`
	Order       int      `json:"order"`
	Builtin     bool     `json:"builtin"`
	Enabled     bool     `json:"enabled"`
	Files       []string `json:"files"`
	SizeBytes   int64    `json:"size_bytes"`
	CreatedAt   string   `json:"created_at,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
	Scope       string   `json:"scope"`
	GroupName   string   `json:"group_name,omitempty"`
}

type TemplateList struct {
	Items []Template `json:"items"`
}

// CreateTemplateRequest needs exactly one source: Archive (a base64 zip bundle) or
// ArtefactID (an artefact the caller can edit; its kind, entry file and database
// default then replace Kind, EntryFile and DBEnabled).
type CreateTemplateRequest struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Badge       string `json:"badge,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Kind        string `json:"kind,omitempty"`
	EntryFile   string `json:"entry_file,omitempty"`
	DBEnabled   bool   `json:"db_enabled,omitempty"`
	Order       int    `json:"order,omitempty"`
	Archive     []byte `json:"archive,omitempty"`
	ArtefactID  string `json:"artefact_id,omitempty"`
}

// ReplaceTemplateFilesRequest needs exactly one source: Archive (a base64 zip bundle)
// or ArtefactID (an artefact the caller can edit; its kind, entry file and database
// default then replace the template's).
type ReplaceTemplateFilesRequest struct {
	Archive    []byte `json:"archive,omitempty"`
	ArtefactID string `json:"artefact_id,omitempty"`
}

type UpdateTemplateRequest struct {
	Enabled bool `json:"enabled"`
}

// PublicAccessPolicy is the instance policy on public links (GET/PUT
// /api/v1/admin/public-access). Mode is "all", "read_only" or "off"; Groups are the SSO
// groups allowed to create or raise public links (empty: everyone).
type PublicAccessPolicy struct {
	Mode   string   `json:"mode"`
	Groups []string `json:"groups"`
}

// PublicAccessImpact is GET /api/v1/admin/public-access/impact?mode=: how many live public
// links (non-trashed, not expired, on the levels owners configured) the mode would cut
// to no access or cap to read. Counts only.
type PublicAccessImpact struct {
	Cut    int64 `json:"cut"`
	Capped int64 `json:"capped"`
}

// UserQuota is one user as administrators see it: identity and storage figures only,
// never artefact ids, titles or content. QuotaBytes is the effective quota (0:
// unlimited); Override is the per-user limit (null: the default applies; 0: unlimited).
type UserQuota struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	UsageBytes  int64  `json:"usage_bytes"`
	QuotaBytes  int64  `json:"quota_bytes"`
	Override    *int64 `json:"override"`
}

// UserQuotaList is one page of GET /api/v1/admin/users; NextCursor is empty on the last
// page.
type UserQuotaList struct {
	Items             []UserQuota `json:"items"`
	NextCursor        string      `json:"next_cursor"`
	DefaultQuotaBytes int64       `json:"default_quota_bytes"`
}

// SetUserQuotaRequest is the body of PUT /api/v1/admin/users/{id}/quota (0: unlimited).
type SetUserQuotaRequest struct {
	MaxBytes *int64 `json:"max_bytes"`
}
