package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

func newArt(t *testing.T, now time.Time) *domain.Artefact {
	t.Helper()
	a, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "t", "", "index.html", true, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestPublicContributeRequiresConfirmationAndExpiresIn24hByDefault(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := newArt(t, now)

	err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, Org: domain.AccessNone}, now)
	if !errors.Is(err, domain.ErrAnonymousWriteNotConfirmed) || !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("unconfirmed anonymous write must be refused, got %v", err)
	}
	if a.PublicAccess() != domain.AccessNone {
		t.Fatal("refused change must not apply")
	}

	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now); err != nil {
		t.Fatal(err)
	}
	exp := a.PublicAccessExpiresAt()
	if exp == nil || !exp.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("default expiry must be 24h, got %v", exp)
	}
	if a.PublicAccessAt(now.Add(23*time.Hour)) != domain.AccessContribute {
		t.Fatal("active before expiry")
	}
	if a.PublicAccessAt(now.Add(24*time.Hour)) != domain.AccessNone {
		t.Fatal("public access must lapse to none at expiry")
	}
}

func TestPublicAccessExpiryBounds(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := newArt(t, now)
	past := now.Add(-time.Minute)
	tooFar := now.Add(31 * 24 * time.Hour)
	week := now.Add(7 * 24 * time.Hour)

	for _, exp := range []*time.Time{&past, &tooFar} {
		err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true, ExpiresAt: exp}, now)
		if !errors.Is(err, domain.ErrInvalidAccessExpiry) {
			t.Fatalf("expiry %v must be refused, got %v", exp, err)
		}
	}
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true, ExpiresAt: &week}, now); err != nil {
		t.Fatal(err)
	}
	if !a.PublicAccessExpiresAt().Equal(week) {
		t.Fatal("explicit expiry kept")
	}

	// read: no expiry unless asked; an explicit one is honoured.
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now); err != nil {
		t.Fatal(err)
	}
	if a.PublicAccessExpiresAt() != nil || a.PublicAccessAt(now.Add(400*24*time.Hour)) != domain.AccessRead {
		t.Fatal("public read has no default expiry")
	}
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, ExpiresAt: &week}, now); err != nil {
		t.Fatal(err)
	}
	if a.PublicAccessAt(week) != domain.AccessNone {
		t.Fatal("explicit read expiry honoured")
	}

	// none clears the expiry.
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone}, now); err != nil {
		t.Fatal(err)
	}
	if a.PublicAccessExpiresAt() != nil {
		t.Fatal("none clears expiry")
	}
}

func TestExpiredPublicAccessGrantsNothing(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := newArt(t, now)
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now); err != nil {
		t.Fatal(err)
	}
	if r := domain.EffectiveRoleAt(nil, a, nil, now.Add(time.Hour)); r != domain.RoleContribute {
		t.Fatalf("anonymous role before expiry = %v", r)
	}
	if _, err := domain.AuthorizeAt(nil, a, nil, domain.RoleRead, now.Add(25*time.Hour)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("after expiry anonymous visitors get 404, got %v", err)
	}
}

func TestPublicExposureWarnings(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := newArt(t, now) // db_enabled = true
	if w := domain.PublicExposureWarnings(a, now); len(w) != 0 {
		t.Fatalf("private artefact: no warnings, got %v", w)
	}
	_ = a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now)
	if w := domain.PublicExposureWarnings(a, now); len(w) != 1 {
		t.Fatalf("public read + DocumentDB: 1 warning, got %v", w)
	}
	_ = a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now)
	if w := domain.PublicExposureWarnings(a, now); len(w) != 2 {
		t.Fatalf("public contribute + DocumentDB: 2 warnings, got %v", w)
	}
}

// Changing only the org access must neither re-require the anonymous-write confirmation
// nor silently extend the public expiry.
func TestUnchangedPublicAccessKeepsItsExpiry(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := newArt(t, now)
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now); err != nil {
		t.Fatal(err)
	}
	later := now.Add(10 * time.Hour)
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, Org: domain.AccessRead}, later); err != nil {
		t.Fatalf("unchanged public contribute needs no new confirmation: %v", err)
	}
	if !a.PublicAccessExpiresAt().Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("expiry must be kept, got %v", a.PublicAccessExpiresAt())
	}

	// Once expired, enabling contribute again is a new grant: confirmation required.
	expired := now.Add(25 * time.Hour)
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute}, expired); !errors.Is(err, domain.ErrAnonymousWriteNotConfirmed) {
		t.Fatalf("expired grant must be re-confirmed, got %v", err)
	}

	// read with an expiry keeps it when only org changes.
	week := now.Add(7 * 24 * time.Hour)
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, ExpiresAt: &week}, now); err != nil {
		t.Fatal(err)
	}
	if err := a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessContribute}, later); err != nil {
		t.Fatal(err)
	}
	if !a.PublicAccessExpiresAt().Equal(week) {
		t.Fatal("read expiry kept when unchanged")
	}
}
