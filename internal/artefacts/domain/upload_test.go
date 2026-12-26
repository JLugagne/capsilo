package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

func TestNewCreateUploadGrantValidatesSpec(t *testing.T) {
	now := time.Now()
	uid := domain.UserID(domain.NewID())
	g, err := domain.NewCreateUploadGrant("h", uid, domain.UploadCreateSpec{Title: "Board"}, "", now)
	if err != nil {
		t.Fatalf("valid spec: %v", err)
	}
	if g.CreateSpec() == nil || g.CreateSpec().Kind != domain.KindCode || g.ArtefactID() != "" || g.Mode() != domain.UploadModeReplace {
		t.Fatalf("unexpected grant: %+v", g)
	}
	if _, err := domain.NewCreateUploadGrant("h", uid, domain.UploadCreateSpec{Title: ""}, "", now); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("empty title must be rejected, got %v", err)
	}
	if _, err := domain.NewCreateUploadGrant("h", uid, domain.UploadCreateSpec{Title: "x", Kind: "spreadsheet"}, "", now); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("bad kind must be rejected, got %v", err)
	}
	b, err := domain.NewUploadGrant("h", domain.NewArtefactID(), uid, "", "", now)
	if err != nil || b.CreateSpec() != nil {
		t.Fatalf("bound grant must have no create spec: %v", err)
	}
}
