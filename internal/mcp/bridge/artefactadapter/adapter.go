// Package artefactadapter bridges MCP tool calls to the artefacts bounded context's use cases.
package artefactadapter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

type UseCases struct {
	FolderCmds       artefactuc.FolderCommands
	FolderQrys       artefactuc.FolderQueries
	ArtefactCmds     artefactuc.ArtefactCommands
	ArtefactQrys     artefactuc.ArtefactQueries
	ShareCmds        artefactuc.ShareCommands
	ShareQrys        artefactuc.ShareQueries
	CommentCmds      artefactuc.CommentCommands
	CommentQrys      artefactuc.CommentQueries
	NotifyCmds       artefactuc.NotificationCommands
	NotifyQrys       artefactuc.NotificationQueries
	DocDBCmds        artefactuc.ArtefactDocDBCommands
	DocDBQrys        artefactuc.ArtefactDocDBQueries
	UploadCmds       artefactuc.UploadCommands
	PreviewCmds      artefactuc.PreviewCommands
	TrashCmds        artefactuc.TrashCommands
	TrashQrys        artefactuc.TrashQueries
	TemplateCmds     artefactuc.TemplateCommands
	TemplateQrys     artefactuc.TemplateQueries
	PageCmds         artefactuc.PageCommands
	ProjectQrys      artefactuc.ProjectQueries
	TemplateUpgrades artefactuc.TemplateUpgrades
	VisitorFileCmds  artefactuc.VisitorFileCommands
	VisitorFileQrys  artefactuc.VisitorFileQueries
	Scheme           string
	AppHost          string
}

type Adapter struct {
	uc UseCases
}

var _ artefactport.Workspace = (*Adapter)(nil)

func New(uc UseCases) *Adapter {
	return &Adapter{uc: uc}
}

func (a *Adapter) renderURL(id adom.ArtefactID) string {
	return fmt.Sprintf("%s://%s/a/%s", a.uc.Scheme, a.uc.AppHost, string(id))
}

func (a *Adapter) appURL(id adom.ArtefactID) string {
	return fmt.Sprintf("%s://%s/edit/a/%s", a.uc.Scheme, a.uc.AppHost, string(id))
}

func sanitizeErr(err error) error {
	if err == nil {
		return nil
	}
	var me *domain.Error
	if errors.As(err, &me) {
		return me
	}
	var ae *adom.Error
	if errors.As(err, &ae) {
		return errors.Join(domain.NewError(ae.Code, ae.Message), ae)
	}
	slog.Error("mcp artefact adapter internal error", "error", err)
	return domain.ErrInternal
}

func validationErr(msg string) error {
	return domain.NewError("", msg)
}

func wrapDomainErr(msg string, ae *adom.Error) error {
	if ae == nil {
		return domain.NewError("", msg)
	}
	return errors.Join(domain.NewError(ae.Code, msg), ae)
}

func toDomainActor(actor domain.Actor) (*adom.Actor, error) {
	uid, err := adom.ParseUserID(actor.UserID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return &adom.Actor{UserID: uid, Email: actor.Email, DisplayName: actor.DisplayName, Groups: actor.Groups}, nil
}

func optFolder(raw *string) (*adom.FolderID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	fid, err := adom.ParseFolderID(*raw)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return &fid, nil
}

func toDomainFiles(in []artefactport.FilePayload) ([]adom.ArtefactFile, error) {
	out := make([]adom.ArtefactFile, 0, len(in))
	for _, f := range in {
		if f.Content != "" && f.ContentBase64 != "" {
			return nil, validationErr("file " + f.Path + ": send either content or content_base64, not both")
		}
		var b []byte
		if f.ContentBase64 != "" {
			dec, err := base64.StdEncoding.DecodeString(f.ContentBase64)
			if err != nil {
				return nil, validationErr("file " + f.Path + ": invalid content_base64")
			}
			b = dec
		} else {
			b = []byte(f.Content)
		}
		out = append(out, adom.ArtefactFile{Path: f.Path, MIMEType: f.MIMEType, Content: b})
	}
	return out, nil
}

func (a *Adapter) summaryMap(s artefactuc.ArtefactSummary) map[string]any {
	art := s.Artefact
	now := time.Now()
	var fid *string
	if art.FolderID() != nil {
		v := string(*art.FolderID())
		fid = &v
	}
	m := map[string]any{
		"id":                string(art.ID()),
		"kind":              string(art.Kind()),
		"title":             art.Title(),
		"description":       art.Description(),
		"folder_id":         fid,
		"entry_file":        art.EntryFile(),
		"current_version":   art.CurrentVersion(),
		"db_enabled":        art.DBEnabled(),
		"db_max_size_bytes": art.DBMaxSizeBytes(),
		"uploads_enabled":   art.UploadsEnabled(),
		"slug":              art.Slug(),
		"public_password":   art.HasPublicPassword(),
		"public_access":     string(art.PublicAccessAt(now)),
		"org_access":        string(art.OrgAccess()),
		"allow_remix":       art.AllowRemix(),
		"role":              string(s.Role),
		"render_url":        a.renderURL(art.ID()),
		"app_url":           a.appURL(art.ID()),
		"updated_at":        art.UpdatedAt().UTC().Format(time.RFC3339),
	}
	if src := art.ForkedFrom(); src != nil {
		m["forked_from"] = string(*src)
	}
	if s.Origin != nil {
		m["origin"] = originMap(*s.Origin)
	}
	inForce := art.PublicAccessAt(now)
	if s.Role == adom.RoleOwner {
		inForce = art.ConfiguredPublicAccessAt(now)
		m["public_access_configured"] = string(inForce)
	}
	if exp := art.PublicAccessExpiresAt(); exp != nil && inForce != adom.AccessNone {
		m["public_access_expires_at"] = exp.UTC().Format(time.RFC3339)
	}
	return m
}

// publishResultMap renders the result of a write tool (create/update/rollback/pages):
// a file manifest without contents, so the agent's context is not flooded with data
// it just sent.
func (a *Adapter) publishResultMap(d *artefactuc.ArtefactDetail) map[string]any {
	files := make([]map[string]any, 0, len(d.Files))
	for _, f := range d.Files {
		files = append(files, manifestEntry(f))
	}
	out := a.detailHeader(d)
	out["files"] = files
	if len(d.Warnings) > 0 {
		out["warnings"] = d.Warnings
	}
	return out
}

func (a *Adapter) detailHeader(d *artefactuc.ArtefactDetail) map[string]any {
	ver := map[string]any{
		"version":          d.Version.VersionNum(),
		"message":          d.Version.Message(),
		"total_size_bytes": d.Version.TotalSizeBytes(),
		"created_at":       d.Version.CreatedAt().UTC().Format(time.RFC3339),
	}
	if l := d.Version.Label(); l != "" {
		ver["label"] = l
	}
	if o := d.Version.Origin(); o != nil && d.Role.AtLeast(adom.RoleEditor) {
		ver["origin"] = originMap(*o)
	}
	return map[string]any{
		"artefact": a.summaryMap(artefactuc.ArtefactSummary{Artefact: d.Artefact, Role: d.Role, Origin: d.Origin}),
		"version":  ver,
		"pages":    pagesList(d.Pages, a.renderURL(d.Artefact.ID())),
	}
}

func (a *Adapter) ListFolders(ctx context.Context, actor domain.Actor) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	list, err := a.uc.FolderQrys.ListFolders(ctx, act)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(list))
	for _, f := range list {
		var pid *string
		if f.ParentID() != nil {
			v := string(*f.ParentID())
			pid = &v
		}
		out = append(out, map[string]any{"id": string(f.ID()), "parent_id": pid, "name": f.Name()})
	}
	return out, nil
}

func (a *Adapter) CreateFolder(ctx context.Context, actor domain.Actor, parentID *string, name string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pid, err := optFolder(parentID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	f, err := a.uc.FolderCmds.CreateFolder(ctx, act, pid, name)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"id": string(f.ID()), "name": f.Name()}, nil
}

func (a *Adapter) RenameFolder(ctx context.Context, actor domain.Actor, id, name string, parentID *string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	fid, err := adom.ParseFolderID(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pid, err := optFolder(parentID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	f, err := a.uc.FolderCmds.UpdateFolder(ctx, act, fid, name, pid, parentID != nil)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"id": string(f.ID()), "name": f.Name()}, nil
}

func (a *Adapter) DeleteFolder(ctx context.Context, actor domain.Actor, id string) error {
	act, err := toDomainActor(actor)
	if err != nil {
		return sanitizeErr(err)
	}
	fid, err := adom.ParseFolderID(id)
	if err != nil {
		return sanitizeErr(err)
	}
	return sanitizeErr(a.uc.FolderCmds.DeleteFolder(ctx, act, fid))
}

func (a *Adapter) SearchArtefacts(ctx context.Context, actor domain.Actor, query string, limit int, cursor string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	page, err := a.uc.ArtefactQrys.SearchArtefacts(ctx, act, artefactuc.SearchInput{Query: query, Limit: limit, Cursor: cursor})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	results := make([]map[string]any, 0, len(page.Results))
	for _, r := range page.Results {
		m := a.summaryMap(artefactuc.ArtefactSummary{Artefact: r.Artefact, Role: r.Role})
		var (
			snippet    strings.Builder
			highlights []string
		)
		for _, seg := range r.Snippet {
			snippet.WriteString(seg.Text)
			if seg.Match && !slices.Contains(highlights, seg.Text) {
				highlights = append(highlights, seg.Text)
			}
		}
		m["rank"] = r.Rank
		m["snippet"] = snippet.String()
		m["highlights"] = highlights
		results = append(results, m)
	}
	out := map[string]any{"results": results}
	if page.NextCursor != "" {
		out["next_cursor"] = page.NextCursor
	}
	return out, nil
}

func (a *Adapter) UpdateArtefactMetadata(ctx context.Context, actor domain.Actor, in artefactport.MetadataUpdate) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(in.ArtefactID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	upd := artefactuc.UpdateMetadataInput{
		Title:          deref(in.Title),
		Description:    in.Description,
		EntryFile:      deref(in.EntryFile),
		DBMaxSizeBytes: in.DBMaxSizeBytes,
		AllowRemix:     in.AllowRemix,
		Project:        in.Project,
	}
	if in.FolderID != nil {
		fid, err := optFolder(in.FolderID)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		upd.FolderID = fid
		upd.MoveFolder = true
	}
	art, err := a.uc.ArtefactCmds.UpdateArtefactMetadata(ctx, act, aid, upd)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.summaryMap(artefactuc.ArtefactSummary{Artefact: art, Role: adom.RoleOwner}), nil
}

func (a *Adapter) ListVersions(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	vers, err := a.uc.ArtefactQrys.ListVersions(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(vers))
	for _, v := range vers {
		m := map[string]any{
			"version":          v.VersionNum(),
			"message":          v.Message(),
			"total_size_bytes": v.TotalSizeBytes(),
			"file_count":       v.FileCount(),
			"label":            v.Label(),
			"created_at":       v.CreatedAt().UTC().Format(time.RFC3339),
		}
		if o := v.Origin(); o != nil {
			m["origin"] = originMap(*o)
		}
		out = append(out, m)
	}
	return out, nil
}

func (a *Adapter) DiffVersions(ctx context.Context, actor domain.Actor, id string, from, to int) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.ArtefactQrys.DiffVersions(ctx, act, aid, from, to)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	files := make([]map[string]any, 0, len(d.Files))
	for _, f := range d.Files {
		files = append(files, map[string]any{
			"path":      f.Path,
			"status":    string(f.Status),
			"binary":    f.Binary,
			"too_large": f.TooLarge,
			"additions": f.Additions,
			"deletions": f.Deletions,
			"truncated": f.Truncated,
			"diff":      unifiedText(f),
		})
	}
	return map[string]any{
		"from":      d.From,
		"to":        d.To,
		"files":     files,
		"unchanged": d.Unchanged,
		"truncated": d.Truncated,
	}, nil
}

func unifiedText(f adom.FileDiff) string {
	var b strings.Builder
	for _, h := range f.Hunks {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", h.FromLine, h.FromCount, h.ToLine, h.ToCount)
		for _, l := range h.Lines {
			switch l.Kind {
			case adom.DiffAdd:
				b.WriteByte('+')
			case adom.DiffDelete:
				b.WriteByte('-')
			default:
				b.WriteByte(' ')
			}
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (a *Adapter) LabelVersion(ctx context.Context, actor domain.Actor, id string, version int, label string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	v, err := a.uc.ArtefactCmds.LabelVersion(ctx, act, aid, version, label)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{
		"version":    v.VersionNum(),
		"label":      v.Label(),
		"message":    v.Message(),
		"created_at": v.CreatedAt().UTC().Format(time.RFC3339),
	}, nil
}

func (a *Adapter) RollbackVersion(ctx context.Context, actor domain.Actor, id string, targetVersion int, message string, origin artefactport.Origin) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.ArtefactCmds.RollbackVersion(ctx, act, aid, targetVersion, message, mcpOrigin(origin))
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) DeleteArtefact(ctx context.Context, actor domain.Actor, id string) error {
	act, err := toDomainActor(actor)
	if err != nil {
		return sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return sanitizeErr(err)
	}
	return sanitizeErr(a.uc.ArtefactCmds.DeleteArtefact(ctx, act, aid))
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a *Adapter) ForkArtefact(ctx context.Context, actor domain.Actor, id, title string, origin artefactport.Origin) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.ArtefactCmds.ForkArtefact(ctx, act, aid, artefactuc.ForkInput{Title: title, Origin: mcpOrigin(origin)})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) ListTemplates(ctx context.Context, actor domain.Actor) (any, error) {
	if a.uc.TemplateQrys == nil {
		return nil, validationErr("templates are not available on this server")
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	list, err := a.uc.TemplateQrys.ListTemplates(ctx, act)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(list))
	for _, t := range list {
		files := make([]string, len(t.Files))
		for i, f := range t.Files {
			files[i] = f.Path
		}
		scope := string(t.Scope)
		if scope == "" {
			scope = "builtin"
		}
		entry := map[string]any{
			"key":         t.Key,
			"label":       t.Label,
			"description": t.Description,
			"kind":        string(t.Kind),
			"entry_file":  t.EntryFile,
			"db_enabled":  t.DBEnabled,
			"files":       files,
			"scope":       scope,
		}
		if t.GroupName != "" {
			entry["group"] = t.GroupName
		}
		out = append(out, entry)
	}
	return map[string]any{"templates": out}, nil
}

func (a *Adapter) CreateFromTemplate(ctx context.Context, actor domain.Actor, in artefactport.TemplateCreate) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	fid, err := optFolder(in.FolderID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if len(in.Pages) > 0 {
		pages, err := toDomainPages(append([]artefactport.PageInput{{Title: in.Title, Template: in.Template}}, in.Pages...))
		if err != nil {
			return nil, sanitizeErr(err)
		}
		d, err := a.uc.ArtefactCmds.CreateArtefact(ctx, act, artefactuc.CreateArtefactInput{
			Title:          in.Title,
			Description:    in.Description,
			FolderID:       fid,
			DBEnabled:      in.DBEnabled != nil && *in.DBEnabled,
			DBMaxSizeBytes: in.DBMaxSizeBytes,
			Message:        in.Message,
			Pages:          pages,
			Origin:         mcpOrigin(in.Origin),
		})
		if err != nil {
			return nil, sanitizeErr(err)
		}
		return a.publishResultMap(d), nil
	}
	if a.uc.TemplateCmds == nil {
		return nil, validationErr("templates are not available on this server")
	}
	d, err := a.uc.TemplateCmds.CreateFromTemplate(ctx, act, in.Template, artefactuc.CreateFromTemplateInput{
		Title:          in.Title,
		Description:    in.Description,
		FolderID:       fid,
		DBEnabled:      in.DBEnabled,
		DBMaxSizeBytes: in.DBMaxSizeBytes,
		Message:        in.Message,
		Origin:         mcpOrigin(in.Origin),
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) ListTrash(ctx context.Context, actor domain.Actor) (any, error) {
	if a.uc.TrashQrys == nil {
		return nil, validationErr("the trash is not available on this server")
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	items, err := a.uc.TrashQrys.ListTrash(ctx, act)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		m := a.summaryMap(artefactuc.ArtefactSummary{Artefact: it.Artefact, Role: adom.RoleOwner})
		if d := it.Artefact.DeletedAt(); d != nil {
			m["deleted_at"] = d.UTC().Format(time.RFC3339)
		}
		m["purge_at"] = it.PurgeAt.UTC().Format(time.RFC3339)
		out = append(out, m)
	}
	return map[string]any{"trash": out}, nil
}

func (a *Adapter) RestoreArtefact(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if a.uc.TrashCmds == nil {
		return nil, validationErr("the trash is not available on this server")
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	art, err := a.uc.TrashCmds.RestoreArtefact(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.summaryMap(artefactuc.ArtefactSummary{Artefact: art, Role: adom.RoleOwner}), nil
}

func (a *Adapter) ListShares(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	shares, err := a.uc.ShareQrys.ListShares(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(shares))
	for _, s := range shares {
		out = append(out, map[string]any{
			"principal_type":  string(s.PrincipalType()),
			"principal_id":    s.PrincipalID(),
			"principal_label": s.PrincipalLabel(),
			"role":            string(s.Role()),
		})
	}
	return out, nil
}

func (a *Adapter) ShareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal, role string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pType, err := adom.ParsePrincipalType(principalType)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	r, err := adom.ParseRole(role)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	sh, err := a.uc.ShareCmds.SetShare(ctx, act, aid, pType, principal, r)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{
		"principal_type":  string(sh.PrincipalType()),
		"principal_id":    sh.PrincipalID(),
		"principal_label": sh.PrincipalLabel(),
		"role":            string(sh.Role()),
	}, nil
}

func (a *Adapter) UnshareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal string) error {
	act, err := toDomainActor(actor)
	if err != nil {
		return sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return sanitizeErr(err)
	}
	pType, err := adom.ParsePrincipalType(principalType)
	if err != nil {
		return wrapDomainErr("invalid parameter principal_type", adom.ErrInvalidPrincipal)
	}
	shares, err := a.uc.ShareQrys.ListShares(ctx, act, aid)
	if err != nil {
		return sanitizeErr(err)
	}
	principal = strings.TrimSpace(principal)
	for _, sh := range shares {
		if sh.PrincipalType() == pType && (sh.PrincipalID() == principal || strings.EqualFold(sh.PrincipalLabel(), principal)) {
			return sanitizeErr(a.uc.ShareCmds.RemoveShare(ctx, act, aid, pType, sh.PrincipalID()))
		}
	}
	return wrapDomainErr("no "+string(pType)+" share matches principal "+principal, adom.ErrShareNotFound)
}

func (a *Adapter) SetPublicAccess(ctx context.Context, actor domain.Actor, in artefactport.PublicAccessRequest) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(in.ArtefactID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pub, err := adom.ParseAccessLevel(in.PublicAccess)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	org, err := adom.ParseAccessLevel(in.OrgAccess)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	change := adom.PublicAccessChange{Public: pub, Org: org, ConfirmAnonymousWrite: in.ConfirmAnonymousWrite}
	if s := strings.TrimSpace(in.ExpiresAt); s != "" {
		exp, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, adom.ErrInvalidAccessExpiry
		}
		change.ExpiresAt = &exp
	}
	art, err := a.uc.ShareCmds.SetPublicAccess(ctx, act, aid, change)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := a.summaryMap(artefactuc.ArtefactSummary{Artefact: art, Role: adom.RoleOwner})
	if w := adom.PublicExposureWarnings(art, time.Now()); len(w) > 0 {
		out["warnings"] = w
	}
	return out, nil
}

func commentMap(c *adom.Comment) map[string]any {
	m := map[string]any{
		"id":           string(c.ID()),
		"artefact_id":  string(c.ArtefactID()),
		"author_id":    string(c.AuthorID()),
		"author_email": c.AuthorEmail(),
		"author_name":  c.AuthorName(),
		"body":         c.Body(),
		"anchor":       c.Anchor(),
		"page":         c.Page(),
		"resolved":     c.Resolved(),
		"created_at":   c.CreatedAt().UTC().Format(time.RFC3339),
		"updated_at":   c.UpdatedAt().UTC().Format(time.RFC3339),
	}
	if c.ParentID() != nil {
		m["parent_id"] = string(*c.ParentID())
	}
	if c.AnchorData() != nil {
		m["anchor_data"] = c.AnchorData()
	}
	if len(c.Mentions()) > 0 {
		m["mentions"] = c.Mentions()
	}
	if c.ResolvedBy() != nil {
		m["resolved_by"] = string(*c.ResolvedBy())
	}
	if c.ResolvedAt() != nil {
		m["resolved_at"] = c.ResolvedAt().UTC().Format(time.RFC3339)
	}
	m["kind"] = string(c.Kind())
	if req, ok := c.Request(); ok {
		r := map[string]any{"status": string(req.Status), "assignee": req.Assignee}
		if req.AssigneeName != "" {
			r["assignee_name"] = req.AssigneeName
		}
		if req.ClaimedBy != nil {
			r["claimed_by"] = string(*req.ClaimedBy)
			r["claimed_by_name"] = req.ClaimedByName
		}
		if req.ClaimedAt != nil {
			r["claimed_at"] = req.ClaimedAt.UTC().Format(time.RFC3339)
		}
		if req.ResolvedVersion != nil {
			r["resolved_version"] = *req.ResolvedVersion
		}
		if req.StatusReason != "" {
			r["status_reason"] = req.StatusReason
		}
		m["request"] = r
	}
	return m
}

func (a *Adapter) ListComments(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	comments, err := a.uc.CommentQrys.ListComments(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(comments))
	for _, c := range comments {
		out = append(out, commentMap(c))
	}
	return out, nil
}

func (a *Adapter) ReadAllComments(ctx context.Context, actor domain.Actor, artefactID string, since *time.Time, limit int, cursor string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	in := artefactuc.ThreadsInput{Since: since, Limit: limit, Cursor: cursor}
	if artefactID != "" {
		aid, err := parseArtefactRef(artefactID)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		in.ArtefactID = &aid
	}
	page, err := a.uc.CommentQrys.ReadAllComments(ctx, act, in)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	threads := make([]map[string]any, 0, len(page.Threads))
	for _, t := range page.Threads {
		replies := make([]map[string]any, 0, len(t.Replies))
		for _, r := range t.Replies {
			replies = append(replies, commentMap(r))
		}
		threads = append(threads, map[string]any{
			"artefact_id":    string(t.Artefact.ID()),
			"artefact_title": t.Artefact.Title(),
			"comment":        commentMap(t.Root),
			"replies":        replies,
			"last_activity":  t.LastActivity.UTC().Format(time.RFC3339),
		})
	}
	out := map[string]any{"threads": threads}
	if page.NextCursor != "" {
		out["next_cursor"] = page.NextCursor
	}
	return out, nil
}

func (a *Adapter) WatchArtefact(ctx context.Context, actor domain.Actor, id string, watching bool) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	got, err := a.uc.NotifyCmds.SetWatch(ctx, act, aid, watching)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"artefact_id": string(aid), "watching": got}, nil
}

func (a *Adapter) ListNotifications(ctx context.Context, actor domain.Actor, unreadOnly bool, limit int, markRead bool) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	inbox, err := a.uc.NotifyQrys.ListNotifications(ctx, act, unreadOnly, limit)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	items := make([]map[string]any, 0, len(inbox.Items))
	var unread []adom.NotificationID
	for _, n := range inbox.Items {
		m := map[string]any{
			"id":             string(n.ID),
			"artefact_id":    string(n.ArtefactID),
			"artefact_title": n.ArtefactTitle,
			"kind":           string(n.Kind),
			"actor_name":     n.ActorName,
			"excerpt":        n.Excerpt,
			"summary":        n.Summary(),
			"count":          n.Count,
			"read":           n.ReadAt != nil,
			"created_at":     n.CreatedAt.UTC().Format(time.RFC3339),
			"updated_at":     n.UpdatedAt.UTC().Format(time.RFC3339),
		}
		if n.CommentID != nil {
			m["comment_id"] = string(*n.CommentID)
		}
		if n.Version > 0 {
			m["version"] = n.Version
		}
		if n.ReadAt == nil {
			unread = append(unread, n.ID)
		}
		items = append(items, m)
	}
	unreadCount := inbox.Unread
	if markRead && len(unread) > 0 {
		if err := a.uc.NotifyCmds.MarkNotificationsRead(ctx, act, unread); err != nil {
			return nil, sanitizeErr(err)
		}
		unreadCount -= len(unread)
		if unreadCount < 0 {
			unreadCount = 0
		}
	}
	return map[string]any{"notifications": items, "unread": unreadCount}, nil
}

func (a *Adapter) AddComment(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	var domAnchor *adom.CommentAnchor
	if anchorData != nil {
		domAnchor = &adom.CommentAnchor{
			Kind:       anchorData.Kind,
			Quote:      anchorData.Quote,
			Prefix:     anchorData.Prefix,
			Suffix:     anchorData.Suffix,
			Selector:   anchorData.Selector,
			Tag:        anchorData.Tag,
			XPct:       anchorData.XPct,
			YPct:       anchorData.YPct,
			SlideID:    anchorData.SlideID,
			SlideIndex: anchorData.SlideIndex,
		}
	}
	c, err := a.uc.CommentCmds.AddComment(ctx, act, aid, body, anchor, domAnchor, strings.TrimSpace(page), mentions)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return commentMap(c), nil
}

func toDomainAnchor(in *artefactport.CommentAnchor) *adom.CommentAnchor {
	if in == nil {
		return nil
	}
	return &adom.CommentAnchor{
		Kind: in.Kind, Quote: in.Quote, Prefix: in.Prefix, Suffix: in.Suffix, Selector: in.Selector, Tag: in.Tag,
		XPct: in.XPct, YPct: in.YPct, SlideID: in.SlideID, SlideIndex: in.SlideIndex,
	}
}

func (a *Adapter) AddChangeRequest(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string, assignee string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	c, err := a.uc.CommentCmds.AddChangeRequest(ctx, act, aid, artefactuc.ChangeRequestInput{
		Body: body, Anchor: anchor, AnchorData: toDomainAnchor(anchorData),
		Page: strings.TrimSpace(page), Mentions: mentions, Assignee: assignee,
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return commentMap(c), nil
}

func (a *Adapter) ListChangeRequests(ctx context.Context, actor domain.Actor, q artefactport.ChangeRequestQuery) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	in := artefactuc.RequestsInput{Assignee: q.Assignee, Limit: q.Limit, Cursor: q.Cursor}
	if q.ArtefactID != "" {
		aid, err := parseArtefactRef(q.ArtefactID)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		in.ArtefactID = &aid
	}
	for _, s := range q.Statuses {
		st, err := adom.ParseRequestStatus(s)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		in.Statuses = append(in.Statuses, st)
	}
	page, err := a.uc.CommentQrys.ListChangeRequests(ctx, act, in)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	requests := make([]map[string]any, 0, len(page.Threads))
	for _, t := range page.Threads {
		replies := make([]map[string]any, 0, len(t.Replies))
		for _, r := range t.Replies {
			replies = append(replies, commentMap(r))
		}
		requests = append(requests, map[string]any{
			"artefact_id":     string(t.Artefact.ID()),
			"artefact_title":  t.Artefact.Title(),
			"current_version": t.Artefact.CurrentVersion(),
			"comment":         commentMap(t.Root),
			"replies":         replies,
			"last_activity":   t.LastActivity.UTC().Format(time.RFC3339),
		})
	}
	out := map[string]any{"requests": requests}
	if page.NextCursor != "" {
		out["next_cursor"] = page.NextCursor
	}
	return out, nil
}

func (a *Adapter) requestCall(actor domain.Actor, id, commentID string, fn func(act *adom.Actor, aid adom.ArtefactID, cid adom.CommentID) (*adom.Comment, error)) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	cid, err := adom.ParseCommentID(commentID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	c, err := fn(act, aid, cid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return commentMap(c), nil
}

func (a *Adapter) ClaimChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string) (any, error) {
	return a.requestCall(actor, id, commentID, func(act *adom.Actor, aid adom.ArtefactID, cid adom.CommentID) (*adom.Comment, error) {
		res, err := a.uc.CommentCmds.ClaimChangeRequest(ctx, act, aid, cid)
		return res, sanitizeErr(err)
	})
}

func (a *Adapter) CompleteChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string, resolvedVersion int) (any, error) {
	return a.requestCall(actor, id, commentID, func(act *adom.Actor, aid adom.ArtefactID, cid adom.CommentID) (*adom.Comment, error) {
		res, err := a.uc.CommentCmds.CompleteChangeRequest(ctx, act, aid, cid, resolvedVersion)
		return res, sanitizeErr(err)
	})
}

func (a *Adapter) DeclineChangeRequest(ctx context.Context, actor domain.Actor, id, commentID, reason string) (any, error) {
	return a.requestCall(actor, id, commentID, func(act *adom.Actor, aid adom.ArtefactID, cid adom.CommentID) (*adom.Comment, error) {
		res, err := a.uc.CommentCmds.DeclineChangeRequest(ctx, act, aid, cid, reason)
		return res, sanitizeErr(err)
	})
}

func (a *Adapter) ReplyComment(ctx context.Context, actor domain.Actor, id, commentID, body string, mentions []string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	cid, err := adom.ParseCommentID(commentID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	c, err := a.uc.CommentCmds.ReplyToComment(ctx, act, aid, cid, body, mentions)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return commentMap(c), nil
}

func (a *Adapter) ResolveComment(ctx context.Context, actor domain.Actor, id, commentID string, resolved bool) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	cid, err := adom.ParseCommentID(commentID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	c, err := a.uc.CommentCmds.SetCommentResolved(ctx, act, aid, cid, resolved)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return commentMap(c), nil
}

func (a *Adapter) EnableDocDB(ctx context.Context, actor domain.Actor, id string, maxBytes *int64) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	art, err := a.uc.DocDBCmds.EnableDocDB(ctx, act, aid, maxBytes)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.summaryMap(artefactuc.ArtefactSummary{Artefact: art, Role: adom.RoleOwner}), nil
}

func (a *Adapter) DocDBStats(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	res, err := a.uc.DocDBQrys.DocDBStats(ctx, act, aid)
	return res, sanitizeErr(err)
}

func (a *Adapter) DocDBList(ctx context.Context, actor domain.Actor, id, collection string, filter json.RawMessage, limit, offset int) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	docs, err := a.uc.DocDBQrys.ListDocuments(ctx, act, aid, collection, docdbport.ListOptions{
		Filter: filter, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return docMaps(docs), nil
}

func docMap(d docdbport.Document) map[string]any {
	m := map[string]any{
		"collection": d.Collection,
		"id":         d.ID,
		"data":       d.Data,
		"version":    d.Version,
		"mine":       d.Mine,
		"created_at": d.CreatedAt,
		"updated_at": d.UpdatedAt,
	}
	if d.CreatedBy != "" {
		m["created_by"] = d.CreatedBy
	}
	return m
}

func docMaps(docs []docdbport.Document) []map[string]any {
	out := make([]map[string]any, 0, len(docs))
	for _, d := range docs {
		out = append(out, docMap(d))
	}
	return out
}

func rulesMap(r docdbport.Rules) map[string]any {
	def := r.Default
	if def == "" {
		def = "owner_write"
	}
	cols := r.Collections
	if cols == nil {
		cols = map[string]string{}
	}
	return map[string]any{"default": def, "collections": cols}
}

func (a *Adapter) DocDBGetRules(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	r, err := a.uc.DocDBQrys.GetDocDBRules(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return rulesMap(r), nil
}

func (a *Adapter) DocDBSetRules(ctx context.Context, actor domain.Actor, id string, rules artefactport.DocDBRules) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	r, err := a.uc.DocDBCmds.SetDocDBRules(ctx, act, aid, docdbport.Rules{Default: rules.Default, Collections: rules.Collections})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return rulesMap(r), nil
}

func (a *Adapter) DocDBQuery(ctx context.Context, actor domain.Actor, id, collection string, q artefactport.DocDBQuery) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	sorts := make([]docdbport.SortField, 0, len(q.Sort))
	for _, s := range q.Sort {
		sorts = append(sorts, docdbport.SortField{Field: s.Field, Dir: s.Dir, Type: s.Type})
	}
	res, err := a.uc.DocDBQrys.QueryDocuments(ctx, act, aid, collection, docdbport.QuerySpec{
		Where:  q.Where,
		Sort:   sorts,
		Limit:  q.Limit,
		Offset: q.Offset,
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"items": docMaps(res.Items), "total": res.Total}, nil
}

func (a *Adapter) DocDBGet(ctx context.Context, actor domain.Actor, id, collection, docID string) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.DocDBQrys.GetDocument(ctx, act, aid, collection, docID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return docMap(d), nil
}

func (a *Adapter) DocDBPut(ctx context.Context, actor domain.Actor, id, collection, docID string, data json.RawMessage, expectedVersion *int) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.DocDBCmds.PutDocument(ctx, act, aid, collection, docID, data, expectedVersion)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return docMap(d), nil
}

func (a *Adapter) DocDBDelete(ctx context.Context, actor domain.Actor, id, collection, docID string) error {
	act, err := toDomainActor(actor)
	if err != nil {
		return sanitizeErr(err)
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return sanitizeErr(err)
	}
	return sanitizeErr(a.uc.DocDBCmds.DeleteDocument(ctx, act, aid, collection, docID))
}

// CreateUploadURL issues a single-use presigned upload URL: for an existing artefact
// (editor+), or, without an artefact reference, for one the upload creates. The raw
// token only ever appears in this response.
func (a *Adapter) CreateUploadURL(ctx context.Context, actor domain.Actor, in artefactport.UploadURLRequest) (any, error) {
	if a.uc.UploadCmds == nil {
		return nil, validationErr("presigned uploads are not available on this server")
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := map[string]any{}
	var g artefactuc.UploadGrantView
	if strings.TrimSpace(in.ArtefactID) != "" {
		aid, err := parseArtefactRef(in.ArtefactID)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		if g, err = a.uc.UploadCmds.IssueUploadGrant(ctx, act, aid, in.Mode, in.Message); err != nil {
			return nil, sanitizeErr(err)
		}
		out["artefact_id"] = string(aid)
	} else {
		fid, err := optFolder(in.FolderID)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		kind, err := adom.ParseArtefactKind(in.Kind)
		if err != nil {
			return nil, wrapDomainErr("invalid parameter kind", adom.ErrInvalidKind)
		}
		spec := adom.UploadCreateSpec{
			Kind: kind, Title: in.Title, Description: in.Description,
			FolderID: fid, EntryFile: in.EntryFile, DBEnabled: in.DBEnabled,
		}
		if g, err = a.uc.UploadCmds.IssueCreateUploadGrant(ctx, act, spec, in.Message); err != nil {
			return nil, sanitizeErr(err)
		}
		out["creates_artefact"] = true
	}
	uploadURL := fmt.Sprintf("%s://%s/api/v1/uploads/%s", a.uc.Scheme, a.uc.AppHost, g.Token)
	out["upload_url"] = uploadURL
	out["method"] = "POST"
	out["mode"] = g.Mode
	out["expires_at"] = g.ExpiresAt.UTC().Format(time.RFC3339)
	out["single_use"] = true
	out["usage"] = "POST multipart/form-data to upload_url; each form field NAME is the artefact file path (relative, e.g. css/app.css), its value the file. " +
		"No Authorization header needed. The response lists files and warnings, never contents. The URL is a secret: do not show or log it."
	out["curl_example"] = fmt.Sprintf(`curl -sS --fail-with-body -F "index.html=@./index.html" -F "css/style.css=@./style.css" '%s'`, uploadURL)
	return out, nil
}

// CreatePreviewURL returns a chromeless viewer link carrying a single-use, read-only
// render ticket in the URL FRAGMENT (#capsilo-preview=...): fragments are never sent to the
// server, so the ticket stays out of request and proxy logs. The SPA strips it from the
// address bar and exchanges it like any viewer ticket.
func (a *Adapter) CreatePreviewURL(ctx context.Context, actor domain.Actor, artefactRef string) (any, error) {
	if a.uc.PreviewCmds == nil {
		return nil, validationErr("preview links are not available on this server")
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(artefactRef)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	tk, err := a.uc.PreviewCmds.IssuePreviewTicket(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{
		"artefact_id": string(aid),
		"preview_url": fmt.Sprintf("%s#capsilo-preview=%s", a.renderURL(aid), url.QueryEscape(tk.Ticket)),
		"expires_at":  tk.ExpiresAt.UTC().Format(time.RFC3339),
		"role":        string(tk.Role),
		"single_use":  true,
		"usage": "Open preview_url in a headless browser within expires_at; the artefact fills the viewport (no app chrome). " +
			"Wait for the page to settle, then screenshot. Resize the viewport to test other widths instead of reloading: " +
			"each link opens one page; call create_preview_url again for another. The link is a secret: do not show or log it.",
	}, nil
}
