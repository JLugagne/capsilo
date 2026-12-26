package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthorizeAntiIDORAndGroupHierarchy(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	aliceID := domain.UserID(domain.NewID())
	strangerID := domain.UserID(domain.NewID())

	art, err := domain.NewArtefact(ownerID, nil, "Dashboard", "", "index.html", false, 0, now)
	require.NoError(t, err)

	shGroup, err := domain.NewShare(art.ID(), domain.PrincipalGroup, "eng-team", "eng-team", domain.RoleContribute, ownerID, now)
	require.NoError(t, err)
	shUser, err := domain.NewShare(art.ID(), domain.PrincipalUser, string(aliceID), "alice@corp.io", domain.RoleRead, ownerID, now)
	require.NoError(t, err)
	shares := []*domain.Share{shGroup, shUser}

	// Stranger has NO access -> MUST return ErrArtefactNotFound (404), NOT ErrForbidden (403)!
	_, err = domain.AuthorizeAt(&domain.Actor{UserID: strangerID, Groups: []string{"sales"}}, art, shares, domain.RoleRead, now)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)

	// Alice has direct read + group contribute -> effective role is contribute!
	alice := &domain.Actor{UserID: aliceID, Groups: []string{"eng-team"}}
	role, err := domain.AuthorizeAt(alice, art, shares, domain.RoleContribute, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleContribute, role)

	// Alice cannot perform editor action -> returns ErrForbidden (403) because she has read access.
	_, err = domain.AuthorizeAt(alice, art, shares, domain.RoleEditor, now)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// Owner always has owner role.
	role, err = domain.AuthorizeAt(&domain.Actor{UserID: ownerID}, art, shares, domain.RoleOwner, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleOwner, role)
}

func TestPublicAndOrgAccessRulesAndNeverGrantEditor(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	ssoUserID := domain.UserID(domain.NewID())
	editorID := domain.UserID(domain.NewID())

	// ParseAccessLevel strictly allows only none, read, contribute — NEVER editor or owner.
	for _, valid := range []struct {
		raw  string
		want domain.AccessLevel
	}{
		{"", domain.AccessNone},
		{"none", domain.AccessNone},
		{"read", domain.AccessRead},
		{"contribute", domain.AccessContribute},
		{" READ ", domain.AccessRead},
	} {
		got, err := domain.ParseAccessLevel(valid.raw)
		require.NoError(t, err)
		assert.Equal(t, valid.want, got)
	}
	for _, invalid := range []string{"editor", "owner", "admin", "write"} {
		_, err := domain.ParseAccessLevel(invalid)
		assert.ErrorIs(t, err, domain.ErrInvalidAccessLevel)
	}

	art, err := domain.NewArtefact(ownerID, nil, "Public Board", "", "index.html", true, 1<<20, now)
	require.NoError(t, err)
	assert.Equal(t, domain.AccessNone, art.PublicAccess())
	assert.Equal(t, domain.AccessNone, art.OrgAccess())

	// Attempting to set editor/owner via SetPublicAccess fails.
	assert.ErrorIs(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessLevel("editor"), Org: domain.AccessNone}, now), domain.ErrInvalidAccessLevel)
	assert.ErrorIs(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessLevel("owner")}, now), domain.ErrInvalidAccessLevel)

	// 1. Org-only read access: SSO user gets read, cannot contribute or edit; anonymous gets RoleNone.
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessRead}, now))
	assert.Equal(t, domain.RoleNone, domain.EffectiveRoleAt(nil, art, nil, now))
	ssoActor := &domain.Actor{UserID: ssoUserID}
	role, err := domain.AuthorizeAt(ssoActor, art, nil, domain.RoleRead, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleRead, role)
	_, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleContribute, now)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleEditor, now)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 2. Public read + Org contribute: anonymous gets read, SSO user gets contribute, neither can edit.
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessContribute}, now))
	assert.Equal(t, domain.RoleRead, domain.EffectiveRoleAt(nil, art, nil, now))
	role, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleContribute, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleContribute, role)
	_, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleEditor, now)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 3. Public contribute: anonymous gets contribute, SSO user gets contribute, NEVER editor.
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, Org: domain.AccessNone, ConfirmAnonymousWrite: true}, now))
	assert.Equal(t, domain.RoleContribute, domain.EffectiveRoleAt(nil, art, nil, now))
	role, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleContribute, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleContribute, role)
	_, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleEditor, now)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 4. Explicit editor share still wins over public/org access.
	shEditor, err := domain.NewShare(art.ID(), domain.PrincipalUser, string(editorID), "ed@corp.io", domain.RoleEditor, ownerID, now)
	require.NoError(t, err)
	role, err = domain.AuthorizeAt(&domain.Actor{UserID: editorID}, art, []*domain.Share{shEditor}, domain.RoleEditor, now)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleEditor, role)

	// 5. Revoking back to none restores strict anti-IDOR 404.
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessNone}, now))
	assert.Equal(t, domain.RoleNone, domain.EffectiveRoleAt(nil, art, nil, now))
	_, err = domain.AuthorizeAt(ssoActor, art, nil, domain.RoleRead, now)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
}

func TestArtefactKindsAndCommentsRules(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	authorID := domain.UserID(domain.NewID())
	otherID := domain.UserID(domain.NewID())

	// ParseArtefactKind accepts code, document, presentation (empty defaults to code).
	for _, tc := range []struct {
		raw  string
		want domain.ArtefactKind
	}{
		{"", domain.KindCode},
		{"code", domain.KindCode},
		{"document", domain.KindDocument},
		{"presentation", domain.KindPresentation},
		{" DOCUMENT ", domain.KindDocument},
	} {
		got, err := domain.ParseArtefactKind(tc.raw)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
	_, err := domain.ParseArtefactKind("spreadsheet")
	assert.ErrorIs(t, err, domain.ErrInvalidKind)

	art, err := domain.NewArtefact(ownerID, nil, "Q4 Deck", "", "index.html", false, 0, now)
	require.NoError(t, err)
	assert.Equal(t, domain.KindCode, art.Kind())
	require.NoError(t, art.SetKind(domain.KindPresentation))
	assert.Equal(t, domain.KindPresentation, art.Kind())
	assert.ErrorIs(t, art.SetKind(domain.ArtefactKind("unknown")), domain.ErrInvalidKind)

	// Comments require authenticated author and non-empty body <= 4000 chars.
	_, err = domain.NewComment(art.ID(), "", "a@corp.io", "Alice", "hello", "", nil, now)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
	_, err = domain.NewComment(art.ID(), authorID, "a@corp.io", "Alice", "   ", "", nil, now)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)

	// Structured anchor_data validation + automatic anchor summary.
	xPct, yPct := 42.5, 18.0
	anchored, err := domain.NewComment(art.ID(), authorID, "alice@corp.io", "Alice Martin", "Check this figure — naïve estimate", "", &domain.CommentAnchor{
		Kind:     "text",
		Quote:    "Budget Q4",
		Prefix:   "Total for ",
		Suffix:   " estimate",
		Selector: "main > h2:nth-of-type(1)",
		Tag:      "h2",
		XPct:     &xPct,
		YPct:     &yPct,
	}, now)
	require.NoError(t, err)
	assert.Equal(t, "« Budget Q4 » · <h2>", anchored.Anchor())
	require.NotNil(t, anchored.AnchorData())
	assert.Equal(t, "text", anchored.AnchorData().Kind)
	assert.Equal(t, "Budget Q4", anchored.AnchorData().Quote)
	assert.Equal(t, "main > h2:nth-of-type(1)", anchored.AnchorData().Selector)

	// Invalid anchor_data kind or out-of-range coordinates rejected.
	badPct := 150.0
	_, err = domain.NewComment(art.ID(), authorID, "a@corp.io", "Alice", "oops", "", &domain.CommentAnchor{Kind: "bogus"}, now)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)
	_, err = domain.NewComment(art.ID(), authorID, "a@corp.io", "Alice", "oops", "", &domain.CommentAnchor{Kind: "element", XPct: &badPct}, now)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)

	c, err := domain.NewComment(art.ID(), authorID, "alice@corp.io", "Alice Martin", "Great slide 2!", "slide:2", nil, now)
	require.NoError(t, err)
	assert.Equal(t, "Great slide 2!", c.Body())
	assert.Equal(t, "slide:2", c.Anchor())
	assert.False(t, c.Resolved())

	// Delete permission: author or artefact owner only.
	assert.True(t, c.CanDelete(&domain.Actor{UserID: authorID}, domain.RoleRead))
	assert.True(t, c.CanDelete(&domain.Actor{UserID: ownerID}, domain.RoleOwner))
	assert.False(t, c.CanDelete(&domain.Actor{UserID: otherID}, domain.RoleEditor))
	assert.False(t, c.CanDelete(nil, domain.RoleRead))

	// Resolve / unresolve.
	c.SetResolved(true, ownerID, now.Add(time.Minute))
	assert.True(t, c.Resolved())
	require.NotNil(t, c.ResolvedBy())
	assert.Equal(t, ownerID, *c.ResolvedBy())
	c.SetResolved(false, ownerID, now.Add(2*time.Minute))
	assert.False(t, c.Resolved())
	assert.Nil(t, c.ResolvedBy())
}

func TestValidateFilesSecurityRules(t *testing.T) {
	limits := domain.FileLimits{MaxFileSizeBytes: 1024, MaxVersionSizeBytes: 2048}

	// Rejects path traversal and reserved /_ prefix.
	_, err := domain.ValidateFiles([]domain.ArtefactFile{{Path: "../secret.html", Content: []byte("x")}}, limits)
	assert.ErrorIs(t, err, domain.ErrInvalidFilePath)

	_, err = domain.ValidateFiles([]domain.ArtefactFile{{Path: "_runtime/artefact.js", Content: []byte("x")}}, limits)
	assert.ErrorIs(t, err, domain.ErrInvalidFilePath)

	// Rejects unsupported MIME type (e.g. executable).
	_, err = domain.ValidateFiles([]domain.ArtefactFile{{Path: "malware.exe", MIMEType: "application/x-msdownload", Content: []byte("x")}}, limits)
	assert.ErrorIs(t, err, domain.ErrUnsupportedMIME)

	// Rejects oversized file.
	_, err = domain.ValidateFiles([]domain.ArtefactFile{{Path: "index.html", Content: make([]byte, 2000)}}, limits)
	assert.ErrorIs(t, err, domain.ErrFileTooLarge)

	// Accepts valid HTML + JS + PNG bundle.
	files, err := domain.ValidateFiles([]domain.ArtefactFile{
		{Path: "index.html", Content: []byte("<h1>Hi</h1>")},
		{Path: "js/app.js", Content: []byte("console.log(1)")},
		{Path: "img/logo.png", Content: []byte{0x89, 0x50, 0x4e, 0x47}},
	}, limits)
	require.NoError(t, err)
	require.Len(t, files, 3)
	assert.Equal(t, "text/html", files[0].MIMEType)
	assert.Equal(t, "application/javascript", files[1].MIMEType)
	assert.Equal(t, "image/png", files[2].MIMEType)
}
