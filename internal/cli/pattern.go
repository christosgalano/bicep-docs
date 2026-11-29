package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// defaultPattern is the basename glob used in directory mode when none is given.
const defaultPattern = "main.bicep"

// readmeStem is the name (without extension) of the README.md that main.bicep is documented in, whatever its case.
const readmeStem = "readme"

// bicepExtension is the only extension that directory mode ever processes, whatever the pattern matches.
const bicepExtension = ".bicep"

var (
	// ErrPatternWithFile is returned when --pattern is given together with a single-file input.
	ErrPatternWithFile = errors.New("--pattern is only valid with directory input")
	// ErrOutputCollision is returned when two matched Bicep files would write the same output file.
	ErrOutputCollision = errors.New("output collision")
)

// jsonExtension is the extension of the JSON documentation files: '<stem>.docs.json'.
const jsonExtension = ".docs.json"

// target pairs a Bicep file with the file documenting it (Markdown or JSON, depending on the format).
type target struct {
	bicep  string
	output string
}

// validatePattern reports whether pattern is a well-formed glob (an error wrapping filepath.ErrBadPattern otherwise).
func validatePattern(pattern string) error {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return fmt.Errorf("invalid --pattern %q: %w", pattern, err)
	}
	return nil
}

// findMatches walks dirPath and returns the '.bicep' files whose basename matches pattern.
// Hidden directories (name starting with '.') are skipped, except dirPath itself.
func findMatches(dirPath, pattern string) ([]string, error) {
	var matches []string
	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dirPath && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), bicepExtension) {
			return nil
		}
		ok, err := filepath.Match(pattern, d.Name())
		if err != nil {
			return fmt.Errorf("invalid --pattern %q: %w", pattern, err)
		}
		if ok {
			matches = append(matches, path)
		}
		return nil
	})
	return matches, err
}

// outputFileName returns the documentation file name for a matched Bicep file.
//
// For Markdown it is 'README.md' only for 'main.bicep', and '<stem>.md' for every other file
// (e.g. 'storage.module.bicep' -> 'storage.module.md'), so that a README that was not generated
// from main.bicep is never overwritten.
// For JSON it is '<stem>.docs.json' for every file, 'main.bicep' included ('main.docs.json').
func outputFileName(bicepFile string, format types.Format) string {
	base := filepath.Base(bicepFile)
	if format == types.FormatJSON {
		return strings.TrimSuffix(base, bicepExtension) + jsonExtension
	}
	if base == defaultPattern {
		return defaultOutput
	}
	return strings.TrimSuffix(base, bicepExtension) + ".md"
}

// planTargets assigns an output file to every match, in the order given.
// It returns an error wrapping ErrOutputCollision if two matches would write the same file
// (compared case-insensitively, since common file systems are), or, for Markdown, if a match other than main.bicep
// is named 'readme' in any case: on a case-insensitive file system its '<stem>.md' is the README.md of main.bicep.
func planTargets(matches []string, format types.Format) ([]target, error) {
	var targets []target
	owners := make(map[string]string, len(matches))
	for _, m := range matches {
		stem := strings.TrimSuffix(filepath.Base(m), bicepExtension)
		if format != types.FormatJSON && strings.EqualFold(stem, readmeStem) {
			return nil, fmt.Errorf("%w: %s would write %s, which is reserved for the README of main.bicep", ErrOutputCollision, m, stem+".md")
		}
		out := filepath.Join(filepath.Dir(m), outputFileName(m, format))
		key := strings.ToLower(out)
		if other, taken := owners[key]; taken {
			return nil, fmt.Errorf("%w: %s and %s would both write %s", ErrOutputCollision, other, m, out)
		}
		owners[key] = m
		targets = append(targets, target{bicep: m, output: out})
	}
	return targets, nil
}
