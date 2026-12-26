// Package queries holds read-side HTTP handlers for folders, artefacts, shares, and DocDB.
package queries

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

type App interface {
	artefactuc.FolderQueries
	artefactuc.ArtefactQueries
	artefactuc.ShareQueries
	artefactuc.CommentQueries
	artefactuc.ArtefactDocDBQueries
	artefactuc.TrashQueries
	artefactuc.TemplateQueries
	artefactuc.NotificationQueries
	artefactuc.EventQueries
	artefactuc.ViewQueries
	artefactuc.ProjectQueries
	artefactuc.StorageQueries
	artefactuc.VisitorFileQueries
}

type svc struct {
	app           App
	urlBuilder    converters.RenderURLBuilder
	exportLimiter *ratelimit.Limiter
}

func SetupRouter(api *mux.Router, app App, urlBuilder converters.RenderURLBuilder) {
	s := svc{
		app:           app,
		urlBuilder:    urlBuilder,
		exportLimiter: ratelimit.New(12, time.Minute),
	}

	api.HandleFunc("/folders", shared.WithActor(s.listFolders)).Methods(http.MethodGet)
	api.HandleFunc("/me/usage", shared.WithActor(s.myUsage)).Methods(http.MethodGet)
	api.HandleFunc("/me/public-access", shared.WithActor(s.myPublicAccess)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts", shared.WithActor(s.listMyArtefacts)).Methods(http.MethodGet)
	api.HandleFunc("/projects", shared.WithActor(s.listProjects)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/public", shared.WithActor(s.listMyPublicArtefacts)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/shared", shared.WithActor(s.listSharedWithMe)).Methods(http.MethodGet)
	api.HandleFunc("/search", shared.WithActor(s.search)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}", shared.WithActor(s.getArtefact)).Methods(http.MethodGet)
	api.HandleFunc("/trash", shared.WithActor(s.listTrash)).Methods(http.MethodGet)
	api.HandleFunc("/templates", shared.WithActor(s.listTemplates)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/versions", shared.WithActor(s.listVersions)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/versions/{n:[0-9]+}/export.zip", shared.WithActor(s.exportVersion)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/versions/{from:[0-9]+}/diff/{to:[0-9]+}", shared.WithActor(s.diffVersions)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/shares", shared.WithActor(s.listShares)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/visitor-files/rules", shared.WithActor(s.getFileRules)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/visitor-files/buckets", shared.WithActor(s.listVisitorFileBuckets)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/visitor-files", shared.WithActor(s.listVisitorFiles)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/share-candidates", shared.WithActor(s.shareCandidates)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/comments", shared.WithActor(s.listComments)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/assignee-candidates", shared.WithActor(s.assigneeCandidates)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/mention-candidates", shared.WithActor(s.mentionCandidates)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/watch", shared.WithActor(s.getWatch)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/events", shared.WithActor(s.listEvents)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/views", shared.WithActor(s.listViews)).Methods(http.MethodGet)
	api.HandleFunc("/notifications", shared.WithActor(s.listNotifications)).Methods(http.MethodGet)
	api.HandleFunc("/notifications/webhook", shared.WithActor(s.getWebhook)).Methods(http.MethodGet)

	api.HandleFunc("/artefacts/{id}/db/stats", shared.WithActor(s.docDBStats)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/db/rules", shared.WithActor(s.docDBRules)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/db/collections/{collection}/documents", shared.WithActor(s.listDocuments)).Methods(http.MethodGet)
	api.HandleFunc("/artefacts/{id}/db/collections/{collection}/query", shared.WithActor(s.queryDocuments)).Methods(http.MethodPost)
	api.HandleFunc("/artefacts/{id}/db/collections/{collection}/documents/{doc_id}", shared.WithActor(s.getDocument)).Methods(http.MethodGet)
}

func (s svc) listFolders(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	folders, err := s.app.ListFolders(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Folder, 0, len(folders))
	for _, f := range folders {
		out = append(out, converters.ToPublicFolder(f))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listTemplates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	list, err := s.app.ListTemplates(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Template, 0, len(list))
	for _, t := range list {
		out = append(out, converters.ToPublicTemplate(t))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listTrash(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	items, err := s.app.ListTrash(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.TrashItem, 0, len(items))
	for _, it := range items {
		out = append(out, converters.ToPublicTrashItem(it, s.urlBuilder))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

// listMyArtefacts lists owned artefacts; ?project= lists instead every owned or
// editable artefact labelled with that project, across folders.
func (s svc) listMyArtefacts(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	q := r.URL.Query()
	if q.Has("project") {
		s.listByProject(w, r, actor, q.Get("project"))
		return
	}
	var fid *domain.FolderID
	rootOnly := q.Get("root_only") == "true"
	if raw := q.Get("folder_id"); raw != "" {
		parsed, err := domain.ParseFolderID(raw)
		if err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
		fid = &parsed
	}
	items, err := s.app.ListMyArtefacts(r.Context(), actor, fid, rootOnly)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.ArtefactSummary, 0, len(items))
	for _, it := range items {
		out = append(out, converters.ToPublicSummary(it, s.urlBuilder))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listMyPublicArtefacts(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	items, err := s.app.ListMyPublicArtefacts(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.ArtefactSummary, 0, len(items))
	for _, it := range items {
		out = append(out, converters.ToPublicSummary(it, s.urlBuilder))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listSharedWithMe(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	items, err := s.app.ListSharedWithMe(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.ArtefactSummary, 0, len(items))
	for _, it := range items {
		out = append(out, converters.ToPublicSummary(it, s.urlBuilder))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) getArtefact(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var vNum *int
	if raw := r.URL.Query().Get("version"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			shared.WriteDomainError(w, r, domain.ErrValidation)
			return
		}
		vNum = &n
	}
	detail, err := s.app.GetArtefact(r.Context(), actor, id, vNum)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDetail(detail, s.urlBuilder))
}

func (s svc) exportVersion(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	if s.exportLimiter != nil && actor != nil {
		if ok, retry := s.exportLimiter.Allow("export-zip:" + string(actor.UserID)); !ok {
			if secs := int(retry.Seconds()); secs > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(secs))
			}
			httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many export requests; try again shortly")
			return
		}
	}
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	n, err := strconv.Atoi(mux.Vars(r)["n"])
	if err != nil || n < 1 {
		shared.WriteDomainError(w, r, domain.ErrValidation)
		return
	}
	d, err := s.app.ExportVersion(r.Context(), actor, id, n)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	entries := make([]zipbundle.File, len(d.Files))
	for i, f := range d.Files {
		entries[i] = zipbundle.File{Path: f.Path, Content: f.Content}
	}
	var buf bytes.Buffer
	if err := zipbundle.Write(&buf, entries, d.Version.CreatedAt()); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-v%d.zip"`, exportSlug(d.Artefact.Title()), n))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(buf.Bytes())
}

func exportSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "artefact"
	}
	return slug
}

func (s svc) listVersions(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	vers, err := s.app.ListVersions(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Version, 0, len(vers))
	for _, v := range vers {
		out = append(out, converters.ToPublicVersion(v))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) diffVersions(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	from, errFrom := strconv.Atoi(mux.Vars(r)["from"])
	to, errTo := strconv.Atoi(mux.Vars(r)["to"])
	if errFrom != nil || errTo != nil {
		shared.WriteDomainError(w, r, domain.ErrInvalidDiffRange)
		return
	}
	diff, err := s.app.DiffVersions(r.Context(), actor, id, from, to)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicVersionDiff(diff))
}

func (s svc) listShares(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	shares, err := s.app.ListShares(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Share, 0, len(shares))
	for _, sh := range shares {
		out = append(out, converters.ToPublicShare(sh))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) shareCandidates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	candidates, err := s.app.SearchShareCandidates(r.Context(), actor, id, r.URL.Query().Get("q"))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.ShareCandidate, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, converters.ToPublicShareCandidate(c))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listComments(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	comments, err := s.app.ListComments(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	reactions, err := s.app.CommentReactions(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Comment, 0, len(comments))
	for _, c := range comments {
		pc := converters.ToPublicComment(c)
		pc.Reactions = converters.ToPublicReactions(reactions[c.ID()])
		out = append(out, pc)
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) docDBStats(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	st, err := s.app.DocDBStats(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDocDBStats(st))
}

func (s svc) docDBRules(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rules, err := s.app.GetDocDBRules(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDocDBRules(rules))
}

func (s svc) listDocuments(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	q := r.URL.Query()
	opts := docdbport.ListOptions{}
	if f := q.Get("filter"); f != "" {
		if len(f) > 4096 {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_FILTER", "filter exceeds maximum length")
			return
		}
		opts.Filter = json.RawMessage(f)
	}
	if l := q.Get("limit"); l != "" {
		opts.Limit, _ = strconv.Atoi(l)
	}
	if o := q.Get("offset"); o != "" {
		opts.Offset, _ = strconv.Atoi(o)
	}
	docs, err := s.app.ListDocuments(r.Context(), actor, id, mux.Vars(r)["collection"], opts)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.Document, 0, len(docs))
	for _, d := range docs {
		out = append(out, converters.ToPublicDocument(d))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) queryDocuments(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.QueryDocumentsRequest
	if err := httpjson.DecodeLimit(w, r, &req, 64<<10); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	res, err := s.app.QueryDocuments(r.Context(), actor, id, mux.Vars(r)["collection"], converters.ToDomainQuerySpec(req))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicQueryResult(res))
}

func (s svc) getDocument(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	doc, err := s.app.GetDocument(r.Context(), actor, id, vars["collection"], vars["doc_id"])
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicDocument(doc))
}

func (s svc) mentionCandidates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	got, err := s.app.MentionCandidates(r.Context(), actor, id, r.URL.Query().Get("q"))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.MentionCandidate, 0, len(got))
	for _, c := range got {
		out = append(out, v1.MentionCandidate{UserID: string(c.UserID), DisplayName: c.DisplayName})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) assigneeCandidates(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	got, err := s.app.AssigneeCandidates(r.Context(), actor, id, r.URL.Query().Get("q"))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.AssigneeCandidate, 0, len(got))
	for _, c := range got {
		out = append(out, v1.AssigneeCandidate{UserID: string(c.UserID), DisplayName: c.DisplayName, Email: c.Email})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) getWatch(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	watching, err := s.app.GetWatch(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.WatchState{Watching: watching})
}

func (s svc) search(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer")
			return
		}
		limit = n
	}
	page, err := s.app.SearchArtefacts(r.Context(), actor, artefactuc.SearchInput{Query: q.Get("q"), Limit: limit, Cursor: q.Get("cursor")})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSearchResults(page, s.urlBuilder))
}

func (s svc) listNotifications(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	inbox, err := s.app.ListNotifications(r.Context(), actor, q.Get("unread") == "true" || q.Get("unread") == "1", limit)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := v1.NotificationInbox{Items: make([]v1.Notification, 0, len(inbox.Items)), Unread: inbox.Unread}
	for _, n := range inbox.Items {
		out.Items = append(out.Items, converters.ToPublicNotification(n))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) getWebhook(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	got, err := s.app.GetWebhook(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicWebhookSettings(got))
}

func (s svc) listEvents(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer")
			return
		}
		limit = n
	}
	page, err := s.app.ListEvents(r.Context(), actor, id, q.Get("before"), limit)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicEventPage(page))
}

func (s svc) listViews(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cache-Control", "no-store")
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	days := 0
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > domain.MaxViewDays {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_DAYS", "days must be an integer between 1 and 365")
			return
		}
		days = n
	}
	stats, err := s.app.ListViews(r.Context(), actor, id, days)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicViewStats(stats))
}

func (s svc) listByProject(w http.ResponseWriter, r *http.Request, actor *domain.Actor, project string) {
	items, err := s.app.ListByProject(r.Context(), actor, project)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.ArtefactSummary, 0, len(items))
	for _, it := range items {
		out = append(out, converters.ToPublicSummary(it, s.urlBuilder))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listProjects(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	projects, err := s.app.ListProjects(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := v1.ProjectList{Projects: make([]v1.Project, 0, len(projects))}
	for _, p := range projects {
		out.Projects = append(out.Projects, v1.Project{Name: p.Name, Count: p.Count})
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) myUsage(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	st, err := s.app.MyStorage(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.StorageUsage{
		UsageBytes:        st.Usage.Total(),
		FilesBytes:        st.Usage.Files,
		DocDBBytes:        st.Usage.DocDB,
		VisitorFilesBytes: st.Usage.VisitorFiles,
		QuotaBytes:        st.Quota,
	})
}

func (s svc) myPublicAccess(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	g, err := s.app.MyPublicAccess(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.PublicAccessGrant{
		Mode:     string(g.Mode),
		MaxLevel: string(g.MaxLevel),
		MayGrant: g.MayGrant,
	})
}
