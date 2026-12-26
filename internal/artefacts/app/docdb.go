package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

func (a *App) EnableDocDB(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, maxSizeBytes *int64) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	if a.docdb == nil {
		return nil, domain.ErrDocDBNotEnabled
	}
	if !art.DBEnabled() || (maxSizeBytes != nil && *maxSizeBytes > art.DBMaxSizeBytes()) {
		if err := a.requireStorageHeadroom(ctx, art.OwnerID()); err != nil {
			return nil, err
		}
	}
	if maxSizeBytes == nil && art.DBMaxSizeBytes() > 0 {
		set := art.DBMaxSizeBytes()
		maxSizeBytes = &set
	}
	if a.quotas != nil {
		limit, qErr := a.quotaLimit(ctx, art.OwnerID())
		if qErr != nil {
			return nil, qErr
		}
		if limit > 0 {
			if maxSizeBytes != nil {
				if *maxSizeBytes > limit {
					return nil, domain.ErrStorageQuotaExceeded
				}
			} else if a.defaultDataQuota() > limit {
				if limit < domain.MinDataQuotaBytes {
					return nil, domain.ErrStorageQuotaExceeded
				}
				clamped := limit
				maxSizeBytes = &clamped
			}
		}
	}
	quota, err := a.docdb.Provision(ctx, art.ID(), maxSizeBytes)
	if err != nil {
		return nil, err
	}
	art.EnableDB(quota, a.now())
	if err := a.artefacts.Update(ctx, art); err != nil {
		return nil, err
	}
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) docDBArtefact(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, min domain.Role) (*domain.Artefact, docdbport.Caller, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, artefactID, min)
	if err != nil {
		return nil, docdbport.Caller{}, err
	}
	if !art.DBEnabled() || a.docdb == nil {
		return nil, docdbport.Caller{}, domain.ErrDocDBNotEnabled
	}
	return art, docdbport.CallerFor(string(actor.UserID), role), nil
}

func (a *App) SetDocDBRules(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, rules docdbport.Rules) (docdbport.Rules, error) {
	art, _, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return docdbport.Rules{}, err
	}
	return a.docdb.SetRules(ctx, art.ID(), rules)
}

func (a *App) GetDocDBRules(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (docdbport.Rules, error) {
	art, _, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return docdbport.Rules{}, err
	}
	return a.docdb.GetRules(ctx, art.ID())
}

func (a *App) DocDBStats(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (docdbport.Stats, error) {
	art, _, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return docdbport.Stats{}, err
	}
	return a.docdb.Stats(ctx, art.ID())
}

func redactAuthor(d docdbport.Document, caller docdbport.Caller) docdbport.Document {
	if !caller.Privileged {
		d.CreatedBy = ""
	}
	return d
}

func redactAuthors(docs []docdbport.Document, caller docdbport.Caller) []docdbport.Document {
	for i := range docs {
		docs[i] = redactAuthor(docs[i], caller)
	}
	return docs
}

func (a *App) ListDocuments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection string, opts docdbport.ListOptions) ([]docdbport.Document, error) {
	art, caller, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	docs, err := a.docdb.ListDocuments(ctx, art.ID(), collection, opts, caller)
	return redactAuthors(docs, caller), err
}

func (a *App) QueryDocuments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection string, spec docdbport.QuerySpec) (docdbport.QueryResult, error) {
	art, caller, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return docdbport.QueryResult{}, err
	}
	res, err := a.docdb.QueryDocuments(ctx, art.ID(), collection, spec, caller)
	res.Items = redactAuthors(res.Items, caller)
	return res, err
}

func (a *App) GetDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string) (docdbport.Document, error) {
	art, caller, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return docdbport.Document{}, err
	}
	d, err := a.docdb.GetDocument(ctx, art.ID(), collection, docID, caller)
	return redactAuthor(d, caller), err
}

func (a *App) PutDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string, data json.RawMessage, expectedVersion *int) (docdbport.Document, error) {
	art, caller, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleContribute)
	if err != nil {
		return docdbport.Document{}, err
	}
	d, err := a.docdb.PutDocument(ctx, art.ID(), collection, docID, data, expectedVersion, caller)
	return redactAuthor(d, caller), err
}

func (a *App) DeleteDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string) error {
	art, caller, err := a.docDBArtefact(ctx, actor, artefactID, domain.RoleContribute)
	if err != nil {
		return err
	}
	return a.docdb.DeleteDocument(ctx, art.ID(), collection, docID, caller)
}

func renderCaller(c artefactuc.RenderCaller) docdbport.Caller {
	return docdbport.CallerFor(c.Principal, c.Role)
}

func (a *App) docdbForRender(ctx context.Context, artefactID domain.ArtefactID) (*domain.Artefact, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	if !art.DBEnabled() || a.docdb == nil {
		return nil, domain.ErrDocDBNotEnabled
	}
	return art, nil
}

func (a *App) DocDBStatsForRender(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Stats, error) {
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return docdbport.Stats{}, err
	}
	return a.docdb.Stats(ctx, art.ID())
}

func (a *App) ListDocumentsForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, collection string, opts docdbport.ListOptions) ([]docdbport.Document, error) {
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	c := renderCaller(caller)
	docs, err := a.docdb.ListDocuments(ctx, art.ID(), collection, opts, c)
	return redactAuthors(docs, c), err
}

func (a *App) QueryDocumentsForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, collection string, spec docdbport.QuerySpec) (docdbport.QueryResult, error) {
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return docdbport.QueryResult{}, err
	}
	c := renderCaller(caller)
	res, err := a.docdb.QueryDocuments(ctx, art.ID(), collection, spec, c)
	res.Items = redactAuthors(res.Items, c)
	return res, err
}

func (a *App) GetDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, collection, docID string) (docdbport.Document, error) {
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return docdbport.Document{}, err
	}
	c := renderCaller(caller)
	d, err := a.docdb.GetDocument(ctx, art.ID(), collection, docID, c)
	return redactAuthor(d, c), err
}

func (a *App) PutDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, collection, docID string, data json.RawMessage, expectedVersion *int) (docdbport.Document, error) {
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return docdbport.Document{}, domain.ErrForbidden
	}
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return docdbport.Document{}, err
	}
	c := renderCaller(caller)
	d, err := a.docdb.PutDocument(ctx, art.ID(), collection, docID, data, expectedVersion, c)
	return redactAuthor(d, c), err
}

func (a *App) DocumentChangeForRender(ctx context.Context, artefactID domain.ArtefactID, collection, docID string, withDocument bool) (artefactuc.RenderChange, error) {
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return artefactuc.RenderChange{}, err
	}
	rules, err := a.docdb.GetRules(ctx, art.ID())
	if err != nil {
		return artefactuc.RenderChange{}, err
	}
	out := artefactuc.RenderChange{ReadOwn: rules.PolicyFor(collection) == docdbport.PolicyReadOwn}
	if !withDocument {
		return out, nil
	}
	d, err := a.docdb.GetDocument(ctx, art.ID(), collection, docID, docdbport.Caller{Privileged: true})
	if errors.Is(err, domain.ErrDocumentNotFound) {
		return out, nil
	}
	if err != nil {
		return artefactuc.RenderChange{}, err
	}
	out.Document = &d
	return out, nil
}

func (a *App) DeleteDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, collection, docID string) error {
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return domain.ErrForbidden
	}
	art, err := a.docdbForRender(ctx, artefactID)
	if err != nil {
		return err
	}
	return a.docdb.DeleteDocument(ctx, art.ID(), collection, docID, renderCaller(caller))
}
