package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

// uploadTokenBytes is the entropy of a raw upload token (256 bits).
const uploadTokenBytes = 32

func (a *App) IssueUploadGrant(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, mode, message string) (artefactuc.UploadGrantView, error) {
	if a.uploadGrants == nil {
		return artefactuc.UploadGrantView{}, domain.ErrForbidden
	}
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	raw, err := crypto.RandomToken(uploadTokenBytes)
	if err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	g, err := domain.NewUploadGrant(crypto.SHA256Hex(raw), art.ID(), actor.UserID, mode, message, a.now())
	if err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	if err := a.uploadGrants.Create(ctx, g); err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventUploadGrantCreate, map[string]string{
		"mode":       g.Mode(),
		"expires_at": g.ExpiresAt().UTC().Format(time.RFC3339),
	})
	return artefactuc.UploadGrantView{Token: raw, ExpiresAt: g.ExpiresAt(), Mode: g.Mode()}, nil
}

func (a *App) IssueCreateUploadGrant(ctx context.Context, actor *domain.Actor, spec domain.UploadCreateSpec, message string) (artefactuc.UploadGrantView, error) {
	if a.uploadGrants == nil {
		return artefactuc.UploadGrantView{}, domain.ErrForbidden
	}
	if err := requireActor(actor); err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	// Fail fast on a foreign folder (404, anti-IDOR); CreateArtefact re-checks on upload.
	if spec.FolderID != nil {
		if _, err := a.folders.FindByIDForOwner(ctx, *spec.FolderID, actor.UserID); err != nil {
			return artefactuc.UploadGrantView{}, err
		}
	}
	raw, err := crypto.RandomToken(uploadTokenBytes)
	if err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	g, err := domain.NewCreateUploadGrant(crypto.SHA256Hex(raw), actor.UserID, spec, message, a.now())
	if err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	if err := a.uploadGrants.Create(ctx, g); err != nil {
		return artefactuc.UploadGrantView{}, err
	}
	return artefactuc.UploadGrantView{Token: raw, ExpiresAt: g.ExpiresAt(), Mode: g.Mode()}, nil
}

func (a *App) CheckUploadGrant(ctx context.Context, rawToken string) error {
	hash, ok := a.uploadTokenHash(rawToken)
	if !ok {
		return domain.ErrUploadGrantNotFound
	}
	_, err := a.uploadGrants.FindActive(ctx, hash, a.now())
	return err
}

func (a *App) PublishWithUploadGrant(ctx context.Context, rawToken string, files []domain.ArtefactFile) (*artefactuc.ArtefactDetail, error) {
	hash, ok := a.uploadTokenHash(rawToken)
	if !ok {
		return nil, domain.ErrUploadGrantNotFound
	}
	if _, err := a.uploadGrants.FindActive(ctx, hash, a.now()); err != nil {
		return nil, err
	}
	// Reject malformed payloads before burning the single-use grant.
	if _, err := domain.ValidateFiles(files, a.fileLimits); err != nil {
		return nil, err
	}
	g, err := a.uploadGrants.Consume(ctx, hash, a.now())
	if err != nil {
		return nil, err
	}
	// Act as the issuing user with their CURRENT identity (groups), so a share or
	// group membership revoked since issuance is honoured.
	if a.identity == nil {
		return nil, domain.ErrUnauthorized
	}
	u, err := a.identity.FindUserByID(ctx, g.UserID())
	if err != nil {
		return nil, domain.ErrUploadGrantNotFound
	}
	actor := &domain.Actor{UserID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Groups: u.Groups}
	var detail *artefactuc.ArtefactDetail
	if spec := g.CreateSpec(); spec != nil {
		detail, err = a.createArtefact(ctx, actor, artefactuc.CreateArtefactInput{
			Kind:        spec.Kind,
			Title:       spec.Title,
			Description: spec.Description,
			FolderID:    spec.FolderID,
			EntryFile:   spec.EntryFile,
			DBEnabled:   spec.DBEnabled,
			Message:     g.Message(),
			Files:       files,
			Origin:      domain.Origin{Source: domain.OriginUpload},
		}, createOpts{})
	} else {
		detail, err = a.publish(ctx, actor, g.ArtefactID(), artefactuc.UpdateFilesInput{
			Mode:    g.Mode(),
			Message: g.Message(),
			Files:   files,
			Origin:  domain.Origin{Source: domain.OriginUpload},
		}, nil)
	}
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return nil, domain.ErrUploadGrantNotFound
		}
		return nil, err
	}
	a.recordEvent(ctx, detail.Artefact.ID(), actor, domain.EventUploadGrantConsume, versionDetails(detail, map[string]string{"mode": g.Mode()}))
	return detail, nil
}

func (a *App) uploadTokenHash(rawToken string) (string, bool) {
	rawToken = strings.TrimSpace(rawToken)
	if a.uploadGrants == nil || rawToken == "" || len(rawToken) > 128 {
		return "", false
	}
	return crypto.SHA256Hex(rawToken), true
}
