package tsxbuild

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// WorkerArg is the hidden first command-line argument that turns the binary into a
// one-shot build worker (see MaybeRunWorker). It is not a user-facing command.
const WorkerArg = "__oa-tsx-build-worker"

const (
	workerMaxStack  = 256 << 20
	workerMemLimit  = 1 << 30
	workerAddrSpace = 4 << 30
	workerMaxInput  = 128 << 20
)

type workerRequest struct {
	Imports        map[string]string `json:"imports"`
	Files          []workerFile      `json:"files"`
	Entries        []string          `json:"entries"`
	MaxOutputBytes int64             `json:"max_output_bytes"`
	TimeoutMS      int64             `json:"timeout_ms"`
}

type workerFile struct {
	Path          string `json:"path"`
	Content       []byte `json:"content"`
	GeneratedFrom string `json:"generated_from,omitempty"`
}

type workerResponse struct {
	Files []workerFile `json:"files,omitempty"`
	Error string       `json:"error,omitempty"`
}

// MaybeRunWorker turns the process into a build worker when its first argument is
// WorkerArg: it caps its own stack, memory and (on Linux) address space, reads one
// build request on stdin, writes the result on stdout and exits; a source that
// overflows those limits kills only this worker. Call it first in main, and in the
// TestMain of every test package that builds through a Bundler, before anything reads
// configuration or opens connections. It returns at once in any other process.
func MaybeRunWorker() {
	if len(os.Args) < 2 || os.Args[1] != WorkerArg {
		return
	}
	os.Exit(serveWorker(os.Stdin, os.Stdout))
}

func serveWorker(in io.Reader, out io.Writer) int {
	debug.SetMaxStack(workerMaxStack)
	debug.SetMemoryLimit(workerMemLimit)
	limitAddressSpace(workerAddrSpace)
	var req workerRequest
	if err := json.NewDecoder(io.LimitReader(in, workerMaxInput)).Decode(&req); err != nil {
		return 1
	}
	if err := json.NewEncoder(out).Encode(compileRequest(req)); err != nil {
		return 1
	}
	return 0
}

func compileRequest(req workerRequest) workerResponse {
	timeout := time.Duration(req.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	files := make([]domain.ArtefactFile, len(req.Files))
	for i, f := range req.Files {
		files[i] = domain.ArtefactFile{Path: f.Path, Content: f.Content}
	}
	c := &compiler{imports: req.Imports}
	built, err := c.build(context.Background(), files, req.Entries, req.MaxOutputBytes, timeout)
	if err != nil {
		var derr *domain.Error
		if errors.As(err, &derr) {
			return workerResponse{Error: derr.Message}
		}
		return workerResponse{Error: "the TSX/JSX build failed"}
	}
	resp := workerResponse{Files: make([]workerFile, len(built))}
	for i, f := range built {
		resp.Files[i] = workerFile{Path: f.Path, Content: f.Content, GeneratedFrom: f.GeneratedFrom}
	}
	return resp
}
