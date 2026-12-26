package domain_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewEventSanitizesActorAndDetails(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ev := domain.NewEvent("a", "u", "  Eve\u202e\x07 ", domain.EventShareSet, map[string]string{
		"label":       "line\nbreak\u2066<b>x</b>",
		"Bad-Key":     "dropped",
		"":            "dropped",
		"long":        strings.Repeat("é", 500),
		"principal":   "<img src=x onerror=alert(1)>",
		"invalid_utf": "a\xffb",
	}, now)

	_, err := domain.ParseEventID(string(ev.ID))
	require.NoError(t, err, "ids are UUIDs")
	assert.Equal(t, "Eve", ev.ActorName)
	assert.Equal(t, "linebreak<b>x</b>", ev.Details["label"], "markup stays as text; control and bidi characters go")
	assert.Equal(t, "<img src=x onerror=alert(1)>", ev.Details["principal"])
	assert.Equal(t, "ab", ev.Details["invalid_utf"])
	assert.NotContains(t, ev.Details, "Bad-Key")
	assert.NotContains(t, ev.Details, "")
	assert.Equal(t, 201, utf8.RuneCountInString(ev.Details["long"]), "200 characters and an ellipsis")
	assert.True(t, strings.HasSuffix(ev.Details["long"], "…"))
	assert.Equal(t, now, ev.CreatedAt)
}

func TestNewEventKeepsAtMostEightDetails(t *testing.T) {
	details := map[string]string{}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		details[k] = k
	}
	ev := domain.NewEvent("a", "", "", domain.EventVersionPublish, details, time.Now())
	assert.Len(t, ev.Details, 8)
	assert.Empty(t, ev.ActorID, "anonymous actors have no id")
}

func TestClampEventLimit(t *testing.T) {
	assert.Equal(t, domain.EventDefaultLimit, domain.ClampEventLimit(0))
	assert.Equal(t, domain.EventDefaultLimit, domain.ClampEventLimit(-5))
	assert.Equal(t, 10, domain.ClampEventLimit(10))
	assert.Equal(t, domain.EventMaxLimit, domain.ClampEventLimit(10_000))
}

func TestParseEventIDRejectsGarbage(t *testing.T) {
	_, err := domain.ParseEventID("1 OR 1=1")
	assert.ErrorIs(t, err, domain.ErrInvalidID)
}
