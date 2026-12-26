package app

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

const publishKeyAttempts = 3

func (a *App) PublishTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.PublishTemplateInput) (domain.TemplateEntry, error) {
	if a.templateStore == nil {
		return domain.TemplateEntry{}, domain.ErrForbidden
	}
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	if err := a.requireStorageHeadroom(ctx, actor.UserID); err != nil {
		return domain.TemplateEntry{}, err
	}
	n, err := a.templateStore.CountPublishedBy(ctx, actor.UserID)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	if n >= domain.MaxPublishedTemplatesPerOwner {
		return domain.TemplateEntry{}, domain.ErrTooManyTemplates
	}
	label := in.Label
	if label == "" {
		label = domain.TruncateRunes(art.Title(), domain.MaxTemplateLabel)
	}
	description := in.Description
	if description == "" {
		description = domain.TruncateRunes(art.Description(), domain.MaxTemplateDescription)
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	pub := domain.TemplatePublication{OwnerID: actor.UserID, SourceArtefactID: art.ID(), PublishedAt: a.now()}
	for attempt := 1; ; attempt++ {
		tpl, err := domain.NewUserTemplate(domain.Template{
			Key: domain.NewUserTemplateKey(), Label: label, Description: description,
			Kind: art.Kind(), EntryFile: art.EntryFile(), DBEnabled: art.DBEnabled(), Order: domain.UserTemplateOrder,
			Files: files, Scope: in.Scope, GroupName: in.GroupName,
		}, actor, a.fileLimits)
		if err != nil {
			return domain.TemplateEntry{}, err
		}
		var addedBytes int64
		for _, f := range tpl.Files {
			addedBytes += int64(len(f.Content))
		}
		err = a.runWithOwnerQuotaDelta(ctx, actor.UserID, addedBytes, func() error {
			return a.templateStore.Publish(ctx, tpl, pub)
		})
		if errors.Is(err, domain.ErrTemplateExists) && attempt < publishKeyAttempts {
			continue
		}
		if err != nil {
			return domain.TemplateEntry{}, err
		}
		a.recordEvent(ctx, art.ID(), actor, domain.EventTemplatePublish, templateEventDetails(tpl, map[string]string{
			"version": strconv.Itoa(art.CurrentVersion()),
		}))
		return listedEntry(tpl, pub.PublishedAt), nil
	}
}

func (a *App) UpdatePublishedTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, key string) (domain.TemplateEntry, error) {
	if a.templateStore == nil {
		return domain.TemplateEntry{}, domain.ErrTemplateNotFound
	}
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	if err := a.requireStorageHeadroom(ctx, actor.UserID); err != nil {
		return domain.TemplateEntry{}, err
	}
	published, err := a.templateStore.ListPublished(ctx, art.ID())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	idx := slices.IndexFunc(published, func(e domain.TemplateEntry) bool { return e.Key == key })
	if idx < 0 {
		return domain.TemplateEntry{}, domain.ErrTemplateNotFound
	}
	prev := published[idx]
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	tpl, err := domain.NewUserTemplate(domain.Template{
		Key: prev.Key, Label: prev.Label, Description: prev.Description, Badge: prev.Badge, Placeholder: prev.Placeholder,
		Kind: art.Kind(), EntryFile: art.EntryFile(), DBEnabled: art.DBEnabled(), Order: prev.Order,
		Files: files, Scope: prev.Scope, GroupName: prev.GroupName,
	}, actor, a.fileLimits)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	now := a.now()
	source := art.ID()
	var newBytes int64
	for _, f := range tpl.Files {
		newBytes += int64(len(f.Content))
	}
	if err := a.runWithOwnerQuotaDelta(ctx, actor.UserID, newBytes-prev.SizeBytes, func() error {
		return a.templateStore.ReplaceFiles(ctx, tpl, &source, now)
	}); err != nil {
		return domain.TemplateEntry{}, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventTemplateUpdate, templateEventDetails(tpl, map[string]string{
		"version": strconv.Itoa(art.CurrentVersion()),
	}))
	out := listedEntry(tpl, prev.CreatedAt)
	out.Enabled, out.UpdatedAt = prev.Enabled, now
	return out, nil
}

func (a *App) UnpublishTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, key string) error {
	if a.templateStore == nil {
		return domain.ErrTemplateNotFound
	}
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return err
	}
	published, err := a.templateStore.ListPublished(ctx, art.ID())
	if err != nil {
		return err
	}
	idx := -1
	for i, e := range published {
		if e.Key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return domain.ErrTemplateNotFound
	}
	if err := a.templateStore.Unpublish(ctx, key, art.ID()); err != nil {
		return err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventTemplateUnpublish, templateEventDetails(published[idx].Template, nil))
	return nil
}

func (a *App) ListPublishedTemplates(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]domain.TemplateEntry, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	if a.templateStore == nil {
		return []domain.TemplateEntry{}, nil
	}
	return a.templateStore.ListPublished(ctx, art.ID())
}

func templateEventDetails(t domain.Template, extra map[string]string) map[string]string {
	out := map[string]string{"template": t.Key, "scope": string(t.Scope)}
	if t.GroupName != "" {
		out["group"] = t.GroupName
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
