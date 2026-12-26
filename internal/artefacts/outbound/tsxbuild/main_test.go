package tsxbuild_test

import (
	"os"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/outbound/tsxbuild"
)

func TestMain(m *testing.M) {
	tsxbuild.MaybeRunWorker()
	os.Exit(m.Run())
}
