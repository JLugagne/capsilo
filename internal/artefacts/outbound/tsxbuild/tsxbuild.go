// Package tsxbuild implements the publish-time TSX/JSX/TS bundler with the esbuild Go
// API. esbuild only parses and prints text: it never executes artefact code. Every
// module is resolved and loaded by in-memory hooks that only know the files of the
// version being published, so nothing is ever read from the disk or the network.
//
// esbuild's parsers are recursive: a hostile, deeply nested source overflows the Go
// stack, which is a fatal runtime error that recover() cannot catch. Every build
// therefore runs in a one-shot child process (the same binary, see MaybeRunWorker) with
// an empty environment and its own stack, memory and address-space limits: a crash
// kills the child and rejects the publish, never the server.
package tsxbuild

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/bundler"
)

const (
	defaultTimeout  = 10 * time.Second
	defaultParallel = 2
	outputMIMEType  = "application/javascript"
	workerMaxStderr = 8 << 10
	workerOutSlack  = 1 << 20
	workerMaxOutput = 256 << 20
	workerKillGrace = 2 * time.Second
	slotWaitFactor  = 2
)

var (
	errOutputTooLarge = domain.NewBuildError("the build output exceeds the version size limit")
	errWorkerCrashed  = domain.NewBuildError("the TSX/JSX build crashed: the sources are probably nested too deeply or too large to compile")
	errWorkerInvalid  = domain.NewBuildError("the TSX/JSX build returned an invalid result")
	errWorkerMissing  = domain.NewBuildError("the TSX/JSX build is unavailable on this server")
	errBuildCancelled = domain.NewBuildError("the build was cancelled")
	errBuildBusy      = domain.NewBuildError("the build could not start: too many builds are running, retry in a moment")
)

// Options tunes the bundler; zero values mean a 10 s timeout and 2 concurrent builds.
type Options struct {
	// Timeout bounds one Build call (all its entries); the worker is killed after it.
	Timeout time.Duration
	// MaxConcurrent bounds the builds (worker processes) running at once across the
	// process; extra callers wait for a slot at most twice Timeout, or until their
	// context ends.
	MaxConcurrent int
}

// Bundler is safe for concurrent use. Each Build re-executes os.Executable() with
// WorkerArg, so the binary (and the TestMain of any test package that builds) must call
// MaybeRunWorker first.
type Bundler struct {
	imports map[string]string
	timeout time.Duration
	slots   chan struct{}
}

var _ bundler.Bundler = (*Bundler)(nil)

// New returns a bundler whose only allowed bare imports are the keys of imports, each
// rewritten to its absolute URL value (the runtime libraries of the CDN host, see
// cdnlibs.Imports). The map is copied.
func New(imports map[string]string, opts Options) *Bundler {
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.MaxConcurrent <= 0 {
		opts.MaxConcurrent = defaultParallel
	}
	cp := make(map[string]string, len(imports))
	for k, v := range imports {
		cp[k] = v
	}
	return &Bundler{imports: cp, timeout: opts.Timeout, slots: make(chan struct{}, opts.MaxConcurrent)}
}

func (b *Bundler) Build(ctx context.Context, files []domain.ArtefactFile, entries []string, maxOutputBytes int64) ([]domain.ArtefactFile, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	present := make(map[string]bool, len(files))
	for _, f := range files {
		present[f.Path] = true
	}
	for _, entry := range entries {
		if !present[entry] {
			return nil, domain.NewBuildError(entry + ": entry point is not a file of this version")
		}
	}
	if err := b.acquire(ctx); err != nil {
		return nil, err
	}
	defer func() { <-b.slots }()

	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()

	req := workerRequest{
		Imports:        b.imports,
		Files:          make([]workerFile, len(files)),
		Entries:        entries,
		MaxOutputBytes: maxOutputBytes,
		TimeoutMS:      b.timeout.Milliseconds(),
	}
	for i, f := range files {
		req.Files[i] = workerFile{Path: f.Path, Content: f.Content}
	}
	resp, err := b.spawn(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.artefactFiles(entries, maxOutputBytes)
}

func (b *Bundler) acquire(ctx context.Context) error {
	select {
	case b.slots <- struct{}{}:
		return nil
	default:
	}
	wait := time.NewTimer(slotWaitFactor * b.timeout)
	defer wait.Stop()
	select {
	case b.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return errBuildBusy
	case <-wait.C:
		return errBuildBusy
	}
}

func (b *Bundler) spawn(ctx context.Context, req workerRequest) (workerResponse, error) {
	exe, err := os.Executable()
	if err != nil {
		return workerResponse{}, errWorkerMissing
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return workerResponse{}, errWorkerInvalid
	}
	stdout := &cappedBuffer{max: workerOutputCap(req.MaxOutputBytes)}
	cmd := exec.CommandContext(ctx, exe, WorkerArg)
	cmd.Env = workerEnv()
	cmd.Dir = "/"
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = stdout
	cmd.Stderr = &cappedBuffer{max: workerMaxStderr}
	cmd.WaitDelay = workerKillGrace
	runErr := cmd.Run()
	if cerr := ctx.Err(); cerr != nil {
		if errors.Is(cerr, context.DeadlineExceeded) {
			return workerResponse{}, timeoutError(b.timeout)
		}
		return workerResponse{}, errBuildCancelled
	}
	if runErr != nil {
		return workerResponse{}, errWorkerCrashed
	}
	if stdout.overflow {
		return workerResponse{}, errOutputTooLarge
	}
	var resp workerResponse
	dec := json.NewDecoder(bytes.NewReader(stdout.buf.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&resp); err != nil {
		return workerResponse{}, errWorkerInvalid
	}
	return resp, nil
}

func workerOutputCap(maxOutputBytes int64) int {
	if maxOutputBytes <= 0 || maxOutputBytes > workerMaxOutput/2 {
		return workerMaxOutput
	}
	return int(maxOutputBytes)*2 + workerOutSlack
}

func (r workerResponse) artefactFiles(entries []string, maxOutputBytes int64) ([]domain.ArtefactFile, error) {
	if r.Error != "" {
		msg := r.Error
		if len(msg) > maxErrorBytes {
			msg = strings.ToValidUTF8(msg[:maxErrorBytes], "") + "..."
		}
		return nil, domain.NewBuildError(msg)
	}
	if len(r.Files) != len(entries) {
		return nil, errWorkerInvalid
	}
	out := make([]domain.ArtefactFile, 0, len(entries))
	var total int64
	for i, f := range r.Files {
		if f.GeneratedFrom != entries[i] || f.Path != domain.BuildOutputPath(entries[i]) {
			return nil, errWorkerInvalid
		}
		total += int64(len(f.Content))
		if maxOutputBytes > 0 && total > maxOutputBytes {
			return nil, errOutputTooLarge
		}
		out = append(out, domain.ArtefactFile{Path: f.Path, MIMEType: outputMIMEType, Content: f.Content, GeneratedFrom: f.GeneratedFrom})
	}
	return out, nil
}

type cappedBuffer struct {
	buf      bytes.Buffer
	max      int
	overflow bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); len(p) > room {
		c.overflow = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		return len(p), nil
	}
	c.buf.Write(p)
	return len(p), nil
}
