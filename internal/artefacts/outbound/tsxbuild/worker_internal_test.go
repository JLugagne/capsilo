package tsxbuild

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkerEnvironmentCarriesNoSecrets(t *testing.T) {
	t.Setenv("CAPSILO_DATABASE__PASSWORD", "hunter2")
	t.Setenv("CAPSILO_AUTH__MASTER_KEY", "master")
	for _, kv := range workerEnv() {
		assert.True(t, strings.HasPrefix(kv, "GORACE="), "the worker never inherits the server environment: %q", kv)
	}
}
