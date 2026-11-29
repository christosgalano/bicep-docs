package cli

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/markdown"
	"github.com/christosgalano/bicep-docs/internal/types"
)

// update rewrites the golden files of this package (go test ./internal/cli -run Test_GenerateDocs_json_golden -update).
var update = flag.Bool("update", false, "rewrite the golden files")

// allSections are the default sections, in order.
func allSections(t *testing.T) []types.Section {
	t.Helper()
	sections, err := computeSectionDifference(defaultSections, "")
	if err != nil {
		t.Fatal(err)
	}
	return sections
}

// parameterListTemplate is a custom template with a title and the parameter names.
const parameterListTemplate = "# {{ .Title }}\n{{ range .Parameters }}\n- {{ code .Name }}{{ end }}\n"

func Test_resolveOptions_format(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sub", "app.bicep")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, file, "param a string\n")

	tests := []struct {
		name           string
		args           []string
		cfg            *fileConfig
		expectedFormat types.Format
		expectedOutput string
		expectedTmpl   string
		expectedError  error
	}{
		{name: "default_is_markdown", args: []string{"-i", file}, expectedFormat: types.FormatMarkdown, expectedOutput: defaultOutput},
		{name: "flag_json_names_output_after_the_input", args: []string{"-i", file, "--format", "json"}, expectedFormat: types.FormatJSON, expectedOutput: "app.docs.json"},
		{name: "flag_json_case_insensitive", args: []string{"-i", file, "--format", "JSON"}, expectedFormat: types.FormatJSON, expectedOutput: "app.docs.json"},
		{
			name: "explicit_output_wins_over_json_name", args: []string{"-i", file, "--format", "json", "-o", "out.json"},
			expectedFormat: types.FormatJSON, expectedOutput: "out.json",
		},
		{
			name: "config_format_json", args: []string{"-i", file}, cfg: &fileConfig{Format: strPtr("json")},
			expectedFormat: types.FormatJSON, expectedOutput: "app.docs.json",
		},
		{
			name: "config_input_json_next_to_the_input", cfg: &fileConfig{Input: strPtr(file), Format: strPtr("json")},
			expectedFormat: types.FormatJSON, expectedOutput: filepath.Join(dir, "sub", "app.docs.json"),
		},
		{
			name: "config_input_markdown_still_readme_next_to_the_input", cfg: &fileConfig{Input: strPtr(file)},
			expectedFormat: types.FormatMarkdown, expectedOutput: filepath.Join(dir, "sub", defaultOutput),
		},
		{
			name: "config_output_wins_over_json_name", args: []string{"-i", file}, cfg: &fileConfig{Format: strPtr("json"), Output: strPtr("cfg.json")},
			expectedFormat: types.FormatJSON, expectedOutput: "cfg.json",
		},
		{
			name: "directory_input_keeps_default_output", args: []string{"-i", dir, "--format", "json"},
			expectedFormat: types.FormatJSON, expectedOutput: defaultOutput,
		},
		{
			name: "flag_format_overrides_config", args: []string{"-i", file, "--format", "markdown"}, cfg: &fileConfig{Format: strPtr("json")},
			expectedFormat: types.FormatMarkdown, expectedOutput: defaultOutput,
		},
		{name: "invalid_flag_format", args: []string{"-i", file, "--format", "yaml"}, expectedError: types.ErrInvalidFormat},
		{name: "invalid_config_format", args: []string{"-i", file}, cfg: &fileConfig{Format: strPtr("xml")}, expectedError: types.ErrInvalidFormat},
		{
			name: "json_with_inject_mode", args: []string{"-i", file, "--format", "json", "--mode", "inject"},
			expectedError: markdown.ErrModeWithJSON,
		},
		{
			name: "json_with_config_inject_mode", args: []string{"-i", file}, cfg: &fileConfig{Format: strPtr("json"), Mode: strPtr("inject")},
			expectedError: markdown.ErrModeWithJSON,
		},
		{
			name: "json_with_explicit_replace_mode", args: []string{"-i", file, "--format", "json", "--mode", "replace"},
			expectedFormat: types.FormatJSON, expectedOutput: "app.docs.json",
		},
		{
			name: "json_with_template", args: []string{"-i", file, "--format", "json", "--template", "t.tmpl"},
			expectedError: markdown.ErrTemplateWithJSON,
		},
		{
			name: "template_flag", args: []string{"-i", file, "--template", "t.tmpl"},
			expectedFormat: types.FormatMarkdown, expectedOutput: defaultOutput, expectedTmpl: "t.tmpl",
		},
		{
			name: "template_flag_overrides_config", args: []string{"-i", file, "--template", "flag.tmpl"}, cfg: &fileConfig{Template: strPtr("cfg.tmpl")},
			expectedFormat: types.FormatMarkdown, expectedOutput: defaultOutput, expectedTmpl: "flag.tmpl",
		},
		{
			name: "template_config", args: []string{"-i", file}, cfg: &fileConfig{Template: strPtr("cfg.tmpl")},
			expectedFormat: types.FormatMarkdown, expectedOutput: defaultOutput, expectedTmpl: "cfg.tmpl",
		},
		{
			name: "stdout_output_flag", args: []string{"-i", file, "-o", "-", "--format", "json"},
			expectedFormat: types.FormatJSON, expectedOutput: stdoutOutput,
		},
		{
			name: "stdout_output_config", args: []string{"-i", file}, cfg: &fileConfig{Output: strPtr(stdoutOutput)},
			expectedFormat: types.FormatMarkdown, expectedOutput: stdoutOutput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveOptions(parseFlags(t, tt.args...), tt.cfg)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if tt.expectedError != nil {
				return
			}
			if got.opts.Format != tt.expectedFormat {
				t.Errorf("format: got %q, want %q", got.opts.Format, tt.expectedFormat)
			}
			if got.output != tt.expectedOutput {
				t.Errorf("output: got %q, want %q", got.output, tt.expectedOutput)
			}
			if got.opts.Template != tt.expectedTmpl {
				t.Errorf("template: got %q, want %q", got.opts.Template, tt.expectedTmpl)
			}
		})
	}
}

func Test_loadConfig_formatAndTemplate(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "abs.tmpl")
	quote := func(p string) string { return "'" + strings.ReplaceAll(p, "'", "''") + "'" }
	tests := []struct {
		name           string
		content        string
		expectedFormat *string
		expectedTmpl   *string
		expectedOutput *string
	}{
		{name: "format", content: "format: json\n", expectedFormat: strPtr("json")},
		{name: "relative_template_is_resolved_against_the_config_dir", content: "template: tmpl/docs.tmpl\n", expectedTmpl: strPtr(filepath.Join(dir, "tmpl", "docs.tmpl"))},
		{name: "absolute_template_untouched", content: "template: " + quote(abs) + "\n", expectedTmpl: strPtr(abs)},
		{name: "empty_template_is_not_set", content: "template: ''\n"},
		{name: "stdout_output_is_not_a_path", content: "output: '-'\n", expectedOutput: strPtr("-")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			writeFixture(t, path, tt.content)
			cfg, _, err := loadConfig(path, true)
			if err != nil {
				t.Fatal(err)
			}
			want := &fileConfig{Format: tt.expectedFormat, Template: tt.expectedTmpl, Output: tt.expectedOutput}
			if tt.name == "relative_template_is_resolved_against_the_config_dir" {
				want.Template = strPtr(filepath.Join(filepath.Dir(path), "tmpl", "docs.tmpl"))
			}
			if formatConfig(cfg) != formatConfig(want) {
				t.Errorf("config: got %s, want %s", formatConfig(cfg), formatConfig(want))
			}
		})
	}
}

// generateJSON writes the JSON documentation of the main.bicep in dir and returns the path of the file.
func generateJSON(t *testing.T, dir string) string {
	t.Helper()
	out := filepath.Join(dir, "main.docs.json")
	opts := types.Options{Sections: checkSections, Format: types.FormatJSON}
	if err := GenerateDocs(filepath.Join(dir, "main.bicep"), out, &opts); err != nil {
		t.Fatalf("failed to generate the JSON: %v", err)
	}
	return out
}

// writeGolden rewrites a golden file of the testdata directory.
func writeGolden(t *testing.T, name string, content []byte) {
	t.Helper()
	root, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile(name, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func Test_GenerateDocs_json_golden(t *testing.T) {
	root := t.TempDir()
	bicep := copyMainBicep(t, root)
	out := filepath.Join(root, "main.docs.json")
	opts := types.Options{Sections: allSections(t), Format: types.FormatJSON, Mode: types.ModeAuto}
	if err := GenerateDocs(bicep, out, &opts); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	golden := filepath.Join("testdata", "main.docs.json")
	if *update {
		writeGolden(t, "main.docs.json", got)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	// A checkout with autocrlf converts the golden file.
	if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("JSON differs from %s (rerun with -update to accept):\n%s", golden, got)
	}
}

func Test_GenerateDocs_json_sectionFiltering(t *testing.T) {
	tests := []struct {
		name        string
		sections    []types.Section
		contains    []string
		notContains []string
	}{
		{
			name:        "only_parameters",
			sections:    []types.Section{types.ParametersSection},
			contains:    []string{`"parameters"`, `"test_parameter"`},
			notContains: []string{`"outputs"`, `"resources"`, `"variables"`, `"This is a test template."`, `"usage"`},
		},
		{
			name:        "outputs_and_resources",
			sections:    []types.Section{types.OutputsSection, types.ResourcesSection},
			contains:    []string{`"outputs"`, `"resources"`, `"test_resource"`},
			notContains: []string{`"parameters"`, `"variables"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bicep := copyMainBicep(t, root)
			out := filepath.Join(root, "main.docs.json")
			if err := GenerateDocs(bicep, out, &types.Options{Sections: tt.sections, Format: types.FormatJSON}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range tt.contains {
				if !strings.Contains(string(data), s) {
					t.Errorf("output does not contain %s:\n%s", s, data)
				}
			}
			for _, s := range tt.notContains {
				if strings.Contains(string(data), s) {
					t.Errorf("output contains %s:\n%s", s, data)
				}
			}
		})
	}
}

func Test_GenerateDocs_json_secureParameterFileValues(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "main.bicep"), "@secure()\nparam password string\nparam name string = 'x'\n")
	writeFixture(t, filepath.Join(root, "dev.bicepparam"), "using 'main.bicep'\n\nparam password = readEnvironmentVariable('TOP_SECRET_VALUE')\nparam name = 'dev'\n")
	out := filepath.Join(root, "main.docs.json")
	opts := types.Options{Sections: []types.Section{types.ParameterFilesSection}, Format: types.FormatJSON}
	if err := GenerateDocs(filepath.Join(root, "main.bicep"), out, &opts); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "TOP_SECRET_VALUE") {
		t.Errorf("the expression of a secure parameter leaked:\n%s", data)
	}
	for _, s := range []string{`"secure": true`, `"value": "'dev'"`, `"dev.bicepparam"`} {
		if !strings.Contains(string(data), s) {
			t.Errorf("output does not contain %s:\n%s", s, data)
		}
	}
}

func Test_GenerateDocs_json_check(t *testing.T) {
	tests := []struct {
		name          string
		setup         func(t *testing.T, root string)
		expectedError error
	}{
		{name: "up_to_date", setup: func(t *testing.T, root string) { generateJSON(t, root) }},
		{
			name:          "stale",
			setup:         func(t *testing.T, root string) { writeFixture(t, filepath.Join(root, "main.docs.json"), "{}\n") },
			expectedError: ErrOutOfDate,
		},
		{name: "missing", setup: func(*testing.T, string) {}, expectedError: ErrOutOfDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bicep := copyMainBicep(t, root)
			tt.setup(t, root)
			opts := types.Options{Sections: checkSections, Format: types.FormatJSON, Check: true}
			if err := GenerateDocs(bicep, filepath.Join(root, "main.docs.json"), &opts); !errors.Is(err, tt.expectedError) {
				t.Errorf("GenerateDocs() error = %v, want %v", err, tt.expectedError)
			}
			dirOpts := opts
			if err := GenerateDocs(root, "", &dirOpts); !errors.Is(err, tt.expectedError) {
				t.Errorf("GenerateDocs() on the directory: error = %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func Test_GenerateDocs_json_directoryNaming(t *testing.T) {
	root := t.TempDir()
	copyMainBicep(t, filepath.Join(root, "a"))
	copyMainBicep(t, filepath.Join(root, "b"))
	writeFixture(t, filepath.Join(root, "a", "other.bicep"), "param p string\n")

	tests := []struct {
		name     string
		pattern  string
		expected []string
	}{
		{name: "default_pattern", pattern: "", expected: []string{"a/main.docs.json", "b/main.docs.json"}},
		{name: "all_files", pattern: "*.bicep", expected: []string{"a/main.docs.json", "a/other.docs.json", "b/main.docs.json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(root)); err != nil {
				t.Fatal(err)
			}
			opts := types.Options{Sections: checkSections, Format: types.FormatJSON, Pattern: tt.pattern}
			if err := GenerateDocs(dir, "", &opts); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, name := range []string{"a/main.docs.json", "a/other.docs.json", "b/main.docs.json"} {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err == nil {
					got = append(got, name)
				}
			}
			if strings.Join(got, ",") != strings.Join(tt.expected, ",") {
				t.Errorf("generated %v, want %v", got, tt.expected)
			}
			for _, readme := range []string{"a/README.md", "b/README.md", "a/other.md"} {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(readme))); err == nil {
					t.Errorf("%s was generated for the JSON format", readme)
				}
			}
		})
	}
}

func Test_GenerateDocs_optionErrors(t *testing.T) {
	root := t.TempDir()
	bicep := copyMainBicep(t, root)
	tmpl := filepath.Join(root, "docs.tmpl")
	writeFixture(t, tmpl, parameterListTemplate)

	tests := []struct {
		name          string
		input         string
		output        string
		opts          types.Options
		expectedError error
	}{
		{name: "json_inject", input: bicep, output: filepath.Join(root, "o.json"), opts: types.Options{Format: types.FormatJSON, Mode: types.ModeInject}, expectedError: markdown.ErrModeWithJSON},
		{name: "json_template", input: bicep, output: filepath.Join(root, "o.json"), opts: types.Options{Format: types.FormatJSON, Template: tmpl}, expectedError: markdown.ErrTemplateWithJSON},
		{name: "stdout_directory", input: root, output: "-", opts: types.Options{}, expectedError: ErrStdoutDirectory},
		{name: "stdout_check", input: bicep, output: "-", opts: types.Options{Check: true}, expectedError: ErrStdoutCheck},
		{name: "stdout_directory_json", input: root, output: "-", opts: types.Options{Format: types.FormatJSON}, expectedError: ErrStdoutDirectory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := generateDocs(tt.input, tt.output, &tt.opts, &stdout, &bytes.Buffer{})
			if !errors.Is(err, tt.expectedError) {
				t.Errorf("error = %v, want %v", err, tt.expectedError)
			}
			if stdout.Len() != 0 {
				t.Errorf("unexpected output on stdout: %q", stdout.String())
			}
		})
	}
}

func Test_GenerateDocs_stdout(t *testing.T) {
	root := t.TempDir()
	bicep := copyMainBicep(t, root)
	tmpl := filepath.Join(root, "docs.tmpl")
	writeFixture(t, tmpl, parameterListTemplate)
	marked := markdown.BeginMarker + "\nstale\n" + markdown.EndMarker + "\n"

	tests := []struct {
		name string
		opts types.Options
	}{
		{name: "markdown_auto", opts: types.Options{Sections: checkSections, Mode: types.ModeAuto}},
		{name: "markdown_inject", opts: types.Options{Sections: checkSections, Mode: types.ModeInject}},
		{name: "markdown_replace", opts: types.Options{Sections: checkSections, Mode: types.ModeReplace}},
		{name: "markdown_no_title", opts: types.Options{Sections: checkSections, NoTitle: true}},
		{name: "json", opts: types.Options{Sections: checkSections, Format: types.FormatJSON}},
		{name: "template", opts: types.Options{Sections: checkSections, Template: tmpl}},
		{name: "template_inject", opts: types.Options{Sections: checkSections, Template: tmpl, Mode: types.ModeInject}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// What a file run writes into a file that does not exist yet, which has nothing to inject into.
			fileOpts := tt.opts
			fileOpts.Mode = types.ModeReplace
			file := filepath.Join(t.TempDir(), "out")
			if err := GenerateDocs(bicep, file, &fileOpts); err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}

			// An existing README with markers next to the input must not be touched or used.
			readme := filepath.Join(root, "README.md")
			writeFixture(t, readme, marked)

			var stdout, stderr bytes.Buffer
			if err := generateDocs(bicep, "-", &tt.opts, &stdout, &stderr); err != nil {
				t.Fatal(err)
			}
			if stdout.String() != string(want) {
				t.Errorf("stdout differs from the file content:\n got %q\nwant %q", stdout.String(), want)
			}
			if stderr.Len() != 0 {
				t.Errorf("unexpected stderr: %q", stderr.String())
			}
			if got := readFixture(t, readme); got != marked {
				t.Errorf("README.md was modified: %q", got)
			}
		})
	}
}

func Test_GenerateDocs_stdout_verboseGoesToStderr(t *testing.T) {
	bicep := copyMainBicep(t, t.TempDir())
	var stdout, stderr bytes.Buffer
	opts := types.Options{Sections: checkSections, Verbose: true}
	if err := generateDocs(bicep, "-", &opts, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), "Using Bicep") || !strings.HasPrefix(stdout.String(), "# test\n") {
		t.Errorf("stdout is not just the documentation:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Using Bicep ") {
		t.Errorf("verbose message missing on stderr: %q", stderr.String())
	}
}

// templateFixture returns a Bicep file and a custom template that lists its parameters.
func templateFixture(t *testing.T) (bicep, tmpl string) {
	t.Helper()
	root := t.TempDir()
	bicep = copyMainBicep(t, root)
	tmpl = filepath.Join(root, "docs.tmpl")
	writeFixture(t, tmpl, parameterListTemplate)
	return bicep, tmpl
}

// readFixture returns the content of path.
func readFixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const templateOutput = "# test\n\n- `test_parameter`\n"

func Test_GenerateDocs_template(t *testing.T) {
	bicep, tmpl := templateFixture(t)
	markers := func(content string) string {
		return "intro\n" + markdown.BeginMarker + "\n" + content + markdown.EndMarker + "\noutro\n"
	}

	tests := []struct {
		name     string
		existing string // the content of the output file; empty means it does not exist
		opts     types.Options
		expected string
	}{
		{name: "renders_into_a_new_file", opts: types.Options{Template: tmpl, Mode: types.ModeReplace}, expected: templateOutput},
		{name: "inject_between_markers", existing: markers("old\n"), opts: types.Options{Template: tmpl}, expected: markers(templateOutput)},
		{name: "replace_overwrites_markers", existing: markers("old\n"), opts: types.Options{Template: tmpl, Mode: types.ModeReplace}, expected: templateOutput},
		{name: "no_title_empties_the_title", opts: types.Options{Template: tmpl, NoTitle: true}, expected: "# \n\n- `test_parameter`\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "README.md")
			if tt.existing != "" {
				writeFixture(t, out, tt.existing)
			}
			tt.opts.Sections = checkSections
			if err := GenerateDocs(bicep, out, &tt.opts); err != nil {
				t.Fatal(err)
			}
			if got := readFixture(t, out); got != tt.expected {
				t.Errorf("got %q, want %q", got, tt.expected)
			}
		})
	}
}

func Test_GenerateDocs_template_check(t *testing.T) {
	bicep, tmpl := templateFixture(t)
	tests := []struct {
		name          string
		existing      string // the content of the output file; empty means it does not exist
		expectedError error
	}{
		{name: "up_to_date", existing: templateOutput},
		{name: "stale", existing: "# old\n", expectedError: ErrOutOfDate},
		{name: "missing", expectedError: ErrOutOfDate},
		{name: "crlf_up_to_date", existing: strings.ReplaceAll(templateOutput, "\n", "\r\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "README.md")
			if tt.existing != "" {
				writeFixture(t, out, tt.existing)
			}
			opts := types.Options{Sections: checkSections, Template: tmpl, Mode: types.ModeReplace, Check: true}
			if err := GenerateDocs(bicep, out, &opts); !errors.Is(err, tt.expectedError) {
				t.Errorf("error = %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func Test_GenerateDocs_template_errors(t *testing.T) {
	bicep, _ := templateFixture(t)
	tests := []struct {
		name     string
		source   string
		missing  bool // the template file does not exist
		contains []string
	}{
		{name: "parse_error_names_file_and_line", source: "a\n\n{{ if }}\n", contains: []string{"bad.tmpl:3"}},
		{name: "unknown_field_names_file_and_line", source: "a\n{{ .Missing }}\n", contains: []string{"bad.tmpl:2", "Missing"}},
		{name: "missing_template_file", missing: true, contains: []string{"bad.tmpl"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.tmpl")
			if !tt.missing {
				writeFixture(t, path, tt.source)
			}
			out := filepath.Join(t.TempDir(), "README.md")
			err := GenerateDocs(bicep, out, &types.Options{Sections: checkSections, Template: path})
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, part := range tt.contains {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err, part)
				}
			}
			if _, statErr := os.Stat(out); statErr == nil {
				t.Error("the output file was written despite the error")
			}
		})
	}
}

func Test_GenerateDocs_template_fromConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tmpl"), 0o750); err != nil {
		t.Fatal(err)
	}
	copyMainBicep(t, filepath.Join(root, "bicep"))
	writeFixture(t, filepath.Join(root, "tmpl", "docs.tmpl"), parameterListTemplate)
	writeFixture(t, filepath.Join(root, "docs.yaml"),
		"input: bicep/main.bicep\ntemplate: tmpl/docs.tmpl\ninclude-sections: [parameters]\n")

	// The working directory is not the directory of the config file: the paths are relative to the latter.
	s, _, err := prepare(parseFlags(t, "--config", filepath.Join(root, "docs.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "tmpl", "docs.tmpl"); s.opts.Template != want {
		t.Fatalf("template = %q, want %q", s.opts.Template, want)
	}
	if err := GenerateDocs(s.input, s.output, &s.opts); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "bicep", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "# test\n\n- `test_parameter`\n"; string(data) != want {
		t.Errorf("got %q, want %q", data, want)
	}
}

// Test_GenerateDocs_exampleTemplate generates examples/template from its config file and requires the shipped documentation.
func Test_GenerateDocs_exampleTemplate(t *testing.T) {
	shipped := filepath.Join("..", "..", "examples", "template", "bicep", "README.md")
	want, err := os.ReadFile(shipped)
	if err != nil {
		t.Fatal(err)
	}

	root := copyExamples(t)
	generated := filepath.Join(root, "template", "bicep", "README.md")
	if err := os.Remove(generated); err != nil {
		t.Fatal(err)
	}
	s, _, err := prepare(parseFlags(t, "--config", filepath.Join(root, "template", ".bicep-docs.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	if err := GenerateDocs(s.input, s.output, &s.opts); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(generated)
	if err != nil {
		t.Fatalf("the example did not write its documentation next to the input: %v", err)
	}
	if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("examples/template/bicep/README.md is out of date; got:\n%s", got)
	}

	s.opts.Check = true
	if err := GenerateDocs(s.input, s.output, &s.opts); err != nil {
		t.Errorf("--check on the generated example: %v", err)
	}
}

// secureFixtureSecrets are the literal secrets of testdata/secure: defaults in main.bicep and values in dev.bicepparam
// of parameters whose type is or contains a secure value (a user-defined or imported type, an array of it, a nested object).
var secureFixtureSecrets = []string{
	"DEFAULT-token-a1b2c3", "DEFAULT-user", "DEFAULT-pw-d4e5f6", "DEFAULT-list-g7h8i9", "DEFAULT-wrapped-user", "DEFAULT-wrapped-pw-j0k1l2",
	"DEFAULT-imported-p6q7r8", "DEFAULT-plain-s9t0u1",
	"LITERAL-token-v2w3x4", "LITERAL-user", "LITERAL-pw-y5z6a7", "LITERAL-list-b8c9d0", "LITERAL-wrapped-user", "LITERAL-wrapped-pw-e1f2g3",
	"LITERAL-nullable-h4i5j6", "LITERAL-imported-k7l8m9", "LITERAL-plain-n0o1p2",
}

// copySecureFixture copies testdata/secure into a new temporary directory and returns it.
func copySecureFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "secure"))); err != nil {
		t.Fatalf("failed to copy the fixture: %v", err)
	}
	return root
}

// Test_GenerateDocs_secureTypesNeverLeak compiles a template whose parameters are typed with secure user-defined types
// (also imported ones, arrays, nested objects and nullable types) and checks that neither the defaults nor the values
// of the parameter file appear anywhere in the Markdown or JSON output, in file and in directory mode.
func Test_GenerateDocs_secureTypesNeverLeak(t *testing.T) {
	sections := []types.Section{types.DescriptionSection, types.UsageSection, types.ParametersSection, types.ParameterFilesSection, types.OutputsSection}
	tests := []struct {
		name        string
		format      types.Format
		output      string
		directory   bool
		template    bool // render with the custom template testdata/secure/dump.tmpl
		contains    []string
		notContains []string
	}{
		{
			name: "custom_template", format: types.FormatMarkdown, output: "README.md", template: true,
			contains: []string{"token|secure=true||null", "name|secure=false|'visible-default'|\"visible-default\"", "name:'visible-value'", "// token: (secure default hidden)"},
		},
		{
			name: "markdown_file_mode", format: types.FormatMarkdown, output: "README.md",
			contains: []string{"| name | `'visible-value'` |", "| token | (secure) |", "| account | (secure) |", "// token: (secure default hidden)", "name: 'visible-default'"},
		},
		{
			name: "markdown_directory_mode", format: types.FormatMarkdown, output: "README.md", directory: true,
			contains: []string{"| name | `'visible-value'` |", "| token | (secure) |", "| maybe | (secure) |", "// account: (secure default hidden)"},
		},
		{
			name: "json_file_mode", format: types.FormatJSON, output: "main.docs.json",
			contains:    []string{`"secure": true`, `"value": "'visible-value'"`, `"defaultValue": "visible-default"`, "// tokens: (secure default hidden)"},
			notContains: []string{`"defaultBicep": "'DEFAULT`},
		},
		{
			name: "json_directory_mode", format: types.FormatJSON, output: "main.docs.json", directory: true,
			contains: []string{`"secure": true`, `"value": "'visible-value'"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := copySecureFixture(t)
			opts := types.Options{Sections: sections, Format: tt.format, Mode: types.ModeReplace}
			if tt.template {
				opts.Template = filepath.Join("testdata", "secure", "dump.tmpl")
			}
			out := filepath.Join(root, tt.output)
			input := filepath.Join(root, "main.bicep")
			if tt.directory {
				input = root
			}
			if err := GenerateDocs(input, out, &opts); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got := readFile(t, out)
			checkContains(t, got, tt.contains, append(tt.notContains, secureFixtureSecrets...))
		})
	}
}

// checkContains reports every string of contains that is missing from got and every string of notContains that is in it.
func checkContains(t *testing.T, got string, contains, notContains []string) {
	t.Helper()
	for _, want := range contains {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
	for _, unwanted := range notContains {
		if strings.Contains(got, unwanted) {
			t.Errorf("output contains %q:\n%s", unwanted, got)
		}
	}
}
