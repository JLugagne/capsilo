package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// CommentAnchor holds structured location metadata so a comment can be pinned
// to a specific word/phrase, HTML tag/selector, or presentation slide.
type CommentAnchor struct {
	Kind       string   `json:"kind"`                  // "text" | "element" | "slide"
	Quote      string   `json:"quote,omitempty"`       // selected word or sentence
	Prefix     string   `json:"prefix,omitempty"`      // surrounding text before quote
	Suffix     string   `json:"suffix,omitempty"`      // surrounding text after quote
	Selector   string   `json:"selector,omitempty"`    // CSS selector for targeted HTML element
	Tag        string   `json:"tag,omitempty"`         // HTML tag name (e.g. h1, button, table)
	XPct       *float64 `json:"x_pct,omitempty"`       // relative X coordinate (0..100)
	YPct       *float64 `json:"y_pct,omitempty"`       // relative Y coordinate (0..100)
	SlideID    string   `json:"slide_id,omitempty"`    // presentation slide ID
	SlideIndex *int     `json:"slide_index,omitempty"` // 0-based slide index
}

// ValidateCommentAnchor validates and normalizes optional structured anchor metadata.
func ValidateCommentAnchor(in *CommentAnchor) (*CommentAnchor, error) {
	if in == nil {
		return nil, nil
	}
	out := &CommentAnchor{
		Kind:     strings.ToLower(strings.TrimSpace(in.Kind)),
		Quote:    strings.TrimSpace(in.Quote),
		Prefix:   in.Prefix,
		Suffix:   in.Suffix,
		Selector: strings.TrimSpace(in.Selector),
		Tag:      strings.ToLower(strings.TrimSpace(in.Tag)),
		SlideID:  strings.TrimSpace(in.SlideID),
	}
	switch out.Kind {
	case "point", "text", "element", "slide":
	default:
		return nil, ErrInvalidComment
	}
	if utf8.RuneCountInString(out.Quote) > 300 ||
		utf8.RuneCountInString(out.Prefix) > 100 ||
		utf8.RuneCountInString(out.Suffix) > 100 ||
		utf8.RuneCountInString(out.Selector) > 400 ||
		utf8.RuneCountInString(out.Tag) > 32 ||
		utf8.RuneCountInString(out.SlideID) > 64 {
		return nil, ErrInvalidComment
	}
	if in.XPct != nil {
		v := *in.XPct
		if v < 0 || v > 100 {
			return nil, ErrInvalidComment
		}
		out.XPct = &v
	}
	if in.YPct != nil {
		v := *in.YPct
		if v < 0 || v > 100 {
			return nil, ErrInvalidComment
		}
		out.YPct = &v
	}
	if in.SlideIndex != nil {
		idx := *in.SlideIndex
		if idx < 0 || idx > 500 {
			return nil, ErrInvalidComment
		}
		out.SlideIndex = &idx
	}
	return out, nil
}

func summarizeAnchor(a *CommentAnchor) string {
	if a == nil {
		return ""
	}
	var parts []string
	if a.Kind == "slide" && a.SlideIndex != nil {
		parts = append(parts, fmt.Sprintf("Slide %d", *a.SlideIndex+1))
	}
	if a.Quote != "" {
		q := a.Quote
		if utf8.RuneCountInString(q) > 70 {
			runes := []rune(q)
			q = string(runes[:69]) + "…"
		}
		parts = append(parts, "« "+q+" »")
	}
	if a.Kind == "point" && a.XPct != nil && a.YPct != nil && a.Quote == "" {
		parts = append(parts, fmt.Sprintf("Position (%.0f%%, %.0f%%)", *a.XPct, *a.YPct))
	}
	if a.Tag != "" {
		parts = append(parts, "<"+a.Tag+">")
	} else if a.Selector != "" && len(parts) == 0 {
		sel := a.Selector
		if utf8.RuneCountInString(sel) > 80 {
			runes := []rune(sel)
			sel = string(runes[:79]) + "…"
		}
		parts = append(parts, sel)
	}
	res := strings.Join(parts, " · ")
	if utf8.RuneCountInString(res) > 200 {
		res = string([]rune(res)[:200])
	}
	return res
}

// Comment represents an authenticated user's review comment on any artefact kind
// (code, document, or presentation). Anonymous commenting is strictly forbidden.
type Comment struct {
	id          CommentID
	artefactID  ArtefactID
	authorID    UserID
	parentID    *CommentID
	authorEmail string
	authorName  string
	body        string
	anchor      string
	anchorData  *CommentAnchor
	resolved    bool
	resolvedBy  *UserID
	resolvedAt  *time.Time
	createdAt   time.Time
	updatedAt   time.Time
	mentions    []Mention
	page        string
	request     *ChangeRequest
}

func NewComment(artefactID ArtefactID, authorID UserID, authorEmail, authorName, body, anchor string, anchorData *CommentAnchor, now time.Time) (*Comment, error) {
	if strings.TrimSpace(string(authorID)) == "" {
		return nil, ErrActorRequired
	}
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		return nil, ErrInvalidComment
	}
	validAnchorData, err := ValidateCommentAnchor(anchorData)
	if err != nil {
		return nil, err
	}
	anchor = strings.TrimSpace(anchor)
	if anchor == "" && validAnchorData != nil {
		anchor = summarizeAnchor(validAnchorData)
	}
	if utf8.RuneCountInString(anchor) > 200 {
		return nil, ErrInvalidComment
	}
	authorEmail = strings.TrimSpace(authorEmail)
	authorName = strings.TrimSpace(authorName)
	if authorName == "" {
		authorName = authorEmail
	}
	return &Comment{
		id:          CommentID(NewID()),
		artefactID:  artefactID,
		authorID:    authorID,
		authorEmail: authorEmail,
		authorName:  authorName,
		body:        body,
		anchor:      anchor,
		anchorData:  validAnchorData,
		createdAt:   now,
		updatedAt:   now,
	}, nil
}

// NewReply answers the thread rooted at parent. Threads are one level deep, so replying
// to a reply returns ErrInvalidComment; replies carry no anchor of their own.
func NewReply(parent *Comment, authorID UserID, authorEmail, authorName, body string, now time.Time) (*Comment, error) {
	if parent == nil || parent.parentID != nil {
		return nil, ErrInvalidComment
	}
	c, err := NewComment(parent.artefactID, authorID, authorEmail, authorName, body, "", nil, now)
	if err != nil {
		return nil, err
	}
	pid := parent.id
	c.parentID = &pid
	c.page = parent.page
	return c, nil
}

func ReconstituteComment(
	id CommentID, artefactID ArtefactID, authorID UserID,
	authorEmail, authorName, body, anchor string,
	anchorData *CommentAnchor,
	resolved bool, resolvedBy *UserID, resolvedAt *time.Time,
	createdAt, updatedAt time.Time,
) *Comment {
	return &Comment{
		id: id, artefactID: artefactID, authorID: authorID,
		authorEmail: authorEmail, authorName: authorName, body: body, anchor: anchor,
		anchorData: anchorData,
		resolved:   resolved, resolvedBy: resolvedBy, resolvedAt: resolvedAt,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

func (c *Comment) ID() CommentID          { return c.id }
func (c *Comment) ArtefactID() ArtefactID { return c.artefactID }
func (c *Comment) AuthorID() UserID       { return c.authorID }

// ParentID is the thread root a reply answers (nil for a thread root).
func (c *Comment) ParentID() *CommentID { return c.parentID }

// RestoreParent sets the persisted thread root when rehydrating a reply.
func (c *Comment) RestoreParent(id *CommentID) { c.parentID = id }

func (c *Comment) AuthorEmail() string        { return c.authorEmail }
func (c *Comment) AuthorName() string         { return c.authorName }
func (c *Comment) Body() string               { return c.body }
func (c *Comment) Anchor() string             { return c.anchor }
func (c *Comment) AnchorData() *CommentAnchor { return c.anchorData }
func (c *Comment) Resolved() bool             { return c.resolved }
func (c *Comment) ResolvedBy() *UserID        { return c.resolvedBy }
func (c *Comment) ResolvedAt() *time.Time     { return c.resolvedAt }
func (c *Comment) CreatedAt() time.Time       { return c.createdAt }
func (c *Comment) UpdatedAt() time.Time       { return c.updatedAt }

// Mentions are the users the comment notified; they had access when it was posted.
func (c *Comment) Mentions() []Mention { return c.mentions }

// Page is the slug of the page the comment is about; empty means the root page (or the
// only page of a single-page artefact). Replies inherit the page of their thread root.
func (c *Comment) Page() string { return c.page }

// SetPage binds the comment to a page slug (empty: root page). Errors: ErrInvalidPage.
func (c *Comment) SetPage(slug string) error {
	if slug == "" {
		c.page = ""
		return nil
	}
	s, err := NormalizePageSlug(slug)
	if err != nil {
		return err
	}
	c.page = s
	return nil
}

// SetMentions records at most MaxMentions resolved mentions, deduplicated by user.
func (c *Comment) SetMentions(m []Mention) {
	seen := make(map[UserID]bool, len(m))
	out := make([]Mention, 0, len(m))
	for _, x := range m {
		if x.UserID == "" || seen[x.UserID] || len(out) >= MaxMentions {
			continue
		}
		seen[x.UserID] = true
		out = append(out, x)
	}
	c.mentions = out
}

func (c *Comment) SetResolved(resolved bool, by UserID, now time.Time) {
	c.resolved = resolved
	if resolved {
		uid := by
		t := now
		c.resolvedBy = &uid
		c.resolvedAt = &t
	} else {
		c.resolvedBy = nil
		c.resolvedAt = nil
	}
	c.updatedAt = now
}

func (c *Comment) CanDelete(actor *Actor, artefactRole Role) bool {
	if actor == nil || actor.UserID == "" {
		return false
	}
	return c.authorID == actor.UserID || artefactRole == RoleOwner
}
