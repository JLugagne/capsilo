package e2eapi_test

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	sharedPGOnce sync.Once
	sharedPG     *tcpostgres.PostgresContainer
	sharedPGDSN  string
	sharedPGErr  error
	sharedDBSeq  atomic.Uint64
)

func getSharedPostgres(t *testing.T) string {
	t.Helper()
	sharedPGOnce.Do(func() {
		sharedPG, sharedPGErr = tcpostgres.Run(context.Background(), "postgres:19-alpine",
			tcpostgres.WithDatabase("postgres"),
			tcpostgres.WithUsername("postgres"),
			tcpostgres.WithPassword("postgres"),
			tcpostgres.BasicWaitStrategies(),
		)
		if sharedPGErr != nil {
			return
		}
		sharedPGDSN, sharedPGErr = sharedPG.ConnectionString(context.Background(), "sslmode=disable")
	})
	if sharedPGErr != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("docker/postgres unavailable in CI: %v", sharedPGErr)
		}
		t.Skipf("docker/postgres unavailable: %v", sharedPGErr)
	}
	return sharedPGDSN
}

func runTests(m *testing.M) int {
	code := m.Run()
	if sharedPG != nil {
		_ = sharedPG.Terminate(context.Background())
	}
	return code
}

func TestMain(m *testing.M) {
	artefacts.RunBuildWorkerIfRequested()
	os.Exit(runTests(m))
}
