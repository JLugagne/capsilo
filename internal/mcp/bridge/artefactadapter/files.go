package artefactadapter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

const (
	maxContentBytes  = 200 << 10
	defaultReadLines = 2000
	defaultListLimit = 50
	maxListLimit     = 200
)

var textMIMEs = map[string]bool{
	"application/javascript":    true,
	"application/json":          true,
	"application/manifest+json": true,
	"application/xml":           true,
	"image/svg+xml":             true,
}

func isText(f adom.ArtefactFile) bool {
	mime, _, _ := strings.Cut(f.MIMEType, ";")
	if strings.HasPrefix(mime, "text/") || textMIMEs[mime] {
		return true
	}
	if mime == "application/wasm" || strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "font/") {
		return false
	}
	return utf8.Valid(f.Content) && !bytes.ContainsRune(f.Content, 0)
}

func fileSHA(f adom.ArtefactFile) string {
	if f.SHA256 != "" {
		return f.SHA256
	}
	h := sha256.Sum256(f.Content)
	return hex.EncodeToString(h[:])
}

func manifestEntry(f adom.ArtefactFile) map[string]any {
	size := f.SizeBytes
	if size == 0 {
		size = int64(len(f.Content))
	}
	item := map[string]any{
		"path":       f.Path,
		"mime_type":  f.MIMEType,
		"size_bytes": size,
		"sha256":     fileSHA(f),
	}
	if f.GeneratedFrom != "" {
		item["generated_from"] = f.GeneratedFrom
	}
	return item
}

func normalizePath(raw string) (string, error) {
	p, err := adom.NormalizeFilePath(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
	if err != nil {
		return "", wrapDomainErr("invalid file path "+raw, adom.ErrInvalidFilePath)
	}
	return p, nil
}

func findFile(files []adom.ArtefactFile, path string) (adom.ArtefactFile, bool) {
	i := slices.IndexFunc(files, func(f adom.ArtefactFile) bool { return f.Path == path })
	if i < 0 {
		return adom.ArtefactFile{}, false
	}
	return files[i], true
}

func (a *Adapter) loadDetail(ctx context.Context, actor domain.Actor, ref string, version *int) (*adom.Actor, *artefactuc.ArtefactDetail, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, nil, err
	}
	aid, err := parseArtefactRef(ref)
	if err != nil {
		return nil, nil, err
	}
	d, err := a.uc.ArtefactQrys.GetArtefact(ctx, act, aid, version)
	if err != nil {
		return nil, nil, sanitizeErr(err)
	}
	return act, d, nil
}

// GetArtefact returns metadata, pages and the file manifest. Contents are added only
// for the requested paths, or for every file with IncludeContent, until
// maxContentBytes; files left out are flagged and truncated is set.
func (a *Adapter) GetArtefact(ctx context.Context, actor domain.Actor, in artefactport.ArtefactRead) (any, error) {
	_, d, err := a.loadDetail(ctx, actor, in.ArtefactID, in.Version)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	wanted := map[string]bool{}
	var missing []string
	for _, raw := range in.Paths {
		p, err := normalizePath(raw)
		if err != nil {
			return nil, sanitizeErr(err)
		}
		if _, ok := findFile(d.Files, p); !ok {
			missing = append(missing, raw)
			continue
		}
		wanted[p] = true
	}
	budget := maxContentBytes
	truncated := false
	files := make([]map[string]any, 0, len(d.Files))
	for _, f := range d.Files {
		item := manifestEntry(f)
		if in.IncludeContent || wanted[f.Path] {
			key, val := "content", string(f.Content)
			if !isText(f) {
				key, val = "content_base64", base64.StdEncoding.EncodeToString(f.Content)
			}
			if len(val) > budget {
				item["content_omitted"] = "output cap reached: use read_file"
				truncated = true
			} else {
				item[key] = val
				budget -= len(val)
			}
		}
		files = append(files, item)
	}
	out := a.detailHeader(d)
	out["files"] = files
	out["truncated"] = truncated
	if len(missing) > 0 {
		out["missing_paths"] = missing
	}
	return out, nil
}

// ReadFile returns a line range of one text file, or a small binary file as base64.
// Requires editor+ role (source files are not exposed to readers/contributors).
func (a *Adapter) ReadFile(ctx context.Context, actor domain.Actor, in artefactport.FileRead) (any, error) {
	_, d, err := a.loadDetail(ctx, actor, in.ArtefactID, in.Version)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if !d.Role.AtLeast(adom.RoleEditor) {
		return nil, sanitizeErr(adom.ErrForbidden)
	}
	p, err := normalizePath(in.Path)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	f, ok := findFile(d.Files, p)
	if !ok {
		return nil, wrapDomainErr("file "+p+" not found in version "+fmt.Sprint(d.Version.VersionNum()), adom.ErrFileNotFound)
	}
	out := manifestEntry(f)
	out["version"] = d.Version.VersionNum()
	if !isText(f) {
		enc := base64.StdEncoding.EncodeToString(f.Content)
		if len(enc) > maxContentBytes {
			return nil, validationErr(fmt.Sprintf("binary file %s is too large for read_file (%d bytes)", p, len(f.Content)))
		}
		out["content_base64"] = enc
		return out, nil
	}
	if in.Offset < 0 || in.Limit < 0 {
		return nil, validationErr("invalid parameter offset or limit: must not be negative")
	}
	offset, limit := max(in.Offset, 1), in.Limit
	if limit == 0 {
		limit = defaultReadLines
	}
	lines := strings.SplitAfter(string(f.Content), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	out["total_lines"] = len(lines)
	out["offset"] = offset
	var b strings.Builder
	n := 0
	truncated := false
	for i := offset - 1; i < len(lines) && n < limit; i++ {
		if b.Len()+len(lines[i]) > maxContentBytes && n > 0 {
			truncated = true
			break
		}
		b.WriteString(lines[i])
		n++
	}
	out["line_count"] = n
	out["content"] = b.String()
	next := offset + n
	out["truncated"] = truncated || next <= len(lines)
	if next <= len(lines) {
		out["next_offset"] = next
	}
	return out, nil
}

func (a *Adapter) CreateArtefact(ctx context.Context, actor domain.Actor, in artefactport.ArtefactCreate) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	kind, err := adom.ParseArtefactKind(in.Kind)
	if err != nil {
		return nil, wrapDomainErr("invalid parameter kind", adom.ErrInvalidKind)
	}
	fid, err := optFolder(in.FolderID)
	if err != nil {
		return nil, wrapDomainErr("invalid parameter folder_id", adom.ErrInvalidID)
	}
	df, err := toDomainFiles(in.Files)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pages, err := toDomainPages(in.Pages)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.ArtefactCmds.CreateArtefact(ctx, act, artefactuc.CreateArtefactInput{
		Kind:           kind,
		Title:          in.Title,
		Description:    in.Description,
		FolderID:       fid,
		EntryFile:      in.EntryFile,
		DBEnabled:      in.DBEnabled,
		DBMaxSizeBytes: in.DBMaxSizeBytes,
		Message:        in.Message,
		Files:          df,
		Pages:          pages,
		Origin:         mcpOrigin(in.Origin),
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) UpdateArtefactFiles(ctx context.Context, actor domain.Actor, in artefactport.FilesUpdate) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	aid, err := parseArtefactRef(in.ArtefactID)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	df, err := toDomainFiles(in.Files)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	d, err := a.uc.ArtefactCmds.PublishVersion(ctx, act, aid, artefactuc.UpdateFilesInput{
		Mode:            in.Mode,
		Message:         in.Message,
		Files:           df,
		DeletePaths:     in.DeletePaths,
		ExpectedVersion: in.ExpectedVersion,
		Origin:          mcpOrigin(in.Origin),
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

// EditArtefactFile applies a string replacement to one text file of the current
// version and publishes it in patch mode, pinned to the version it read so a
// concurrent publish fails as stale instead of being overwritten.
func (a *Adapter) EditArtefactFile(ctx context.Context, actor domain.Actor, in artefactport.FileEdit) (any, error) {
	if in.OldString == "" {
		return nil, validationErr("missing required parameter: old_string")
	}
	if in.OldString == in.NewString {
		return nil, validationErr("old_string and new_string are identical: nothing to edit")
	}
	act, d, err := a.loadDetail(ctx, actor, in.ArtefactID, nil)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if !d.Role.AtLeast(adom.RoleEditor) {
		return nil, sanitizeErr(adom.ErrForbidden)
	}
	current := d.Version.VersionNum()
	if in.ExpectedVersion > 0 && in.ExpectedVersion != current {
		return nil, wrapDomainErr(fmt.Sprintf("expected_version %d is not the current version %d", in.ExpectedVersion, current), adom.ErrStaleVersion)
	}
	p, err := normalizePath(in.Path)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	f, ok := findFile(d.Files, p)
	if !ok {
		return nil, wrapDomainErr("file "+p+" not found: create it with update_artefact_files", adom.ErrFileNotFound)
	}
	if f.GeneratedFrom != "" {
		return nil, validationErr("file " + p + " is generated from " + f.GeneratedFrom + " on every publish: edit the source file instead")
	}
	if !isText(f) {
		return nil, validationErr("file " + p + " is binary: replace it with update_artefact_files")
	}
	if sum := fileSHA(f); in.ExpectedSHA256 != "" && !strings.EqualFold(in.ExpectedSHA256, sum) {
		return nil, validationErr("expected_sha256 does not match the current content of " + p + " (sha256 " + sum + "): read the file again")
	}
	content := string(f.Content)
	n := strings.Count(content, in.OldString)
	switch {
	case n == 0:
		return nil, validationErr("old_string not found in " + p + ": read the file again and copy the exact text, whitespace included")
	case n > 1 && !in.ReplaceAll:
		return nil, validationErr(fmt.Sprintf("old_string found %d times in %s: add surrounding context to make it unique, or set replace_all", n, p))
	}
	updated := strings.Replace(content, in.OldString, in.NewString, 1)
	if in.ReplaceAll {
		updated = strings.ReplaceAll(content, in.OldString, in.NewString)
	}
	msg := in.Message
	if strings.TrimSpace(msg) == "" {
		msg = "Edited " + p
	}
	res, err := a.uc.ArtefactCmds.PublishVersion(ctx, act, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode:            adom.UploadModePatch,
		Message:         msg,
		Files:           []adom.ArtefactFile{{Path: p, MIMEType: f.MIMEType, Content: []byte(updated)}},
		ExpectedVersion: current,
		Origin:          mcpOrigin(in.Origin),
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := a.publishResultMap(res)
	out["replacements"] = n
	return out, nil
}

func (a *Adapter) ListArtefacts(ctx context.Context, actor domain.Actor, in artefactport.ArtefactList) (any, error) {
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if in.Limit < 0 || in.Offset < 0 {
		return nil, validationErr("invalid parameter limit or offset: must not be negative")
	}
	project := strings.TrimSpace(in.Project)
	var list []artefactuc.ArtefactSummary
	switch {
	case project != "" && (in.FolderID != nil || in.PublicOnly):
		return nil, validationErr("invalid parameter project: it cannot be combined with folder_id or public_only")
	case project != "":
		if a.uc.ProjectQrys == nil {
			return nil, errProjectsUnavailable
		}
		list, err = a.uc.ProjectQrys.ListByProject(ctx, act, project)
	case in.PublicOnly:
		list, err = a.uc.ArtefactQrys.ListMyPublicArtefacts(ctx, act)
	default:
		list, err = a.listOwnedAndShared(ctx, act, in)
	}
	if err != nil {
		return nil, sanitizeErr(err)
	}
	limit := in.Limit
	if limit == 0 {
		limit = defaultListLimit
	}
	limit = min(limit, maxListLimit)
	start := min(in.Offset, len(list))
	end := min(start+limit, len(list))
	items := make([]map[string]any, 0, end-start)
	for _, s := range list[start:end] {
		m := a.summaryMap(s)
		m["owned"] = s.Artefact.OwnerID() == act.UserID
		items = append(items, m)
	}
	out := map[string]any{"artefacts": items, "total": len(list)}
	if end < len(list) {
		out["next_offset"] = end
	}
	return out, nil
}

func (a *Adapter) listOwnedAndShared(ctx context.Context, act *adom.Actor, in artefactport.ArtefactList) ([]artefactuc.ArtefactSummary, error) {
	fid, err := optFolder(in.FolderID)
	if err != nil {
		return nil, wrapDomainErr("invalid parameter folder_id", adom.ErrInvalidID)
	}
	list, err := a.uc.ArtefactQrys.ListMyArtefacts(ctx, act, fid, false)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	if !in.IncludeShared || fid != nil {
		return list, nil
	}
	shared, err := a.uc.ArtefactQrys.ListSharedWithMe(ctx, act)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return append(list, shared...), nil
}
