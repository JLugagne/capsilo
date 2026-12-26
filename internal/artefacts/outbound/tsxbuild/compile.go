package tsxbuild

import (
	"context"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/evanw/esbuild/pkg/api"
)

const (
	namespace     = "artefact"
	entryToken    = "oa-entry"
	outFile       = "/oa-tsx-build/out.js"
	workDir       = "/oa-tsx-build"
	maxMessages   = 10
	maxErrorBytes = 4096
)

var loaders = map[string]api.Loader{
	".tsx":  api.LoaderTSX,
	".ts":   api.LoaderTS,
	".jsx":  api.LoaderJSX,
	".js":   api.LoaderJS,
	".mjs":  api.LoaderJS,
	".json": api.LoaderJSON,
}

var computedImportRe = regexp.MustCompile(`\b(?:import|require)\s*\((?:\s|\(|/\*[\s\S]*?\*/|//[^\n]*\n)*(?:` + "`" + `|"(?:[^"\\\n]|\\.)*"\s*\+|'(?:[^'\\\n]|\\.)*'\s*\+)`)

var resolveExts = []string{".tsx", ".ts", ".jsx", ".js", ".mjs", ".json"}

type compiler struct {
	imports map[string]string
}

func timeoutError(d time.Duration) error {
	return domain.NewBuildError("the build did not finish in time (" + d.String() + ")")
}

func (c *compiler) build(ctx context.Context, files []domain.ArtefactFile, entries []string, maxOutputBytes int64, timeout time.Duration) ([]domain.ArtefactFile, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sources := make(map[string]string, len(files))
	for _, f := range files {
		sources[f.Path] = string(f.Content)
	}
	out := make([]domain.ArtefactFile, 0, len(entries))
	var total int64
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, timeoutError(timeout)
		}
		if _, ok := sources[entry]; !ok {
			return nil, domain.NewBuildError(entry + ": entry point is not a file of this version")
		}
		code, err := c.buildOne(ctx, sources, entry, timeout)
		if err != nil {
			return nil, err
		}
		total += int64(len(code))
		if maxOutputBytes > 0 && total > maxOutputBytes {
			return nil, errOutputTooLarge
		}
		out = append(out, domain.ArtefactFile{
			Path:          domain.BuildOutputPath(entry),
			MIMEType:      outputMIMEType,
			Content:       code,
			GeneratedFrom: entry,
		})
	}
	return out, nil
}

func (c *compiler) buildOne(ctx context.Context, sources map[string]string, entry string, timeout time.Duration) ([]byte, error) {
	bctx, cerr := api.Context(c.options(sources, entry))
	if cerr != nil {
		return nil, domain.NewBuildError(formatMessages(cerr.Errors))
	}
	defer bctx.Dispose()

	done := make(chan api.BuildResult, 1)
	go func() { done <- bctx.Rebuild() }()
	var res api.BuildResult
	select {
	case res = <-done:
	case <-ctx.Done():
		bctx.Cancel()
		<-done
		return nil, timeoutError(timeout)
	}
	if len(res.Errors) > 0 {
		return nil, domain.NewBuildError(formatMessages(res.Errors))
	}
	if len(res.OutputFiles) != 1 || res.OutputFiles[0].Path != outFile {
		return nil, domain.NewBuildError(entry + ": the build produced unexpected outputs")
	}
	return res.OutputFiles[0].Contents, nil
}

func (c *compiler) options(sources map[string]string, entry string) api.BuildOptions {
	return api.BuildOptions{
		EntryPoints:     []string{entryToken},
		Outfile:         outFile,
		AbsWorkingDir:   workDir,
		Write:           false,
		Bundle:          true,
		Format:          api.FormatESModule,
		Platform:        api.PlatformBrowser,
		Target:          api.ES2022,
		Sourcemap:       api.SourceMapInline,
		SourcesContent:  api.SourcesContentInclude,
		JSX:             api.JSXAutomatic,
		JSXImportSource: "preact",
		TsconfigRaw:     "{}",
		LogLevel:        api.LogLevelSilent,
		Banner:          map[string]string{"js": domain.GeneratedBanner(entry)},
		Plugins: []api.Plugin{{
			Name: "artefact-files",
			Setup: func(pb api.PluginBuild) {
				pb.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
					return c.resolve(sources, entry, args), nil
				})
				pb.OnLoad(api.OnLoadOptions{Filter: ".*"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
					return load(sources, args), nil
				})
			},
		}},
	}
}

func reject(text string) api.OnResolveResult {
	return api.OnResolveResult{Errors: []api.Message{{Text: text}}}
}

func (c *compiler) resolve(sources map[string]string, entry string, args api.OnResolveArgs) api.OnResolveResult {
	spec := args.Path
	if args.Kind == api.ResolveEntryPoint {
		if _, ok := sources[entry]; ok && spec == entryToken {
			return api.OnResolveResult{Path: entry, Namespace: namespace}
		}
		return reject(strconv.Quote(entry) + " is not a file of this version")
	}
	if args.Namespace != namespace {
		return reject("imports are only resolved among the artefact files")
	}
	switch {
	case spec == "" || strings.ContainsAny(spec, "\\\x00"):
		return reject("invalid import path " + strconv.Quote(spec))
	case spec == "." || spec == ".." || strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../"):
		return resolveRelative(sources, args.Importer, spec)
	case strings.HasPrefix(spec, "/"):
		return reject("absolute import " + strconv.Quote(spec) + " is not allowed: import artefact files with a relative path (./file)")
	case strings.Contains(spec, ":"):
		return reject("import " + strconv.Quote(spec) + " is not allowed: URLs and node: modules cannot be imported, only artefact files and the runtime libraries")
	}
	if url, ok := c.imports[spec]; ok {
		return api.OnResolveResult{Path: url, External: true}
	}
	return reject("package " + strconv.Quote(spec) + " is not available: only the runtime libraries (preact, preact/hooks, htm, react, react-dom, react/jsx-runtime, ...) can be imported")
}

func resolveRelative(sources map[string]string, importer, spec string) api.OnResolveResult {
	joined := path.Join(path.Dir(importer), spec)
	if joined == ".." || strings.HasPrefix(joined, "../") {
		return reject("import " + strconv.Quote(spec) + " escapes the artefact files")
	}
	candidates := make([]string, 0, 2+2*len(resolveExts))
	if joined != "." {
		candidates = append(candidates, joined)
		for _, ext := range resolveExts {
			candidates = append(candidates, joined+ext)
		}
	}
	for _, ext := range resolveExts {
		candidates = append(candidates, path.Join(joined, "index"+ext))
	}
	for _, c := range candidates {
		if _, ok := sources[c]; ok {
			return api.OnResolveResult{Path: c, Namespace: namespace}
		}
	}
	return reject("cannot find " + strconv.Quote(spec) + " among the artefact files")
}

func load(sources map[string]string, args api.OnLoadArgs) api.OnLoadResult {
	if args.Namespace != namespace {
		return api.OnLoadResult{Errors: []api.Message{{Text: "only artefact files can be loaded"}}}
	}
	content, ok := sources[args.Path]
	if !ok {
		return api.OnLoadResult{Errors: []api.Message{{Text: strconv.Quote(args.Path) + " is not a file of this version"}}}
	}
	loader, ok := loaders[strings.ToLower(path.Ext(args.Path))]
	if !ok {
		return api.OnLoadResult{Errors: []api.Message{{Text: strconv.Quote(args.Path) + " cannot be imported: only .ts, .tsx, .js, .jsx, .mjs and .json files can (link stylesheets and assets from HTML)"}}}
	}
	if loader != api.LoaderJSON {
		if msgs := computedImports(args.Path, content, loader); len(msgs) > 0 {
			return api.OnLoadResult{Errors: msgs}
		}
	}
	return api.OnLoadResult{Contents: &content, Loader: loader}
}

func computedImports(file, content string, loader api.Loader) []api.Message {
	res := api.Transform(content, api.TransformOptions{
		Loader:          loader,
		Sourcefile:      file,
		Format:          api.FormatESModule,
		Target:          api.ES2022,
		JSX:             api.JSXAutomatic,
		JSXImportSource: "preact",
		TsconfigRaw:     "{}",
		LogLevel:        api.LogLevelSilent,
	})
	if len(res.Errors) > 0 {
		return res.Errors
	}
	if computedImportRe.Match(res.Code) {
		return []api.Message{{Text: file + ": import() and require() need a plain string path (computed paths such as template literals or concatenations are not supported)"}}
	}
	return nil
}

func formatMessages(msgs []api.Message) string {
	var sb strings.Builder
	for i, m := range msgs {
		if i == maxMessages {
			sb.WriteString("\n(" + strconv.Itoa(len(msgs)-maxMessages) + " more errors)")
			break
		}
		if i > 0 {
			sb.WriteString("\n")
		}
		if loc := m.Location; loc != nil {
			sb.WriteString(strings.TrimPrefix(loc.File, namespace+":") + ":" + strconv.Itoa(loc.Line) + ":" + strconv.Itoa(loc.Column+1) + ": ")
		}
		sb.WriteString(m.Text)
	}
	msg := sb.String()
	if msg == "" {
		msg = "the TSX/JSX build failed"
	}
	if len(msg) > maxErrorBytes {
		msg = strings.ToValidUTF8(msg[:maxErrorBytes], "") + "..."
	}
	return msg
}
