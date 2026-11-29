package markdown

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// writeTemplate writes a custom template into a new directory and returns its path.
func writeTemplate(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "docs.tmpl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const exampleTemplate = `# {{ .Title | default "Untitled" }}
{{ range .Parameters }}
- {{ code .Name }} ({{ .Type }}){{ if not .Required }} = {{ .DefaultBicep | code }}{{ end }}
{{- end }}
`

func Test_templateFuncs(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		data     any
		expected string
	}{
		{name: "join_strings", source: `{{ join ", " . }}`, data: []string{"a", "b"}, expected: "a, b"},
		{name: "join_any", source: `{{ join "|" . }}`, data: []any{"a", 2, true}, expected: "a|2|true"},
		{name: "join_pipeline", source: `{{ . | join "-" }}`, data: []string{"x", "y"}, expected: "x-y"},
		{name: "join_nil", source: `{{ join "," . }}`, data: nil, expected: ""},
		{name: "code_simple", source: `{{ code . }}`, data: "a", expected: "`a`"},
		{name: "code_backticks", source: `{{ code . }}`, data: "a`b", expected: "``a`b``"},
		{name: "code_edge_backtick", source: `{{ code . }}`, data: "`a", expected: "`` `a ``"},
		{name: "code_newline", source: `{{ code . }}`, data: "a\nb", expected: "`a b`"},
		{name: "code_empty", source: `{{ code . }}`, data: "", expected: ""},
		{name: "mdEscape_pipe_and_newline", source: `{{ mdEscape . }}`, data: "a|b\r\nc\nd", expected: `a\|b<br>c<br>d`},
		{name: "default_empty_string", source: `{{ default "x" . }}`, data: "", expected: "x"},
		{name: "default_value", source: `{{ default "x" . }}`, data: "v", expected: "v"},
		{name: "default_nil", source: `{{ default "x" . }}`, data: nil, expected: "x"},
		{name: "default_empty_slice", source: `{{ default "x" . }}`, data: []string{}, expected: "x"},
		{name: "default_false", source: `{{ default "x" . }}`, data: false, expected: "x"},
		{name: "default_nil_pointer", source: `{{ default "x" . }}`, data: (*int)(nil), expected: "x"},
		{name: "toJSON_compact", source: `{{ toJSON . }}`, data: map[string]any{"b": []any{1, "<"}, "a": nil}, expected: `{"a":null,"b":[1,"<"]}`},
		{name: "bicepLiteral_string", source: `{{ bicepLiteral . }}`, data: "it's", expected: `'it\'s'`},
		{name: "bicepLiteral_object", source: `{{ bicepLiteral . }}`, data: map[string]any{"a": float64(1)}, expected: "{\n  a: 1\n}"},
		{name: "lower_upper_trim", source: `{{ lower "AbC" }}{{ upper "AbC" }}{{ trim "  x " }}`, data: nil, expected: "abcABCx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := template.New(tt.name).Funcs(templateFuncs).Option("missingkey=error").Parse(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			var sb strings.Builder
			if err := tmpl.Execute(&sb, tt.data); err != nil {
				t.Fatal(err)
			}
			if sb.String() != tt.expected {
				t.Errorf("got %q, want %q", sb.String(), tt.expected)
			}
		})
	}

	t.Run("join_non_slice_fails", func(t *testing.T) {
		tmpl := template.Must(template.New("t").Funcs(templateFuncs).Parse(`{{ join "," . }}`))
		if err := tmpl.Execute(&strings.Builder{}, 5); err == nil {
			t.Error("expected an error")
		}
	})
}

func Test_executeTemplate(t *testing.T) {
	doc, err := BuildDocument(documentFixture(), &types.Options{Sections: []types.Section{types.ParametersSection}})
	if err != nil {
		t.Fatal(err)
	}
	untitled, err := BuildDocument(documentFixture(), &types.Options{Sections: []types.Section{types.ParametersSection}, NoTitle: true})
	if err != nil {
		t.Fatal(err)
	}
	// The default of "settings" is multi-line Bicep; code puts it on one line.
	const params = "- `count` (int) = `0`\n- `enabled` (bool) = `false`\n- `location` (string) = `'westeurope'`\n- `optional` (string) = `null`\n" +
		"- `password` (string)\n- `settings` (object) = `{   a: '<tag>'   b: [     'x'     2   ] }`\n- `sizes` (sizeT[]) = `[]`\n"

	tests := []struct {
		name          string
		source        string
		doc           *types.Document
		expected      string
		expectedParts []string // the error message must contain all of them
	}{
		{name: "renders_the_model", source: exampleTemplate, doc: doc, expected: "# storage\n\n" + params},
		{name: "title_is_empty_without_title", source: "[{{ .Title }}]", doc: untitled, expected: "[]\n"},
		{name: "trailing_newlines_normalized", source: "x\n\n\n", doc: doc, expected: "x\n"},
		{name: "crlf_template_becomes_lf", source: "a\r\nb\r\n", doc: doc, expected: "a\nb\n"},
		{
			name: "unknown_field", source: "line1\n{{ .Nope }}\n", doc: doc,
			expectedParts: []string{"docs.tmpl:2", "Nope"},
		},
		{
			name: "missing_map_key", source: "{{ range .Parameters }}{{ if eq .Name \"settings\" }}{{ .DefaultValue.nokey }}{{ end }}{{ end }}", doc: doc,
			expectedParts: []string{"docs.tmpl:1", "nokey"},
		},
		{name: "parse_error", source: "ok\nok\n{{ if }}\n", doc: doc, expectedParts: []string{"docs.tmpl:3", "invalid custom template"}},
		{name: "unknown_function", source: "{{ nofunc 1 }}", doc: doc, expectedParts: []string{"docs.tmpl:1", "nofunc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTemplate(t, tt.source)
			got, err := executeTemplate(path, tt.doc)
			if len(tt.expectedParts) > 0 {
				if err == nil {
					t.Fatalf("expected an error, got output %q", got)
				}
				for _, part := range tt.expectedParts {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("error %q does not contain %q", err, part)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.expected {
				t.Errorf("got %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestValidateTemplate(t *testing.T) {
	tests := []struct {
		name          string
		path          func(t *testing.T) string
		expectedError bool
		expectedPart  string
	}{
		{name: "valid", path: func(t *testing.T) string { return writeTemplate(t, "{{ .Title }}") }},
		{name: "syntax_error_names_file_and_line", path: func(t *testing.T) string { return writeTemplate(t, "\n{{ end }}") }, expectedError: true, expectedPart: "docs.tmpl:2"},
		{name: "missing_file", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "nope.tmpl") }, expectedError: true, expectedPart: "nope.tmpl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateTemplate(tt.path(t))
			if (err != nil) != tt.expectedError {
				t.Fatalf("error = %v, want error: %v", err, tt.expectedError)
			}
			if err != nil && !strings.Contains(err.Error(), tt.expectedPart) {
				t.Errorf("error %q does not contain %q", err, tt.expectedPart)
			}
		})
	}
}

func TestValidateOptions(t *testing.T) {
	tests := []struct {
		name          string
		opts          *types.Options
		expectedError error
	}{
		{name: "nil", opts: nil},
		{name: "markdown_default", opts: &types.Options{}},
		{name: "markdown_inject", opts: &types.Options{Mode: types.ModeInject}},
		{name: "markdown_template", opts: &types.Options{Template: "t.tmpl"}},
		{name: "json_auto", opts: &types.Options{Format: types.FormatJSON, Mode: types.ModeAuto}},
		{name: "json_replace", opts: &types.Options{Format: types.FormatJSON, Mode: types.ModeReplace}},
		{name: "json_inject", opts: &types.Options{Format: types.FormatJSON, Mode: types.ModeInject}, expectedError: ErrModeWithJSON},
		{name: "json_template", opts: &types.Options{Format: types.FormatJSON, Template: "t.tmpl"}, expectedError: ErrTemplateWithJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateOptions(tt.opts); !errors.Is(err, tt.expectedError) {
				t.Errorf("error = %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func TestRender_formats(t *testing.T) {
	tmplPath := writeTemplate(t, "# {{ .Title }}\n\n{{ len .Parameters }} parameters\n")
	base := types.Options{Sections: []types.Section{types.ParametersSection}}
	with := func(f func(o *types.Options)) types.Options {
		o := base
		f(&o)
		return o
	}
	const generated = "# storage\n\n7 parameters\n"

	tests := []struct {
		name            string
		existing        *string
		opts            types.Options
		expectedChanged bool
		expectedContent func(got string) bool
		expectedError   error
	}{
		{
			name: "template_new_file", opts: with(func(o *types.Options) { o.Template = tmplPath }),
			expectedChanged: true, expectedContent: func(got string) bool { return got == generated },
		},
		{
			name: "template_up_to_date", existing: ptr(generated), opts: with(func(o *types.Options) { o.Template = tmplPath }),
			expectedContent: func(got string) bool { return got == generated },
		},
		{
			name: "template_inject_between_markers", existing: ptr("intro\n" + BeginMarker + "\nold\n" + EndMarker + "\noutro\n"),
			opts:            with(func(o *types.Options) { o.Template = tmplPath }),
			expectedChanged: true,
			expectedContent: func(got string) bool { return got == "intro\n"+BeginMarker+"\n"+generated+EndMarker+"\noutro\n" },
		},
		{
			name: "template_replace_ignores_markers", existing: ptr("intro\n" + BeginMarker + "\nold\n" + EndMarker + "\n"),
			opts:            with(func(o *types.Options) { o.Template = tmplPath; o.Mode = types.ModeReplace }),
			expectedChanged: true, expectedContent: func(got string) bool { return got == generated },
		},
		{
			name: "template_crlf_preserved", existing: ptr("# storage\r\n\r\n7 parameters\r\n"),
			opts:            with(func(o *types.Options) { o.Template = tmplPath }),
			expectedContent: func(got string) bool { return got == "# storage\r\n\r\n7 parameters\r\n" },
		},
		{
			name: "template_no_title", opts: with(func(o *types.Options) { o.Template = tmplPath; o.NoTitle = true }),
			expectedChanged: true, expectedContent: func(got string) bool { return got == "# \n\n7 parameters\n" },
		},
		{
			name: "json_new_file", opts: with(func(o *types.Options) { o.Format = types.FormatJSON }),
			expectedChanged: true, expectedContent: func(got string) bool {
				return strings.HasPrefix(got, "{\n  \"schemaVersion\": 1,\n  \"title\": \"storage\",\n  \"parameters\": [") && strings.HasSuffix(got, "}\n")
			},
		},
		{
			name: "json_replaces_markdown_with_markers", existing: ptr("x\n" + BeginMarker + "\n" + EndMarker + "\n"),
			opts:            with(func(o *types.Options) { o.Format = types.FormatJSON }),
			expectedChanged: true, expectedContent: func(got string) bool { return strings.HasPrefix(got, "{\n") && !strings.Contains(got, BeginMarker) },
		},
		{
			name: "json_inject_error", opts: with(func(o *types.Options) { o.Format = types.FormatJSON; o.Mode = types.ModeInject }),
			expectedError: ErrModeWithJSON,
		},
		{
			name: "json_with_template_error", opts: with(func(o *types.Options) { o.Format = types.FormatJSON; o.Template = tmplPath }),
			expectedError: ErrTemplateWithJSON,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "out")
			if tt.existing != nil {
				if err := os.WriteFile(filename, []byte(*tt.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, changed, err := Render(filename, documentFixture(), &tt.opts)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error = %v, want %v", err, tt.expectedError)
			}
			if tt.expectedError != nil {
				return
			}
			if changed != tt.expectedChanged {
				t.Errorf("changed = %v, want %v", changed, tt.expectedChanged)
			}
			if !tt.expectedContent(got) {
				t.Errorf("unexpected content %q", got)
			}
		})
	}
}

func TestCreateFile_json_staleness(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.docs.json")
	opts := &types.Options{Format: types.FormatJSON, Sections: []types.Section{types.OutputsSection}}
	if err := CreateFile(filename, documentFixture(), opts); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := Render(filename, documentFixture(), opts); err != nil || changed {
		t.Errorf("fresh file: changed = %v, err = %v", changed, err)
	}
	if err := os.WriteFile(filename, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := Render(filename, documentFixture(), opts); err != nil || !changed {
		t.Errorf("stale file: changed = %v, err = %v", changed, err)
	}
}

func TestGenerate(t *testing.T) {
	if _, err := Generate(nil, &types.Options{}); !errors.Is(err, ErrNilTemplate) {
		t.Errorf("nil template: error = %v", err)
	}
	out, err := Generate(documentFixture(), nil)
	if err != nil || out != "# storage\n" {
		t.Errorf("nil options: got %q, %v", out, err)
	}
	if _, err := Generate(documentFixture(), &types.Options{Template: filepath.Join(t.TempDir(), "missing.tmpl")}); err == nil {
		t.Error("expected an error for a missing template")
	}
}
