package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/markdown"
	"github.com/christosgalano/bicep-docs/internal/types"
)

var checkSections = []types.Section{types.DescriptionSection, types.ParametersSection}

// copyMainBicep copies testdata/main.bicep into dir (created if needed) and returns the new path.
func copyMainBicep(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "main.bicep"))
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("failed to create %s: %v", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("failed to open %s: %v", dir, err)
	}
	defer root.Close()
	if err := root.WriteFile("main.bicep", data, 0o600); err != nil {
		t.Fatalf("failed to write main.bicep in %s: %v", dir, err)
	}
	return filepath.Join(dir, "main.bicep")
}

// writeFixture writes content to path.
func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

// generateReadme runs a normal (non-check) run for the Bicep file in dir.
func generateReadme(t *testing.T, dir string, mode types.Mode) string {
	t.Helper()
	readme := filepath.Join(dir, "README.md")
	opts := types.Options{Sections: checkSections, Mode: mode}
	if err := GenerateDocs(filepath.Join(dir, "main.bicep"), readme, opts); err != nil {
		t.Fatalf("failed to generate docs: %v", err)
	}
	return readme
}

func TestGenerateDocs_check(t *testing.T) {
	tests := []struct {
		name            string
		mode            types.Mode
		setup           func(t *testing.T, root string) (input, output string)
		expectedError   error
		expectedMessage string
	}{
		{
			name: "up_to_date_file",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				bicep := copyMainBicep(t, root)
				return bicep, generateReadme(t, root, types.ModeReplace)
			},
		},
		{
			name: "stale_file",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				bicep := copyMainBicep(t, root)
				readme := filepath.Join(root, "README.md")
				writeFixture(t, readme, "# outdated\n")
				return bicep, readme
			},
			expectedError:   ErrOutOfDate,
			expectedMessage: "1 file(s) out of date; run bicep-docs to update",
		},
		{
			name: "missing_file",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				return copyMainBicep(t, root), filepath.Join(root, "README.md")
			},
			expectedError:   ErrOutOfDate,
			expectedMessage: "1 file(s) out of date; run bicep-docs to update",
		},
		{
			name: "directory_up_to_date",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				for _, sub := range []string{"a", "b"} {
					copyMainBicep(t, filepath.Join(root, sub))
					generateReadme(t, filepath.Join(root, sub), types.ModeReplace)
				}
				return root, ""
			},
		},
		{
			name: "directory_mixed",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				copyMainBicep(t, filepath.Join(root, "a"))
				generateReadme(t, filepath.Join(root, "a"), types.ModeReplace)
				copyMainBicep(t, filepath.Join(root, "b"))
				writeFixture(t, filepath.Join(root, "b", "README.md"), "# outdated\n")
				return root, ""
			},
			expectedError:   ErrOutOfDate,
			expectedMessage: "1 file(s) out of date; run bicep-docs to update",
		},
		{
			name: "directory_all_stale_aggregates",
			mode: types.ModeReplace,
			setup: func(t *testing.T, root string) (string, string) {
				copyMainBicep(t, filepath.Join(root, "a"))
				writeFixture(t, filepath.Join(root, "a", "README.md"), "# outdated\n")
				copyMainBicep(t, filepath.Join(root, "b"))
				copyMainBicep(t, filepath.Join(root, "c"))
				generateReadme(t, filepath.Join(root, "c"), types.ModeReplace)
				return root, ""
			},
			expectedError:   ErrOutOfDate,
			expectedMessage: "2 file(s) out of date; run bicep-docs to update",
		},
		{
			name: "check_inject_mode_up_to_date",
			mode: types.ModeInject,
			setup: func(t *testing.T, root string) (string, string) {
				bicep := copyMainBicep(t, root)
				readme := filepath.Join(root, "README.md")
				writeFixture(t, readme, "intro\n")
				generateReadme(t, root, types.ModeInject)
				return bicep, readme
			},
		},
		{
			name: "check_inject_mode_stale_block",
			mode: types.ModeInject,
			setup: func(t *testing.T, root string) (string, string) {
				bicep := copyMainBicep(t, root)
				readme := filepath.Join(root, "README.md")
				writeFixture(t, readme, "intro\n\n"+markdown.BeginMarker+"\nold\n"+markdown.EndMarker+"\n")
				return bicep, readme
			},
			expectedError:   ErrOutOfDate,
			expectedMessage: "1 file(s) out of date; run bicep-docs to update",
		},
		{
			name: "malformed_markers",
			mode: types.ModeAuto,
			setup: func(t *testing.T, root string) (string, string) {
				bicep := copyMainBicep(t, root)
				readme := filepath.Join(root, "README.md")
				writeFixture(t, readme, markdown.BeginMarker+"\n")
				return bicep, readme
			},
			expectedError: markdown.ErrMalformedMarkers,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			input, output := tt.setup(t, root)
			before := snapshotDir(t, root)

			err := GenerateDocs(input, output, types.Options{Sections: checkSections, Mode: tt.mode, Check: true})
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if tt.expectedMessage != "" && err.Error() != tt.expectedMessage {
				t.Errorf("message: got %q, want %q", err.Error(), tt.expectedMessage)
			}

			// --check must never write anything.
			after := snapshotDir(t, root)
			if len(before) != len(after) {
				t.Fatalf("files changed: before %v, after %v", before, after)
			}
			for path, content := range before {
				if after[path] != content {
					t.Errorf("%s was modified by --check", path)
				}
			}
		})
	}
}

func TestGenerateDocs_check_build_error(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "main.bicep"), "param = = =\n")

	err := GenerateDocs(root, "", types.Options{Sections: checkSections, Mode: types.ModeReplace, Check: true})
	if err == nil {
		t.Fatal("expected a build error, got nil")
	}
	if errors.Is(err, ErrOutOfDate) {
		t.Errorf("build error must not be reported as out of date: %v", err)
	}
}

func Test_reportOutOfDate(t *testing.T) {
	tests := []struct {
		name           string
		paths          []string
		expectedStderr string
		expectedError  error
		expectedText   string
	}{
		{name: "none", paths: nil, expectedStderr: "", expectedError: nil},
		{
			name:           "sorted_by_path",
			paths:          []string{"b/README.md", "c/README.md", "a/README.md"},
			expectedStderr: "a/README.md: out of date\nb/README.md: out of date\nc/README.md: out of date\n",
			expectedError:  ErrOutOfDate,
			expectedText:   "3 file(s) out of date; run bicep-docs to update",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := reportOutOfDate(&buf, tt.paths)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if err != nil && err.Error() != tt.expectedText {
				t.Errorf("message: got %q, want %q", err.Error(), tt.expectedText)
			}
			if buf.String() != tt.expectedStderr {
				t.Errorf("stderr: got %q, want %q", buf.String(), tt.expectedStderr)
			}
		})
	}
}

func Test_rootCmd_check_flag(t *testing.T) {
	if rootCmd.Flags().Lookup("check") == nil {
		t.Error("flag --check not registered")
	}

	orig := check
	t.Cleanup(func() { check = orig })

	tests := []struct {
		name     string
		check    bool
		expected bool
	}{
		{name: "check_enabled", check: true, expected: true},
		{name: "check_disabled", check: false, expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check = tt.check
			if got := currentOptions().Check; got != tt.expected {
				t.Errorf("Options.Check: got %v, want %v", got, tt.expected)
			}
		})
	}
}

// snapshotDir maps every regular file below root (slash-separated relative path) to its content.
func snapshotDir(t *testing.T, root string) map[string]string {
	t.Helper()
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatalf("failed to open %s: %v", root, err)
	}
	defer r.Close()

	files := map[string]string{}
	err = fs.WalkDir(r.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, readErr := fs.ReadFile(r.FS(), path)
		if readErr != nil {
			return readErr
		}
		files[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("failed to snapshot %s: %v", root, err)
	}
	return files
}
