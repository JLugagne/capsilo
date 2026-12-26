package domain

// InstanceStats are instance-wide aggregates served to administrators. They carry
// counts and byte sizes only, never artefact ids, titles or content.
type InstanceStats struct {
	Artefacts    int64
	Trashed      int64
	ByKind       map[ArtefactKind]int64
	DBEnabled    int64
	Versions     int64
	LogicalBytes int64
	StoredBlobs  int64
	StoredBytes  int64
	Shares       int64
	Comments     int64
	PublicRead   int64
	PublicWrite  int64
	OrgAccess    int64
	CRDTDocs     int64
	CRDTBytes    int64
	VisitorFiles int64
	// VisitorFileBytes sums the visitor files of every artefact, trashed ones included.
	VisitorFileBytes int64
	Webhooks         int64
	Notifications    int64
	// EventCounts counts event log entries per action over domain.EventStatsWindow.
	EventCounts map[EventAction]int64
}
