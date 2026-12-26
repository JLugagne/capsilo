// Package commands holds write-side HTTP handlers for folders, artefacts, shares, and DocDB.
package commands

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

type App interface {
	artefactuc.FolderCommands
	artefactuc.ArtefactCommands
	artefactuc.ShareCommands
	artefactuc.CommentCommands
	artefactuc.ArtefactDocDBCommands
	artefactuc.TrashCommands
	artefactuc.TemplateCommands
	artefactuc.TemplatePublishing
	artefactuc.NotificationCommands
	artefactuc.PageCommands
	artefactuc.TemplateUpgrades
	artefactuc.VisitorFileCommands
}

func webOrigin(project string) domain.Origin {
	return domain.Origin{Source: domain.OriginWeb, Project: project}
}

type svc struct {
	app        App
	urlBuilder converters.RenderURLBuilder
}

func SetupRouter(api *mux.Router, app App, urlBuilder converters.RenderURLBuilder) {
	s := svc{app: app, urlBuilder: urlBuilder}

	// Folders
	api.HandleFunc("/folders", shared.WithActor(s.createFolder)).Methods(http.MethodPost)
	api.HandleFunc("/folders/{id}", shared.WithActor(s.updateFolder)).Methods(http.MethodPatch)
	api.HandleFunc("/folders/{id}", shared.WithActor(s.deleteFolder)).Methods(http.MethodDelete)

	// Artefacts & versions
	api.HandleFunc("/artefacts", shared.WithActor(s.createArtefact)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}", shared.WithActor(s.updateMetadata)).Methods(http.MethodPatch)
	api.HandleFunc("/artefacts/{id}", shared.WithActor(s.deleteArtefact)).Methods(http.MethodDelete)
	api.HandleFunc("/artefacts/{id}/versions", shared.WithActor(s.publishVersion)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/versions/{n:[0-9]+}", shared.WithActor(s.labelVersion)).Methods(http.MethodPatch)
	api.HandleFunc("/artefacts/{id}/rollback", shared.WithActor(s.rollbackVersion)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/fork", shared.WithActor(s.forkArtefact)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/pages", shared.WithActor(s.addPage)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/pages/order", shared.WithActor(s.reorderPages)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/pages/{slug}", shared.WithActor(s.updatePage)).Methods(http.MethodPatch)
	api.HandleFunc("/artefacts/{id}/pages/{slug}", shared.WithActor(s.deletePage)).Methods(http.MethodDelete)
	api.HandleFunc("/artefacts/{id}/render-ticket", shared.WithActor(s.issueRenderTicket)).Methods(http.MethodPost)

	// Trash (owner only)
	api.HandleFunc("/trash/{id}/restore", shared.WithActor(s.restoreArtefact)).Methods(http.MethodPost)
	api.HandleFunc("/trash/{id}", shared.WithActor(s.purgeTrashedArtefact)).Methods(http.MethodDelete)
	api.HandleFunc("/trash", shared.WithActor(s.emptyTrash)).Methods(http.MethodDelete)

	// Sharing (owner only)
	api.HandleFunc("/artefacts/{id}/shares", shared.WithActor(s.setShare)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/shares/{type}/{principal}", shared.WithActor(s.removeShare)).Methods(http.MethodDelete)
	api.HandleFunc("/artefacts/{id}/public-access", shared.WithActor(s.setPublicAccess)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/public-password", shared.WithActor(s.setPublicPassword)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/public-password", shared.WithActor(s.removePublicPassword)).Methods(http.MethodDelete)

	// Template gallery (owner only): publish a snapshot to the organisation or a group
	api.HandleFunc("/artefacts/{id}/templates", shared.WithActor(s.listPublishedTemplates)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/templates", shared.WithActor(s.publishTemplate)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/templates/{key}", shared.WithActor(s.updatePublishedTemplate)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/templates/{key}", shared.WithActor(s.unpublishTemplate)).Methods(http.MethodDelete)
	api.HandleFunc("/artefacts/{id}/template-update", shared.WithActor(s.checkTemplateUpdate)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/template-update", shared.WithActor(s.applyTemplateUpdate)).Methods(http.MethodPost)

	// Comments (authenticated users only; anonymous forbidden)
	api.HandleFunc("/artefacts/{id}/comments", shared.WithActor(s.addComment)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/replies", shared.WithActor(s.replyComment)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}", shared.WithActor(s.resolveComment)).Methods(http.MethodPatch)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}", shared.WithActor(s.deleteComment)).Methods(http.MethodDelete)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request/claim", shared.WithActor(s.claimRequest)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request/complete", shared.WithActor(s.completeRequest)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request/decline", shared.WithActor(s.declineRequest)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request/reopen", shared.WithActor(s.reopenRequest)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request/withdraw", shared.WithActor(s.withdrawRequest)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/request", shared.WithActor(s.assignRequest)).Methods(http.MethodPatch)
	api.HandleFunc("/artefacts/{id}/comments/{comment_id}/reactions", shared.WithActor(s.setReaction)).Methods(http.MethodPut)

	// Watching & notifications (the caller's own inbox and webhook only)
	api.HandleFunc("/artefacts/{id}/watch", shared.WithActor(s.setWatch)).Methods(http.MethodPut)
	api.HandleFunc("/notifications/read", shared.WithActor(s.markNotificationsRead)).Methods(http.MethodPost)
	api.HandleFunc("/notifications/webhook", shared.WithActor(s.setWebhook)).Methods(http.MethodPut)
	api.HandleFunc("/notifications/webhook", shared.WithActor(s.deleteWebhook)).Methods(http.MethodDelete)

	// DocumentDB (owner enables; contribute+ writes)
	api.HandleFunc("/artefacts/{id}/db/enable", shared.WithActor(s.enableDocDB)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/db/rules", shared.WithActor(s.setDocDBRules)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/db/collections/{collection}/documents/{doc_id}", shared.WithActor(s.putDocument)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/db/collections/{collection}/documents/{doc_id}", shared.WithActor(s.deleteDocument)).Methods(http.MethodDelete)

	// Visitor files: uploads switch and moderation (editor+), data quota and bucket rules (owner)
	api.HandleFunc("/artefacts/{id}/visitor-uploads", shared.WithActor(s.setVisitorUploads)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/data-quota", shared.WithActor(s.setDataQuota)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/visitor-files/rules", shared.WithActor(s.setFileRules)).Methods(http.MethodPut)
	api.HandleFunc("/artefacts/{id}/visitor-files/{file_id}", shared.WithActor(s.deleteVisitorFile)).Methods(http.MethodDelete)
}

func (s svc) createFolder(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.CreateFolderRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	pid, err := converters.ParseOptionalFolderID(req.ParentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	f, err := s.app.CreateFolder(r.Context(), actor, pid, req.Name)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicFolder(f))
}

func (s svc) updateFolder(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseFolderID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.UpdateFolderRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	pid, err := converters.ParseOptionalFolderID(req.ParentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	f, err := s.app.UpdateFolder(r.Context(), actor, id, req.Name, pid, req.MoveParent)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicFolder(f))
}

func (s svc) deleteFolder(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseFolderID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	switch r.URL.Query().Get("contents") {
	case "":
		err = s.app.DeleteFolder(r.Context(), actor, id)
	case "delete":
		_, err = s.app.DeleteFolderAndContents(r.Context(), actor, id)
	default:
		err = domain.ErrInvalidFolderContents
	}
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) createArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.CreateArtefactRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	fid, err := converters.ParseOptionalFolderID(req.FolderID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if req.Template != "" && len(req.Pages) == 0 {
		s.createFromTemplate(w, r, actor, req, fid)
		return
	}
	if req.Template != "" {
		if len(req.Files) > 0 {
			httpjson.Error(w, r, http.StatusBadRequest, "TEMPLATE_WITH_FILES", "send either a template or files, not both")
			return
		}
		req.Pages = append([]v1.PageInput{{Title: req.Title, Template: req.Template}}, req.Pages...)
	}
	pages := make([]artefactuc.PageInput, 0, len(req.Pages))
	for _, pin := range req.Pages {
		p, err := converters.ToDomainPageInput(pin)
		if err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
		pages = append(pages, p)
	}
	files, err := converters.ToDomainFiles(req.Files)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	kind, err := domain.ParseArtefactKind(req.Kind)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.CreateArtefact(r.Context(), actor, artefactuc.CreateArtefactInput{
		Kind:           kind,
		Title:          req.Title,
		Description:    req.Description,
		FolderID:       fid,
		EntryFile:      req.EntryFile,
		DBEnabled:      req.DBEnabled,
		DBMaxSizeBytes: req.DBMaxSizeBytes,
		Message:        req.Message,
		Files:          files,
		Pages:          pages,
		Origin:         webOrigin(req.Project),
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) createFromTemplate(w http.ResponseWriter, r *http.Request, actor *domain.Actor, req v1.CreateArtefactRequest, fid *domain.FolderID) {
	if len(req.Files) > 0 {
		httpjson.Error(w, r, http.StatusBadRequest, "TEMPLATE_WITH_FILES", "send either a template or files, not both")
		return
	}
	dbEnabled := req.DBEnabled
	detail, err := s.app.CreateFromTemplate(r.Context(), actor, req.Template, artefactuc.CreateFromTemplateInput{
		Title:          req.Title,
		Description:    req.Description,
		FolderID:       fid,
		DBEnabled:      &dbEnabled,
		DBMaxSizeBytes: req.DBMaxSizeBytes,
		Message:        req.Message,
		Origin:         webOrigin(req.Project),
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) updateMetadata(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.UpdateMetadataRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	fid, err := converters.ParseOptionalFolderID(req.FolderID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.UpdateArtefactMetadata(r.Context(), actor, id, artefactuc.UpdateMetadataInput{
		Title:          req.Title,
		Description:    &req.Description,
		FolderID:       fid,
		MoveFolder:     true,
		EntryFile:      req.EntryFile,
		DBMaxSizeBytes: req.DBMaxSizeBytes,
		AllowRemix:     req.AllowRemix,
		Project:        req.Project,
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) deleteArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.DeleteArtefact(r.Context(), actor, id); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) forkArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.ForkRequest
	if r.ContentLength != 0 {
		if err := httpjson.Decode(w, r, &req); err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
	}
	detail, err := s.app.ForkArtefact(r.Context(), actor, id, artefactuc.ForkInput{Title: req.Title, Origin: webOrigin("")})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) restoreArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.RestoreArtefact(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) purgeTrashedArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.PurgeTrashedArtefact(r.Context(), actor, id); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) emptyTrash(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	n, err := s.app.EmptyTrash(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.EmptyTrashResponse{Purged: n})
}

func (s svc) publishVersion(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.PublishVersionRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	files, err := converters.ToDomainFiles(req.Files)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.PublishVersion(r.Context(), actor, id, artefactuc.UpdateFilesInput{
		Mode:            req.Mode,
		Message:         req.Message,
		Files:           files,
		DeletePaths:     req.DeletePaths,
		ExpectedVersion: req.ExpectedVersion,
		Origin:          webOrigin(""),
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) rollbackVersion(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.RollbackVersionRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.RollbackVersion(r.Context(), actor, id, req.TargetVersion, req.Message, webOrigin(""))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) labelVersion(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	n, err := strconv.Atoi(mux.Vars(r)["n"])
	if err != nil {
		shared.WriteDomainError(w, r, domain.ErrVersionNotFound)
		return
	}
	var req v1.LabelVersionRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if req.Label == nil {
		shared.WriteDomainError(w, r, domain.ErrInvalidVersionLabel)
		return
	}
	ver, err := s.app.LabelVersion(r.Context(), actor, id, n, *req.Label)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicVersion(ver))
}

// issueRenderTicket mints a viewer ticket; ?version=<n> pins it to that version (read-only).
func (s svc) issueRenderTicket(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var tk artefactuc.RenderTicketView
	if raw := r.URL.Query().Get("version"); raw != "" {
		n, convErr := strconv.Atoi(raw)
		if convErr != nil || n <= 0 {
			shared.WriteDomainError(w, r, domain.ErrVersionNotFound)
			return
		}
		tk, err = s.app.IssuePinnedRenderTicket(r.Context(), actor, id, n)
	} else {
		tk, err = s.app.IssueRenderTicket(r.Context(), actor, id)
	}
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.RenderTicketResponse{
		Ticket:      tk.Ticket,
		CallbackURL: s.urlBuilder.Callback(id, tk.Ticket),
		RenderURL:   s.urlBuilder.Origin(id),
		Role:        string(tk.Role),
		Version:     tk.Version,
		ExpiresAt:   tk.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (s svc) setShare(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetShareRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	pType, err := domain.ParsePrincipalType(req.PrincipalType)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	role, err := domain.ParseRole(req.Role)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	sh, err := s.app.SetShare(r.Context(), actor, id, pType, req.Principal, role)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicShare(sh))
}

func (s svc) removeShare(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	pType, err := domain.ParsePrincipalType(vars["type"])
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.RemoveShare(r.Context(), actor, id, pType, vars["principal"]); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) setPublicAccess(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetPublicAccessRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	pubAccess, err := domain.ParseAccessLevel(req.PublicAccess)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	orgAccess, err := domain.ParseAccessLevel(req.OrgAccess)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.SetPublicAccess(r.Context(), actor, id, domain.PublicAccessChange{
		Public: pubAccess, Org: orgAccess,
		ExpiresAt: req.PublicAccessExpiresAt, ConfirmAnonymousWrite: req.ConfirmAnonymousWrite,
	})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.SetPublicAccessResponse{
		ArtefactSummary: converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder),
		Warnings:        domain.PublicExposureWarnings(art, time.Now()),
	})
}

func (s svc) enableDocDB(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.EnableDocDBRequest
	if r.ContentLength != 0 && r.Body != nil {
		if err := httpjson.Decode(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
			shared.WriteDomainError(w, r, err)
			return
		}
	}
	art, err := s.app.EnableDocDB(r.Context(), actor, id, req.MaxSizeBytes)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) setDocDBRules(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.DocDBRules
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rules, err := s.app.SetDocDBRules(r.Context(), actor, id, docdbport.Rules{Default: req.Default, Collections: req.Collections})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDocDBRules(rules))
}

func (s svc) putDocument(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	var req v1.PutDocumentRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	doc, err := s.app.PutDocument(r.Context(), actor, id, vars["collection"], vars["doc_id"], req.Data, req.ExpectedVersion)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDocument(doc))
}

func (s svc) deleteDocument(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	if err := s.app.DeleteDocument(r.Context(), actor, id, vars["collection"], vars["doc_id"]); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) addComment(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.CreateCommentRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	kind, err := domain.ParseCommentKind(req.Kind)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if kind == domain.KindComment && strings.TrimSpace(req.Assignee) != "" {
		shared.WriteDomainError(w, r, domain.ErrInvalidAssignee)
		return
	}
	var c *domain.Comment
	if kind == domain.KindRequest {
		c, err = s.app.AddChangeRequest(r.Context(), actor, id, artefactuc.ChangeRequestInput{
			Body: req.Body, Anchor: req.Anchor, AnchorData: converters.ToDomainCommentAnchor(req.AnchorData),
			Page: req.Page, Mentions: req.Mentions, Assignee: req.Assignee,
		})
	} else {
		c, err = s.app.AddComment(r.Context(), actor, id, req.Body, req.Anchor, converters.ToDomainCommentAnchor(req.AnchorData), req.Page, req.Mentions)
	}
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicComment(c))
}

func (s svc) replyComment(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	cid, err := shared.PathID(r, "comment_id", domain.ParseCommentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.ReplyCommentRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	c, err := s.app.ReplyToComment(r.Context(), actor, id, cid, req.Body, req.Mentions)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicComment(c))
}

func (s svc) resolveComment(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	cid, err := shared.PathID(r, "comment_id", domain.ParseCommentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.ResolveCommentRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	c, err := s.app.SetCommentResolved(r.Context(), actor, id, cid, req.Resolved)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicComment(c))
}

func (s svc) deleteComment(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	cid, err := shared.PathID(r, "comment_id", domain.ParseCommentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.DeleteComment(r.Context(), actor, id, cid); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) setReaction(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	cid, err := shared.PathID(r, "comment_id", domain.ParseCommentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetReactionRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	got, err := s.app.SetCommentReaction(r.Context(), actor, id, cid, req.Emoji, req.Active)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.ReactionsResponse{Reactions: converters.ToPublicReactions(got)})
}

func (s svc) setWatch(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.WatchState
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	watching, err := s.app.SetWatch(r.Context(), actor, id, req.Watching)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.WatchState{Watching: watching})
}

func (s svc) markNotificationsRead(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.MarkNotificationsReadRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if len(req.IDs) > 500 {
		shared.WriteDomainError(w, r, domain.ErrInvalidID)
		return
	}
	ids := make([]domain.NotificationID, 0, len(req.IDs))
	for _, raw := range req.IDs {
		id, err := domain.ParseNotificationID(raw)
		if err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
		ids = append(ids, id)
	}
	if err := s.app.MarkNotificationsRead(r.Context(), actor, ids); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) setWebhook(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.SetWebhookRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	got, err := s.app.SetWebhook(r.Context(), actor, req.URL)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicWebhookSettings(got))
}

func (s svc) deleteWebhook(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	if err := s.app.DeleteWebhook(r.Context(), actor); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) setPublicPassword(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetPublicPasswordRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.SetPublicPassword(r.Context(), actor, id, req.Password)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) removePublicPassword(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.RemovePublicPassword(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) addPage(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.AddPageRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	in, err := converters.ToDomainPageInput(req.PageInput)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.AddPage(r.Context(), actor, id, in, req.Message, webOrigin(""))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) updatePage(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.UpdatePageRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	in := artefactuc.UpdatePageInput{Title: req.Title, EntryFile: req.EntryFile, Message: req.Message, Origin: webOrigin("")}
	if req.Kind != nil {
		k := domain.ArtefactKind(*req.Kind)
		in.Kind = &k
	}
	detail, err := s.app.UpdatePage(r.Context(), actor, id, mux.Vars(r)["slug"], in)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) reorderPages(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.ReorderPagesRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.ReorderPages(r.Context(), actor, id, req.Slugs, req.Message, webOrigin(""))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) deletePage(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	detail, err := s.app.DeletePage(r.Context(), actor, id, mux.Vars(r)["slug"], r.URL.Query().Get("message"), webOrigin(""))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) requestAction(w http.ResponseWriter, r *http.Request, body any, act func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error)) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	cid, err := shared.PathID(r, "comment_id", domain.ParseCommentID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if body != nil {
		if err := httpjson.Decode(w, r, body); err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
	}
	c, err := act(r.Context(), id, cid)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicComment(c))
}

func (s svc) claimRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	s.requestAction(w, r, nil, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.ClaimChangeRequest(ctx, actor, id, cid)
	})
}

func (s svc) completeRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.CompleteRequestRequest
	s.requestAction(w, r, &req, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.CompleteChangeRequest(ctx, actor, id, cid, req.ResolvedVersion)
	})
}

func (s svc) declineRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.DeclineRequestRequest
	s.requestAction(w, r, &req, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.DeclineChangeRequest(ctx, actor, id, cid, req.Reason)
	})
}

func (s svc) reopenRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	s.requestAction(w, r, nil, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.ReopenChangeRequest(ctx, actor, id, cid)
	})
}

func (s svc) withdrawRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	s.requestAction(w, r, nil, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.WithdrawChangeRequest(ctx, actor, id, cid)
	})
}

func (s svc) assignRequest(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.AssignRequestRequest
	s.requestAction(w, r, &req, func(ctx context.Context, id domain.ArtefactID, cid domain.CommentID) (*domain.Comment, error) {
		return s.app.AssignChangeRequest(ctx, actor, id, cid, req.Assignee)
	})
}
