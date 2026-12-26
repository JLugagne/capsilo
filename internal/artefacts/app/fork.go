package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

const forkSuffix = " (fork)"

func (a *App) ForkArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ForkInput) (*artefactuc.ArtefactDetail, error) {
	src, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	if !src.CanFork(role) {
		return nil, domain.ErrForbidden
	}
	ver, err := a.artefacts.FindVersion(ctx, src.ID(), src.CurrentVersion())
	if err != nil {
		return nil, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return nil, err
	}
	var dbMax *int64
	if src.DBEnabled() {
		m := src.DBMaxSizeBytes()
		dbMax = &m
	}
	srcID := src.ID()
	detail, err := a.createArtefact(ctx, actor, artefactuc.CreateArtefactInput{
		Kind:           src.Kind(),
		Title:          forkTitle(src.Title(), in.Title),
		Description:    src.Description(),
		EntryFile:      src.EntryFile(),
		DBEnabled:      src.DBEnabled(),
		DBMaxSizeBytes: dbMax,
		Message:        fmt.Sprintf("Forked from %q v%d", src.Title(), ver.VersionNum()),
		Files:          files,
		Origin:         in.Origin,
	}, createOpts{forkedFrom: &srcID, pages: ver.Pages()})
	if err != nil {
		return nil, err
	}
	if src.DBEnabled() && detail.Artefact.DBEnabled() && a.docdb != nil {
		rules, err := a.docdb.GetRules(ctx, src.ID())
		if err != nil {
			return nil, err
		}
		if _, err := a.docdb.SetRules(ctx, detail.Artefact.ID(), rules); err != nil {
			return nil, err
		}
	}
	if rules := src.FileRules(); rules.Default != "" || len(rules.Buckets) > 0 {
		if err := detail.Artefact.SetFileRules(rules, a.now()); err != nil {
			return nil, err
		}
		if err := a.artefacts.SetFileRules(ctx, detail.Artefact.ID(), rules); err != nil {
			return nil, err
		}
	}
	a.recordEvent(ctx, detail.Artefact.ID(), actor, domain.EventVersionPublish, versionDetails(detail, map[string]string{
		"source":      "fork",
		"forked_from": string(src.ID()),
	}))
	return detail, nil
}

func forkTitle(source, requested string) string {
	if t := strings.TrimSpace(requested); t != "" {
		return t
	}
	const maxTitle = 200
	base := source
	for len(base)+len(forkSuffix) > maxTitle {
		_, size := utf8.DecodeLastRuneInString(base)
		base = base[:len(base)-size]
	}
	return base + forkSuffix
}
