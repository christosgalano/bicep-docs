package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// defaultPattern is the basename glob used in directory mode when none is given.
const defaultPattern = "main.bicep"

// bicepExtension is the only extension that directory mode ever processes, whatever the pattern matches.
const bicepExtension = ".bicep"

var (
	// ErrPatternWithFile is returned when --pattern is given together with a single-file input.
	ErrPatternWithFile = errors.New("--pattern is only valid with directory input")
	// ErrOutputCollision is returned when two matched Bicep files would write the same output file.
	ErrOutputCollision = errors.New("output collision")
)

// target pairs a Bicep file with the Markdown file documenting it.
type target struct {
	bicep    string
	markdown string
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

// outputFileName returns the Markdown file name for a matched Bicep file.
//
// It is 'README.md' when the file is 'main.bicep' or the only match in its directory
// (matchesInDir == 1), and '<stem>.md' otherwise (e.g. 'storage.module.bicep' -> 'storage.module.md').
func outputFileName(bicepFile string, matchesInDir int) string {
	base := filepath.Base(bicepFile)
	if base == defaultPattern || matchesInDir == 1 {
		return "README.md"
	}
	return strings.TrimSuffix(base, bicepExtension) + ".md"
}

// planTargets assigns an output file to every match, in the order given.
// It returns an error wrapping ErrOutputCollision if two matches would write the same file
// (compared case-insensitively, since common file systems are).
func planTargets(matches []string) ([]target, error) {
	perDir := make(map[string]int, len(matches))
	for _, m := range matches {
		perDir[filepath.Dir(m)]++
	}

	var targets []target
	owners := make(map[string]string, len(matches))
	for _, m := range matches {
		dir := filepath.Dir(m)
		md := filepath.Join(dir, outputFileName(m, perDir[dir]))
		key := strings.ToLower(md)
		if other, taken := owners[key]; taken {
			return nil, fmt.Errorf("%w: %s and %s would both write %s", ErrOutputCollision, other, m, md)
		}
		owners[key] = m
		targets = append(targets, target{bicep: m, markdown: md})
	}
	return targets, nil
}
