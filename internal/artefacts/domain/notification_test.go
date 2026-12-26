package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebhookAllowlist(t *testing.T) {
	_, err := domain.WebhookAllowlist(nil).ValidateWebhookURL("https://hooks.slack.com/services/x")
	require.ErrorIs(t, err, domain.ErrWebhooksDisabled)

	l := domain.WebhookAllowlist{"hooks.slack.com", "*.example.com"}
	got, err := l.ValidateWebhookURL(" https://Hooks.Slack.com/services/T0/B0/xyz ")
	require.NoError(t, err)
	assert.Equal(t, "https://hooks.slack.com/services/T0/B0/xyz", got)
	_, err = l.ValidateWebhookURL("https://ci.example.com:443/hook")
	require.NoError(t, err)

	for _, bad := range []string{
		"http://hooks.slack.com/x",
		"https://example.com/x",
		"https://evil.com/x",
		"https://hooks.slack.com.evil.com/x",
		"https://user:pw@hooks.slack.com/x",
		"https://hooks.slack.com:8443/x",
		"https://10.0.0.1/x",
		"https://[::1]/x",
		"https://hooks.slack.com/x#frag",
		"hooks.slack.com/x",
	} {
		_, err := l.ValidateWebhookURL(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidWebhookURL, bad)
	}
}

func TestReactionsAndExcerpt(t *testing.T) {
	require.NoError(t, domain.ValidateReaction("🎉"))
	assert.ErrorIs(t, domain.ValidateReaction("💩"), domain.ErrInvalidReaction)
	assert.Equal(t, "a b c", domain.Excerpt("a\n  b\tc", 10))
	assert.Equal(t, "abcd…", domain.Excerpt("abcdefgh", 5))
}

func TestNotificationSummaryAndPayload(t *testing.T) {
	n := domain.Notification{ArtefactID: "a1", ArtefactTitle: "Board", Kind: domain.NotifyVersion, ActorName: "Alice", Version: 4, Count: 3}
	assert.Equal(t, "3 new versions of “Board” (latest v4 by Alice)", n.Summary())
	n.Count = 1
	assert.Equal(t, "Alice published version 4 of “Board”", n.Summary())
	n.Kind, n.Excerpt = domain.NotifyMention, "@Bob look"
	assert.Equal(t, "Alice mentioned you on “Board”: @Bob look", n.Summary())

	p := domain.NewWebhookPayload(n, "https://app.example.com/")
	assert.Equal(t, "https://app.example.com/a/a1", p.Artefact.URL)
	assert.Equal(t, "Alice mentioned you on “Board”: @Bob look\nhttps://app.example.com/a/a1", p.Text)
	assert.Equal(t, domain.NotifyMention, p.Event)
}
