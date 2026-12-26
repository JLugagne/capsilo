package app_test

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo/originrepotest"
)

func acceptingOrigins() originrepo.OriginRepository {
	return &originrepotest.MockOriginRepository{
		SetArtefactOriginFn: func(context.Context, domain.ArtefactID, domain.Origin, time.Time) error { return nil },
		SetProjectFn:        func(context.Context, domain.ArtefactID, string, time.Time) error { return nil },
		SetVersionOriginFn:  func(context.Context, domain.ArtefactID, domain.VersionID, domain.Origin) error { return nil },
	}
}
