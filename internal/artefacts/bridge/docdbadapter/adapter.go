// Package docdbadapter is the anti-corruption bridge from artefacts to docdb.
package docdbadapter

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	ddomain "github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
)

type Adapter struct {
	schemas docdbuc.SchemaCommands
	docsCmd docdbuc.DocumentCommands
	docsQry docdbuc.DocumentQueries
}

var _ docdbport.DocDB = (*Adapter)(nil)

func New(schemas docdbuc.SchemaCommands, docsCmd docdbuc.DocumentCommands, docsQry docdbuc.DocumentQueries) *Adapter {
	return &Adapter{schemas: schemas, docsCmd: docsCmd, docsQry: docsQry}
}

func (a *Adapter) Provision(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes *int64) (int64, error) {
	info, err := a.schemas.Provision(ctx, string(artefactID), maxSizeBytes)
	if err != nil {
		return 0, mapErr(err)
	}
	return info.MaxSizeBytes(), nil
}

func (a *Adapter) UpdateQuota(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes int64) (int64, error) {
	info, err := a.schemas.UpdateQuota(ctx, string(artefactID), maxSizeBytes)
	if err != nil {
		return 0, mapErr(err)
	}
	return info.MaxSizeBytes(), nil
}

func (a *Adapter) Drop(ctx context.Context, artefactID domain.ArtefactID) error {
	return mapErr(a.schemas.Drop(ctx, string(artefactID)))
}

func (a *Adapter) UsedBytes(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error) {
	out := make(map[domain.ArtefactID]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if a.schemas == nil {
		return nil, domain.ErrDocDBNotEnabled
	}
	raw := make([]string, len(ids))
	for i, id := range ids {
		raw[i] = string(id)
	}
	sizes, err := a.schemas.UsedBytes(ctx, raw)
	if err != nil {
		return nil, mapErr(err)
	}
	for id, n := range sizes {
		out[domain.ArtefactID(id)] = n
	}
	return out, nil
}

func (a *Adapter) Stats(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Stats, error) {
	st, err := a.docsQry.Stats(ctx, string(artefactID))
	if err != nil {
		return docdbport.Stats{}, mapErr(err)
	}
	cols := make([]docdbport.CollectionStat, 0, len(st.Collections))
	for _, c := range st.Collections {
		cols = append(cols, docdbport.CollectionStat{Name: c.Name, Count: c.Count})
	}
	return docdbport.Stats{
		ArtefactID:   artefactID,
		SchemaName:   st.SchemaName,
		UsedBytes:    st.UsedBytes,
		MaxSizeBytes: st.MaxSizeBytes,
		Collections:  cols,
	}, nil
}

func toCaller(c docdbport.Caller) ddomain.Caller {
	return ddomain.Caller{Principal: c.Principal, CanWrite: c.CanWrite, Privileged: c.Privileged}
}

func toPortRules(r ddomain.Rules) docdbport.Rules {
	out := docdbport.Rules{Default: string(r.Default)}
	if len(r.Collections) > 0 {
		out.Collections = make(map[string]string, len(r.Collections))
		for k, v := range r.Collections {
			out.Collections[k] = string(v)
		}
	}
	return out
}

func (a *Adapter) GetRules(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Rules, error) {
	info, err := a.docsQry.GetSchemaInfo(ctx, string(artefactID))
	if err != nil {
		return docdbport.Rules{}, mapErr(err)
	}
	return toPortRules(info.Rules()), nil
}

func (a *Adapter) SetRules(ctx context.Context, artefactID domain.ArtefactID, rules docdbport.Rules) (docdbport.Rules, error) {
	in := ddomain.Rules{Default: ddomain.Policy(rules.Default)}
	if len(rules.Collections) > 0 {
		in.Collections = make(map[string]ddomain.Policy, len(rules.Collections))
		for k, v := range rules.Collections {
			in.Collections[k] = ddomain.Policy(v)
		}
	}
	info, err := a.schemas.SetRules(ctx, string(artefactID), in)
	if err != nil {
		return docdbport.Rules{}, mapErr(err)
	}
	return toPortRules(info.Rules()), nil
}

func (a *Adapter) ListDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, opts docdbport.ListOptions, caller docdbport.Caller) ([]docdbport.Document, error) {
	docs, err := a.docsQry.ListDocuments(ctx, string(artefactID), collection, engine.ListOptions{
		Filter: opts.Filter,
		Limit:  opts.Limit,
		Offset: opts.Offset,
	}, toCaller(caller))
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]docdbport.Document, 0, len(docs))
	for _, d := range docs {
		out = append(out, toPortDoc(d))
	}
	return out, nil
}

func (a *Adapter) QueryDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, spec docdbport.QuerySpec, caller docdbport.Caller) (docdbport.QueryResult, error) {
	sortFields := make([]ddomain.SortField, 0, len(spec.Sort))
	for _, sf := range spec.Sort {
		sortFields = append(sortFields, ddomain.SortField{
			Field: sf.Field,
			Dir:   sf.Dir,
			Type:  sf.Type,
		})
	}
	res, err := a.docsQry.QueryDocuments(ctx, string(artefactID), collection, ddomain.QuerySpec{
		Where:  spec.Where,
		Sort:   sortFields,
		Limit:  spec.Limit,
		Offset: spec.Offset,
	}, toCaller(caller))
	if err != nil {
		return docdbport.QueryResult{}, mapErr(err)
	}
	items := make([]docdbport.Document, 0, len(res.Items))
	for _, d := range res.Items {
		items = append(items, toPortDoc(d))
	}
	return docdbport.QueryResult{Items: items, Total: res.Total}, nil
}

func (a *Adapter) GetDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) (docdbport.Document, error) {
	d, err := a.docsQry.GetDocument(ctx, string(artefactID), collection, id, toCaller(caller))
	if err != nil {
		return docdbport.Document{}, mapErr(err)
	}
	return toPortDoc(d), nil
}

func (a *Adapter) PutDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller docdbport.Caller) (docdbport.Document, error) {
	d, err := a.docsCmd.PutDocument(ctx, string(artefactID), collection, id, data, expectedVersion, toCaller(caller))
	if err != nil {
		return docdbport.Document{}, mapErr(err)
	}
	return toPortDoc(d), nil
}

func (a *Adapter) DeleteDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) error {
	return mapErr(a.docsCmd.DeleteDocument(ctx, string(artefactID), collection, id, toCaller(caller)))
}

func toPortDoc(d ddomain.Document) docdbport.Document {
	return docdbport.Document{
		Collection: d.Collection,
		ID:         d.ID,
		Data:       d.Data,
		Version:    d.Version,
		CreatedBy:  d.CreatedBy,
		Mine:       d.Mine,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ddomain.ErrSchemaNotFound):
		return domain.ErrDocDBNotEnabled
	case errors.Is(err, ddomain.ErrDocumentNotFound):
		return domain.ErrDocumentNotFound
	case errors.Is(err, ddomain.ErrQuotaExceeded):
		return domain.ErrQuotaExceeded
	case errors.Is(err, ddomain.ErrInvalidQuota):
		return domain.ErrInvalidQuota
	case errors.Is(err, ddomain.ErrVersionConflict):
		return domain.ErrVersionConflict
	case errors.Is(err, ddomain.ErrPolicyDenied):
		return domain.ErrDocDBPolicyDenied
	case errors.Is(err, ddomain.ErrForbidden):
		return domain.ErrForbidden
	case errors.Is(err, ddomain.ErrValidation):
		return errors.Join(domain.ErrValidation, err)
	default:
		return err
	}
}
