package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExchangeAndMeListThePagesOfTheSessionVersion(t *testing.T) {
	artID := uuid.NewString()
	var asked []int
	var titleAsked []int
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ExchangeTicketFn: func(_ context.Context, raw, aid string) (identityport.ExchangedTokens, error) {
				if raw != "tk" || aid != artID {
					return identityport.ExchangedTokens{}, domain.ErrUnauthorized
				}
				return identityport.ExchangedTokens{
					Session:     identityport.Session{UserID: "u1", ArtefactID: artID, Role: "read", VersionNum: 3},
					CookieToken: "asset", TabToken: "tab",
				}, nil
			},
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if tok != "tab" || aid != artID {
					return identityport.Session{}, domain.ErrUnauthorized
				}
				return identityport.Session{UserID: "u1", ArtefactID: artID, Role: "read"}, nil
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			RecordViewFn: func(context.Context, string) error { return nil },
			GetPagesFn: func(_ context.Context, aid string, v int) ([]artefactport.Page, error) {
				require.Equal(t, artID, aid)
				asked = append(asked, v)
				return []artefactport.Page{{Slug: "main", Title: "Home"}, {Slug: "deck", Title: "Deck", Dir: "pages/deck"}}, nil
			},
			GetTitleFn: func(_ context.Context, aid string, v int) (string, error) {
				require.Equal(t, artID, aid)
				titleAsked = append(titleAsked, v)
				return "Designs", nil
			},
		},
	})
	h := newHandler(t, svc)
	appOrigin := "http://app.localhost:8080"
	type page struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
		Dir   string `json:"dir"`
	}
	want := []page{{Slug: "main", Title: "Home"}, {Slug: "deck", Title: "Deck", Dir: "pages/deck"}}

	rec := do(h, http.MethodPost, appOrigin+"/_r/"+artID+"/_auth/exchange", `{"ticket":"tk"}`, map[string]string{"Origin": appOrigin})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var exch struct {
		Pages []page `json:"pages"`
		Title string `json:"title"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exch))
	assert.Equal(t, want, exch.Pages)
	assert.Equal(t, "Designs", exch.Title)

	rec = do(h, http.MethodGet, appOrigin+"/_r/"+artID+"/_auth/me", "", map[string]string{"Origin": appOrigin, "Authorization": "Bearer tab"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var me struct {
		Pages []page `json:"pages"`
		Title string `json:"title"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
	assert.Equal(t, want, me.Pages)
	assert.Equal(t, "Designs", me.Title)
	assert.Equal(t, []int{3, 0}, asked, "a pinned session lists the pages of its version")
	assert.Equal(t, []int{3, 0}, titleAsked, "a pinned session reports the title of its version")
}
