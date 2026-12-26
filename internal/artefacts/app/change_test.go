package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocumentChangeForRender(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	owner := domain.UserID(domain.NewID())
	withDB := domain.ReconstituteArtefact(domain.NewArtefactID(), owner, nil, "Poll", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	noDB := domain.ReconstituteArtefact(domain.NewArtefactID(), owner, nil, "Page", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	a := app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				switch id {
				case withDB.ID():
					return withDB, nil
				case noDB.ID():
					return noDB, nil
				}
				return nil, domain.ErrArtefactNotFound
			},
		},
		DocDB: &docdbporttest.MockDocDB{
			GetRulesFn: func(context.Context, domain.ArtefactID) (docdbport.Rules, error) {
				return docdbport.Rules{Collections: map[string]string{"answers": "read_own"}}, nil
			},
			GetDocumentFn: func(_ context.Context, _ domain.ArtefactID, _ string, id string, caller docdbport.Caller) (docdbport.Document, error) {
				assert.True(t, caller.Privileged, "the feed loads the document once, unfiltered")
				if id == "gone" {
					return docdbport.Document{}, domain.ErrDocumentNotFound
				}
				return docdbport.Document{ID: id, Data: json.RawMessage(`{}`), CreatedBy: "u1", Version: 2}, nil
			},
		},
		Now: func() time.Time { return now },
	})
	ctx := context.Background()

	ch, err := a.DocumentChangeForRender(ctx, withDB.ID(), "answers", "x", true)
	require.NoError(t, err)
	assert.True(t, ch.ReadOwn)
	require.NotNil(t, ch.Document)
	assert.Equal(t, "u1", ch.Document.CreatedBy)

	ch, err = a.DocumentChangeForRender(ctx, withDB.ID(), "votes", "x", false)
	require.NoError(t, err)
	assert.False(t, ch.ReadOwn)
	assert.Nil(t, ch.Document)

	ch, err = a.DocumentChangeForRender(ctx, withDB.ID(), "votes", "gone", true)
	require.NoError(t, err)
	assert.Nil(t, ch.Document)

	_, err = a.DocumentChangeForRender(ctx, noDB.ID(), "votes", "x", true)
	assert.ErrorIs(t, err, domain.ErrDocDBNotEnabled)
	_, err = a.DocumentChangeForRender(ctx, domain.NewArtefactID(), "votes", "x", true)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
}
