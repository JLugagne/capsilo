package domain

// SchemaUsage is the size of one DocumentDB against its quota, without its artefact id.
type SchemaUsage struct {
	UsedBytes int64
	MaxBytes  int64
}

// InstanceStats aggregates every DocumentDB for administrators. Buckets count databases
// by quota usage: below 50 %, 50 to 80 %, 80 to 95 % and 95 % or more.
type InstanceStats struct {
	Databases       int64
	UsedBytes       int64
	QuotaBytes      int64
	UsageBuckets    [4]int64
	MaxUsagePercent float64
}

// NewInstanceStats folds per-database usage into instance aggregates.
func NewInstanceStats(usage []SchemaUsage) InstanceStats {
	var s InstanceStats
	for _, u := range usage {
		s.Databases++
		s.UsedBytes += u.UsedBytes
		s.QuotaBytes += u.MaxBytes
		pct := 0.0
		if u.MaxBytes > 0 {
			pct = float64(u.UsedBytes) * 100 / float64(u.MaxBytes)
		}
		s.MaxUsagePercent = max(s.MaxUsagePercent, pct)
		switch {
		case pct >= 95:
			s.UsageBuckets[3]++
		case pct >= 80:
			s.UsageBuckets[2]++
		case pct >= 50:
			s.UsageBuckets[1]++
		default:
			s.UsageBuckets[0]++
		}
	}
	return s
}
