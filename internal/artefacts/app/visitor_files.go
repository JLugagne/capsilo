package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

const defaultDataQuotaBytes int64 = 10 << 20

var (
	_ artefactuc.VisitorFileCommands = (*App)(nil)
	_ artefactuc.VisitorFileQueries  = (*App)(nil)
	_ artefactuc.VisitorFileRender   = (*App)(nil)
)

func (a *App) SetVisitorUploads(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, enabled bool) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	if art.UploadsEnabled() == enabled {
		return art, nil
	}
	if enabled {
		if a.visitorFiles == nil {
			return nil, domain.ErrUploadsDisabled
		}
		if err := a.requireStorageHeadroom(ctx, art.OwnerID()); err != nil {
			return nil, err
		}
	}
	art.SetUploadsEnabled(enabled, a.now())
	if err := a.artefacts.Update(ctx, art); err != nil {
		return nil, err
	}
	action := domain.EventUploadsDisable
	if enabled {
		action = domain.EventUploadsEnable
	}
	a.recordEvent(ctx, art.ID(), actor, action, nil)
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) SetDataQuota(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, maxBytes int64) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	if err := a.prepareDataQuota(ctx, art, maxBytes); err != nil {
		return nil, err
	}
	if err := a.artefacts.Update(ctx, art); err != nil {
		return nil, err
	}
	if art.DBEnabled() && a.docdb != nil {
		if _, err := a.docdb.UpdateQuota(ctx, art.ID(), maxBytes); err != nil {
			return nil, err
		}
	}
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) prepareDataQuota(ctx context.Context, art *domain.Artefact, maxBytes int64) error {
	if maxBytes > art.DataQuotaBytes(a.defaultDataQuota()) {
		if err := a.requireStorageHeadroom(ctx, art.OwnerID()); err != nil {
			return err
		}
	}
	if a.quotas != nil {
		if limit, err := a.quotaLimit(ctx, art.OwnerID()); err != nil {
			return err
		} else if limit > 0 && maxBytes > limit {
			return domain.ErrStorageQuotaExceeded
		}
	}
	return art.SetDataQuotaBytes(maxBytes, a.hardDataQuota, a.now())
}

func (a *App) SetFileRules(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, rules domain.FileRules) (domain.FileRules, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return domain.FileRules{}, err
	}
	if err := art.SetFileRules(rules, a.now()); err != nil {
		return domain.FileRules{}, err
	}
	if err := a.artefacts.SetFileRules(ctx, art.ID(), art.FileRules()); err != nil {
		return domain.FileRules{}, err
	}
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art.FileRules(), nil
}

func (a *App) GetFileRules(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (domain.FileRules, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return domain.FileRules{}, err
	}
	return art.FileRules(), nil
}

func (a *App) DeleteVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) error {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return err
	}
	if a.visitorFiles == nil {
		return domain.ErrFileNotFound
	}
	fid, err := domain.ParseVisitorFileID(fileID)
	if err != nil {
		return err
	}
	return a.visitorFiles.Delete(ctx, art.ID(), fid)
}

func (a *App) VisitorFileBuckets(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	if a.visitorFiles == nil {
		return []visitorfilerepo.BucketUsage{}, nil
	}
	return a.visitorFiles.Buckets(ctx, art.ID())
}

func (a *App) ListVisitorFiles(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.VisitorFileListInput) (artefactuc.VisitorFileList, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return artefactuc.VisitorFileList{}, err
	}
	return a.listVisitorFiles(ctx, art, role, actor.UserID, in)
}

func (a *App) GetVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) (artefactuc.VisitorFileView, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visibleFile(ctx, art, role, actor.UserID, "", fileID, false)
	return viewFor(f, role, actor.UserID), err
}

func (a *App) ReadVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) (artefactuc.VisitorFileView, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visibleFile(ctx, art, role, actor.UserID, "", fileID, true)
	return viewFor(f, role, actor.UserID), err
}

func (a *App) UploadVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, bucket, name string, data []byte) (artefactuc.VisitorFileView, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if caller.UserID == "" {
		return artefactuc.VisitorFileView{}, domain.ErrSignInRequired
	}
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return artefactuc.VisitorFileView{}, domain.ErrForbidden
	}
	if !art.UploadsEnabled() || a.visitorFiles == nil {
		return artefactuc.VisitorFileView{}, domain.ErrUploadsDisabled
	}
	if err := domain.ValidateBucket(bucket); err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if !art.FileRules().AccessFor(bucket, caller.Role, caller.UserID).Upload {
		return artefactuc.VisitorFileView{}, domain.ErrFilePolicyDenied
	}
	f, err := domain.NewVisitorFile(art.ID(), bucket, name, caller.UserID, caller.DisplayName, data, a.visitorMaxBytes, a.now())
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if err := a.visitorFiles.Create(ctx, f, art.DataQuotaBytes(a.defaultDataQuota())); err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f.Content = nil
	return viewFor(f, caller.Role, caller.UserID), nil
}

func (a *App) ListVisitorFilesForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, in artefactuc.VisitorFileListInput) (artefactuc.VisitorFileList, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileList{}, err
	}
	return a.listVisitorFiles(ctx, art, caller.Role, caller.UserID, in)
}

func (a *App) GetVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, bucket, fileID string) (artefactuc.VisitorFileView, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if err := domain.ValidateBucket(bucket); err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visibleFile(ctx, art, caller.Role, caller.UserID, bucket, fileID, false)
	return viewFor(f, caller.Role, caller.UserID), err
}

func (a *App) DeleteVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, bucket, fileID string) error {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return err
	}
	if err := domain.ValidateBucket(bucket); err != nil {
		return err
	}
	stored, err := a.visibleFile(ctx, art, caller.Role, caller.UserID, bucket, fileID, false)
	if err != nil {
		return err
	}
	if caller.UserID == "" {
		return domain.ErrSignInRequired
	}
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return domain.ErrForbidden
	}
	privileged := caller.Role.AtLeast(domain.RoleEditor)
	if !art.UploadsEnabled() && !privileged {
		return domain.ErrUploadsDisabled
	}
	if !art.FileRules().AccessFor(bucket, caller.Role, caller.UserID).CanDelete(stored) {
		return domain.ErrFilePolicyDenied
	}
	return a.visitorFiles.Delete(ctx, art.ID(), stored.ID)
}

func (a *App) OpenVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, fileID string) (artefactuc.VisitorFileView, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visibleFile(ctx, art, caller.Role, caller.UserID, "", fileID, true)
	return viewFor(f, caller.Role, caller.UserID), err
}

func (a *App) StatVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, fileID string) (artefactuc.VisitorFileView, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visibleFile(ctx, art, caller.Role, caller.UserID, "", fileID, false)
	return viewFor(f, caller.Role, caller.UserID), err
}

func (a *App) OpenVisitorFileRangeForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderFileCaller, fileID string, start, length int64) (artefactuc.VisitorFileView, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if a.visitorFiles == nil {
		return artefactuc.VisitorFileView{}, domain.ErrFileNotFound
	}
	fid, err := domain.ParseVisitorFileID(fileID)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	f, err := a.visitorFiles.OpenRange(ctx, art.ID(), fid, start, length)
	if err != nil {
		return artefactuc.VisitorFileView{}, err
	}
	if !art.FileRules().AccessFor(f.Bucket, caller.Role, caller.UserID).CanSee(f) {
		return artefactuc.VisitorFileView{}, domain.ErrFileNotFound
	}
	return viewFor(f, caller.Role, caller.UserID), nil
}

func (a *App) defaultDataQuota() int64 {
	if a.dataQuota > 0 {
		return a.dataQuota
	}
	return defaultDataQuotaBytes
}

func (a *App) listVisitorFiles(ctx context.Context, art *domain.Artefact, role domain.Role, user domain.UserID, in artefactuc.VisitorFileListInput) (artefactuc.VisitorFileList, error) {
	if err := domain.ValidateBucket(in.Bucket); err != nil {
		return artefactuc.VisitorFileList{}, err
	}
	empty := artefactuc.VisitorFileList{Items: []artefactuc.VisitorFileView{}}
	if a.visitorFiles == nil {
		return empty, nil
	}
	access := art.FileRules().AccessFor(in.Bucket, role, user)
	filter := visitorfilerepo.ListFilter{Bucket: in.Bucket, Limit: in.Limit, Offset: in.Offset}
	if in.Mine || access.ReadOwnOnly {
		if user == "" {
			return empty, nil
		}
		filter.CreatedBy = user
	}
	page, err := a.visitorFiles.List(ctx, art.ID(), filter)
	if err != nil {
		return artefactuc.VisitorFileList{}, err
	}
	out := artefactuc.VisitorFileList{Items: make([]artefactuc.VisitorFileView, 0, len(page.Items)), Total: page.Total}
	for _, f := range page.Items {
		out.Items = append(out.Items, viewFor(f, role, user))
	}
	return out, nil
}

func (a *App) visibleFile(ctx context.Context, art *domain.Artefact, role domain.Role, user domain.UserID, bucket, fileID string, withContent bool) (domain.VisitorFile, error) {
	if a.visitorFiles == nil {
		return domain.VisitorFile{}, domain.ErrFileNotFound
	}
	fid, err := domain.ParseVisitorFileID(fileID)
	if err != nil {
		return domain.VisitorFile{}, err
	}
	var f domain.VisitorFile
	if withContent {
		f, err = a.visitorFiles.Open(ctx, art.ID(), fid)
	} else {
		f, err = a.visitorFiles.Find(ctx, art.ID(), fid)
	}
	if err != nil {
		return domain.VisitorFile{}, err
	}
	if (bucket != "" && f.Bucket != bucket) || !art.FileRules().AccessFor(f.Bucket, role, user).CanSee(f) {
		return domain.VisitorFile{}, domain.ErrFileNotFound
	}
	return f, nil
}

func viewFor(f domain.VisitorFile, role domain.Role, user domain.UserID) artefactuc.VisitorFileView {
	v := artefactuc.VisitorFileView{File: f, Mine: user != "" && f.CreatedBy == user}
	if !role.AtLeast(domain.RoleEditor) {
		v.File.CreatedBy = ""
		v.File.CreatedByName = ""
	}
	return v
}
