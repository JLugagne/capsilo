// Package artefactadapter bridges renderer to artefacts file and isolated DocDB use cases.
package artefactadapter

import (
	"context"
	"encoding/json"
	"errors"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
)

type Adapter struct {
	qrys artefactuc.RenderQueries
}

var _ artefactport.Artefacts = (*Adapter)(nil)

func New(qrys artefactuc.RenderQueries) *Adapter { return &Adapter{qrys: qrys} }

func (a *Adapter) GetPublicAccess(ctx context.Context, artefactID string) (string, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return "none", domain.ErrNotFound
	}
	lvl, err := a.qrys.GetPublicAccessForRender(ctx, aid)
	if err != nil {
		return "none", mapErr(err)
	}
	return string(lvl), nil
}

func (a *Adapter) PublicGate(ctx context.Context, artefactID string) (artefactport.PublicGate, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.PublicGate{Level: "none"}, domain.ErrNotFound
	}
	gate, err := a.qrys.PublicRenderGateForRender(ctx, aid)
	if err != nil {
		return artefactport.PublicGate{Level: "none"}, mapErr(err)
	}
	return artefactport.PublicGate{Level: string(gate.Level), Binding: gate.Binding, ExpiresAt: gate.ExpiresAt}, nil
}

func (a *Adapter) VerifyPublicPassword(ctx context.Context, artefactID, password string) (artefactport.PublicGate, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.PublicGate{Level: "none"}, domain.ErrNotFound
	}
	gate, err := a.qrys.VerifyPublicPasswordForRender(ctx, aid, password)
	if err != nil {
		return artefactport.PublicGate{Level: "none"}, mapErr(err)
	}
	return artefactport.PublicGate{Level: string(gate.Level), Binding: gate.Binding, ExpiresAt: gate.ExpiresAt}, nil
}

func (a *Adapter) GetPages(ctx context.Context, artefactID string, versionNum int) ([]artefactport.Page, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	pages, err := a.qrys.GetPagesForRender(ctx, aid, versionNum)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]artefactport.Page, len(pages))
	for i, p := range pages {
		out[i] = artefactport.Page{Slug: p.Slug, Title: p.Title, Dir: p.Dir}
	}
	return out, nil
}

func (a *Adapter) GetTitle(ctx context.Context, artefactID string, versionNum int) (string, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return "", domain.ErrNotFound
	}
	title, err := a.qrys.GetTitleForRender(ctx, aid, versionNum)
	if err != nil {
		return "", mapErr(err)
	}
	return title, nil
}

func (a *Adapter) RecordView(ctx context.Context, artefactID string) error {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return domain.ErrNotFound
	}
	return mapErr(a.qrys.RecordViewForRender(ctx, aid))
}

func (a *Adapter) GetFile(ctx context.Context, artefactID, filePath string, versionNum int) (artefactport.File, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.File{}, domain.ErrNotFound
	}
	rf, err := a.qrys.GetFileForRender(ctx, aid, filePath, versionNum)
	if err != nil {
		return artefactport.File{}, mapErr(err)
	}
	out := artefactport.File{
		Path:       rf.File.Path,
		MIMEType:   rf.File.MIMEType,
		Content:    rf.File.Content,
		SHA256:     rf.File.SHA256,
		VersionNum: rf.VersionNum,
		Title:      rf.Title,
	}
	if rf.Page != nil {
		out.PageSlug = rf.Page.Slug
		out.PageDir = rf.Page.Dir
		out.DataPrefix = rf.Page.DataPrefix()
	}
	return out, nil
}

func (a *Adapter) DocDBStats(ctx context.Context, artefactID string) (artefactport.DocDBStats, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.DocDBStats{}, domain.ErrNotFound
	}
	st, err := a.qrys.DocDBStatsForRender(ctx, aid)
	if err != nil {
		return artefactport.DocDBStats{}, mapErr(err)
	}
	cols := make([]artefactport.CollectionStat, 0, len(st.Collections))
	for _, c := range st.Collections {
		cols = append(cols, artefactport.CollectionStat{Name: c.Name, Count: c.Count})
	}
	return artefactport.DocDBStats{
		ArtefactID:   artefactID,
		UsedBytes:    st.UsedBytes,
		MaxSizeBytes: st.MaxSizeBytes,
		Collections:  cols,
	}, nil
}

func toRenderCaller(c artefactport.Caller) (artefactuc.RenderCaller, error) {
	r, err := adom.ParseRole(c.Role)
	if err != nil {
		return artefactuc.RenderCaller{}, domain.ErrForbidden
	}
	return artefactuc.RenderCaller{Role: r, Principal: c.Principal}, nil
}

func (a *Adapter) ListDocuments(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, opts artefactport.ListOptions) ([]artefactport.Document, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return nil, err
	}
	docs, err := a.qrys.ListDocumentsForRender(ctx, aid, rc, collection, docdbport.ListOptions{
		Filter: opts.Filter,
		Limit:  opts.Limit,
		Offset: opts.Offset,
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]artefactport.Document, 0, len(docs))
	for _, d := range docs {
		out = append(out, toDoc(d))
	}
	return out, nil
}

func (a *Adapter) QueryDocuments(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, spec artefactport.QuerySpec) (artefactport.QueryResult, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.QueryResult{}, domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return artefactport.QueryResult{}, err
	}
	sorts := make([]docdbport.SortField, 0, len(spec.Sort))
	for _, s := range spec.Sort {
		sorts = append(sorts, docdbport.SortField{Field: s.Field, Dir: s.Dir, Type: s.Type})
	}
	res, err := a.qrys.QueryDocumentsForRender(ctx, aid, rc, collection, docdbport.QuerySpec{
		Where:  spec.Where,
		Sort:   sorts,
		Limit:  spec.Limit,
		Offset: spec.Offset,
	})
	if err != nil {
		return artefactport.QueryResult{}, mapErr(err)
	}
	items := make([]artefactport.Document, 0, len(res.Items))
	for _, d := range res.Items {
		items = append(items, toDoc(d))
	}
	return artefactport.QueryResult{Items: items, Total: res.Total}, nil
}

func (a *Adapter) GetDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) (artefactport.Document, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.Document{}, domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return artefactport.Document{}, err
	}
	d, err := a.qrys.GetDocumentForRender(ctx, aid, rc, collection, docID)
	if err != nil {
		return artefactport.Document{}, mapErr(err)
	}
	return toDoc(d), nil
}

func (a *Adapter) PutDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string, data json.RawMessage, expectedVersion *int) (artefactport.Document, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.Document{}, domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return artefactport.Document{}, err
	}
	d, err := a.qrys.PutDocumentForRender(ctx, aid, rc, collection, docID, data, expectedVersion)
	if err != nil {
		return artefactport.Document{}, mapErr(err)
	}
	return toDoc(d), nil
}

func (a *Adapter) DeleteDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) error {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return err
	}
	return mapErr(a.qrys.DeleteDocumentForRender(ctx, aid, rc, collection, docID))
}

func (a *Adapter) DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.Change{}, domain.ErrNotFound
	}
	ch, err := a.qrys.DocumentChangeForRender(ctx, aid, collection, docID, withDocument)
	if errors.Is(err, adom.ErrNotFound) {
		return artefactport.Change{}, domain.ErrNotFound
	}
	if err != nil {
		return artefactport.Change{}, err
	}
	out := artefactport.Change{ReadOwn: ch.ReadOwn}
	if ch.Document != nil {
		d := toDoc(*ch.Document)
		out.Document = &d
		out.CreatedBy = ch.Document.CreatedBy
	}
	return out, nil
}

func toDoc(d docdbport.Document) artefactport.Document {
	return artefactport.Document{
		Collection: d.Collection,
		ID:         d.ID,
		Data:       d.Data,
		Version:    d.Version,
		Mine:       d.Mine,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

func (a *Adapter) LoadCRDT(ctx context.Context, artefactID, name string, since int64) (artefactport.CRDTState, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.CRDTState{}, domain.ErrNotFound
	}
	st, err := a.qrys.LoadCRDTForRender(ctx, aid, name, since)
	if err != nil {
		return artefactport.CRDTState{}, mapErr(err)
	}
	out := artefactport.CRDTState{
		Snapshot:    st.Snapshot,
		SnapshotSeq: st.SnapshotSeq,
		HeadSeq:     st.HeadSeq,
		Updates:     make([]artefactport.CRDTUpdate, 0, len(st.Updates)),
		Compact:     st.NeedsCompaction(),
	}
	for _, u := range st.Updates {
		out.Updates = append(out.Updates, artefactport.CRDTUpdate{Seq: u.Seq, Update: u.Data})
	}
	return out, nil
}

func (a *Adapter) AppendCRDT(ctx context.Context, artefactID string, caller artefactport.Caller, name string, update []byte) (artefactport.CRDTAppend, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return artefactport.CRDTAppend{}, domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return artefactport.CRDTAppend{}, err
	}
	res, err := a.qrys.AppendCRDTForRender(ctx, aid, rc, name, update)
	if err != nil {
		return artefactport.CRDTAppend{}, mapErr(err)
	}
	return artefactport.CRDTAppend{Seq: res.Seq, Compact: res.Compact}, nil
}

func (a *Adapter) CompactCRDT(ctx context.Context, artefactID string, caller artefactport.Caller, name string, snapshot []byte, uptoSeq int64) error {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return domain.ErrNotFound
	}
	rc, err := toRenderCaller(caller)
	if err != nil {
		return err
	}
	return mapErr(a.qrys.CompactCRDTForRender(ctx, aid, rc, name, snapshot, uptoSeq))
}

func (a *Adapter) CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error) {
	aid, err := adom.ParseArtefactID(artefactID)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	data, err := a.qrys.CRDTUpdateForRender(ctx, aid, name, seq)
	if err != nil {
		return nil, mapErr(err)
	}
	return data, nil
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, adom.ErrPublicPasswordRequired):
		return domain.ErrPasswordRequired
	case errors.Is(err, adom.ErrPublicPasswordInvalid):
		return domain.ErrPasswordInvalid
	case errors.Is(err, adom.ErrCRDTCompaction):
		return domain.ErrCRDTCompaction
	case errors.Is(err, adom.ErrCRDTStaleSnapshot):
		return domain.ErrCRDTStale
	case errors.Is(err, adom.ErrCRDTTooLarge):
		return domain.ErrCRDTTooLarge
	case errors.Is(err, adom.ErrInvalidCRDTDoc):
		return domain.ErrCRDTInvalidDoc
	case errors.Is(err, adom.ErrCRDTTooManyDocs):
		return domain.ErrCRDTTooManyDocs
	case errors.Is(err, adom.ErrDocDBPolicyDenied):
		return domain.ErrPolicyDenied
	case errors.Is(err, adom.ErrUploadsDisabled):
		return domain.ErrUploadsDisabled
	case errors.Is(err, adom.ErrSignInRequired):
		return domain.ErrSignInRequired
	case errors.Is(err, adom.ErrFilePolicyDenied):
		return domain.ErrFilePolicyDenied
	case errors.Is(err, adom.ErrFileNotFound):
		return domain.ErrFileNotFound
	case errors.Is(err, adom.ErrInvalidBucket):
		return domain.ErrInvalidBucket
	case errors.Is(err, adom.ErrEmptyVisitorFile):
		return domain.ErrEmptyFile
	case errors.Is(err, adom.ErrVisitorFileTooLarge):
		return domain.ErrFileTooLarge
	case errors.Is(err, adom.ErrDataQuotaExceeded):
		return domain.ErrDataQuotaExceeded
	case errors.Is(err, adom.ErrUnsupportedFileType):
		return domain.ErrUnsupportedFileType
	case errors.Is(err, adom.ErrNotFound):
		return domain.ErrNotFound
	case errors.Is(err, adom.ErrForbidden):
		return domain.ErrForbidden
	case errors.Is(err, adom.ErrQuotaExceeded):
		return domain.ErrQuotaExceeded
	case errors.Is(err, adom.ErrConflict):
		return domain.ErrConflict
	case errors.Is(err, adom.ErrValidation):
		return domain.ErrValidation
	default:
		return err
	}
}
