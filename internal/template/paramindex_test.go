package template

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func TestParamSearchRoot(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string // relative to the temp dir; a name ending in "/" is an empty directory
		dirs     []string
		template string // relative to the temp dir
		want     string // relative to the temp dir
	}{
		{name: "git_directory_above", dirs: []string{".git", "infra/deep"}, template: "infra/deep/main.bicep", want: "."},
		{name: "git_file_of_a_worktree", files: map[string]string{".git": "gitdir: /elsewhere/.git/worktrees/x\n"}, dirs: []string{"infra"}, template: "infra/main.bicep", want: "."},
		{name: "git_next_to_the_template", dirs: []string{"repo/.git"}, template: "repo/main.bicep", want: "repo"},
		{name: "nearest_git_wins", dirs: []string{".git", "sub/.git", "sub/infra"}, template: "sub/infra/main.bicep", want: "sub"},
		{name: "no_git_uses_the_template_directory", dirs: []string{"infra/deep"}, template: "infra/deep/main.bicep", want: "infra/deep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, d := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			writeFiles(t, dir, tt.files)

			got, err := ParamSearchRoot(filepath.Join(dir, filepath.FromSlash(tt.template)))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := filepath.Join(dir, filepath.FromSlash(tt.want))
			if got != want {
				t.Errorf("root = %q, want %q", got, want)
			}
		})
	}
}

func TestParamSearchRoot_independentOfHowTheTemplateIsSpelled(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"infra/main.bicep": "param a string"})

	t.Chdir(filepath.Join(dir, "infra"))
	var roots []string
	for _, spelling := range []string{"main.bicep", "./main.bicep", filepath.Join("..", "infra", "main.bicep"), filepath.Join(dir, "infra", "main.bicep")} {
		root, err := ParamSearchRoot(spelling)
		if err != nil {
			t.Fatal(err)
		}
		roots = append(roots, root)
	}
	for _, root := range roots[1:] {
		if root != roots[0] {
			t.Errorf("roots differ: %q", roots)
		}
	}
}

func TestParamIndex_Find_usesTheGitRoot(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git":                  "gitdir: /elsewhere\n",
		"infra/main.bicep":      "param a string",
		"params/dev.bicepparam": "using '../infra/main.bicep'\nparam a = 'dev'",
	})
	got, err := NewParamIndex(nil).Find(filepath.Join(dir, "infra", "main.bicep"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Path != filepath.Join(dir, "params", "dev.bicepparam") {
		t.Errorf("unexpected result: %#v", got)
	}

	// Without a repository only the directory of the template is searched.
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	got, err = NewParamIndex(nil).Find(filepath.Join(dir, "infra", "main.bicep"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("unexpected result: %#v", got)
	}
}

func TestParamIndex_walksEachRootOnce(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"a/other.bicep": "param a string"}
	var templates []string
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		files[name+"/main.bicep"] = "param a string"
		files[name+"/x.bicepparam"] = "using './main.bicep'\nparam a = '" + name + "'"
		templates = append(templates, filepath.Join(dir, name, "main.bicep"))
	}
	writeFiles(t, dir, files)
	index := NewParamIndex(nil)

	var g errgroup.Group
	const lookups = 4 // Concurrent lookups of each template.
	results := make([][]types.ParamFile, len(templates)*lookups)
	for i, tmpl := range templates {
		for j := range lookups {
			g.Go(func() error {
				got, err := index.FindIn(tmpl, dir)
				results[i*lookups+j] = got
				return err
			})
		}
	}
	if err := g.Wait(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if walks := index.walks.Load(); walks != 1 {
		t.Errorf("walks = %d, want 1", walks)
	}
	for k, got := range results {
		i := k / lookups
		if len(got) != 1 || got[0].Path != filepath.Join(filepath.Dir(templates[i]), "x.bicepparam") {
			t.Errorf("template %d: unexpected result %#v", i, got)
		}
	}

	// Another root is another walk.
	if _, err := index.FindIn(templates[0], filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	if walks := index.walks.Load(); walks != 2 {
		t.Errorf("walks = %d, want 2", walks)
	}
}

func TestParamIndex_failedRootIsCached(t *testing.T) {
	dir := t.TempDir()
	index := NewParamIndex(nil)
	for range 3 {
		if _, err := index.FindIn(filepath.Join(dir, "main.bicep"), filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error: got %v, want %v", err, fs.ErrNotExist)
		}
	}
	if walks := index.walks.Load(); walks != 1 {
		t.Errorf("walks = %d, want 1", walks)
	}
}

// warningsNaming returns the warnings that contain text.
func warningsNaming(warnings []string, text string) []string {
	var named []string
	for _, w := range warnings {
		if strings.Contains(w, text) {
			named = append(named, w)
		}
	}
	return named
}

func TestParamIndex_unusableFilesAreSkippedWithAWarning(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string
		symlink     bool   // add a broken symlink broken.bicepparam
		problemFile string // file that the warning must name (relative)
	}{
		{
			name:        "missing_base",
			files:       map[string]string{"bad.bicepparam": "using './main.bicep'\nextends './missing.bicepparam'"},
			problemFile: "bad.bicepparam",
		},
		{
			name: "cycle",
			files: map[string]string{
				"bad.bicepparam":  "using './main.bicep'\nextends './base.bicepparam'",
				"base.bicepparam": "using none\nextends './bad.bicepparam'",
			},
			problemFile: "bad.bicepparam",
		},
		{
			name:        "self_cycle",
			files:       map[string]string{"bad.bicepparam": "using './main.bicep'\nextends './bad.bicepparam'"},
			problemFile: "bad.bicepparam",
		},
		{name: "broken_symlink", symlink: true, problemFile: "broken.bicepparam"},
		{
			name:        "unclosed_brace_swallows_following_params",
			files:       map[string]string{"bad.bicepparam": "using './main.bicep'\nparam plain = {\nparam token = 'VAL-secret'\n"},
			problemFile: "bad.bicepparam",
		},
		{
			name:        "unterminated_string",
			files:       map[string]string{"bad.bicepparam": "using './main.bicep'\nparam a = 'abc\nparam token = 'VAL-secret'\n"},
			problemFile: "bad.bicepparam",
		},
		{
			name:        "stray_closer",
			files:       map[string]string{"bad.bicepparam": "using './main.bicep'\nparam a = 1}\nparam token = 'VAL-secret'\n"},
			problemFile: "bad.bicepparam",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"main.bicep": "param a string", "ok.bicepparam": "using './main.bicep'\nparam a = 1"}
			for k, v := range tt.files {
				files[k] = v
			}
			writeFiles(t, dir, files)
			if tt.symlink {
				if err := os.Symlink(filepath.Join(dir, "does-not-exist"), filepath.Join(dir, "broken.bicepparam")); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			}

			var warnings []string
			index := NewParamIndex(func(message string) { warnings = append(warnings, message) })
			template := filepath.Join(dir, "main.bicep")
			// Several lookups (several templates of one run) must still warn only once per file.
			for range 3 {
				got, err := index.FindIn(template, dir)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if len(got) != 1 || got[0].Path != filepath.Join(dir, "ok.bicepparam") {
					t.Errorf("unexpected result: %#v", got)
				}
			}

			if named := warningsNaming(warnings, filepath.Join(dir, tt.problemFile)); len(named) != 1 {
				t.Errorf("warnings naming %s: %q, want exactly one (all: %q)", tt.problemFile, named, warnings)
			}
			if len(warnings) != 1 {
				t.Errorf("warnings = %q, want exactly one", warnings)
			}
		})
	}
}

// A malformed base file makes the file that extends it unusable, and it is a malformed parameter file itself.
func TestParamIndex_malformedBaseSkipsTheExtendingFile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.bicep":       "param a string",
		"ok.bicepparam":    "using './main.bicep'\nparam a = 1",
		"child.bicepparam": "using './main.bicep'\nextends './base.bicepparam'\nparam a = 2",
		"base.bicepparam":  "using none\nparam b = {\nparam token = 'VAL-secret'\n",
	})

	var warnings []string
	index := NewParamIndex(func(message string) { warnings = append(warnings, message) })
	got, err := index.FindIn(filepath.Join(dir, "main.bicep"), dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Path != filepath.Join(dir, "ok.bicepparam") {
		t.Errorf("unexpected result: %#v", got)
	}
	for _, name := range []string{"child.bicepparam", "base.bicepparam"} {
		if named := warningsNaming(warnings, filepath.Join(dir, name)); len(named) == 0 {
			t.Errorf("no warning names %s (all: %q)", name, warnings)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "VAL-secret") {
			t.Errorf("a warning contains a value: %q", w)
		}
	}
}

func TestParamIndex_warningsAreSerialized(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"main.bicep": "param a string"}
	for _, name := range []string{"a", "b", "c", "d"} {
		files[name+"/bad.bicepparam"] = "using '../main.bicep'\nextends './missing.bicepparam'"
	}
	writeFiles(t, dir, files)

	// The counter is not synchronized: the race detector reports concurrent calls of warn.
	count := 0
	index := NewParamIndex(func(string) { count++ })
	var g errgroup.Group
	for _, sub := range []string{"a", "b", "c", "d"} {
		g.Go(func() error {
			_, err := index.FindIn(filepath.Join(dir, "main.bicep"), filepath.Join(dir, sub))
			return err
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Errorf("warnings = %d, want 4", count)
	}
}

func TestParamIndex_sameResultForEveryLookup(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.bicep":       "param a string",
		"b.bicepparam":     "using './main.bicep'\nparam a = 'b'",
		"a.bicepparam":     "using './main.bicep'\nparam a = 'a'",
		"sub/c.bicepparam": "using '../main.bicep'\nparam a = 'c'",
	})
	index := NewParamIndex(nil)
	first, err := index.FindIn(filepath.Join(dir, "main.bicep"), dir)
	if err != nil {
		t.Fatal(err)
	}
	// Modifying a result must not change what the index returns next.
	first[0] = types.ParamFile{}
	second, err := index.FindIn(filepath.Join(dir, "main.bicep"), dir)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, pf := range second {
		paths = append(paths, filepath.ToSlash(strings.TrimPrefix(pf.Path, dir+string(filepath.Separator))))
	}
	if want := []string{"a.bicepparam", "b.bicepparam", "sub/c.bicepparam"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %q, want %q", paths, want)
	}
}

func TestParseParamSource_lineBreaksAreNormalized(t *testing.T) {
	lf := "using './main.bicep'\nparam a = '''line1\nline2'''\nparam b = [\n  1\n  2\n]\n"
	tests := []struct {
		name   string
		source string
	}{
		{name: "lf", source: lf},
		{name: "crlf", source: strings.ReplaceAll(lf, "\n", "\r\n")},
		{name: "lone_cr", source: strings.ReplaceAll(lf, "\n", "\r")},
		{name: "crlf_with_bom", source: bom + strings.ReplaceAll(lf, "\n", "\r\n")},
	}
	want, err := parseParamSource(lf)
	if err != nil {
		t.Fatal(err)
	}
	if want.params["a"] != "'''line1\nline2'''" {
		t.Fatalf("unexpected LF result: %#v", want.params)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseParamSource(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %#v, want %#v", got, want)
			}
			for name, expression := range got.params {
				if strings.Contains(expression, "\r") {
					t.Errorf("%s: expression contains a CR: %q", name, expression)
				}
			}
		})
	}
}
