package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExampleTemplatesKeepEnabledBuiltinAndAdminTemplatesInOrder(t *testing.T) {
	entries := []domain.TemplateEntry{
		{Template: domain.Template{Key: "blank"}, Builtin: true, Enabled: true},
		{Template: domain.Template{Key: "off"}, Builtin: true, Enabled: false},
		{Template: domain.Template{Key: "brand", Scope: domain.TemplateScopeAdmin}, Enabled: true},
		{Template: domain.Template{Key: "brand-off", Scope: domain.TemplateScopeAdmin}, Enabled: false},
		{Template: domain.Template{Key: "u-org", Scope: domain.TemplateScopeOrg}, Enabled: true},
		{Template: domain.Template{Key: "u-grp", Scope: domain.TemplateScopeGroup, GroupName: "eng"}, Enabled: true},
	}

	got := domain.ExampleTemplates(entries)

	keys := make([]string, len(got))
	for i, tpl := range got {
		keys[i] = tpl.Key
	}
	assert.Equal(t, []string{"blank", "brand"}, keys)
}

func TestFindExamplesFolderMatchesOnlyARootFolderNamedExactlyExamples(t *testing.T) {
	owner := domain.UserID(domain.NewID())
	now := time.Now()
	parent, err := domain.NewFolder(owner, nil, "Work", now)
	require.NoError(t, err)
	pid := parent.ID()
	nested, err := domain.NewFolder(owner, &pid, domain.ExamplesFolderName, now)
	require.NoError(t, err)
	lower, err := domain.NewFolder(owner, nil, "examples", now)
	require.NoError(t, err)

	assert.Nil(t, domain.FindExamplesFolder([]*domain.Folder{parent, nested, lower}))

	root, err := domain.NewFolder(owner, nil, domain.ExamplesFolderName, now)
	require.NoError(t, err)
	assert.Equal(t, root, domain.FindExamplesFolder([]*domain.Folder{parent, nested, lower, root}))
}

func TestExampleDescriptionNamesTheTemplate(t *testing.T) {
	assert.Equal(t, "Example created from the Kanban board template", domain.ExampleDescription("Kanban board"))
}
