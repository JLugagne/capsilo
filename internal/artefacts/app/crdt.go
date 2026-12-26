package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

func (a *App) crdtArtefact(ctx context.Context, artefactID domain.ArtefactID, name string) error {
	if err := domain.ValidateCRDTDocName(name); err != nil {
		return err
	}
	if a.crdt == nil {
		return domain.ErrArtefactNotFound
	}
	_, err := a.artefacts.FindByID(ctx, artefactID)
	return err
}

func (a *App) LoadCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error) {
	if err := a.crdtArtefact(ctx, artefactID, name); err != nil {
		return domain.CRDTState{}, err
	}
	return a.crdt.Load(ctx, artefactID, name, max(since, 0))
}

func (a *App) AppendCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, name string, update []byte) (domain.CRDTAppend, error) {
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return domain.CRDTAppend{}, domain.ErrForbidden
	}
	if len(update) == 0 || len(update) > domain.MaxCRDTUpdateBytes {
		return domain.CRDTAppend{}, domain.ErrCRDTTooLarge
	}
	if err := a.crdtArtefact(ctx, artefactID, name); err != nil {
		return domain.CRDTAppend{}, err
	}
	st, err := a.crdt.Append(ctx, artefactID, name, update)
	if err != nil {
		return domain.CRDTAppend{}, err
	}
	return domain.CRDTAppend{Seq: st.HeadSeq, Compact: st.NeedsCompaction()}, nil
}

func (a *App) CompactCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, caller artefactuc.RenderCaller, name string, snapshot []byte, uptoSeq int64) error {
	if !caller.Role.AtLeast(domain.RoleContribute) {
		return domain.ErrForbidden
	}
	if len(snapshot) == 0 || len(snapshot) > domain.MaxCRDTSnapshotBytes {
		return domain.ErrCRDTTooLarge
	}
	if err := a.crdtArtefact(ctx, artefactID, name); err != nil {
		return err
	}
	return a.crdt.Compact(ctx, artefactID, name, snapshot, uptoSeq)
}

func (a *App) CRDTUpdateForRender(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error) {
	if err := a.crdtArtefact(ctx, artefactID, name); err != nil {
		return nil, err
	}
	return a.crdt.GetUpdate(ctx, artefactID, name, seq)
}
