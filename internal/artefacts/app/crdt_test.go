package app_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/crdtrepo/crdtrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCRDTForRender(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), domain.UserID(domain.NewID()), nil, "Board", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	appended := 0
	a := app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				if id == art.ID() {
					return art, nil
				}
				return nil, domain.ErrArtefactNotFound
			},
		},
		CRDT: &crdtrepotest.MockCRDTRepository{
			AppendFn: func(_ context.Context, _ domain.ArtefactID, _ string, _ []byte) (domain.CRDTState, error) {
				appended++
				return domain.CRDTState{HeadSeq: 7, LogCount: domain.CRDTCompactAfterCount}, nil
			},
			LoadFn: func(_ context.Context, _ domain.ArtefactID, _ string, since int64) (domain.CRDTState, error) {
				assert.Zero(t, since, "a negative position is clamped")
				return domain.CRDTState{HeadSeq: 7}, nil
			},
		},
		Now: func() time.Time { return now },
	})
	ctx := context.Background()
	reader := artefactuc.RenderCaller{Role: domain.RoleRead}
	writer := artefactuc.RenderCaller{Role: domain.RoleContribute, Principal: "anon:x"}

	_, err := a.AppendCRDTForRender(ctx, art.ID(), reader, "board", []byte{1})
	require.ErrorIs(t, err, domain.ErrForbidden)
	require.ErrorIs(t, a.CompactCRDTForRender(ctx, art.ID(), reader, "board", []byte{1}, 1), domain.ErrForbidden)

	_, err = a.AppendCRDTForRender(ctx, art.ID(), writer, "../board", []byte{1})
	require.ErrorIs(t, err, domain.ErrInvalidCRDTDoc)
	_, err = a.AppendCRDTForRender(ctx, art.ID(), writer, "board", bytes.Repeat([]byte{1}, domain.MaxCRDTUpdateBytes+1))
	require.ErrorIs(t, err, domain.ErrCRDTTooLarge)
	_, err = a.AppendCRDTForRender(ctx, art.ID(), writer, "board", nil)
	require.ErrorIs(t, err, domain.ErrCRDTTooLarge)
	_, err = a.AppendCRDTForRender(ctx, domain.NewArtefactID(), writer, "board", []byte{1})
	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.Zero(t, appended)

	res, err := a.AppendCRDTForRender(ctx, art.ID(), writer, "board", []byte{1})
	require.NoError(t, err)
	assert.Equal(t, domain.CRDTAppend{Seq: 7, Compact: true}, res)

	st, err := a.LoadCRDTForRender(ctx, art.ID(), "board", -5)
	require.NoError(t, err)
	assert.Equal(t, int64(7), st.HeadSeq)

	require.ErrorIs(t, a.CompactCRDTForRender(ctx, art.ID(), writer, "board", bytes.Repeat([]byte{1}, domain.MaxCRDTSnapshotBytes+1), 1), domain.ErrCRDTTooLarge)
}
