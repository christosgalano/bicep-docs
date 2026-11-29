package template

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// gitEntry is the name of the entry (directory, or file in a worktree or submodule) that marks the root of a repository.
const gitEntry = ".git"

// ParamSearchRoot returns the directory that is searched for the parameter files of the template at templatePath:
// the nearest ancestor directory of the template (the template's own directory included) that contains a ".git"
// entry, which is a directory in a repository and a file in a worktree or submodule. A template that is not in a
// repository is searched for in its own directory.
//
// The root depends only on where the template is, not on how it was given to the program, so a run on a directory and
// a run on a single file document the same parameter files.
func ParamSearchRoot(templatePath string) (string, error) {
	abs, err := filepath.Abs(templatePath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve path %q: %w", templatePath, err)
	}
	start := filepath.Dir(abs)
	for dir := start; ; {
		if _, err := os.Lstat(filepath.Join(dir, gitEntry)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start, nil
		}
		dir = parent
	}
}

// ParamIndex finds the .bicepparam files that target a template. It reads each search root at most once: the first
// lookup walks the root, parses every parameter file in it and indexes them by the template they use, so looking up
// many templates (a directory of templates) does not read the files again. It is safe for concurrent use.
//
// A parameter file that cannot be used (it is unreadable, or the file it extends is missing or extends it back) is
// skipped and reported through the warn function given to NewParamIndex, once per file.
type ParamIndex struct {
	warn   func(string)
	warnMu sync.Mutex // Serializes calls of warn.

	mu    sync.Mutex // Guards roots.
	roots map[string]*paramRoot

	walks atomic.Int32 // Number of roots that were walked, for tests.
}

// paramRoot is the index of one search root, built once.
type paramRoot struct {
	once     sync.Once
	byTarget map[string][]types.ParamFile // Sorted by path, keyed by the path key of the targeted template.
	err      error
}

// NewParamIndex returns an empty index. The warn function (nil: warnings are dropped) is called with the text of a
// warning; calls are serialized.
func NewParamIndex(warn func(string)) *ParamIndex {
	return &ParamIndex{warn: warn, roots: make(map[string]*paramRoot)}
}

// Find returns the parameter files whose using target is the template at templatePath, sorted by path. It searches
// the root given by ParamSearchRoot; see FindIn for the rest.
func (ix *ParamIndex) Find(templatePath string) ([]types.ParamFile, error) {
	root, err := ParamSearchRoot(templatePath)
	if err != nil {
		return nil, err
	}
	return ix.FindIn(templatePath, root)
}

// FindIn returns the .bicepparam files below root whose using target is the template at templatePath, sorted by path.
//
// Hidden directories (names starting with ".") are skipped. Parameter values are taken from the source text only;
// values of extended base files are merged in and marked with the file they were inherited from.
// An error is returned only if root cannot be searched at all; unusable parameter files are skipped with a warning.
func (ix *ParamIndex) FindIn(templatePath, root string) ([]types.ParamFile, error) {
	want, err := pathKey(templatePath)
	if err != nil {
		return nil, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path %q: %w", root, err)
	}

	ix.mu.Lock()
	r, ok := ix.roots[absRoot]
	if !ok {
		r = &paramRoot{}
		ix.roots[absRoot] = r
	}
	ix.mu.Unlock()

	r.once.Do(func() { r.byTarget, r.err = ix.build(root) })
	if r.err != nil {
		return nil, r.err
	}
	return slices.Clone(r.byTarget[want]), nil
}

// build walks root and indexes the parameter files in it by the template they use.
func (ix *ParamIndex) build(root string) (map[string][]types.ParamFile, error) {
	ix.walks.Add(1)
	byTarget := make(map[string][]types.ParamFile)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		switch {
		case walkErr != nil && path == root:
			return walkErr
		case walkErr != nil:
			// Only a part of the tree is lost: skip it (a directory that cannot be read is not descended into).
			ix.warnf("skipping %s: %v", path, walkErr)
			return nil
		case d.IsDir():
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		case !strings.EqualFold(filepath.Ext(path), paramFileExt):
			return nil
		}
		target, pf, ok, err := loadParamFile(path)
		if err != nil {
			ix.warnf("skipping parameter file %s: %v", path, err)
		} else if ok {
			byTarget[target] = append(byTarget[target], pf)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to find parameter files in %q: %w", root, err)
	}

	for _, files := range byTarget {
		slices.SortFunc(files, func(a, b types.ParamFile) int { return strings.Compare(a.Path, b.Path) })
	}
	return byTarget, nil
}

// warnf reports a problem that does not stop the search.
func (ix *ParamIndex) warnf(format string, args ...any) {
	if ix.warn == nil {
		return
	}
	ix.warnMu.Lock()
	defer ix.warnMu.Unlock()
	ix.warn(fmt.Sprintf(format, args...))
}

// loadParamFile parses the file at path. If it uses a local template, it returns the path key of that template and the
// file with its (merged) values; ok is false for a file that uses none (or a registry or template spec).
func loadParamFile(path string) (target string, pf types.ParamFile, ok bool, err error) {
	src, err := readParamSource(path)
	if err != nil {
		return "", types.ParamFile{}, false, err
	}
	if src.using == "" {
		return "", types.ParamFile{}, false, nil
	}
	if target, err = pathKey(resolveRelative(path, src.using)); err != nil {
		return "", types.ParamFile{}, false, err
	}
	self, err := pathKey(path)
	if err != nil {
		return "", types.ParamFile{}, false, err
	}
	values, err := resolveValues(path, src, []string{self})
	if err != nil {
		return "", types.ParamFile{}, false, err
	}
	return target, types.ParamFile{Path: path, Values: values}, true, nil
}
