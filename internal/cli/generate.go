package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/christosgalano/bicep-docs/internal/markdown"
	"github.com/christosgalano/bicep-docs/internal/template"
	"github.com/christosgalano/bicep-docs/internal/types"
)

// ErrNoMatches is returned in check mode when directory input contains no file matching the pattern,
// so that a wrong directory or pattern cannot make a CI check pass vacuously.
var ErrNoMatches = errors.New("no matching files found")

// ErrOutOfDate is returned in check mode when at least one output file is missing or differs from the generated content.
var ErrOutOfDate = errors.New("file(s) out of date; run bicep-docs to update")

// ErrGraphUnavailable is returned in check mode when the dependencies section is requested but the engine cannot provide
// the deployment graph (the build engine): the documentation could not be compared without the section.
var ErrGraphUnavailable = errors.New("dependencies section unavailable")

// GenerateDocs generates documentation based on the input file or directory.
//
// If the input is a directory, it generates documentation for all files matching opts.Pattern
// (default 'main.bicep') in the directory tree. An explicit pattern (opts.PatternExplicit) with a file input is an error.
// If the input is a Bicep file, it generates documentation for that file only.
//
// The output is used only when the input is a Bicep file; in other cases it is always set to 'README.md'.
// For a directory input, titles of templates without a name are relative to opts.TitleBase, which defaults to the input directory.
//
// The opts carry the remaining settings: the sections to include, verbosity,
// decorator columns, the output mode (replace/inject/auto) and whether to omit the title.
//
// If opts.Check is set nothing is written: every target is compared with the content that a normal
// run would produce, and an error wrapping ErrOutOfDate is returned if any of them is missing or stale.
//
// A nil opts is treated as the zero Options.
func GenerateDocs(input, output string, opts *types.Options) error {
	if opts == nil {
		opts = &types.Options{}
	}
	f, err := os.Stat(input)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no such file or directory %q", input)
		}
		return err
	}

	if f.IsDir() {
		if opts.TitleBase == "" {
			// Without a config file, titles are relative to the input directory, so that they do not
			// depend on the working directory or on how the directory was spelled ('.' vs 'bicep').
			dirOpts := *opts
			dirOpts.TitleBase = input
			opts = &dirOpts
		}
		return generateDocsFromDirectory(input, opts, os.Stderr)
	}
	if opts.PatternExplicit {
		return ErrPatternWithFile
	}
	return generateDocsFromBicepFile(input, output, opts, os.Stderr)
}

// generateDocsFromDirectory processes the directory and its subdirectories recursively.
//
// Every '.bicep' file whose name matches opts.Pattern (default 'main.bicep') gets a Markdown file in the
// same directory: 'README.md' for 'main.bicep', '<stem>.md' otherwise.
// Hidden subdirectories are skipped.
//
// In check mode the out-of-date files are listed on stderr, also when another file fails to build.
// If nothing matches, a warning is written to stderr (normal mode) or an error wrapping ErrNoMatches is returned (check mode).
//
//nolint:mnd // Sensible default.
func generateDocsFromDirectory(dirPath string, opts *types.Options, stderr io.Writer) error {
	pattern := opts.Pattern
	if pattern == "" {
		pattern = defaultPattern
	}
	if err := validatePattern(pattern); err != nil {
		return err
	}

	matches, err := findMatches(dirPath, pattern)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		if opts.Check {
			return fmt.Errorf("%w: no files matching %q found under %s", ErrNoMatches, pattern, dirPath)
		}
		fmt.Fprintf(stderr, "warning: no files matching %q found under %s\n", pattern, dirPath)
		return nil
	}
	targets, err := planTargets(matches)
	if err != nil {
		return err
	}

	engine, err := openEngine(opts)
	if err != nil {
		return err
	}
	defer engine.Close()

	g := new(errgroup.Group)
	g.SetLimit(runtime.GOMAXPROCS(0) * 10)
	var stale staleFiles
	r := newRun(opts, dirPath, stderr)

	for _, t := range targets {
		g.Go(func() error {
			if !opts.Check {
				return r.writeDocs(engine, t.bicep, t.markdown)
			}
			isStale, err := r.checkBicepFile(engine, t.bicep, t.markdown)
			if isStale {
				stale.add(t.markdown)
			}
			return err
		})
	}

	// Wait for all goroutines to finish
	waitErr := g.Wait()

	// In check mode, report every out-of-date file at once, even if some other file failed to build:
	// the user should not have to fix the build error to learn about them.
	outOfDateErr := reportOutOfDate(stderr, stale.paths)

	// The first error of a goroutine takes precedence over the out-of-date summary.
	if waitErr != nil {
		return waitErr
	}
	return outOfDateErr
}

// generateDocsFromBicepFile processes a single Bicep template with an engine of its own (one engine per run);
// see processBicepFile for what it does. Warnings and the list of out-of-date files are written to stderr.
func generateDocsFromBicepFile(bicepFile, markdownFile string, opts *types.Options, stderr io.Writer) error {
	engine, err := openEngine(opts)
	if err != nil {
		return err
	}
	defer engine.Close()
	return newRun(opts, "", stderr).processBicepFile(engine, bicepFile, markdownFile)
}

// run holds the settings and the state shared by all the templates of one run.
type run struct {
	opts *types.Options
	// paramRoot is the directory searched for parameter files: the input directory in directory mode.
	// If it is empty, the directory of each template is searched.
	paramRoot string
	stderr    io.Writer
	// graphWarning makes sure that the warning about a missing deployment graph is written once per run.
	graphWarning sync.Once
}

// newRun returns the state of a run with the given options. See run.paramRoot for the meaning of paramRoot.
func newRun(opts *types.Options, paramRoot string, stderr io.Writer) *run {
	return &run{opts: opts, paramRoot: paramRoot, stderr: stderr}
}

// hasSection reports whether the run includes the section.
func (r *run) hasSection(section types.Section) bool {
	return slices.Contains(r.opts.Sections, section)
}

// openEngine creates the engine selected by opts.Engine. In verbose mode it announces the Bicep version and the engine.
// The caller must Close it.
func openEngine(opts *types.Options) (template.Engine, error) {
	var verbose io.Writer
	if opts.Verbose {
		verbose = os.Stdout
	}
	engine, err := template.NewEngine(opts.Engine, verbose)
	if err != nil {
		return nil, err
	}
	if opts.Verbose {
		fmt.Printf("Using Bicep %s (%s)\n", engine.Version(), engine.Name())
	}
	return engine, nil
}

// processBicepFile processes a Bicep template and creates/updates
// a/the corresponding Markdown file.
//
// First it compiles the Bicep template into an ARM template with the engine.
//
// Then it parses both Bicep and ARM templates gathering information about
// the template's resources, modules, parameters, user defined data types,
// user defined functions, variables, outputs, and metadata.
//
// Finally it creates a corresponding Markdown file based on the gathered information
// and the provided section.
//
// If the Markdown file already exists, it is overwritten, or only the region between the
// BEGIN/END markers is updated, depending on opts.Mode.
//
// In check mode (opts.Check) the file is only compared, never written; see checkBicepFile.
func (r *run) processBicepFile(engine template.Engine, bicepFile, markdownFile string) error {
	if r.opts.Check {
		stale, err := r.checkBicepFile(engine, bicepFile, markdownFile)
		if err != nil {
			return err
		}
		if stale {
			return reportOutOfDate(r.stderr, []string{markdownFile})
		}
		return nil
	}
	return r.writeDocs(engine, bicepFile, markdownFile)
}

// writeDocs creates/updates the Markdown file of a Bicep template (a normal, non-check run).
func (r *run) writeDocs(engine template.Engine, bicepFile, markdownFile string) error {
	tmpl, err := r.loadTemplate(engine, bicepFile)
	if err != nil {
		return err
	}

	// Create/Update Markdown file
	if err := markdown.CreateFile(markdownFile, tmpl, r.opts); err != nil {
		return fmt.Errorf("error processing %s: %w", bicepFile, err)
	}

	return nil
}

// checkBicepFile reports whether markdownFile is missing or differs from what a normal run would write.
// It never writes anything. In verbose mode an up-to-date file is announced on stdout.
func (r *run) checkBicepFile(engine template.Engine, bicepFile, markdownFile string) (stale bool, err error) {
	tmpl, err := r.loadTemplate(engine, bicepFile)
	if err != nil {
		return false, err
	}

	_, stale, err = markdown.Render(markdownFile, tmpl, r.opts)
	if err != nil {
		return false, fmt.Errorf("error processing %s: %w", bicepFile, err)
	}

	if !stale && r.opts.Verbose {
		fmt.Printf("%s: up to date\n", markdownFile)
	}
	return stale, nil
}

// loadTemplate compiles the Bicep template into an ARM template with the engine and parses both,
// gathering information about the template's resources, modules, parameters,
// user defined data types, user defined functions, variables, outputs, and metadata.
// It also loads what the dependencies and parameter-files sections need, if they are included.
func (r *run) loadTemplate(engine template.Engine, bicepFile string) (*types.Template, error) {
	armJSON, err := engine.Compile(bicepFile)
	if err != nil {
		return nil, err
	}

	tmpl, err := template.ParseTemplates(bicepFile, armJSON)
	if err != nil {
		return nil, fmt.Errorf("error processing %s: %w", bicepFile, err)
	}

	// The graph is only valid for a file that compiled, hence after Compile.
	if r.hasSection(types.DependenciesSection) {
		if err := r.loadGraph(engine, bicepFile, tmpl); err != nil {
			return nil, err
		}
	}
	if r.hasSection(types.ParameterFilesSection) {
		root := r.paramRoot
		if root == "" {
			root = filepath.Dir(bicepFile)
		}
		if tmpl.ParamFiles, err = template.FindParamFiles(bicepFile, root); err != nil {
			return nil, fmt.Errorf("error processing %s: %w", bicepFile, err)
		}
	}
	return tmpl, nil
}

// loadGraph sets the deployment graph of tmpl. If the engine cannot provide it, the graph stays nil and a warning
// is written (once per run), except in check mode, where an error wrapping ErrGraphUnavailable is returned
// because comparing documentation without the section would be meaningless.
func (r *run) loadGraph(engine template.Engine, bicepFile string, tmpl *types.Template) error {
	graph, err := engine.DeploymentGraph(bicepFile)
	switch {
	case err == nil:
		tmpl.Graph = graph
	case !errors.Is(err, template.ErrGraphUnsupported):
		return fmt.Errorf("error processing %s: %w", bicepFile, err)
	case r.opts.Check:
		return fmt.Errorf("%w: the %s engine cannot provide the deployment graph; "+
			"exclude the section (--exclude-sections dependencies) or use the Bicep JSON-RPC engine (--engine jsonrpc)",
			ErrGraphUnavailable, engine.Name())
	default:
		r.graphWarning.Do(func() {
			fmt.Fprintln(r.stderr, "warning: the dependencies section needs the Bicep JSON-RPC engine (bicep jsonrpc); it was skipped")
		})
	}
	return nil
}

// staleFiles collects the out-of-date output files found concurrently in check mode.
type staleFiles struct {
	mu    sync.Mutex
	paths []string
}

func (s *staleFiles) add(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paths = append(s.paths, path)
}

// reportOutOfDate writes "<path>: out of date" to w for every path (sorted, for deterministic output)
// and returns an error wrapping ErrOutOfDate, or nil if there are no paths.
func reportOutOfDate(w io.Writer, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	for _, p := range sorted {
		fmt.Fprintf(w, "%s: out of date\n", p)
	}
	return fmt.Errorf("%d %w", len(sorted), ErrOutOfDate)
}
