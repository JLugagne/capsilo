package domain

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// NotificationKind is what happened on a watched artefact.
type NotificationKind string

const (
	NotifyVersion             NotificationKind = "version"
	NotifyComment             NotificationKind = "comment"
	NotifyMention             NotificationKind = "mention"
	NotifyShare               NotificationKind = "share"
	NotifyRequestCreated      NotificationKind = "change_request.created"
	NotifyRequestDone         NotificationKind = "change_request.done"
	NotifyRequestDeclined     NotificationKind = "change_request.declined"
	NotifyRequestClaimed      NotificationKind = "change_request.claimed"
	NotifyRequestReopened     NotificationKind = "change_request.reopened"
	NotifyRequestWithdrawn    NotificationKind = "change_request.withdrawn"
	NotifyPublicWriteExpiring NotificationKind = "public_write_expiring"
)

// NotificationBatchWindow merges events of the same kind on the same artefact into one
// inbox entry (and one webhook call) while they keep coming less than this apart.
const NotificationBatchWindow = time.Minute

// PublicWriteExpiryNotice is how long before anonymous write access ends its owner is warned.
const PublicWriteExpiryNotice = 24 * time.Hour

// MaxMentions caps the users one comment may mention.
const MaxMentions = 20

type NotificationID string

// NotificationEvent is one occurrence to record for a recipient; Excerpt is plain text
// shown in the inbox and in webhooks, never HTML.
type NotificationEvent struct {
	UserID     UserID
	ArtefactID ArtefactID
	Kind       NotificationKind
	ActorName  string
	Excerpt    string
	CommentID  *CommentID
	Version    int
}

// Notification is an inbox entry; Count is how many events it merges.
type Notification struct {
	ID            NotificationID
	UserID        UserID
	ArtefactID    ArtefactID
	ArtefactTitle string
	Kind          NotificationKind
	ActorName     string
	Excerpt       string
	CommentID     *CommentID
	Version       int
	Count         int
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ReadAt        *time.Time
}

// Excerpt shortens text to at most n runes on one line.
func Excerpt(text string, n int) string {
	s := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// Reactions is the fixed set of emoji reactions on comments.
var Reactions = []string{"👍", "❤️", "🎉", "😄", "😕", "👀"}

var ErrInvalidReaction = Wrap(ErrValidation, "INVALID_REACTION", "reactions are one of 👍 ❤️ 🎉 😄 😕 👀")

// ValidateReaction returns ErrInvalidReaction for emoji outside Reactions.
func ValidateReaction(emoji string) error {
	if !slices.Contains(Reactions, emoji) {
		return ErrInvalidReaction
	}
	return nil
}

// ReactionSummary aggregates one emoji on one comment for a viewer.
type ReactionSummary struct {
	Emoji string
	Count int
	Mine  bool
}

// AssigneeCandidate is a user who can edit an artefact, offered to editors to assign a
// change request to.
type AssigneeCandidate struct {
	UserID      UserID
	DisplayName string
	Email       string
}

// Mention is a user named in a comment who had access when it was posted.
type Mention struct {
	UserID      UserID `json:"user_id"`
	DisplayName string `json:"display_name"`
}

// MentionCandidate is a user a viewer may mention; emails are never exposed.
type MentionCandidate struct {
	UserID      UserID
	DisplayName string
}

var (
	ErrWebhooksDisabled  = Wrap(ErrForbidden, "WEBHOOKS_DISABLED", "outbound webhooks are not enabled on this server")
	ErrInvalidWebhookURL = Wrap(ErrValidation, "INVALID_WEBHOOK_URL", "webhook URLs must be https:// on a host allowed by the administrator")
	ErrWebhookNotFound   = Wrap(ErrNotFound, "WEBHOOK_NOT_FOUND", "no webhook configured")
)

// WebhookAllowlist matches webhook hosts against administrator patterns: an exact host
// ("hooks.slack.com") or a wildcard over subdomains ("*.example.com", which does not
// match "example.com" itself). An empty allowlist disables webhooks.
type WebhookAllowlist []string

func (l WebhookAllowlist) Enabled() bool { return len(l) > 0 }

func (l WebhookAllowlist) allows(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, p := range l {
		p = strings.ToLower(strings.TrimSpace(p))
		if suffix, ok := strings.CutPrefix(p, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
		} else if p != "" && host == p {
			return true
		}
	}
	return false
}

// ValidateWebhookURL returns the normalized URL. It refuses anything but https on the
// default port, credentials, fragments, IP literals and hosts outside the allowlist; the
// sender still checks the resolved addresses (see the outbound webhook adapter).
func (l WebhookAllowlist) ValidateWebhookURL(raw string) (string, error) {
	if !l.Enabled() {
		return "", ErrWebhooksDisabled
	}
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 {
		return "", ErrInvalidWebhookURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return "", ErrInvalidWebhookURL
	}
	host := u.Hostname()
	if host == "" || (u.Port() != "" && u.Port() != "443") || net.ParseIP(host) != nil || !l.allows(host) {
		return "", ErrInvalidWebhookURL
	}
	u.Host = strings.ToLower(host)
	return u.String(), nil
}

// Webhook is a user's outbound notification endpoint.
type Webhook struct {
	UserID         UserID
	URL            string
	LastError      string
	LastDeliveryAt *time.Time
}

// WebhookDelivery is a closed notification batch to post to its recipient's webhook.
type WebhookDelivery struct {
	Notification Notification
	URL          string
}

// Summary is a one-line plain-text description of the entry.
func (n Notification) Summary() string {
	actor := n.ActorName
	if actor == "" {
		actor = "Someone"
	}
	title := "“" + n.ArtefactTitle + "”"
	switch n.Kind {
	case NotifyVersion:
		if n.Count > 1 {
			return fmt.Sprintf("%d new versions of %s (latest v%d by %s)", n.Count, title, n.Version, actor)
		}
		return fmt.Sprintf("%s published version %d of %s", actor, n.Version, title)
	case NotifyComment:
		if n.Count > 1 {
			return fmt.Sprintf("%d new comments on %s, latest by %s: %s", n.Count, title, actor, n.Excerpt)
		}
		return fmt.Sprintf("%s commented on %s: %s", actor, title, n.Excerpt)
	case NotifyMention:
		return fmt.Sprintf("%s mentioned you on %s: %s", actor, title, n.Excerpt)
	case NotifyShare:
		return fmt.Sprintf("%s shared %s with you (%s)", actor, title, n.Excerpt)
	case NotifyRequestCreated:
		if n.Count > 1 {
			return fmt.Sprintf("%d new change requests on %s, latest by %s: %s", n.Count, title, actor, n.Excerpt)
		}
		return fmt.Sprintf("%s requested a change on %s: %s", actor, title, n.Excerpt)
	case NotifyRequestDone:
		return fmt.Sprintf("%s completed your change request on %s in version %d: %s", actor, title, n.Version, n.Excerpt)
	case NotifyRequestDeclined:
		return fmt.Sprintf("%s declined your change request on %s: %s", actor, title, n.Excerpt)
	case NotifyRequestClaimed:
		return fmt.Sprintf("%s started working on your change request on %s: %s", actor, title, n.Excerpt)
	case NotifyRequestReopened:
		return fmt.Sprintf("%s reopened a change request on %s: %s", actor, title, n.Excerpt)
	case NotifyRequestWithdrawn:
		return fmt.Sprintf("%s withdrew a change request assigned to you on %s: %s", actor, title, n.Excerpt)
	case NotifyPublicWriteExpiring:
		return fmt.Sprintf("Anonymous editing of %s ends %s", title, n.Excerpt)
	}
	return title
}

// WebhookPayload is the JSON posted to user webhooks. Text makes it a valid Slack (and
// Mattermost) incoming-webhook message; the other fields serve generic receivers.
type WebhookPayload struct {
	Text     string                 `json:"text"`
	Event    NotificationKind       `json:"event"`
	Count    int                    `json:"count"`
	Actor    string                 `json:"actor,omitempty"`
	Excerpt  string                 `json:"excerpt,omitempty"`
	Version  int                    `json:"version,omitempty"`
	Artefact WebhookPayloadArtefact `json:"artefact"`
	At       string                 `json:"at"`
}

type WebhookPayloadArtefact struct {
	ID    ArtefactID `json:"id"`
	Title string     `json:"title"`
	URL   string     `json:"url"`
}

// NewWebhookPayload links to the artefact viewer on appOrigin.
func NewWebhookPayload(n Notification, appOrigin string) WebhookPayload {
	link := strings.TrimSuffix(appOrigin, "/") + "/a/" + string(n.ArtefactID)
	return WebhookPayload{
		Text:     n.Summary() + "\n" + link,
		Event:    n.Kind,
		Count:    n.Count,
		Actor:    n.ActorName,
		Excerpt:  n.Excerpt,
		Version:  n.Version,
		Artefact: WebhookPayloadArtefact{ID: n.ArtefactID, Title: n.ArtefactTitle, URL: link},
		At:       n.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
