package domain

var (
	// ErrStorageQuotaExceeded refuses a control-plane write that would push the artefact
	// owner's storage usage above their quota. It is a conflict (HTTP 409), unlike the
	// per-artefact DocumentDB and shared document quotas.
	ErrStorageQuotaExceeded = Wrap(ErrConflict, "QUOTA_EXCEEDED",
		"storage quota exceeded: delete artefacts or old versions, empty the trash, or ask an administrator for more space")
	ErrInvalidUserQuota = Wrap(ErrValidation, "INVALID_QUOTA", "max_bytes must be zero (unlimited) or a positive number of bytes")
)

// StorageUsage is the storage a user's artefacts take, in bytes. Files counts every
// distinct blob referenced by any version of any artefact they own, trashed ones
// included, so identical content is counted once. DocDB is the current on-disk size of
// their DocumentDBs. VisitorFiles is the size of the files visitors uploaded to them.
// Add a term here, in Total and in the usage query when another kind of storage starts
// counting.
type StorageUsage struct {
	Files        int64
	DocDB        int64
	VisitorFiles int64
}

func (u StorageUsage) Total() int64 { return u.Files + u.DocDB + u.VisitorFiles }

// UserStorage is a user's usage against their effective quota (0: unlimited). Override
// is the administrator's per-user limit (nil: the instance default applies; 0:
// unlimited).
type UserStorage struct {
	Usage    StorageUsage
	Quota    int64
	Override *int64
}

// EffectiveQuota is the per-user override when set, otherwise the instance default.
// Zero means unlimited.
func EffectiveQuota(defaultBytes int64, override *int64) int64 {
	if override != nil {
		return max(*override, 0)
	}
	return max(defaultBytes, 0)
}

// ValidateUserQuota answers ErrInvalidUserQuota for a negative limit.
func ValidateUserQuota(maxBytes int64) error {
	if maxBytes < 0 {
		return ErrInvalidUserQuota
	}
	return nil
}

// Exceeds reports whether used bytes go over quota (0: unlimited).
func Exceeds(quota, used int64) bool {
	return quota > 0 && used > quota
}
