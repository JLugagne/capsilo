package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOneUserRunsOneBuildAtATime(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{MaxVersionSizeBytes: 1 << 20}, []domain.ArtefactFile{file("index.html", "<p>v1</p>")})
	editor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	share, err := domain.NewShare(fx.art.ID(), domain.PrincipalUser, string(editor.UserID), "editor", domain.RoleEditor, fx.owner.UserID, time.Now())
	require.NoError(t, err)
	fx.shares = []*domain.Share{share}

	var mu sync.Mutex
	building := map[string]int{}
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	fx.bundler.BuildFn = func(_ context.Context, files []domain.ArtefactFile, entries []string, _ int64) ([]domain.ArtefactFile, error) {
		var marker string
		for _, f := range files {
			if f.Path == "who.txt" {
				marker = string(f.Content)
			}
		}
		mu.Lock()
		building[marker]++
		mu.Unlock()
		started <- struct{}{}
		<-release
		return []domain.ArtefactFile{{Path: domain.BuildOutputPath(entries[0]), MIMEType: "application/javascript", Content: []byte("x"), GeneratedFrom: entries[0]}}, nil
	}
	publish := func(actor *domain.Actor, who string) error {
		_, err := fx.app.PublishVersion(context.Background(), actor, fx.art.ID(), artefactuc.UpdateFilesInput{
			Files: []domain.ArtefactFile{file("index.html", "<p>x</p>"), file("app.tsx", "export {}"), file("who.txt", who)},
		})
		return err
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- publish(fx.owner, "owner-1") }()
	<-started

	secondDone := make(chan error, 1)
	go func() { secondDone <- publish(fx.owner, "owner-2") }()
	select {
	case err := <-secondDone:
		require.Error(t, err, "a second concurrent build of the same user is refused")
		assert.Equal(t, "BUILD_IN_PROGRESS", errCode(t, err))
		assert.ErrorIs(t, err, domain.ErrConflict)
	case <-started:
		t.Fatal("the same user got a second concurrent build slot")
	case <-time.After(5 * time.Second):
		t.Fatal("the second build of the same user waited instead of being refused")
	}

	otherDone := make(chan error, 1)
	go func() { otherDone <- publish(editor, "editor-1") }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("another user's build is blocked by the first user")
	}

	release <- struct{}{}
	require.NoError(t, <-firstDone)
	release <- struct{}{}
	require.NoError(t, <-otherDone)
	mu.Lock()
	assert.Equal(t, map[string]int{"owner-1": 1, "editor-1": 1}, building)
	mu.Unlock()

	fx.bundler.BuildFn = func(_ context.Context, _ []domain.ArtefactFile, entries []string, _ int64) ([]domain.ArtefactFile, error) {
		return []domain.ArtefactFile{{Path: domain.BuildOutputPath(entries[0]), MIMEType: "application/javascript", Content: []byte("x"), GeneratedFrom: entries[0]}}, nil
	}
	require.NoError(t, publish(fx.owner, "owner-3"), "the slot is released once the build ends")
}
