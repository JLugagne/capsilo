package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exportFixture struct {
	art      *domain.Artefact
	owner    *domain.Actor
	reader   *domain.Actor
	stranger *domain.Actor
	admin    *domain.Actor
	files    map[string][]byte
	pages    []domain.Page
	recorded []domain.Event
	app      *app.App
}

func newExportFixture(t *testing.T, kind domain.ArtefactKind) *exportFixture {
	t.Helper()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	fx := &exportFixture{files: map[string][]byte{}}
	fx.owner = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Olivia"}
	fx.reader = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Rita"}
	fx.stranger = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Stan"}
	fx.admin = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Ada", Groups: []string{"admins"}}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Q4 Review", "", "index.html", 2, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	require.NoError(t, fx.art.SetKind(kind))
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.reader.UserID), "rita@corp.io", domain.RoleRead, fx.owner.UserID, now, now),
	}
	versions := map[int]*domain.ArtefactVersion{
		1: domain.ReconstituteArtefactVersion(domain.VersionID("v1-"+domain.NewID()), fx.art.ID(), 1, "init", fx.owner.UserID, 4, 1, now),
		2: domain.ReconstituteArtefactVersion(domain.VersionID("v2-"+domain.NewID()), fx.art.ID(), 2, "next", fx.owner.UserID, 4, 1, now),
	}
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				if id == fx.art.ID() {
					return fx.art, nil
				}
				return nil, domain.ErrArtefactNotFound
			},
			FindVersionFn: func(_ context.Context, _ domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
				if v, ok := versions[n]; ok {
					return v.WithPages(fx.pages), nil
				}
				return nil, domain.ErrVersionNotFound
			},
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Files: &filestoretest.MockFileStore{
			GetVersionFileFn: func(_ context.Context, v domain.VersionID, p string) (domain.ArtefactFile, error) {
				require.Equal(t, versions[2].ID(), v, "exports read the requested version")
				if c, ok := fx.files[p]; ok {
					return domain.ArtefactFile{Path: p, Content: c}, nil
				}
				return domain.ArtefactFile{}, domain.ErrFileNotFound
			},
		},
		Events: &eventrepotest.MockEventRepository{
			RecordFn: func(_ context.Context, ev domain.Event) error {
				fx.recorded = append(fx.recorded, ev)
				return nil
			},
		},
		Now: func() time.Time { return now },
	})
	return fx
}

func TestRecordExportPermissionMatrix(t *testing.T) {
	ctx := context.Background()
	fx := newExportFixture(t, domain.KindCode)
	in := artefactuc.ExportInput{Format: "pdf"}

	_, err := fx.app.RecordExport(ctx, nil, fx.art.ID(), in)
	assert.ErrorIs(t, err, domain.ErrActorRequired, "anonymous callers are refused")
	_, err = fx.app.RecordExport(ctx, fx.stranger, fx.art.ID(), in)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "no access answers not found, never forbidden")
	_, err = fx.app.RecordExport(ctx, fx.admin, fx.art.ID(), in)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "administrators get no content bypass")
	_, err = fx.app.RecordExport(ctx, fx.reader, domain.NewArtefactID(), in)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Empty(t, fx.recorded, "refused exports are not recorded")

	for _, actor := range []*domain.Actor{fx.reader, fx.owner} {
		rec, err := fx.app.RecordExport(ctx, actor, fx.art.ID(), in)
		require.NoError(t, err)
		assert.Equal(t, artefactuc.ExportRecord{Format: domain.ExportPDF, Page: domain.DefaultPageSlug, Version: 2, FileName: "Q4 Review.pdf"}, rec)
	}
	require.Len(t, fx.recorded, 2)
	ev := fx.recorded[0]
	assert.Equal(t, domain.EventExportPDF, ev.Action)
	assert.Equal(t, fx.reader.UserID, ev.ActorID)
	assert.Equal(t, map[string]string{"page": "main", "version": "2", "mode": "browser"}, ev.Details)
}

func TestRecordExportOpenPublicLinkGrantsSignedInReaders(t *testing.T) {
	ctx := context.Background()
	fx := newExportFixture(t, domain.KindCode)
	require.NoError(t, fx.art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessNone}, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)))
	_, err := fx.app.RecordExport(ctx, fx.stranger, fx.art.ID(), artefactuc.ExportInput{Format: "pdf"})
	require.NoError(t, err)

	fx.art.RestorePublicPassword(true)
	_, err = fx.app.RecordExport(ctx, fx.stranger, fx.art.ID(), artefactuc.ExportInput{Format: "pdf"})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "a password-protected link grants nothing through the API")
}

func TestRecordExportValidatesFormatVersionAndPage(t *testing.T) {
	ctx := context.Background()
	fx := newExportFixture(t, domain.KindCode)
	intro, err := domain.NewPage("intro", "Intro", domain.KindDocument, "", "")
	require.NoError(t, err)
	fx.pages = []domain.Page{{Slug: domain.DefaultPageSlug, Title: "Main"}, intro}

	_, err = fx.app.RecordExport(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{Format: "docx"})
	assert.ErrorIs(t, err, domain.ErrInvalidExportFormat)
	_, err = fx.app.RecordExport(ctx, fx.stranger, fx.art.ID(), artefactuc.ExportInput{Format: "docx"})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "access is checked before the input")
	_, err = fx.app.RecordExport(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{Format: "pdf", Version: 9})
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
	_, err = fx.app.RecordExport(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{Format: "pdf", Version: -1})
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
	_, err = fx.app.RecordExport(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{Format: "pdf", Page: "missing"})
	assert.ErrorIs(t, err, domain.ErrPageNotFound)

	rec, err := fx.app.RecordExport(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{Format: "pptx", Page: "intro", Version: 1})
	require.NoError(t, err)
	assert.Equal(t, artefactuc.ExportRecord{Format: domain.ExportPPTX, Page: "intro", Version: 1, FileName: "Q4 Review - Intro.pptx"}, rec)
	require.Len(t, fx.recorded, 1)
	assert.Equal(t, domain.EventExportPPTX, fx.recorded[0].Action)
}

func TestExportPresentationBuildsAnEditableDeck(t *testing.T) {
	ctx := context.Background()
	fx := newExportFixture(t, domain.KindPresentation)
	fx.files["slides.json"] = []byte(`{"theme":"light","slides":[
		{"layout":"title","title":"Q4 <Review> & more","subtitle":"東京"},
		{"layout":"content","title":"Agenda","bodyHtml":"<ul><li>One</li><li><strong>Two</strong></li></ul><script>alert(1)</script>","notes":"Say hello"}
	]}`)

	file, err := fx.app.ExportPresentation(ctx, fx.reader, fx.art.ID(), artefactuc.ExportInput{})
	require.NoError(t, err)
	assert.Equal(t, "Q4 Review.pptx", file.FileName)
	assert.Equal(t, domain.ExportPPTX, file.Format)
	require.True(t, bytes.HasPrefix(file.Content, []byte("PK")))

	zr, err := zip.NewReader(bytes.NewReader(file.Content), int64(len(file.Content)))
	require.NoError(t, err)
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		b, err := io.ReadAll(rc)
		require.NoError(t, err)
		parts[f.Name] = string(b)
	}
	assert.Contains(t, parts["ppt/slides/slide1.xml"], "Q4 &lt;Review&gt; &amp; more")
	assert.Contains(t, parts["ppt/slides/slide1.xml"], "東京")
	assert.Contains(t, parts["ppt/slides/slide1.xml"], `val="FFFFFF"`, "the deck theme is kept")
	assert.Contains(t, parts["ppt/slides/slide2.xml"], "<a:t>Two</a:t>")
	assert.NotContains(t, parts["ppt/slides/slide2.xml"], "alert")
	assert.Contains(t, parts["ppt/notesSlides/notesSlide2.xml"], "Say hello")
	assert.NotContains(t, parts, "ppt/slides/slide3.xml")

	require.Len(t, fx.recorded, 1)
	assert.Equal(t, domain.EventExportPPTX, fx.recorded[0].Action)
	assert.Equal(t, "editable", fx.recorded[0].Details["mode"])
}

func TestExportPresentationRefusesWhatIsNotASlidesDeck(t *testing.T) {
	ctx := context.Background()

	code := newExportFixture(t, domain.KindCode)
	code.files["slides.json"] = []byte(`{"slides":[{"title":"x"}]}`)
	_, err := code.app.ExportPresentation(ctx, code.reader, code.art.ID(), artefactuc.ExportInput{})
	assert.ErrorIs(t, err, domain.ErrPPTXUnavailable, "only presentation pages have an editable deck")

	missing := newExportFixture(t, domain.KindPresentation)
	_, err = missing.app.ExportPresentation(ctx, missing.reader, missing.art.ID(), artefactuc.ExportInput{})
	assert.ErrorIs(t, err, domain.ErrPPTXUnavailable, "a presentation without slides.json is an HTML deck")

	_, err = missing.app.ExportPresentation(ctx, missing.stranger, missing.art.ID(), artefactuc.ExportInput{})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = missing.app.ExportPresentation(ctx, nil, missing.art.ID(), artefactuc.ExportInput{})
	assert.ErrorIs(t, err, domain.ErrActorRequired)
	assert.Empty(t, code.recorded)
	assert.Empty(t, missing.recorded)
}

func TestExportPresentationReadsThePageDirectory(t *testing.T) {
	ctx := context.Background()
	fx := newExportFixture(t, domain.KindCode)
	deck, err := domain.NewPage("deck", "Launch deck", domain.KindPresentation, "", "")
	require.NoError(t, err)
	fx.pages = []domain.Page{{Slug: domain.DefaultPageSlug, Title: "Main"}, deck}
	fx.files["pages/deck/slides.json"] = []byte(`{"slides":[{"title":"From the page"}]}`)

	file, err := fx.app.ExportPresentation(ctx, fx.owner, fx.art.ID(), artefactuc.ExportInput{Page: "deck"})
	require.NoError(t, err)
	assert.Equal(t, "Q4 Review - Launch deck.pptx", file.FileName)
	assert.Equal(t, "deck", file.Page)
	assert.True(t, strings.HasPrefix(string(file.Content), "PK"))

	_, err = fx.app.ExportPresentation(ctx, fx.owner, fx.art.ID(), artefactuc.ExportInput{})
	assert.ErrorIs(t, err, domain.ErrPPTXUnavailable, "the code root page is not a deck")
}
