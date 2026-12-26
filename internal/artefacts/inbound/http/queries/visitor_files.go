package queries

import (
	"net/http"
	"strconv"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
)

func (s svc) getFileRules(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rules, err := s.app.GetFileRules(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicFileRules(rules))
}

func (s svc) listVisitorFileBuckets(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	buckets, err := s.app.VisitorFileBuckets(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rules, err := s.app.GetFileRules(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.VisitorFileBucket, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, v1.VisitorFileBucket{Bucket: b.Bucket, Policy: string(rules.PolicyFor(b.Bucket)), Files: b.Files, Bytes: b.Bytes})
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listVisitorFiles(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	q := r.URL.Query()
	in := artefactuc.VisitorFileListInput{Bucket: q.Get("bucket"), Mine: q.Get("mine") == "true" || q.Get("mine") == "1"}
	in.Limit, _ = strconv.Atoi(q.Get("limit"))
	in.Offset, _ = strconv.Atoi(q.Get("offset"))
	list, err := s.app.ListVisitorFiles(r.Context(), actor, id, in)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := v1.VisitorFileList{Items: make([]v1.VisitorFile, 0, len(list.Items)), Total: list.Total}
	for _, v := range list.Items {
		out.Items = append(out.Items, converters.ToPublicVisitorFile(v))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}
