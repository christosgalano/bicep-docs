package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/template"
	"github.com/christosgalano/bicep-docs/internal/types"
)

const (
	graphWarning = "the dependencies section needs the Bicep JSON-RPC engine"
	graphHeading = "## Dependencies"
	paramHeading = "## Parameter Files"
)

// requireBuildEngine skips the test unless a Bicep binary or the Azure CLI is available.
func requireBuildEngine(tb testing.TB) {
	tb.Helper()
	e, err := template.NewEngine(types.EngineBuild, nil)
	if err != nil {
		tb.Skipf("no usable Bicep binary: %v", err)
	}
	_ = e.Close()
}

// readFile returns the content of path.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}

func TestGenerateDocs_dependencies_buildEngineSkipsTheSection(t *testing.T) {
	requireBuildEngine(t)
	tests := []struct {
		name      string
		directory bool
	}{
		{name: "file"},
		{name: "directory_warns_once", directory: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bicep := copyMainBicep(t, filepath.Join(root, "a"))
			copyMainBicep(t, filepath.Join(root, "b"))
			opts := types.Options{
				Sections: []types.Section{types.DescriptionSection, types.DependenciesSection, types.ParametersSection},
				Mode:     types.ModeReplace,
				Engine:   types.EngineBuild,
			}

			var stderr bytes.Buffer
			readme := filepath.Join(root, "a", "README.md")
			var err error
			if tt.directory {
				err = generateDocsFromDirectory(root, &opts, &stderr)
			} else {
				err = generateDocsFromBicepFile(bicep, readme, &opts, &stderr)
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if n := strings.Count(stderr.String(), graphWarning); n != 1 {
				t.Errorf("warning written %d times, want 1; stderr: %q", n, stderr.String())
			}
			if !strings.HasPrefix(stderr.String(), "warning: ") {
				t.Errorf("stderr = %q, want a warning", stderr.String())
			}
			if content := readFile(t, readme); strings.Contains(content, graphHeading) || !strings.Contains(content, "## Parameters") {
				t.Errorf("unexpected README:\n%s", content)
			}
		})
	}
}

func TestGenerateDocs_dependencies_checkWithBuildEngine(t *testing.T) {
	requireBuildEngine(t)
	tests := []struct {
		name      string
		directory bool
	}{
		{name: "file"},
		{name: "directory", directory: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bicep := copyMainBicep(t, root)
			opts := types.Options{Sections: []types.Section{types.DependenciesSection}, Mode: types.ModeReplace, Engine: types.EngineBuild, Check: true}

			var stderr bytes.Buffer
			var err error
			if tt.directory {
				err = generateDocsFromDirectory(root, &opts, &stderr)
			} else {
				err = generateDocsFromBicepFile(bicep, filepath.Join(root, "README.md"), &opts, &stderr)
			}
			if !errors.Is(err, ErrGraphUnavailable) {
				t.Fatalf("error = %v, want ErrGraphUnavailable", err)
			}
			for _, want := range []string{"--exclude-sections dependencies", "--engine jsonrpc"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
			if strings.Contains(stderr.String(), graphWarning) {
				t.Errorf("check mode must fail instead of warning; stderr: %q", stderr.String())
			}
		})
	}
}

func TestGenerateDocs_dependencies_jsonrpcEngineRendersTheSection(t *testing.T) {
	requireJSONRPC(t)
	root := copyExamples(t)
	dir := filepath.Join(root, "directory", "bicep", "environments", "development")
	readme := filepath.Join(dir, "README.md")
	opts := types.Options{
		Sections: []types.Section{types.ResourcesSection, types.DependenciesSection, types.ParametersSection},
		Mode:     types.ModeReplace,
		Engine:   types.EngineJSONRPC,
	}

	var stderr bytes.Buffer
	if err := generateDocsFromBicepFile(filepath.Join(dir, "main.bicep"), readme, &opts, &stderr); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected stderr: %q", stderr.String())
	}
	// The copied README keeps the line endings of the checkout (CRLF on Windows), and so does the output.
	content := strings.ReplaceAll(readFile(t, readme), "\r\n", "\n")
	for _, want := range []string{graphHeading, "```mermaid\nflowchart LR\n", "n_rg --> n_identity", "[[\"identity<br/>"} {
		if !strings.Contains(content, want) {
			t.Errorf("README does not contain %q:\n%s", want, content)
		}
	}
	if i, j := strings.Index(content, "## Resources"), strings.Index(content, graphHeading); i < 0 || j < i || j > strings.Index(content, "## Parameters") {
		t.Errorf("%s must come right after the resources section:\n%s", graphHeading, content)
	}

	// The documentation is up to date for a check with the same engine.
	opts.Check = true
	if err := generateDocsFromBicepFile(filepath.Join(dir, "main.bicep"), readme, &opts, &stderr); err != nil {
		t.Errorf("--check: %v", err)
	}
}

// copyParamFixtures copies the bicepparam fixtures of the template package into a new directory and returns it.
func copyParamFixtures(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	src := filepath.Join("..", "template", "testdata", "bicepparam")
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatalf("failed to copy %s: %v", src, err)
	}
	return dst
}

func TestGenerateDocs_parameterFiles(t *testing.T) {
	opts := types.Options{
		Sections: []types.Section{types.ParametersSection, types.ParameterFilesSection, types.OutputsSection},
		Mode:     types.ModeReplace,
		NoTitle:  true, // The title of a file input is its path, which differs from the one of a directory input.
	}
	tests := []struct {
		name string
		// run generates the documentation of main.bicep in root into out.
		run func(root, out string) error
	}{
		{
			name: "file_mode",
			run:  func(root, out string) error { return GenerateDocs(filepath.Join(root, "main.bicep"), out, &opts) },
		},
		{
			name: "directory_mode",
			run: func(root, _ string) error {
				return GenerateDocs(root, "", &opts)
			},
		},
	}

	outputs := map[string]string{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := copyParamFixtures(t)
			out := filepath.Join(root, "README.md")
			if err := tt.run(root, out); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			content := readFile(t, out)
			outputs[tt.name] = content

			for _, want := range []string{
				paramHeading,
				"| Parameter | `env/dev.bicepparam` | `env/prod.bicepparam` |",
				"| name | `'app-dev'` | `'app-prod'` |",
				"| location | - | `'westeurope'`† |",
				"| sku | - | `'Premium'` |",
				"| instanceCount | `1` | `readEnvironmentVariable('INSTANCE_COUNT', '3') == '3' ? 3 : …` |",
				"| adminPassword | (secure) | (secure) |",
				"† Inherited from `shared/base.bicepparam`",
			} {
				if !strings.Contains(content, want) {
					t.Errorf("README does not contain %q:\n%s", want, content)
				}
			}
			for _, unwanted := range []string{"other", "dev-only-password", "getSecret", "00000000"} {
				if strings.Contains(content, unwanted) {
					t.Errorf("README must not contain %q:\n%s", unwanted, content)
				}
			}
			if i, j := strings.Index(content, "## Parameters"), strings.Index(content, paramHeading); i < 0 || j < i || j > strings.Index(content, "## Outputs") {
				t.Errorf("%s must come right after the parameters section:\n%s", paramHeading, content)
			}
		})
	}
	if outputs["file_mode"] != outputs["directory_mode"] {
		t.Errorf("file and directory mode differ:\n%s\n---\n%s", outputs["file_mode"], outputs["directory_mode"])
	}
}

// searchRootFixture creates a project with a template in infra and a parameter file for it in params, and marks the
// root of the repository as git says: "dir" (a .git directory), "file" (the .git file of a worktree) or "" (no repository).
func searchRootFixture(t *testing.T, git string) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"infra", "params"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	switch git {
	case "dir":
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
	case "file":
		writeFixture(t, filepath.Join(root, ".git"), "gitdir: /elsewhere/.git/worktrees/x\n")
	}
	writeFixture(t, filepath.Join(root, "infra", "main.bicep"), "param name string\n")
	writeFixture(t, filepath.Join(root, "params", "dev.bicepparam"), "using '../infra/main.bicep'\n\nparam name = 'dev'\n")
	return root
}

func TestGenerateDocs_parameterFiles_searchRoot(t *testing.T) {
	// No title: the title of a file input is its path, which differs from the one of a directory input.
	opts := types.Options{Sections: []types.Section{types.ParameterFilesSection}, Mode: types.ModeReplace, NoTitle: true}
	tests := []struct {
		name string
		// git is how the root of the repository is marked: "dir" (.git directory), "file" (.git file of a worktree) or "" (no repository).
		git string
		// directoryMode runs on the directory instead of on the template.
		directoryMode bool
		wantFiles     bool
	}{
		// The root is the root of the repository, however the input is given.
		{name: "file_mode_git_directory", git: "dir", directoryMode: false, wantFiles: true},
		{name: "directory_mode_git_directory", git: "dir", directoryMode: true, wantFiles: true},
		{name: "file_mode_git_file", git: "file", directoryMode: false, wantFiles: true},
		{name: "directory_mode_git_file", git: "file", directoryMode: true, wantFiles: true},
		// Without a repository only the directory of the template is searched, in both modes.
		{name: "file_mode_without_repository", git: "", directoryMode: false, wantFiles: false},
		{name: "directory_mode_without_repository", git: "", directoryMode: true, wantFiles: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := searchRootFixture(t, tt.git)
			input := filepath.Join(root, "infra", "main.bicep")
			if tt.directoryMode {
				input = root
			}
			readme := filepath.Join(root, "infra", "README.md")
			if err := GenerateDocs(input, readme, &opts); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			content := readFile(t, readme)
			if got := strings.Contains(content, paramHeading); got != tt.wantFiles {
				t.Errorf("section shown = %t, want %t:\n%s", got, tt.wantFiles, content)
			}
			if tt.wantFiles && !strings.Contains(content, "| Parameter | `../params/dev.bicepparam` |") {
				t.Errorf("README does not name the file relative to the template:\n%s", content)
			}

			// --check agrees with the run that wrote the file, whichever way the input is given.
			opts.Check = true
			defer func() { opts.Check = false }()
			for _, checkInput := range []string{filepath.Join(root, "infra", "main.bicep"), root} {
				if err := GenerateDocs(checkInput, readme, &opts); err != nil {
					t.Errorf("--check %s: %v", checkInput, err)
				}
			}
		})
	}
}

// countContaining returns the number of lines that start with prefix and contain text.
func countContaining(lines []string, prefix, text string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) && strings.Contains(line, text) {
			n++
		}
	}
	return n
}

func TestGenerateDocs_parameterFiles_unusableFilesWarn(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o750); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, filepath.Join(root, name, "main.bicep"), "param name string\n")
		writeFixture(t, filepath.Join(root, name, "dev.bicepparam"), "using './main.bicep'\n\nparam name = '"+name+"'\n")
	}
	writeFixture(t, filepath.Join(root, "a", "missing.bicepparam"), "using './main.bicep'\nextends './nope.bicepparam'\n")
	writeFixture(t, filepath.Join(root, "b", "cyc1.bicepparam"), "using './main.bicep'\nextends './cyc2.bicepparam'\n")
	writeFixture(t, filepath.Join(root, "b", "cyc2.bicepparam"), "using none\nextends './cyc1.bicepparam'\n")
	brokenSymlink := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "c", "broken.bicepparam")) == nil

	opts := types.Options{Sections: []types.Section{types.ParameterFilesSection}, Mode: types.ModeReplace}
	var stderr bytes.Buffer
	if err := generateDocs(root, "", &opts, io.Discard, &stderr); err != nil {
		t.Fatalf("unusable parameter files must not fail the run: %v", err)
	}

	// Three templates share one search root: each problem file is reported once, not once per template.
	want := []string{"missing.bicepparam", "cyc1.bicepparam"}
	if brokenSymlink {
		want = append(want, "broken.bicepparam")
	}
	warnings := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(warnings) != len(want) {
		t.Errorf("warnings = %d, want %d:\n%s", len(warnings), len(want), stderr.String())
	}
	for _, file := range want {
		if got := countContaining(warnings, "warning: ", file); got != 1 {
			t.Errorf("warnings naming %s = %d, want 1 (stderr:\n%s)", file, got, stderr.String())
		}
	}

	// The usable files are documented.
	for _, name := range []string{"a", "b", "c"} {
		content := readFile(t, filepath.Join(root, name, "README.md"))
		if !strings.Contains(content, "| name | `'"+name+"'` |") {
			t.Errorf("%s: README does not show the usable parameter file:\n%s", name, content)
		}
	}
}

// A parameter file whose brackets never close would fold the statements after it into one expression: it is skipped
// with a warning, and none of its values is shown (not even in the row of another parameter).
func TestGenerateDocs_parameterFiles_malformedFileIsSkipped(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "main.bicep"), "param plain string = 'visible-default'\n@secure()\nparam token string\n@secure()\nparam pw2 string\n")
	writeFixture(t, filepath.Join(root, "broken.bicepparam"), "using 'main.bicep'\nparam plain = {\nparam token = 'VAL-broken-token'\nparam pw2 = 'VAL-broken-pw2'\n")
	writeFixture(t, filepath.Join(root, "dev.bicepparam"), "using 'main.bicep'\nparam plain = 'dev-plain'\n")

	opts := types.Options{Sections: []types.Section{types.ParametersSection, types.ParameterFilesSection}, Mode: types.ModeReplace}
	for _, format := range []types.Format{types.FormatMarkdown, types.FormatJSON} {
		var stderr bytes.Buffer
		opts.Format = format
		out := filepath.Join(root, "out")
		if err := generateDocs(filepath.Join(root, "main.bicep"), out, &opts, io.Discard, &stderr); err != nil {
			t.Fatalf("%s: a malformed parameter file must not fail the run: %v", format, err)
		}
		warnings := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		if len(warnings) != 1 || countContaining(warnings, "warning: ", "broken.bicepparam") != 1 || !strings.Contains(stderr.String(), "line 2") {
			t.Errorf("%s: stderr = %q, want one warning naming broken.bicepparam and the line", format, stderr.String())
		}
		got := readFile(t, out)
		checkContains(t, got, []string{"dev-plain"}, []string{"VAL-broken", "broken.bicepparam"})
	}
}

func TestGenerateDocs_parameterFiles_noFilesNoSection(t *testing.T) {
	root := t.TempDir()
	bicep := copyMainBicep(t, root)
	readme := filepath.Join(root, "README.md")
	opts := types.Options{Sections: []types.Section{types.DescriptionSection, types.ParameterFilesSection}, Mode: types.ModeReplace}
	if err := GenerateDocs(bicep, readme, &opts); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if content := readFile(t, readme); strings.Contains(content, paramHeading) {
		t.Errorf("unexpected section:\n%s", content)
	}
}

func TestGenerateDocs_parameterFiles_check(t *testing.T) {
	root := copyParamFixtures(t)
	opts := types.Options{Sections: []types.Section{types.ParameterFilesSection}, Mode: types.ModeReplace}
	if err := GenerateDocs(root, "", &opts); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	opts.Check = true
	if err := GenerateDocs(root, "", &opts); err != nil {
		t.Fatalf("--check on fresh docs: %v", err)
	}

	// Changing a parameter file makes the documentation stale.
	dev := filepath.Join(root, "env", "dev.bicepparam")
	writeFixture(t, dev, strings.ReplaceAll(readFile(t, dev), "'app-dev'", "'renamed'"))
	if err := GenerateDocs(root, "", &opts); !errors.Is(err, ErrOutOfDate) {
		t.Errorf("--check after a parameter file changed: error = %v, want ErrOutOfDate", err)
	}
}
