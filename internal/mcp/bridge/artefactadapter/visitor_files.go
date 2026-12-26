package artefactadapter

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

func (a *Adapter) visitorFileArgs(actor domain.Actor, id string) (*adom.Actor, adom.ArtefactID, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, "", err
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, "", err
	}
	return act, aid, nil
}

func visitorFileMap(v artefactuc.VisitorFileView) map[string]any {
	f := v.File
	out := map[string]any{
		"id": f.ID, "bucket": f.Bucket, "page": f.Page, "name": f.Name, "content_type": f.ContentType,
		"size_bytes": f.Size, "sha256": f.SHA256, "mine": v.Mine, "created_at": f.CreatedAt.UTC().Format(time.RFC3339),
	}
	if f.CreatedBy != "" {
		out["created_by"] = string(f.CreatedBy)
		out["created_by_name"] = f.CreatedByName
	}
	return out
}

func fileRulesMap(r adom.FileRules) map[string]any {
	def := string(r.Default)
	if def == "" {
		def = string(adom.FilePolicyOwnerWrite)
	}
	buckets := map[string]string{}
	for b, p := range r.Buckets {
		buckets[b] = string(p)
	}
	return map[string]any{"default": def, "buckets": buckets}
}

func (a *Adapter) SetDataQuota(ctx context.Context, actor domain.Actor, id string, maxBytes int64) (any, error) {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	art, err := a.uc.VisitorFileCmds.SetDataQuota(ctx, act, aid, maxBytes)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"artefact_id": string(art.ID()), "db_max_size_bytes": art.DBMaxSizeBytes(), "db_enabled": art.DBEnabled()}, nil
}

func (a *Adapter) SetVisitorUploads(ctx context.Context, actor domain.Actor, id string, enabled bool) (any, error) {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	art, err := a.uc.VisitorFileCmds.SetVisitorUploads(ctx, act, aid, enabled)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return map[string]any{"artefact_id": string(art.ID()), "uploads_enabled": art.UploadsEnabled()}, nil
}

func (a *Adapter) ListVisitorFiles(ctx context.Context, actor domain.Actor, id, bucket string, mine bool, limit, offset int) (any, error) {
	if limit < 0 || offset < 0 {
		return nil, validationErr("invalid parameter limit or offset: must not be negative")
	}
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if bucket == "" {
		buckets, err := a.uc.VisitorFileQrys.VisitorFileBuckets(ctx, act, aid)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		rules, err := a.uc.VisitorFileQrys.GetFileRules(ctx, act, aid)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		out := make([]map[string]any, 0, len(buckets))
		for _, b := range buckets {
			out = append(out, map[string]any{"bucket": b.Bucket, "policy": string(rules.PolicyFor(b.Bucket)), "files": b.Files, "bytes": b.Bytes})
		}
		return map[string]any{"buckets": out}, nil
	}
	list, err := a.uc.VisitorFileQrys.ListVisitorFiles(ctx, act, aid, artefactuc.VisitorFileListInput{Bucket: bucket, Mine: mine, Limit: limit, Offset: offset})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	items := make([]map[string]any, 0, len(list.Items))
	for _, v := range list.Items {
		items = append(items, visitorFileMap(v))
	}
	out := map[string]any{"bucket": bucket, "files": items, "total": list.Total}
	if next := int64(offset + len(items)); next < list.Total && len(items) > 0 {
		out["next_offset"] = next
	}
	return out, nil
}

func isTextFileType(contentType string) bool {
	base, _, _ := strings.Cut(contentType, ";")
	return base == "text/plain" || base == "text/csv" || base == "application/json"
}

func (a *Adapter) ReadVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) (any, error) {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	v, err := a.uc.VisitorFileQrys.ReadVisitorFile(ctx, act, aid, fileID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := visitorFileMap(v)
	if !isTextFileType(v.File.ContentType) {
		out["content_omitted"] = "binary file: only text, CSV and JSON files are returned"
		return out, nil
	}
	content := v.File.Content
	if len(content) > artefactport.MaxVisitorFileReadBytes {
		cut := artefactport.MaxVisitorFileReadBytes
		for cut > 0 && !utf8.RuneStart(content[cut]) {
			cut--
		}
		content = content[:cut]
		out["truncated"] = true
	}
	out["content"] = string(content)
	return out, nil
}

func (a *Adapter) DeleteVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) error {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return sanitizeErr(err)
	}
	return sanitizeErr(a.uc.VisitorFileCmds.DeleteVisitorFile(ctx, act, aid, fileID))
}

func (a *Adapter) FilesGetRules(ctx context.Context, actor domain.Actor, id string) (any, error) {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	r, err := a.uc.VisitorFileQrys.GetFileRules(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return fileRulesMap(r), nil
}

func (a *Adapter) FilesSetRules(ctx context.Context, actor domain.Actor, id string, rules artefactport.FileRules) (any, error) {
	act, aid, err := a.visitorFileArgs(actor, id)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	in := adom.FileRules{Default: adom.FilePolicy(rules.Default), Buckets: map[string]adom.FilePolicy{}}
	for b, p := range rules.Buckets {
		in.Buckets[b] = adom.FilePolicy(p)
	}
	r, err := a.uc.VisitorFileCmds.SetFileRules(ctx, act, aid, in)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return fileRulesMap(r), nil
}
