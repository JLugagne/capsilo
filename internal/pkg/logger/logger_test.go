package logger_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoggerContext(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(&buf, slog.LevelInfo)
	ctx := logger.WithLogger(context.Background(), log)

	got := logger.FromContext(ctx)
	require.Equal(t, log, got)

	got.Info("hello", "k", "v")
	assert.Contains(t, buf.String(), `"msg":"hello"`)
	assert.Contains(t, buf.String(), `"k":"v"`)
}

func TestFromContextFallback(t *testing.T) {
	assert.NotNil(t, logger.FromContext(context.Background()))
}
