// Package converters maps artefacts domain values to and from public v1 DTOs.
package converters

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
)

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// RenderURLBuilder builds single-domain viewer and render-exchange URLs like
// https://<domain>/a/<id> (Host Shell) and https://<domain>/_r/<id>/_auth/exchange.
type RenderURLBuilder struct {
	AppOrigin string
}

func (b RenderURLBuilder) Origin(artID domain.ArtefactID) string {
	return fmt.Sprintf("%s/a/%s", strings.TrimRight(b.AppOrigin, "/"), string(artID))
}

func (b RenderURLBuilder) Callback(artID domain.ArtefactID, _ string) string {
	return fmt.Sprintf("%s/_r/%s/_auth/exchange", strings.TrimRight(b.AppOrigin, "/"), string(artID))
}

func ToPublicFolder(f *domain.Folder) v1.Folder {
	var pid *string
	if f.ParentID() != nil {
		s := string(*f.ParentID())
		pid = &s
	}
	return v1.Folder{
		ID:        string(f.ID()),
		ParentID:  pid,
		Name:      f.Name(),
		CreatedAt: ts(f.CreatedAt()),
		UpdatedAt: ts(f.UpdatedAt()),
	}
}

func ToDomainFiles(in []v1.FileInput) ([]domain.ArtefactFile, error) {
	out := make([]domain.ArtefactFile, 0, len(in))
	for _, f := range in {
		var content []byte
		if f.ContentBase64 != "" {
			b, err := base64.StdEncoding.DecodeString(f.ContentBase64)
			if err != nil {
				return nil, domain.ErrValidation
			}
			content = b
		} else {
			content = []byte(f.Content)
		}
		out = append(out, domain.ArtefactFile{
			Path:     f.Path,
			MIMEType: f.MIMEType,
			Content:  content,
		})
	}
	return out, nil
}

func ToPublicFile(f domain.ArtefactFile) v1.FileOutput {
	isBin := isBinaryMIME(f.MIMEType)
	out := v1.FileOutput{
		Path:          f.Path,
		MIMEType:      f.MIMEType,
		SizeBytes:     f.SizeBytes,
		SHA256:        f.SHA256,
		IsBinary:      isBin,
		GeneratedFrom: f.GeneratedFrom,
	}
	if isBin {
		out.ContentBase64 = base64.StdEncoding.EncodeToString(f.Content)
	} else {
		out.Content = string(f.Content)
	}
	return out
}

func isBinaryMIME(mt string) bool {
	if strings.HasPrefix(mt, "text/") || mt == "application/javascript" || mt == "application/json" || mt == "image/svg+xml" {
		return false
	}
	return true
}

func ToPublicSummary(s artefactuc.ArtefactSummary, urlBuilder RenderURLBuilder) v1.ArtefactSummary {
	a := s.Artefact
	now := time.Now()
	owner := s.Role == domain.RoleOwner
	configured := ""
	if owner {
		configured = string(a.ConfiguredPublicAccessAt(now))
	}
	var fid *string
	if a.FolderID() != nil {
		str := string(*a.FolderID())
		fid = &str
	}
	return v1.ArtefactSummary{
		ID:                     string(a.ID()),
		OwnerID:                string(a.OwnerID()),
		FolderID:               fid,
		Kind:                   string(a.Kind()),
		Title:                  a.Title(),
		Description:            a.Description(),
		EntryFile:              a.EntryFile(),
		CurrentVersion:         a.CurrentVersion(),
		DBEnabled:              a.DBEnabled(),
		DBMaxSizeBytes:         a.DBMaxSizeBytes(),
		UploadsEnabled:         a.UploadsEnabled(),
		PublicAccess:           string(a.PublicAccessAt(now)),
		PublicAccessConfigured: configured,
		PublicAccessExpiresAt:  activeExpiry(a, owner, now),
		OrgAccess:              string(a.OrgAccess()),
		PublicPassword:         a.HasPublicPassword(),
		Slug:                   a.Slug(),
		AllowRemix:             a.AllowRemix(),
		ForkedFrom:             forkedFrom(a),
		Role:                   string(s.Role),
		RenderURL:              urlBuilder.Origin(a.ID()),
		CreatedAt:              ts(a.CreatedAt()),
		UpdatedAt:              ts(a.UpdatedAt()),
		Origin:                 ToPublicOrigin(s.Origin),
	}
}

func ToPublicOrigin(o *domain.Origin) *v1.Origin {
	if o == nil {
		return nil
	}
	return &v1.Origin{
		Source: string(o.Source), Project: o.Project, Repository: o.Repository, Branch: o.Branch,
		Commit: o.Commit, Request: o.Request, LocalPath: o.LocalPath,
	}
}

// ToDomainOrigin maps a declared origin; source is the channel set by the server.
func ToDomainOrigin(o *v1.Origin, source domain.OriginSource) domain.Origin {
	if o == nil {
		return domain.Origin{Source: source}
	}
	return domain.Origin{
		Source: source, Project: o.Project, Repository: o.Repository, Branch: o.Branch,
		Commit: o.Commit, Request: o.Request, LocalPath: o.LocalPath,
	}
}

func ToPublicPages(pages []domain.Page) []v1.Page {
	out := make([]v1.Page, 0, len(pages))
	for _, p := range pages {
		out = append(out, v1.Page{Slug: p.Slug, Title: p.Title, Kind: string(p.Kind), Dir: p.Dir, EntryFile: p.EntryFile, Template: p.Template})
	}
	return out
}

func ToDomainPageInput(in v1.PageInput) (artefactuc.PageInput, error) {
	files, err := ToDomainFiles(in.Files)
	if err != nil {
		return artefactuc.PageInput{}, err
	}
	return artefactuc.PageInput{
		Slug: in.Slug, Title: in.Title, Kind: domain.ArtefactKind(in.Kind), EntryFile: in.EntryFile,
		Template: in.Template, Files: files,
	}, nil
}

func ToPublicTemplate(t domain.Template) v1.Template {
	files := make([]string, len(t.Files))
	for i, f := range t.Files {
		files[i] = f.Path
	}
	scope := string(t.Scope)
	if scope == "" {
		scope = "builtin"
	}
	return v1.Template{
		Key: t.Key, Label: t.Label, Description: t.Description, Badge: t.Badge, Placeholder: t.Placeholder,
		Kind: string(t.Kind), EntryFile: t.EntryFile, DBEnabled: t.DBEnabled, Files: files,
		Scope: scope, GroupName: t.GroupName,
	}
}

func ToPublishedTemplate(e domain.TemplateEntry) v1.PublishedTemplate {
	files := make([]string, len(e.Files))
	for i, f := range e.Files {
		files[i] = f.Path
	}
	out := v1.PublishedTemplate{
		Key: e.Key, Scope: string(e.Scope), GroupName: e.GroupName, Label: e.Label, Description: e.Description,
		Enabled: e.Enabled, Files: files, SizeBytes: e.SizeBytes, PublishedAt: ts(e.CreatedAt),
	}
	if !e.UpdatedAt.IsZero() {
		out.UpdatedAt = ts(e.UpdatedAt)
	}
	return out
}

func forkedFrom(a *domain.Artefact) *string {
	if a.ForkedFrom() == nil {
		return nil
	}
	s := string(*a.ForkedFrom())
	return &s
}

func ToPublicSearchResults(page artefactuc.SearchPage, urlBuilder RenderURLBuilder) v1.SearchResults {
	out := v1.SearchResults{Results: make([]v1.SearchResult, 0, len(page.Results)), NextCursor: page.NextCursor}
	for _, r := range page.Results {
		snippet := make([]v1.SnippetSegment, 0, len(r.Snippet))
		for _, seg := range r.Snippet {
			snippet = append(snippet, v1.SnippetSegment{Text: seg.Text, Match: seg.Match})
		}
		out.Results = append(out.Results, v1.SearchResult{
			Artefact: ToPublicSummary(artefactuc.ArtefactSummary{Artefact: r.Artefact, Role: r.Role}, urlBuilder),
			Rank:     r.Rank,
			Snippet:  snippet,
		})
	}
	return out
}

func ToPublicTrashItem(it artefactuc.TrashItem, urlBuilder RenderURLBuilder) v1.TrashItem {
	out := v1.TrashItem{
		Artefact: ToPublicSummary(artefactuc.ArtefactSummary{Artefact: it.Artefact, Role: domain.RoleOwner}, urlBuilder),
		PurgeAt:  ts(it.PurgeAt),
	}
	if d := it.Artefact.DeletedAt(); d != nil {
		out.DeletedAt = ts(*d)
	}
	return out
}

func ToPublicVersion(v *domain.ArtefactVersion) v1.Version {
	return v1.Version{
		ID:             string(v.ID()),
		VersionNum:     v.VersionNum(),
		Message:        v.Message(),
		CreatedBy:      string(v.CreatedBy()),
		TotalSizeBytes: v.TotalSizeBytes(),
		FileCount:      v.FileCount(),
		Label:          v.Label(),
		CreatedAt:      ts(v.CreatedAt()),
		Origin:         ToPublicOrigin(v.Origin()),
	}
}

func ToPublicVersionDiff(d domain.VersionDiff) v1.VersionDiff {
	files := make([]v1.FileDiff, 0, len(d.Files))
	for _, f := range d.Files {
		files = append(files, toPublicFileDiff(f))
	}
	return v1.VersionDiff{From: d.From, To: d.To, Files: files, Unchanged: d.Unchanged, Truncated: d.Truncated}
}

func toPublicFileDiff(f domain.FileDiff) v1.FileDiff {
	hunks := make([]v1.DiffHunk, 0, len(f.Hunks))
	for _, h := range f.Hunks {
		lines := make([]v1.DiffLine, 0, len(h.Lines))
		for _, l := range h.Lines {
			lines = append(lines, v1.DiffLine{Kind: string(l.Kind), Text: l.Text})
		}
		hunks = append(hunks, v1.DiffHunk{FromLine: h.FromLine, FromCount: h.FromCount, ToLine: h.ToLine, ToCount: h.ToCount, Lines: lines})
	}
	return v1.FileDiff{
		Path: f.Path, Status: string(f.Status), Binary: f.Binary, TooLarge: f.TooLarge,
		Additions: f.Additions, Deletions: f.Deletions, Truncated: f.Truncated, Hunks: hunks,
	}
}

func ToPublicTemplateUpdate(r domain.TemplateUpdateReport) v1.TemplateUpdate {
	pages := make([]v1.TemplatePageUpdate, 0, len(r.Pages))
	for _, p := range r.Pages {
		conflicts := make([]v1.TemplateConflict, 0, len(p.Conflicts))
		for _, c := range p.Conflicts {
			conflicts = append(conflicts, v1.TemplateConflict{Path: c.Path, Kind: string(c.Kind), Resolvable: c.Resolvable(), Diff: toPublicFileDiff(c.Diff)})
		}
		var def *v1.TemplateDefaultRule
		if p.DefaultRule != nil {
			def = &v1.TemplateDefaultRule{Current: p.DefaultRule.Current, Template: p.DefaultRule.Template}
		}
		pages = append(pages, v1.TemplatePageUpdate{
			Page: p.Page, TemplateKey: p.TemplateKey, TemplateLabel: p.TemplateLabel, Status: string(p.Status),
			Added: nonNil(p.Added), Replaced: nonNil(p.Replaced), Removed: nonNil(p.Removed), RulesAdded: nonNil(p.RulesAdded),
			Conflicts: conflicts, DefaultRule: def, DBExpected: p.DBExpected,
		})
	}
	return v1.TemplateUpdate{Available: r.Available, Version: r.Version, Pages: pages, Truncated: r.Truncated}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func ToDomainTemplateResolutions(in map[string]map[string]string) map[string]map[string]domain.TemplateResolution {
	out := make(map[string]map[string]domain.TemplateResolution, len(in))
	for page, paths := range in {
		res := make(map[string]domain.TemplateResolution, len(paths))
		for p, r := range paths {
			res[p] = domain.TemplateResolution(r)
		}
		out[page] = res
	}
	return out
}

func ToPublicDetail(d *artefactuc.ArtefactDetail, urlBuilder RenderURLBuilder) v1.ArtefactDetail {
	files := make([]v1.FileOutput, 0, len(d.Files))
	for _, f := range d.Files {
		files = append(files, ToPublicFile(f))
	}
	return v1.ArtefactDetail{
		Artefact: ToPublicSummary(artefactuc.ArtefactSummary{Artefact: d.Artefact, Role: d.Role, Origin: d.Origin}, urlBuilder),
		Version:  ToPublicVersion(d.Version),
		Files:    files,
		Pages:    ToPublicPages(d.Pages),
		Warnings: ToPublicWarnings(d.Warnings),
	}
}

func ToPublicShare(s *domain.Share) v1.Share {
	return v1.Share{
		ID:             string(s.ID()),
		ArtefactID:     string(s.ArtefactID()),
		PrincipalType:  string(s.PrincipalType()),
		PrincipalID:    s.PrincipalID(),
		PrincipalLabel: s.PrincipalLabel(),
		Role:           string(s.Role()),
		CreatedAt:      ts(s.CreatedAt()),
		UpdatedAt:      ts(s.UpdatedAt()),
	}
}

func ToPublicShareCandidate(c domain.ShareCandidate) v1.ShareCandidate {
	return v1.ShareCandidate{
		PrincipalType: string(c.PrincipalType),
		Principal:     c.Principal,
		Label:         c.Label,
		Detail:        c.Detail,
	}
}

func ToDomainCommentAnchor(in *v1.CommentAnchor) *domain.CommentAnchor {
	if in == nil {
		return nil
	}
	return &domain.CommentAnchor{
		Kind:       in.Kind,
		Quote:      in.Quote,
		Prefix:     in.Prefix,
		Suffix:     in.Suffix,
		Selector:   in.Selector,
		Tag:        in.Tag,
		XPct:       in.XPct,
		YPct:       in.YPct,
		SlideID:    in.SlideID,
		SlideIndex: in.SlideIndex,
	}
}

func ToPublicCommentAnchor(in *domain.CommentAnchor) *v1.CommentAnchor {
	if in == nil {
		return nil
	}
	return &v1.CommentAnchor{
		Kind:       in.Kind,
		Quote:      in.Quote,
		Prefix:     in.Prefix,
		Suffix:     in.Suffix,
		Selector:   in.Selector,
		Tag:        in.Tag,
		XPct:       in.XPct,
		YPct:       in.YPct,
		SlideID:    in.SlideID,
		SlideIndex: in.SlideIndex,
	}
}

func ToPublicComment(c *domain.Comment) v1.Comment {
	var rb, ra *string
	if c.ResolvedBy() != nil {
		s := string(*c.ResolvedBy())
		rb = &s
	}
	if c.ResolvedAt() != nil {
		s := ts(*c.ResolvedAt())
		ra = &s
	}
	var parent *string
	if c.ParentID() != nil {
		s := string(*c.ParentID())
		parent = &s
	}
	out := v1.Comment{
		Kind:        string(c.Kind()),
		ID:          string(c.ID()),
		ArtefactID:  string(c.ArtefactID()),
		AuthorID:    string(c.AuthorID()),
		ParentID:    parent,
		AuthorEmail: c.AuthorEmail(),
		AuthorName:  c.AuthorName(),
		Body:        c.Body(),
		Anchor:      c.Anchor(),
		AnchorData:  ToPublicCommentAnchor(c.AnchorData()),
		Resolved:    c.Resolved(),
		ResolvedBy:  rb,
		ResolvedAt:  ra,
		CreatedAt:   ts(c.CreatedAt()),
		UpdatedAt:   ts(c.UpdatedAt()),
		Page:        c.Page(),
		Mentions:    ToPublicMentions(c.Mentions()),
		Reactions:   []v1.Reaction{},
	}
	if req, ok := c.Request(); ok {
		out.Request = ToPublicChangeRequest(req)
	}
	return out
}

func ToPublicChangeRequest(req domain.ChangeRequest) *v1.ChangeRequest {
	out := &v1.ChangeRequest{
		Status:          string(req.Status),
		Assignee:        req.Assignee,
		AssigneeName:    req.AssigneeName,
		ClaimedByName:   req.ClaimedByName,
		ResolvedVersion: req.ResolvedVersion,
		StatusReason:    req.StatusReason,
	}
	if req.ClaimedBy != nil {
		s := string(*req.ClaimedBy)
		out.ClaimedBy = &s
	}
	if req.ClaimedAt != nil {
		s := ts(*req.ClaimedAt)
		out.ClaimedAt = &s
	}
	return out
}

func ToPublicMentions(in []domain.Mention) []v1.Mention {
	out := make([]v1.Mention, 0, len(in))
	for _, m := range in {
		out = append(out, v1.Mention{UserID: string(m.UserID), DisplayName: m.DisplayName})
	}
	return out
}

func ToPublicReactions(in []domain.ReactionSummary) []v1.Reaction {
	out := make([]v1.Reaction, 0, len(in))
	for _, r := range in {
		out = append(out, v1.Reaction{Emoji: r.Emoji, Count: r.Count, Mine: r.Mine})
	}
	return out
}

func ToPublicNotification(n domain.Notification) v1.Notification {
	var cid *string
	if n.CommentID != nil {
		s := string(*n.CommentID)
		cid = &s
	}
	return v1.Notification{
		ID:            string(n.ID),
		ArtefactID:    string(n.ArtefactID),
		ArtefactTitle: n.ArtefactTitle,
		Kind:          string(n.Kind),
		ActorName:     n.ActorName,
		Excerpt:       n.Excerpt,
		CommentID:     cid,
		Version:       n.Version,
		Count:         n.Count,
		Summary:       n.Summary(),
		CreatedAt:     ts(n.CreatedAt),
		UpdatedAt:     ts(n.UpdatedAt),
		Read:          n.ReadAt != nil,
	}
}

func ToPublicEventPage(page artefactuc.EventPage) v1.EventPage {
	out := v1.EventPage{Items: make([]v1.Event, 0, len(page.Events)), NextBefore: page.NextBefore}
	for _, ev := range page.Events {
		details := ev.Details
		if details == nil {
			details = map[string]string{}
		}
		out.Items = append(out.Items, v1.Event{
			ID:        string(ev.ID),
			Action:    string(ev.Action),
			ActorID:   string(ev.ActorID),
			ActorName: ev.ActorName,
			Details:   details,
			CreatedAt: ts(ev.CreatedAt),
		})
	}
	return out
}

func ToPublicViewStats(in artefactuc.ViewStats) v1.ViewStats {
	out := v1.ViewStats{Days: make([]v1.DailyViews, 0, len(in.Days)), Total: in.Total}
	for _, d := range in.Days {
		out.Days = append(out.Days, v1.DailyViews{Day: d.Day.Format(time.DateOnly), Views: d.Views})
	}
	return out
}

func ToPublicWebhookSettings(in artefactuc.WebhookSettings) v1.WebhookSettings {
	out := v1.WebhookSettings{Enabled: in.Enabled, AllowedHosts: in.AllowedHosts}
	if out.AllowedHosts == nil {
		out.AllowedHosts = []string{}
	}
	if in.Webhook != nil {
		w := &v1.Webhook{URL: in.Webhook.URL, LastError: in.Webhook.LastError}
		if in.Webhook.LastDeliveryAt != nil {
			s := ts(*in.Webhook.LastDeliveryAt)
			w.LastDeliveryAt = &s
		}
		out.Webhook = w
	}
	return out
}

func ToPublicDocDBStats(st docdbport.Stats) v1.DocDBStats {
	cols := make([]v1.CollectionStat, 0, len(st.Collections))
	for _, c := range st.Collections {
		cols = append(cols, v1.CollectionStat{Name: c.Name, Count: c.Count})
	}
	return v1.DocDBStats{
		ArtefactID:   string(st.ArtefactID),
		SchemaName:   st.SchemaName,
		UsedBytes:    st.UsedBytes,
		MaxSizeBytes: st.MaxSizeBytes,
		Collections:  cols,
	}
}

func ToPublicDocument(d docdbport.Document) v1.Document {
	return v1.Document{
		Collection: d.Collection,
		ID:         d.ID,
		Data:       d.Data,
		Version:    d.Version,
		Mine:       d.Mine,
		CreatedBy:  d.CreatedBy,
		CreatedAt:  ts(d.CreatedAt),
		UpdatedAt:  ts(d.UpdatedAt),
	}
}

func ToPublicFileRules(r domain.FileRules) v1.FileRules {
	out := v1.FileRules{Default: string(r.Default), Buckets: map[string]string{}}
	if out.Default == "" {
		out.Default = string(domain.FilePolicyOwnerWrite)
	}
	for b, p := range r.Buckets {
		out.Buckets[b] = string(p)
	}
	return out
}

func ToDomainFileRules(r v1.FileRules) domain.FileRules {
	out := domain.FileRules{Default: domain.FilePolicy(r.Default), Buckets: map[string]domain.FilePolicy{}}
	for b, p := range r.Buckets {
		out.Buckets[b] = domain.FilePolicy(p)
	}
	return out
}

func ToPublicVisitorFile(v artefactuc.VisitorFileView) v1.VisitorFile {
	f := v.File
	return v1.VisitorFile{
		ID: f.ID, Bucket: f.Bucket, Page: f.Page, Name: f.Name, ContentType: f.ContentType, Size: f.Size,
		SHA256: f.SHA256, Mine: v.Mine, CreatedBy: string(f.CreatedBy), CreatedByName: f.CreatedByName, CreatedAt: ts(f.CreatedAt),
	}
}

func ToPublicDocDBRules(r docdbport.Rules) v1.DocDBRules {
	out := v1.DocDBRules{Default: r.Default, Collections: r.Collections}
	if out.Default == "" {
		out.Default = "owner_write"
	}
	if out.Collections == nil {
		out.Collections = map[string]string{}
	}
	return out
}

func ToDomainQuerySpec(req v1.QueryDocumentsRequest) docdbport.QuerySpec {
	sorts := make([]docdbport.SortField, 0, len(req.Sort))
	for _, s := range req.Sort {
		sorts = append(sorts, docdbport.SortField{Field: s.Field, Dir: s.Dir, Type: s.Type})
	}
	return docdbport.QuerySpec{
		Where:  req.Where,
		Sort:   sorts,
		Limit:  req.Limit,
		Offset: req.Offset,
	}
}

func ToPublicQueryResult(r docdbport.QueryResult) v1.QueryDocumentsResponse {
	items := make([]v1.Document, 0, len(r.Items))
	for _, d := range r.Items {
		items = append(items, ToPublicDocument(d))
	}
	return v1.QueryDocumentsResponse{
		Items: items,
		Total: r.Total,
	}
}

func ParseOptionalFolderID(raw *string) (*domain.FolderID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	fid, err := domain.ParseFolderID(*raw)
	if err != nil {
		return nil, err
	}
	return &fid, nil
}

// ToPublicWarnings converts bundle lint warnings (nil when there are none).
func ToPublicWarnings(ws []domain.FileWarning) []v1.FileWarning {
	if len(ws) == 0 {
		return nil
	}
	out := make([]v1.FileWarning, 0, len(ws))
	for _, w := range ws {
		out = append(out, v1.FileWarning{Path: w.Path, Code: w.Code, Ref: w.Ref, Message: w.Message})
	}
	return out
}

// activeExpiry returns the public access expiry while public access is in force; owners
// also see it while the instance mode caps or cuts their link.
func activeExpiry(a *domain.Artefact, owner bool, now time.Time) *string {
	exp := a.PublicAccessExpiresAt()
	if exp == nil {
		return nil
	}
	level := a.PublicAccessAt(now)
	if owner {
		level = a.ConfiguredPublicAccessAt(now)
	}
	if level == domain.AccessNone {
		return nil
	}
	v := exp.UTC().Format(time.RFC3339)
	return &v
}
