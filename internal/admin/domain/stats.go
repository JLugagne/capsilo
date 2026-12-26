package domain

import "time"

// ActiveWindow is how far back a user counts as active.
const ActiveWindow = 30 * 24 * time.Hour

// EventWindow is the period the per-action event counts cover.
const EventWindow = 30 * 24 * time.Hour

type UserStats struct {
	Total  int64
	Active int64
}

type ArtefactStats struct {
	Total            int64
	Trashed          int64
	ByKind           map[string]int64
	DBEnabled        int64
	Versions         int64
	LogicalBytes     int64
	StoredBlobs      int64
	StoredBytes      int64
	Shares           int64
	Comments         int64
	Webhooks         int64
	Notifications    int64
	VisitorFiles     int64
	VisitorFileBytes int64
}

// ExposureStats count live artefacts reachable beyond their shares (expired public
// access excluded).
type ExposureStats struct {
	PublicRead  int64
	PublicWrite int64
	Org         int64
}

// DocDBStats buckets databases by quota usage: <50 %, 50-80 %, 80-95 %, >=95 %.
type DocDBStats struct {
	Databases       int64
	UsedBytes       int64
	QuotaBytes      int64
	UsageBuckets    [4]int64
	MaxUsagePercent float64
}

type RealtimeStats struct {
	CRDTDocs  int64
	CRDTBytes int64
}

// EventStats count artefact and user security events per action over EventWindow:
// action names and numbers only, never ids, titles, actors or details.
type EventStats struct {
	Window    time.Duration
	Artefacts map[string]int64
	Security  map[string]int64
}

// Stats is the admin dashboard: instance-wide aggregates only, never an artefact id,
// title or any content.
type Stats struct {
	GeneratedAt time.Time
	Users       UserStats
	Artefacts   ArtefactStats
	Exposure    ExposureStats
	DocDB       DocDBStats
	Realtime    RealtimeStats
	Events      EventStats
}

// ArtefactAggregates bundles the artefacts context figures for one snapshot.
type ArtefactAggregates struct {
	Artefacts ArtefactStats
	Exposure  ExposureStats
	Realtime  RealtimeStats
	// Events counts artefact events per action over EventWindow.
	Events map[string]int64
}

// Setting is one non-secret effective configuration value.
type Setting struct {
	Section string
	Key     string
	Value   string
	Env     string
}
