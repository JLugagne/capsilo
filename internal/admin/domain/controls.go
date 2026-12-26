package domain

// PublicAccessPolicy is the instance policy on public links: Mode is "all",
// "read_only" or "off"; Groups are the SSO groups allowed to create or raise public
// links (empty: everyone).
type PublicAccessPolicy struct {
	Mode   string
	Groups []string
}

// PublicAccessImpact counts the public links a mode would cut or cap: aggregates only.
type PublicAccessImpact struct {
	Cut    int64
	Capped int64
}

// UserQuota is what administrators see of a user: identity and storage figures, never
// artefact ids, titles or content (an explicit exception to the aggregates-only rule,
// approved by the product owner). QuotaBytes is the effective quota (0: unlimited);
// Override is the per-user limit (nil: the default applies; 0: unlimited).
type UserQuota struct {
	ID          string
	Email       string
	DisplayName string
	UsageBytes  int64
	QuotaBytes  int64
	Override    *int64
}

// UserQuotaPage is one page of users; NextCursor is empty on the last page.
// DefaultQuotaBytes is the instance default (0: unlimited).
type UserQuotaPage struct {
	Items             []UserQuota
	NextCursor        string
	DefaultQuotaBytes int64
}

// DirectoryUser is a user as the identity directory returns it to administrators.
type DirectoryUser struct {
	ID          string
	Email       string
	DisplayName string
}

// StorageFigures are one user's usage and quota as the artefacts context reports them.
type StorageFigures struct {
	UsageBytes int64
	QuotaBytes int64
	Override   *int64
}

var (
	ErrUserNotFound = Wrap(ErrNotFound, "USER_NOT_FOUND", "user not found")
	ErrInvalidQuota = Wrap(ErrValidation, "INVALID_QUOTA", "max_bytes must be zero (unlimited) or a positive number of bytes")
)
