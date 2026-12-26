package artefactadapter

import (
	"context"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
)

func toFileCaller(c artefactport.FileCaller) (artefactuc.RenderFileCaller, error) {
	r, err := adom.ParseRole(c.Role)
	if err != nil {
		return artefactuc.RenderFileCaller{}, domain.ErrForbidden
	}
	out := artefactuc.RenderFileCaller{Role: r, DisplayName: c.DisplayName}
	if c.UserID != "" {
		uid, err := adom.ParseUserID(c.UserID)
		if err != nil {
			return artefactuc.RenderFileCaller{}, domain.ErrForbidden
		}
		out.UserID = uid
	}
	return out, nil
}

func toVisitorFile(v artefactuc.VisitorFileView) artefactport.VisitorFile {
	f := v.File
	return artefactport.VisitorFile{
		ID: f.ID, Bucket: f.Bucket, Page: f.Page, Name: f.Name, ContentType: f.ContentType, Size: f.Size,
		SHA256: f.SHA256, Mine: v.Mine, CreatedByName: f.CreatedByName, CreatedAt: f.CreatedAt, Content: f.Content,
	}
}

func (a *Adapter) fileArgs(artefactID string, caller artefactport.FileCaller) (adom.ArtefactID, artefactuc.RenderFileCaller, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return "", artefactuc.RenderFileCaller{}, domain.ErrNotFound
	}
	fc, err := toFileCaller(caller)
	return aid, fc, err
}

func (a *Adapter) UploadVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, name string, data []byte) (artefactport.VisitorFile, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	v, err := a.qrys.UploadVisitorFileForRender(ctx, aid, fc, bucket, name, data)
	if err != nil {
		return artefactport.VisitorFile{}, mapErr(err)
	}
	return toVisitorFile(v), nil
}

func (a *Adapter) ListVisitorFiles(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket string, opts artefactport.FileListOptions) (artefactport.FileList, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.FileList{}, err
	}
	list, err := a.qrys.ListVisitorFilesForRender(ctx, aid, fc, artefactuc.VisitorFileListInput{Bucket: bucket, Mine: opts.Mine, Limit: opts.Limit, Offset: opts.Offset})
	if err != nil {
		return artefactport.FileList{}, mapErr(err)
	}
	out := artefactport.FileList{Items: make([]artefactport.VisitorFile, 0, len(list.Items)), Total: list.Total}
	for _, v := range list.Items {
		out.Items = append(out.Items, toVisitorFile(v))
	}
	return out, nil
}

func (a *Adapter) GetVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) (artefactport.VisitorFile, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	v, err := a.qrys.GetVisitorFileForRender(ctx, aid, fc, bucket, fileID)
	if err != nil {
		return artefactport.VisitorFile{}, mapErr(err)
	}
	return toVisitorFile(v), nil
}

func (a *Adapter) DeleteVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) error {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return err
	}
	return mapErr(a.qrys.DeleteVisitorFileForRender(ctx, aid, fc, bucket, fileID))
}

func (a *Adapter) OpenVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	v, err := a.qrys.OpenVisitorFileForRender(ctx, aid, fc, fileID)
	if err != nil {
		return artefactport.VisitorFile{}, mapErr(err)
	}
	return toVisitorFile(v), nil
}

func (a *Adapter) StatVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	v, err := a.qrys.StatVisitorFileForRender(ctx, aid, fc, fileID)
	if err != nil {
		return artefactport.VisitorFile{}, mapErr(err)
	}
	return toVisitorFile(v), nil
}

func (a *Adapter) OpenVisitorFileRange(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string, start, length int64) (artefactport.VisitorFile, error) {
	aid, fc, err := a.fileArgs(artefactID, caller)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	v, err := a.qrys.OpenVisitorFileRangeForRender(ctx, aid, fc, fileID, start, length)
	if err != nil {
		return artefactport.VisitorFile{}, mapErr(err)
	}
	return toVisitorFile(v), nil
}
