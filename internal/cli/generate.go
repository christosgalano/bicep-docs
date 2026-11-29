package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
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
	return generateDocsFromBicepFile(input, output, opts)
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

	for _, t := range targets {
		g.Go(func() error {
			if !opts.Check {
				return writeDocs(engine, t.bicep, t.markdown, opts)
			}
			isStale, err := checkBicepFile(engine, t.bicep, t.markdown, opts)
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
// see processBicepFile for what it does.
func generateDocsFromBicepFile(bicepFile, markdownFile string, opts *types.Options) error {
	engine, err := openEngine(opts)
	if err != nil {
		return err
	}
	defer engine.Close()
	return processBicepFile(engine, bicepFile, markdownFile, opts)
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
func processBicepFile(engine template.Engine, bicepFile, markdownFile string, opts *types.Options) error {
	if opts.Check {
		stale, err := checkBicepFile(engine, bicepFile, markdownFile, opts)
		if err != nil {
			return err
		}
		if stale {
			return reportOutOfDate(os.Stderr, []string{markdownFile})
		}
		return nil
	}
	return writeDocs(engine, bicepFile, markdownFile, opts)
}

// writeDocs creates/updates the Markdown file of a Bicep template (a normal, non-check run).
func writeDocs(engine template.Engine, bicepFile, markdownFile string, opts *types.Options) error {
	tmpl, err := loadTemplate(engine, bicepFile)
	if err != nil {
		return err
	}

	// Create/Update Markdown file
	if err := markdown.CreateFile(markdownFile, tmpl, opts); err != nil {
		return fmt.Errorf("error processing %s: %w", bicepFile, err)
	}

	return nil
}

// checkBicepFile reports whether markdownFile is missing or differs from what a normal run would write.
// It never writes anything. In verbose mode an up-to-date file is announced on stdout.
func checkBicepFile(engine template.Engine, bicepFile, markdownFile string, opts *types.Options) (stale bool, err error) {
	tmpl, err := loadTemplate(engine, bicepFile)
	if err != nil {
		return false, err
	}

	_, stale, err = markdown.Render(markdownFile, tmpl, opts)
	if err != nil {
		return false, fmt.Errorf("error processing %s: %w", bicepFile, err)
	}

	if !stale && opts.Verbose {
		fmt.Printf("%s: up to date\n", markdownFile)
	}
	return stale, nil
}

// loadTemplate compiles the Bicep template into an ARM template with the engine and parses both,
// gathering information about the template's resources, modules, parameters,
// user defined data types, user defined functions, variables, outputs, and metadata.
func loadTemplate(engine template.Engine, bicepFile string) (*types.Template, error) {
	armJSON, err := engine.Compile(bicepFile)
	if err != nil {
		return nil, err
	}

	tmpl, err := template.ParseTemplates(bicepFile, armJSON)
	if err != nil {
		return nil, fmt.Errorf("error processing %s: %w", bicepFile, err)
	}
	return tmpl, nil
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
