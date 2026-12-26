package http

import (
	"net/http"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	"github.com/gorilla/mux"
)

var errTemplateSource = domain.Wrap(domain.ErrValidation, "TEMPLATE_SOURCE", "give exactly one of archive or artefact_id")

func toPublicTemplate(t domain.Template) v1.Template {
	out := v1.Template{
		Key: t.Key, Label: t.Label, Description: t.Description, Badge: t.Badge, Placeholder: t.Placeholder,
		Kind: t.Kind, EntryFile: t.EntryFile, DBEnabled: t.DBEnabled, Order: t.Order,
		Builtin: t.Builtin, Enabled: t.Enabled, Files: t.Files, SizeBytes: t.SizeBytes,
		Scope: t.Scope, GroupName: t.GroupName,
	}
	if out.Files == nil {
		out.Files = []string{}
	}
	if !t.CreatedAt.IsZero() {
		out.CreatedAt = t.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !t.UpdatedAt.IsZero() {
		out.UpdatedAt = t.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s svc) listTemplates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	list, err := s.app.ListTemplates(r.Context(), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := v1.TemplateList{Items: make([]v1.Template, 0, len(list))}
	for _, t := range list {
		out.Items = append(out.Items, toPublicTemplate(t))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) createTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.CreateTemplateRequest
	if err := httpjson.DecodeLimit(w, r, &req, s.cfg.maxCreateBody()); err != nil {
		writeError(w, r, err)
		return
	}
	in := domain.TemplateInput{
		Key: req.Key, Label: req.Label, Description: req.Description, Badge: req.Badge, Placeholder: req.Placeholder,
		Kind: req.Kind, EntryFile: req.EntryFile, DBEnabled: req.DBEnabled, Order: req.Order,
	}
	var (
		t   domain.Template
		err error
	)
	switch {
	case len(req.Archive) > 0 && req.ArtefactID == "":
		t, err = s.app.CreateTemplateFromArchive(r.Context(), actor, in, req.Archive)
	case len(req.Archive) == 0 && req.ArtefactID != "":
		t, err = s.app.CreateTemplateFromArtefact(r.Context(), actor, req.ArtefactID, in)
	default:
		err = errTemplateSource
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, toPublicTemplate(t))
}

func (s svc) replaceTemplateFiles(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.ReplaceTemplateFilesRequest
	if err := httpjson.DecodeLimit(w, r, &req, s.cfg.maxCreateBody()); err != nil {
		writeError(w, r, err)
		return
	}
	key := mux.Vars(r)["key"]
	var (
		t   domain.Template
		err error
	)
	switch {
	case len(req.Archive) > 0 && req.ArtefactID == "":
		t, err = s.app.ReplaceTemplateFilesFromArchive(r.Context(), actor, key, req.Archive)
	case len(req.Archive) == 0 && req.ArtefactID != "":
		t, err = s.app.ReplaceTemplateFilesFromArtefact(r.Context(), actor, key, req.ArtefactID)
	default:
		err = errTemplateSource
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toPublicTemplate(t))
}

func (s svc) updateTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.UpdateTemplateRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.app.SetTemplateEnabled(r.Context(), actor, mux.Vars(r)["key"], req.Enabled); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) deleteTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	if err := s.app.DeleteTemplate(r.Context(), actor, mux.Vars(r)["key"]); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
