package changebus

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingDB struct {
	payloads []string
}

func (r *recordingDB) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	if len(args) == 2 {
		payload, _ := args[1].(string)
		r.payloads = append(r.payloads, payload)
	}
	return pgconn.CommandTag{}, nil
}

func TestPublishChangeSplitsLargeAudiencesUnderTheNotifyLimit(t *testing.T) {
	users := make([]string, 400)
	for i := range users {
		users[i] = strings.Repeat("u", 30) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)) + string(rune('a'+(i/676)%26))
	}
	groups := []string{"engineering", "design", "engineering"}
	db := &recordingDB{}
	pub := NewPublisher(db)

	err := pub.PublishChange(context.Background(), changepub.Change{
		Kind:   changepub.KindArtefacts,
		Reason: "artefact.created",
		Users:  users,
		Groups: groups,
	})
	require.NoError(t, err)
	require.Greater(t, len(db.payloads), 1, "large audience needs several NOTIFY calls")

	seenUsers := map[string]bool{}
	seenGroups := map[string]bool{}
	for _, raw := range db.payloads {
		assert.LessOrEqual(t, len(raw), maxNotifyPayload)
		var evt changepub.Change
		require.NoError(t, json.Unmarshal([]byte(raw), &evt))
		assert.Equal(t, changepub.KindArtefacts, evt.Kind)
		assert.Equal(t, "artefact.created", evt.Reason)
		assert.False(t, len(evt.Users) > 0 && len(evt.Groups) > 0, "users and groups travel in separate payloads")
		for _, u := range evt.Users {
			seenUsers[u] = true
		}
		for _, g := range evt.Groups {
			seenGroups[g] = true
		}
	}
	assert.Len(t, seenUsers, len(users))
	assert.Equal(t, map[string]bool{"engineering": true, "design": true}, seenGroups)
}

func TestPublishChangeDefaultsKindAndSkipsEmptyAudience(t *testing.T) {
	db := &recordingDB{}
	pub := NewPublisher(db)

	require.NoError(t, pub.PublishChange(context.Background(), changepub.Change{Kind: "", Reason: "x", Users: []string{"  "}}))
	assert.Empty(t, db.payloads, "empty audiences are not broadcast")

	require.NoError(t, pub.PublishChange(context.Background(), changepub.Change{Reason: "folder.changed", Users: []string{"user-a"}}))
	require.Len(t, db.payloads, 1)
	var evt changepub.Change
	require.NoError(t, json.Unmarshal([]byte(db.payloads[0]), &evt))
	assert.Equal(t, changepub.KindArtefacts, evt.Kind)
	assert.Equal(t, []string{"user-a"}, evt.Users)
}
