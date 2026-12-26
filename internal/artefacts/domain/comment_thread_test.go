package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepliesStayOneLevelDeep(t *testing.T) {
	now := time.Now()
	art := domain.NewArtefactID()
	root, err := domain.NewComment(art, domain.UserID(domain.NewID()), "a@x.io", "A", "Looks off", "", &domain.CommentAnchor{Kind: "text", Quote: "foo"}, now)
	require.NoError(t, err)

	reply, err := domain.NewReply(root, domain.UserID(domain.NewID()), "b@x.io", "B", "  Fixed  ", now)
	require.NoError(t, err)
	require.NotNil(t, reply.ParentID())
	assert.Equal(t, root.ID(), *reply.ParentID())
	assert.Equal(t, art, reply.ArtefactID())
	assert.Equal(t, "Fixed", reply.Body())
	assert.Nil(t, reply.AnchorData(), "the anchor lives on the thread root only")
	assert.Empty(t, reply.Anchor())
	assert.Nil(t, root.ParentID())

	_, err = domain.NewReply(reply, domain.UserID(domain.NewID()), "c@x.io", "C", "nested", now)
	assert.ErrorIs(t, err, domain.ErrInvalidComment, "replies to replies are refused")
	_, err = domain.NewReply(root, domain.UserID(domain.NewID()), "c@x.io", "C", "   ", now)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)
	_, err = domain.NewReply(root, "", "c@x.io", "C", "anon", now)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
}
