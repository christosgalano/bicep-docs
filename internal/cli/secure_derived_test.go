package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// derivedSecureSecrets are the literal secrets of testdata/derived_secure: defaults in main.bicep, values in p.bicepparam
// and allowed values of parameters typed from a resource (directly, as a property of an object, through a user-defined
// type, in an array). The compiled template does not mark them secure, so they are hidden because of their type.
var derivedSecureSecrets = []string{
	"DEF-direct", "DEF-wrapped", "DEF-typed", "DEF-many", "DEF-allowed1", "DEF-allowed2",
	"VAL-direct", "VAL-wrapped", "VAL-typed", "VAL-many",
}

// Test_GenerateDocs_resourceDerivedTypesNeverLeak compiles a template whose parameters are typed from a resource schema
// and checks that neither their defaults, their allowed values nor the values of the parameter file appear anywhere in
// the Markdown, JSON or custom template output, while the type is still shown and other parameters keep their values.
func Test_GenerateDocs_resourceDerivedTypesNeverLeak(t *testing.T) {
	sections := []types.Section{types.DescriptionSection, types.UsageSection, types.ParametersSection, types.ParameterFilesSection, types.OutputsSection}
	const vmType = "resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile"
	tests := []struct {
		name        string
		format      types.Format
		output      string
		template    string // custom template in testdata/derived_secure
		directory   bool
		decorators  bool
		contains    []string
		notContains []string
	}{
		{
			name: "markdown_file_mode", format: types.FormatMarkdown, output: "README.md", decorators: true,
			contains: []string{
				"| pwd | Optional | `" + vmType + ".adminPassword` |  | (secure) |", "| wrap | Optional | object |  | (secure) |",
				"| pick | Optional | `" + vmType + ".adminUsername` |  | (secure) | (secure) |",
				"| pwd | (secure) |", "| typed | (secure) |", "| many | (secure) |", "| plain | `'visible-value'` |",
				"// pwd: (secure default hidden)", "// wrap: (secure default hidden)", "plain: 'visible-default'",
			},
		},
		{
			name: "markdown_directory_mode", format: types.FormatMarkdown, output: "README.md", directory: true, decorators: true,
			contains: []string{"| pwd | (secure) |", "| wrap | (secure) |", "| plain | `'visible-value'` |", "// typed: (secure default hidden)"},
		},
		{
			name: "json_file_mode", format: types.FormatJSON, output: "main.docs.json",
			contains:    []string{`"secure": true`, `"value": "'visible-value'"`, `"defaultValue": "visible-default"`, "// pwd: (secure default hidden)"},
			notContains: []string{`"allowedValues"`},
		},
		{
			name: "json_directory_mode", format: types.FormatJSON, output: "main.docs.json", directory: true,
			contains: []string{`"secure": true`, `"value": "'visible-value'"`},
		},
		{
			name: "to_json_template", format: types.FormatMarkdown, output: "README.md", template: "dump.tmpl",
			contains: []string{`"secure":true`, `"value":"'visible-value'"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "derived_secure"))); err != nil {
				t.Fatalf("failed to copy the fixture: %v", err)
			}
			opts := types.Options{Sections: sections, Format: tt.format, Mode: types.ModeReplace, ShowAllDecorators: tt.decorators}
			if tt.template != "" {
				opts.Template = filepath.Join("testdata", "derived_secure", tt.template)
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
			checkContains(t, got, tt.contains, append(tt.notContains, derivedSecureSecrets...))
		})
	}
}
