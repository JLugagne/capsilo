package http

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type resolverFunc func(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error)

func (f resolverFunc) DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error) {
	return f(ctx, artefactID, collection, docID, withDocument)
}

func newTestClient(h *Hub, artefactID, role, principal string, subs ...string) *wsClient {
	c := &wsClient{
		artefactID: artefactID,
		send:       make(chan []byte, 8),
		viewer:     domain.Viewer{Role: role, Principal: principal},
		subs:       map[string]struct{}{},
	}
	for _, s := range subs {
		c.subscribe(s)
	}
	h.register(c)
	return c
}

func drain(c *wsClient) []map[string]any {
	var out []map[string]any
	for {
		select {
		case p := <-c.send:
			var m map[string]any
			_ = json.Unmarshal(p, &m)
			out = append(out, m)
		default:
			return out
		}
	}
}

func TestBroadcastDocChangeFiltersPerSubscriber(t *testing.T) {
	h := NewHub()
	author := newTestClient(h, "a1", "contribute", "u1", "answers")
	other := newTestClient(h, "a1", "contribute", "u2", "answers")
	editor := newTestClient(h, "a1", "editor", "u3", "answers")
	notSubscribed := newTestClient(h, "a1", "owner", "u4", "votes")
	otherArtefact := newTestClient(h, "a2", "owner", "u1", "answers")

	calls := 0
	r := resolverFunc(func(_ context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error) {
		calls++
		assert.Equal(t, "a1", artefactID)
		assert.True(t, withDocument)
		return artefactport.Change{
			ReadOwn:   true,
			Document:  &artefactport.Document{Collection: collection, ID: docID, Data: json.RawMessage(`{"x":1}`), Version: 3},
			CreatedBy: "u1",
		}, nil
	})
	h.BroadcastDocChange(context.Background(), r, eventbus.DocChange{ArtefactID: "a1", Collection: "answers", ID: "d1", Op: "put", CreatedBy: "spoofed"})
	assert.Equal(t, 1, calls, "the document is loaded once per event")

	got := drain(author)
	require.Len(t, got, 1)
	assert.Equal(t, "doc_changed", got[0]["type"])
	doc := got[0]["document"].(map[string]any)
	assert.Equal(t, true, doc["mine"])
	assert.NotContains(t, doc, "created_by", "the author principal never reaches clients")

	assert.Empty(t, drain(other), "read_own hides other authors' documents")
	got = drain(editor)
	require.Len(t, got, 1)
	assert.Equal(t, false, got[0]["document"].(map[string]any)["mine"])
	assert.Empty(t, drain(notSubscribed))
	assert.Empty(t, drain(otherArtefact))
}

func TestBroadcastDocChangeDeletesAndIdleArtefacts(t *testing.T) {
	h := NewHub()
	author := newTestClient(h, "a1", "contribute", "u1", "answers")
	other := newTestClient(h, "a1", "read", "u2", "answers")
	r := resolverFunc(func(_ context.Context, _, _, _ string, withDocument bool) (artefactport.Change, error) {
		assert.False(t, withDocument, "deletes never load the document")
		return artefactport.Change{ReadOwn: true}, nil
	})
	h.BroadcastDocChange(context.Background(), r, eventbus.DocChange{ArtefactID: "a1", Collection: "answers", ID: "d1", Op: "delete", CreatedBy: "u1"})
	got := drain(author)
	require.Len(t, got, 1)
	assert.Equal(t, "delete", got[0]["op"])
	assert.NotContains(t, got[0], "document")
	assert.Empty(t, drain(other))

	idle := resolverFunc(func(context.Context, string, string, string, bool) (artefactport.Change, error) {
		panic("no subscriber: nothing must be loaded")
	})
	h.BroadcastDocChange(context.Background(), idle, eventbus.DocChange{ArtefactID: "a9", Collection: "answers", ID: "d1", Op: "put"})
	h.BroadcastDocChange(context.Background(), idle, eventbus.DocChange{ArtefactID: "a1", Collection: "answers", ID: "d1", Op: "drop"})
}

func TestSubscriptionLimit(t *testing.T) {
	c := &wsClient{subs: map[string]struct{}{}}
	for i := range 32 {
		require.True(t, c.subscribe(string(rune('a'+i%26))+string(rune('a'+i/26))))
	}
	assert.False(t, c.subscribe("one-too-many"))
	assert.True(t, c.subscribe("aa"), "re-subscribing is idempotent")
}

func TestDeliverSkipsUnregisteredClients(t *testing.T) {
	h := NewHub()
	c := newTestClient(h, "a1", "read", "", "x")
	h.unregister(c)
	assert.NotPanics(t, func() { h.deliver(c, []byte(`{}`)) })
}
