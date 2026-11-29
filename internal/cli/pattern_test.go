package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func Test_outputFileName(t *testing.T) {
	tests := []struct {
		name      string
		bicepFile string
		format    types.Format
		expected  string
	}{
		{name: "json_main", bicepFile: filepath.Join("d", "main.bicep"), format: types.FormatJSON, expected: "main.docs.json"},
		{name: "json_other", bicepFile: filepath.Join("d", "storage.module.bicep"), format: types.FormatJSON, expected: "storage.module.docs.json"},
		{name: "json_readme_is_not_special", bicepFile: filepath.Join("d", "readme.bicep"), format: types.FormatJSON, expected: "readme.docs.json"},
		{name: "main_only_match", bicepFile: filepath.Join("d", "main.bicep"), expected: "README.md"},
		{name: "main_among_many", bicepFile: filepath.Join("d", "main.bicep"), expected: "README.md"},
		{name: "other_only_match", bicepFile: filepath.Join("d", "storage.bicep"), expected: "storage.md"},
		{name: "other_among_many", bicepFile: filepath.Join("d", "storage.bicep"), expected: "storage.md"},
		{name: "dotted_stem_among_many", bicepFile: filepath.Join("d", "storage.module.bicep"), expected: "storage.module.md"},
		{name: "dotted_stem_only_match", bicepFile: filepath.Join("d", "storage.module.bicep"), expected: "storage.module.md"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := outputFileName(tt.bicepFile, tt.format); got != tt.expected {
				t.Errorf("outputFileName: got %q, want %q", got, tt.expected)
			}
		})
	}
}

func Test_planTargets(t *testing.T) {
	d := filepath.Join

	tests := []struct {
		name          string
		matches       []string
		format        types.Format
		expected      []target
		expectedError error
	}{
		{name: "no_matches", matches: nil, expected: nil},
		{
			name:    "json_names_every_file_after_its_stem",
			matches: []string{d("a", "main.bicep"), d("a", "network.module.bicep"), d("b", "main.bicep")},
			format:  types.FormatJSON,
			expected: []target{
				{bicep: d("a", "main.bicep"), output: d("a", "main.docs.json")},
				{bicep: d("a", "network.module.bicep"), output: d("a", "network.module.docs.json")},
				{bicep: d("b", "main.bicep"), output: d("b", "main.docs.json")},
			},
		},
		{
			name:    "json_readme_does_not_collide",
			matches: []string{d("a", "main.bicep"), d("a", "readme.bicep")},
			format:  types.FormatJSON,
			expected: []target{
				{bicep: d("a", "main.bicep"), output: d("a", "main.docs.json")},
				{bicep: d("a", "readme.bicep"), output: d("a", "readme.docs.json")},
			},
		},
		{
			name:          "json_case_insensitive_collision",
			matches:       []string{d("a", "Main.bicep"), d("a", "main.bicep")},
			format:        types.FormatJSON,
			expectedError: ErrOutputCollision,
		},
		{
			name:    "single_per_directory",
			matches: []string{d("a", "storage.bicep"), d("b", "main.bicep")},
			expected: []target{
				{bicep: d("a", "storage.bicep"), output: d("a", "storage.md")},
				{bicep: d("b", "main.bicep"), output: d("b", "README.md")},
			},
		},
		{
			name:    "multiple_in_directory",
			matches: []string{d("a", "main.bicep"), d("a", "network.module.bicep"), d("a", "storage.module.bicep")},
			expected: []target{
				{bicep: d("a", "main.bicep"), output: d("a", "README.md")},
				{bicep: d("a", "network.module.bicep"), output: d("a", "network.module.md")},
				{bicep: d("a", "storage.module.bicep"), output: d("a", "storage.module.md")},
			},
		},
		{
			name:          "collision_with_readme",
			matches:       []string{d("a", "main.bicep"), d("a", "README.bicep")},
			expectedError: ErrOutputCollision,
		},
		{name: "readme_alone_collides", matches: []string{d("a", "readme.bicep")}, expectedError: ErrOutputCollision},
		{name: "readme_uppercase_alone_collides", matches: []string{d("a", "README.bicep")}, expectedError: ErrOutputCollision},
		{name: "readme_mixed_case_alone_collides", matches: []string{d("a", "Readme.bicep")}, expectedError: ErrOutputCollision},
		{name: "readme_in_other_directory_collides", matches: []string{d("a", "main.bicep"), d("b", "readme.bicep")}, expectedError: ErrOutputCollision},
		{
			name:    "readme_prefix_is_fine",
			matches: []string{d("a", "readme.module.bicep")},
			expected: []target{
				{bicep: d("a", "readme.module.bicep"), output: d("a", "readme.module.md")},
			},
		},
		{
			name:          "collision_case_insensitive",
			matches:       []string{d("a", "main.bicep"), d("a", "readme.bicep")},
			expectedError: ErrOutputCollision,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := planTargets(tt.matches, tt.format)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("targets: got %v, want %v", got, tt.expected)
			}
		})
	}
}

func Test_validatePattern(t *testing.T) {
	tests := []struct {
		name          string
		pattern       string
		expectedError error
		// skipOnWindows is set for patterns that are only invalid where backslash escapes (filepath.Match does not escape on Windows).
		skipOnWindows bool
	}{
		{name: "default", pattern: defaultPattern, expectedError: nil},
		{name: "star", pattern: "*.bicep", expectedError: nil},
		{name: "dotted_star", pattern: "*.module.bicep", expectedError: nil},
		{name: "unclosed_class", pattern: "[", expectedError: filepath.ErrBadPattern},
		{name: "unclosed_class_after_text", pattern: "main[.bicep", expectedError: filepath.ErrBadPattern},
		{name: "trailing_escape", pattern: "main\\", expectedError: filepath.ErrBadPattern, skipOnWindows: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skipOnWindows && runtime.GOOS == "windows" {
				t.Skip("backslash is a path separator, not an escape, in Windows globs")
			}
			if err := validatePattern(tt.pattern); !errors.Is(err, tt.expectedError) {
				t.Errorf("error: got %v, want %v", err, tt.expectedError)
			}
		})
	}
}

// writeBicep writes a copy of testdata/main.bicep at path, creating parent directories.
func writeBicep(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "main.bicep"))
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("failed to create %s: %v", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("failed to open %s: %v", dir, err)
	}
	defer root.Close()
	if err := root.WriteFile(filepath.Base(path), data, 0o600); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

// markdownOutputs lists the Markdown files below root as sorted, slash-separated relative paths.
func markdownOutputs(t *testing.T, root string) []string {
	t.Helper()
	var outputs []string
	for path := range snapshotDir(t, root) {
		if strings.HasSuffix(path, ".md") {
			outputs = append(outputs, path)
		}
	}
	sort.Strings(outputs)
	return outputs
}

func TestGenerateDocs_pattern(t *testing.T) {
	tests := []struct {
		name              string
		bicepFiles        []string // relative to the temp root
		otherFiles        []string // non-Bicep fixtures, relative to the temp root
		input             string   // relative to the temp root; empty means the root itself
		pattern           string
		patternFromConfig bool // the pattern comes from a config file, not an explicit --pattern
		expectedOutputs   []string
		expectedError     error
	}{
		{
			name:            "default_pattern_only_main",
			bicepFiles:      []string{"a/main.bicep", "a/other.bicep", "b/main.bicep"},
			pattern:         "",
			expectedOutputs: []string{"a/README.md", "b/README.md"},
		},
		{
			name:            "explicit_default_pattern",
			bicepFiles:      []string{"a/main.bicep", "a/other.bicep"},
			pattern:         "main.bicep",
			expectedOutputs: []string{"a/README.md"},
		},
		{
			name:            "star_pattern_multiple_per_directory",
			bicepFiles:      []string{"a/main.bicep", "a/storage.bicep"},
			pattern:         "*.bicep",
			expectedOutputs: []string{"a/README.md", "a/storage.md"},
		},
		{
			name:            "star_pattern_only_main_is_readme",
			bicepFiles:      []string{"a/storage.bicep", "b/main.bicep", "b/other.bicep"},
			pattern:         "*.bicep",
			expectedOutputs: []string{"a/storage.md", "b/README.md", "b/other.md"},
		},
		{
			name:            "module_pattern_dotted_stems",
			bicepFiles:      []string{"a/main.bicep", "a/storage.module.bicep", "a/network.module.bicep"},
			pattern:         "*.module.bicep",
			expectedOutputs: []string{"a/network.module.md", "a/storage.module.md"},
		},
		{
			name:            "module_pattern_single_match_is_named_after_stem",
			bicepFiles:      []string{"a/main.bicep", "a/storage.module.bicep"},
			pattern:         "*.module.bicep",
			expectedOutputs: []string{"a/storage.module.md"},
		},
		{
			name:            "hidden_directories_skipped",
			bicepFiles:      []string{"visible/main.bicep", ".hidden/main.bicep", "visible/.nested/main.bicep"},
			pattern:         "main.bicep",
			expectedOutputs: []string{"visible/README.md"},
		},
		{
			name:            "hidden_root_input_is_processed",
			bicepFiles:      []string{".root/main.bicep", ".root/.skip/main.bicep"},
			input:           ".root",
			pattern:         "main.bicep",
			expectedOutputs: []string{".root/README.md"},
		},
		{
			name:            "bicepparam_ignored",
			bicepFiles:      []string{"a/main.bicep"},
			otherFiles:      []string{"a/main.bicepparam", "a/notes.txt"},
			pattern:         "*",
			expectedOutputs: []string{"a/README.md"},
		},
		{
			name:          "invalid_glob",
			bicepFiles:    []string{"a/main.bicep"},
			pattern:       "[",
			expectedError: filepath.ErrBadPattern,
		},
		{
			name:          "output_collision",
			bicepFiles:    []string{"a/main.bicep", "a/README.bicep"},
			pattern:       "*.bicep",
			expectedError: ErrOutputCollision,
		},
		{
			name:          "pattern_with_file_input",
			bicepFiles:    []string{"a/main.bicep"},
			input:         "a/main.bicep",
			pattern:       "*.bicep",
			expectedError: ErrPatternWithFile,
		},
		{
			name:              "config_pattern_with_file_input_ignored",
			bicepFiles:        []string{"a/main.bicep"},
			input:             "a/main.bicep",
			pattern:           "*.bicep",
			patternFromConfig: true,
			expectedOutputs:   []string{"ignored.md"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, f := range tt.bicepFiles {
				writeBicep(t, filepath.Join(root, filepath.FromSlash(f)))
			}
			for _, f := range tt.otherFiles {
				writeFixture(t, filepath.Join(root, filepath.FromSlash(f)), "using 'main.bicep'\n")
			}
			input := root
			if tt.input != "" {
				input = filepath.Join(root, filepath.FromSlash(tt.input))
			}

			opts := types.Options{Sections: checkSections, Mode: types.ModeReplace, Pattern: tt.pattern, PatternExplicit: tt.pattern != "" && !tt.patternFromConfig}
			err := GenerateDocs(input, filepath.Join(root, "ignored.md"), &opts)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}

			got := markdownOutputs(t, root)
			if !reflect.DeepEqual(got, tt.expectedOutputs) {
				t.Errorf("outputs: got %v, want %v", got, tt.expectedOutputs)
			}
		})
	}
}

func TestGenerateDocs_pattern_keeps_existing_readme(t *testing.T) {
	root := t.TempDir()
	writeBicep(t, filepath.Join(root, "main.bicep"))
	writeBicep(t, filepath.Join(root, "storage.module.bicep"))
	readme := filepath.Join(root, "README.md")
	const handWritten = "# Hand written\n"
	writeFixture(t, readme, handWritten)

	opts := types.Options{Sections: checkSections, Mode: types.ModeReplace, Pattern: "*.module.bicep", PatternExplicit: true}
	if err := GenerateDocs(root, "", &opts); err != nil {
		t.Fatalf("generate: %v", err)
	}

	got, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != handWritten {
		t.Errorf("README.md was modified: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "storage.module.md")); err != nil {
		t.Errorf("storage.module.md not created: %v", err)
	}
}

func TestGenerateDocs_pattern_check(t *testing.T) {
	root := t.TempDir()
	writeBicep(t, filepath.Join(root, "main.bicep"))
	writeBicep(t, filepath.Join(root, "storage.bicep"))
	opts := types.Options{Sections: checkSections, Mode: types.ModeReplace, Pattern: "*.bicep"}

	if err := GenerateDocs(root, "", &opts); err != nil {
		t.Fatalf("generate: %v", err)
	}
	opts.Check = true
	if err := GenerateDocs(root, "", &opts); err != nil {
		t.Fatalf("check after generate: %v", err)
	}

	writeFixture(t, filepath.Join(root, "storage.md"), "# outdated\n")
	if err := GenerateDocs(root, "", &opts); !errors.Is(err, ErrOutOfDate) {
		t.Errorf("check with stale storage.md: got %v, want %v", err, ErrOutOfDate)
	}
}

func Test_rootCmd_pattern_flag(t *testing.T) {
	f := rootCmd.Flags().Lookup("pattern")
	if f == nil {
		t.Fatal("flag --pattern not registered")
	}
	if f.DefValue != defaultPattern {
		t.Errorf("default: got %q, want %q", f.DefValue, defaultPattern)
	}
}
