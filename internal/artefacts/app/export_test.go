package app_test

import (
	"context"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExportVersionIsForEditorsOnly(t *testing.T) {
	fx := newForkFixture(t)
	ctx := context.Background()
	v := 3

	d, err := fx.app.ExportVersion(ctx, fx.editor, fx.src.ID(), v)
	require.NoError(t, err)
	require.Len(t, d.Files, 1)
	assert.Equal(t, "board.html", d.Files[0].Path)
	assert.Equal(t, 3, d.Version.VersionNum())

	fx.src.SetAllowRemix(true, fx.src.UpdatedAt())
	_, err = fx.app.ExportVersion(ctx, fx.reader, fx.src.ID(), v)
	assert.ErrorIs(t, err, domain.ErrForbidden, "readers never download sources, even with remix allowed")
	_, err = fx.app.ExportVersion(ctx, &domain.Actor{UserID: domain.UserID(domain.NewID())}, fx.src.ID(), v)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
}
