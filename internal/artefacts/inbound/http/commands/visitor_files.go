package commands

import (
	"net/http"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

func (s svc) setVisitorUploads(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetVisitorUploadsRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.SetVisitorUploads(r.Context(), actor, id, req.Enabled)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.VisitorUploads{UploadsEnabled: art.UploadsEnabled()})
}

func (s svc) setDataQuota(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetDataQuotaRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.SetDataQuota(r.Context(), actor, id, req.MaxSizeBytes)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.DataQuota{DBMaxSizeBytes: art.DBMaxSizeBytes()})
}

func (s svc) setFileRules(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.FileRules
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rules, err := s.app.SetFileRules(r.Context(), actor, id, converters.ToDomainFileRules(req))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicFileRules(rules))
}

func (s svc) deleteVisitorFile(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.DeleteVisitorFile(r.Context(), actor, id, mux.Vars(r)["file_id"]); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
