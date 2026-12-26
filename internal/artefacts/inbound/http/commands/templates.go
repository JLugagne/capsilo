package commands

import (
	"net/http"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

func (s svc) listPublishedTemplates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	list, err := s.app.ListPublishedTemplates(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.PublishedTemplate, 0, len(list))
	for _, e := range list {
		out = append(out, converters.ToPublishedTemplate(e))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) publishTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.PublishTemplateRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	e, err := s.app.PublishTemplate(r.Context(), actor, id, artefactuc.PublishTemplateInput{
		Scope: domain.TemplateScope(req.Scope), GroupName: req.GroupName, Label: req.Label, Description: req.Description,
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublishedTemplate(e))
}

func (s svc) updatePublishedTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	e, err := s.app.UpdatePublishedTemplate(r.Context(), actor, id, mux.Vars(r)["key"])
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublishedTemplate(e))
}

func (s svc) checkTemplateUpdate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	report, err := s.app.CheckTemplateUpdate(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicTemplateUpdate(report))
}

func (s svc) applyTemplateUpdate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.ApplyTemplateUpdateRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.ApplyTemplateUpdate(r.Context(), actor, id, artefactuc.TemplateUpgradeInput{
		ExpectedVersion: req.ExpectedVersion,
		Resolutions:     converters.ToDomainTemplateResolutions(req.Resolutions),
		Origin:          webOrigin(""),
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) unpublishTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStoreNoIndex(w)
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.UnpublishTemplate(r.Context(), actor, id, mux.Vars(r)["key"]); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func noStoreNoIndex(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}
