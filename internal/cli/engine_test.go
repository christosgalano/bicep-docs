package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/template"
	"github.com/christosgalano/bicep-docs/internal/types"
)

// requireJSONRPC skips the test unless a Bicep binary that serves jsonrpc is available.
func requireJSONRPC(tb testing.TB) {
	tb.Helper()
	e, err := template.NewEngine(types.EngineJSONRPC, nil)
	if err != nil {
		tb.Skipf("no usable Bicep binary: %v", err)
	}
	_ = e.Close()
}

// copyExamples copies the examples directory into a new temporary directory and returns it.
func copyExamples(tb testing.TB) string {
	tb.Helper()
	dst := tb.TempDir()
	if err := os.CopyFS(dst, os.DirFS(filepath.Join("..", "..", "examples"))); err != nil {
		tb.Fatalf("failed to copy the examples: %v", err)
	}
	return dst
}

// readmes returns the content of every README.md under root, keyed by its slash-separated path relative to root.
func readmes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "README.md" {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		out[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestGenerateDocs_enginesProduceIdenticalDocs renders every example through the build and the jsonrpc engine
// and requires byte-identical documentation, then checks that --check agrees across the engines.
func TestGenerateDocs_enginesProduceIdenticalDocs(t *testing.T) {
	requireJSONRPC(t)
	tests := []struct {
		name              string
		showAllDecorators bool
	}{
		{name: "default", showAllDecorators: false},
		{name: "show_all_decorators", showAllDecorators: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The dependencies section is the one that depends on the engine: the build engine cannot provide it.
			sections, err := computeSectionDifference(defaultSections, string(types.DependenciesSection))
			if err != nil {
				t.Fatal(err)
			}
			opts := func(engine types.EngineKind) *types.Options {
				return &types.Options{Sections: sections, Mode: types.ModeReplace, Engine: engine, ShowAllDecorators: tt.showAllDecorators}
			}

			built, rpc := copyExamples(t), copyExamples(t)
			if err := GenerateDocs(built, "", opts(types.EngineBuild)); err != nil {
				t.Fatalf("build engine: %v", err)
			}
			if err := GenerateDocs(rpc, "", opts(types.EngineJSONRPC)); err != nil {
				t.Fatalf("jsonrpc engine: %v", err)
			}

			want, got := readmes(t, built), readmes(t, rpc)
			if len(want) < 4 {
				t.Fatalf("expected at least 4 generated READMEs, got %d", len(want))
			}
			for path, content := range want {
				if got[path] != content {
					t.Errorf("%s differs between the engines", path)
				}
			}
			if len(got) != len(want) {
				t.Errorf("jsonrpc engine generated %d READMEs, build engine %d", len(got), len(want))
			}

			// The docs of one engine are up to date for the other.
			checkOpts := opts(types.EngineBuild)
			checkOpts.Check = true
			if err := GenerateDocs(rpc, "", checkOpts); err != nil {
				t.Errorf("--check with the build engine on docs of the jsonrpc engine: %v", err)
			}
		})
	}
}

func TestGenerateDocs_engineUnavailable(t *testing.T) {
	root := t.TempDir()
	bicep := copyMainBicep(t, root)
	t.Setenv("BICEP_DOCS_BICEP", filepath.Join(root, "no-such-bicep"))

	tests := []struct {
		name  string
		input string
		check bool
	}{
		{name: "file", input: bicep},
		{name: "file_check", input: bicep, check: true},
		{name: "directory", input: root},
		{name: "directory_check", input: root, check: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := types.Options{Sections: checkSections, Mode: types.ModeReplace, Check: tt.check}
			err := GenerateDocs(tt.input, filepath.Join(root, "README.md"), &opts)
			if !errors.Is(err, template.ErrEngineUnavailable) || !strings.Contains(err.Error(), "BICEP_DOCS_BICEP") {
				t.Errorf("GenerateDocs() error = %v, want ErrEngineUnavailable naming BICEP_DOCS_BICEP", err)
			}
		})
	}
}

func TestGenerateDocs_verbosePrintsEngineOnce(t *testing.T) {
	requireJSONRPC(t)
	tests := []struct {
		name         string
		engine       types.EngineKind
		expectedName string
		directory    bool
	}{
		{name: "file_jsonrpc", engine: types.EngineJSONRPC, expectedName: "(jsonrpc)"},
		{name: "directory_auto", engine: types.EngineAuto, expectedName: "(jsonrpc)", directory: true},
		{name: "directory_build", engine: types.EngineBuild, expectedName: "(build)", directory: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bicep := copyMainBicep(t, filepath.Join(root, "a"))
			copyMainBicep(t, filepath.Join(root, "b"))
			input := bicep
			if tt.directory {
				input = root
			}
			opts := types.Options{Sections: checkSections, Mode: types.ModeReplace, Verbose: true, Engine: tt.engine}
			out := captureStdout(t, func() {
				if err := GenerateDocs(input, filepath.Join(root, "a", "README.md"), &opts); err != nil {
					t.Errorf("GenerateDocs() error: %v", err)
				}
			})
			if n := strings.Count(out, "Using Bicep "); n != 1 {
				t.Errorf("'Using Bicep' printed %d times, want 1:\n%s", n, out)
			}
			if !strings.Contains(out, tt.expectedName) {
				t.Errorf("output does not contain %q:\n%s", tt.expectedName, out)
			}
		})
	}
}

// captureStdout returns what fn writes to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := io.Copy(&buf, r); err != nil {
			t.Errorf("failed to read the captured output: %v", err)
		}
	}()
	fn()
	_ = w.Close()
	<-done
	return buf.String()
}

// BenchmarkEngines compares the build engine (one process per file) with the jsonrpc engine (one process per run).
// It is informational: both engines produce the same documentation.
func BenchmarkEngines(b *testing.B) {
	requireJSONRPC(b)
	sections := []types.Section{types.DescriptionSection, types.ParametersSection, types.VariablesSection}

	inputs := map[string]func() string{
		"examples": func() string { return copyExamples(b) },
		"files_50": func() string {
			dir, err := createTestDirectory(50)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { os.RemoveAll(dir) })
			return dir
		},
	}
	for _, input := range []string{"examples", "files_50"} {
		dir := inputs[input]()
		for _, engine := range []types.EngineKind{types.EngineBuild, types.EngineJSONRPC} {
			b.Run(input+"/"+string(engine), func(b *testing.B) {
				for range b.N {
					opts := types.Options{Sections: sections, Mode: types.ModeReplace, Engine: engine}
					if err := GenerateDocs(dir, "", &opts); err != nil {
						b.Fatalf("GenerateDocs() failed: %v", err)
					}
				}
			})
		}
	}
}
