package artefacts

import "github.com/JLugagne/capsilo/internal/artefacts/outbound/tsxbuild"

// RunBuildWorkerIfRequested turns the process into the one-shot TSX/JSX build worker
// when it was started with the hidden worker argument (the publish build re-executes
// the binary so a hostile source can only crash the worker), and exits. In any other
// process it returns at once. Call it first in main, and in the TestMain of test
// packages that publish TSX through a full artefacts module.
func RunBuildWorkerIfRequested() { tsxbuild.MaybeRunWorker() }
