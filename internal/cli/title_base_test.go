package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func TestGenerateDocs_directory_titles_relative_to_input(t *testing.T) {
	const bicep = "param p string = 'x'\n"

	tests := []struct {
		name      string
		workDir   func(root string) string // working directory during the run
		input     func(root string) string // directory input
		titleBase func(root string) string // TitleBase option, as set from a config file
		expected  map[string]string        // output file (relative to the root) -> title line
	}{
		{
			name:     "absolute_input",
			workDir:  func(string) string { return "" },
			input:    func(root string) string { return root },
			expected: map[string]string{"README.md": "# main.bicep", "sub/README.md": "# sub/main.bicep"},
		},
		{
			name:     "dot_input",
			workDir:  func(root string) string { return root },
			input:    func(string) string { return "." },
			expected: map[string]string{"README.md": "# main.bicep", "sub/README.md": "# sub/main.bicep"},
		},
		{
			name:     "relative_input_from_parent",
			workDir:  filepath.Dir,
			input:    filepath.Base,
			expected: map[string]string{"README.md": "# main.bicep", "sub/README.md": "# sub/main.bicep"},
		},
		{
			name:     "dotdot_input_from_subdirectory",
			workDir:  func(root string) string { return filepath.Join(root, "sub") },
			input:    func(string) string { return ".." },
			expected: map[string]string{"README.md": "# main.bicep", "sub/README.md": "# sub/main.bicep"},
		},
		{
			name:      "configured_title_base_is_kept",
			workDir:   func(string) string { return "" },
			input:     func(root string) string { return root },
			titleBase: filepath.Dir,
			expected: map[string]string{
				"README.md":     "# " + "proj/main.bicep",
				"sub/README.md": "# " + "proj/sub/main.bicep",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "proj")
			writeFixture(t, filepath.Join(mkdir(t, root), "main.bicep"), bicep)
			writeFixture(t, filepath.Join(mkdir(t, filepath.Join(root, "sub")), "main.bicep"), bicep)

			if dir := tt.workDir(root); dir != "" {
				t.Chdir(dir)
			}
			opts := types.Options{Sections: []types.Section{types.DescriptionSection}, Mode: types.ModeReplace}
			if tt.titleBase != nil {
				opts.TitleBase = tt.titleBase(root)
			}
			if err := GenerateDocs(tt.input(root), "", &opts); err != nil {
				t.Fatalf("failed to generate docs: %v", err)
			}

			for file, want := range tt.expected {
				got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
				if err != nil {
					t.Fatal(err)
				}
				if first, _, _ := strings.Cut(string(got), "\n"); first != want {
					t.Errorf("%s: title got %q, want %q", file, first, want)
				}
			}
			if opts.TitleBase != "" && tt.titleBase == nil {
				t.Errorf("caller's options were modified: TitleBase = %q", opts.TitleBase)
			}
		})
	}
}

// mkdir creates dir (and its parents) and returns it.
func mkdir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("failed to create %s: %v", dir, err)
	}
	return dir
}
