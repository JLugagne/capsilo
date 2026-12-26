package http

import (
	"net/http"
	"strconv"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	"github.com/gorilla/mux"
)

func toPublicPolicy(p domain.PublicAccessPolicy) v1.PublicAccessPolicy {
	groups := p.Groups
	if groups == nil {
		groups = []string{}
	}
	return v1.PublicAccessPolicy{Mode: p.Mode, Groups: groups}
}

func toPublicUserQuota(u domain.UserQuota) v1.UserQuota {
	return v1.UserQuota{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName,
		UsageBytes: u.UsageBytes, QuotaBytes: u.QuotaBytes, Override: u.Override,
	}
}

func (s svc) getPublicAccess(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	p, err := s.app.GetPublicAccessPolicy(r.Context(), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toPublicPolicy(p))
}

func (s svc) setPublicAccess(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.PublicAccessPolicy
	if err := httpjson.Decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.app.SetPublicAccessPolicy(r.Context(), actor, domain.PublicAccessPolicy{Mode: req.Mode, Groups: req.Groups})
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toPublicPolicy(p))
}

func (s svc) publicAccessImpact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	im, err := s.app.PublicAccessImpact(r.Context(), actor, r.URL.Query().Get("mode"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.PublicAccessImpact{Cut: im.Cut, Capped: im.Capped})
}

func (s svc) listUsers(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := s.app.ListUserQuotas(r.Context(), actor, q.Get("q"), q.Get("cursor"), limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := v1.UserQuotaList{Items: make([]v1.UserQuota, 0, len(page.Items)), NextCursor: page.NextCursor, DefaultQuotaBytes: page.DefaultQuotaBytes}
	for _, u := range page.Items {
		out.Items = append(out.Items, toPublicUserQuota(u))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) setUserQuota(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.SetUserQuotaRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if req.MaxBytes == nil {
		writeError(w, r, domain.ErrInvalidQuota)
		return
	}
	u, err := s.app.SetUserQuota(r.Context(), actor, mux.Vars(r)["id"], *req.MaxBytes)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toPublicUserQuota(u))
}

func (s svc) deleteUserQuota(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	u, err := s.app.DeleteUserQuota(r.Context(), actor, mux.Vars(r)["id"])
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toPublicUserQuota(u))
}
