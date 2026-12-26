package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lastChange(t *testing.T, fx *eventFixture) changepub.Change {
	t.Helper()
	require.NotEmpty(t, fx.changes)
	return fx.changes[len(fx.changes)-1]
}

func TestChangeEventsTargetTheArtefactAudience(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.PublishVersion(ctx, fx.editor, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<p>v2</p>")}},
	})
	require.NoError(t, err)
	evt := lastChange(t, fx)
	assert.Equal(t, changepub.KindArtefacts, evt.Kind)
	assert.Equal(t, "artefact.updated", evt.Reason)
	assert.Equal(t, []string{string(fx.owner.UserID), string(fx.editor.UserID), string(fx.reader.UserID)}, evt.Users)
	assert.Empty(t, evt.Groups)

	// A group share reaches every member of the group through the SSE hub, while a
	// user share reaches that user only.
	_, err = fx.app.SetShare(ctx, fx.owner, fx.art.ID(), domain.PrincipalGroup, "team", domain.RoleRead)
	require.NoError(t, err)
	evt = lastChange(t, fx)
	assert.Equal(t, "share.set", evt.Reason)
	assert.Equal(t, []string{"team"}, evt.Groups)
	assert.Contains(t, evt.Users, string(fx.owner.UserID))
	assert.Contains(t, evt.Users, string(fx.reader.UserID))

	// Removing a share targets the removed principal explicitly (it is no longer in
	// the share list) as well as the remaining audience.
	require.NoError(t, fx.app.RemoveShare(ctx, fx.owner, fx.art.ID(), domain.PrincipalUser, string(fx.reader.UserID)))
	evt = lastChange(t, fx)
	assert.Equal(t, "share.removed", evt.Reason)
	assert.Contains(t, evt.Users, string(fx.reader.UserID))
	assert.Contains(t, evt.Users, string(fx.editor.UserID))
	assert.Equal(t, []string{"team"}, evt.Groups)
}

func TestChangeEventsCoverCreateUpdateTrashAndRestore(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.CreateArtefact(ctx, fx.owner, artefactuc.CreateArtefactInput{
		Title: "New", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<p>hi</p>")}},
	})
	require.NoError(t, err)
	evt := lastChange(t, fx)
	assert.Equal(t, "artefact.created", evt.Reason)
	assert.Equal(t, []string{string(fx.owner.UserID)}, evt.Users)

	_, err = fx.app.UpdateArtefactMetadata(ctx, fx.owner, fx.art.ID(), artefactuc.UpdateMetadataInput{Title: "Renamed"})
	require.NoError(t, err)
	evt = lastChange(t, fx)
	assert.Equal(t, "artefact.updated", evt.Reason)
	assert.Contains(t, evt.Users, string(fx.owner.UserID))
	assert.Contains(t, evt.Users, string(fx.reader.UserID))

	require.NoError(t, fx.app.DeleteArtefact(ctx, fx.owner, fx.art.ID()))
	evt = lastChange(t, fx)
	assert.Equal(t, "artefact.deleted", evt.Reason)
	assert.Contains(t, evt.Users, string(fx.owner.UserID))
	assert.Contains(t, evt.Users, string(fx.reader.UserID))

	_, err = fx.app.RestoreArtefact(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)
	evt = lastChange(t, fx)
	assert.Equal(t, "artefact.restored", evt.Reason)
	assert.Contains(t, evt.Users, string(fx.owner.UserID))
	assert.Contains(t, evt.Users, string(fx.editor.UserID))
}

func TestChangeEventsTargetTheOwnerForFolderChanges(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	folder, err := fx.app.CreateFolder(ctx, fx.owner, nil, "Work")
	require.NoError(t, err)
	evt := lastChange(t, fx)
	assert.Equal(t, "folder.changed", evt.Reason)
	assert.Equal(t, []string{string(fx.owner.UserID)}, evt.Users)
	assert.Empty(t, evt.Groups)

	_, err = fx.app.UpdateFolder(ctx, fx.owner, folder.ID(), "Renamed", nil, false)
	require.NoError(t, err)
	assert.Equal(t, "folder.changed", lastChange(t, fx).Reason)

	require.NoError(t, fx.app.DeleteFolder(ctx, fx.owner, folder.ID()))
	assert.Equal(t, "folder.changed", lastChange(t, fx).Reason)
}

func TestFailedChangesPublishNothingAndPublishErrorsNeverFailTheMutation(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.SetPublicAccess(ctx, fx.editor, fx.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead})
	require.ErrorIs(t, err, domain.ErrForbidden)
	assert.Empty(t, fx.changes, "failed mutations publish no invalidation")

	fx.changePub.PublishChangeFn = func(context.Context, changepub.Change) error {
		return errors.New("pg down")
	}
	_, err = fx.app.SetPublicAccess(ctx, fx.owner, fx.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead})
	require.NoError(t, err, "a transport failure must not roll back the committed mutation")
}
