package markdown

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func Test_toBicepLiteral(t *testing.T) {
	tests := []struct {
		name   string
		value  any
		indent int
		want   string
	}{
		{name: "plain_string", value: "StorageV2", want: "'StorageV2'"},
		{name: "empty_string", value: "", want: "''"},
		{name: "string_with_quote", value: "it's", want: `'it\'s'`},
		{name: "string_with_comma", value: "a,b", want: "'a,b'"},
		{name: "string_with_backslash", value: `C:\temp`, want: `'C:\\temp'`},
		{name: "multiline_string", value: "line1\nline2", want: `'line1\nline2'`},
		{name: "string_with_tab_and_cr", value: "a\tb\rc", want: `'a\tb\rc'`},
		{name: "string_with_interpolation", value: "${foo}", want: `'\${foo}'`},
		{name: "string_with_dollar", value: "$5", want: "'$5'"},
		{name: "expression_resource_group_location", value: "[resourceGroup().location]", want: "resourceGroup().location"},
		{name: "expression_parameters_ref", value: "[parameters('name')]", want: "name"},
		{name: "expression_variables_ref", value: "[variables('prefix')]", want: "prefix"},
		{name: "expression_nested_refs", value: "[format('{0}-{1}', parameters('a'), variables('b'))]", want: "format('{0}-{1}', a, b)"},
		{name: "expression_bicep_function", value: "[__bicep.fn(1)]", want: "fn(1)"},
		{name: "expression_nested_bicep_function", value: "[concat(__bicep.pfx(parameters('n')), 'x')]", want: "concat(pfx(n), 'x')"},
		{name: "escaped_bracket_literal", value: "[[foo]", want: "'[foo]'"},
		{name: "bracket_without_closing", value: "[foo", want: "'[foo'"},
		{name: "int", value: 3, want: "3"},
		{name: "int64", value: int64(-7), want: "-7"},
		{name: "float64_integral", value: float64(10), want: "10"},
		{name: "float", value: 1.5, want: "1.5"},
		{name: "json_number", value: json.Number("42"), want: "42"},
		{name: "bool_true", value: true, want: "true"},
		{name: "bool_false", value: false, want: "false"},
		{name: "null", value: nil, want: "null"},
		{name: "empty_array", value: []any{}, want: "[]"},
		{name: "array", value: []any{"a", float64(1)}, want: "[\n  'a'\n  1\n]"},
		{name: "nested_array", value: []any{[]any{"a"}, []any{}}, want: "[\n  [\n    'a'\n  ]\n  []\n]"},
		{name: "empty_object", value: map[string]any{}, want: "{}"},
		{name: "object_sorted_keys", value: map[string]any{"b": true, "a": "x"}, want: "{\n  a: 'x'\n  b: true\n}"},
		{
			name:  "nested_object",
			value: map[string]any{"outer": map[string]any{"inner": []any{"v"}}},
			want:  "{\n  outer: {\n    inner: [\n      'v'\n    ]\n  }\n}",
		},
		{name: "non_identifier_key", value: map[string]any{"my-key": 1, "9lives": 2, "ok_1": 3}, want: "{\n  '9lives': 2\n  'my-key': 1\n  ok_1: 3\n}"},
		{name: "non_identifier_key_with_quote", value: map[string]any{"it's": 1}, want: "{\n  'it\\'s': 1\n}"},
		{name: "expression_in_object", value: map[string]any{"loc": "[parameters('l')]"}, want: "{\n  loc: l\n}"},
		{name: "indented_object", value: map[string]any{"a": []any{"x"}}, indent: 2, want: "{\n      a: [\n        'x'\n      ]\n    }"},
		{name: "typed_string_slice", value: []string{"x", "y"}, want: "[\n  'x'\n  'y'\n]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toBicepLiteral(tt.value, tt.indent); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_generateUsageSection(t *testing.T) {
	tests := []struct {
		name         string
		parameters   []types.Parameter
		wantContains []string
		wantAbsent   []string
	}{
		{
			name: "required_then_optional",
			parameters: []types.Parameter{
				{Name: "name", Type: "string"},
				{Name: "kind", Type: "string", DefaultValue: "StorageV2"},
			},
			wantContains: []string{
				"module reference_name 'path_to_module | container_registry_reference' = {\n  name: 'deployment_name'\n  params: {\n",
				"    // Required parameters\n    name:\n",
				"\n    // Optional parameters\n    kind: 'StorageV2'\n",
			},
		},
		{
			name:         "expression_default_is_bicep",
			parameters:   []types.Parameter{{Name: "location", Type: "string", DefaultValue: "[resourceGroup().location]"}},
			wantContains: []string{"    location: resourceGroup().location\n"},
			wantAbsent:   []string{"'[resourceGroup().location]'"},
		},
		{
			name:         "comma_in_string_preserved",
			parameters:   []types.Parameter{{Name: "list", Type: "string", DefaultValue: "a,b"}},
			wantContains: []string{"    list: 'a,b'\n"},
		},
		{
			name: "nested_defaults",
			parameters: []types.Parameter{
				{Name: "tags", Type: "object", DefaultValue: map[string]any{"env": "dev", "my-key": "v"}},
				{Name: "zones", Type: "array", DefaultValue: []any{"1", "2"}},
				{Name: "empty", Type: "object", DefaultValue: map[string]any{}},
			},
			wantContains: []string{
				"    tags: {\n      env: 'dev'\n      'my-key': 'v'\n    }\n",
				"    zones: [\n      '1'\n      '2'\n    ]\n",
				"    empty: {}\n",
			},
		},
		{
			name:         "nullable_without_default",
			parameters:   []types.Parameter{{Name: "opt", Type: "string", Nullable: true}},
			wantContains: []string{"    opt: null\n"},
		},
		{
			name:       "no_square_bracket_footnote",
			parameters: []types.Parameter{{Name: "a", Type: "string", DefaultValue: "x"}},
			wantAbsent: []string{"Note:", "square brackets"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateUsageSection(&types.Template{Parameters: tt.parameters})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q:\n%s", want, got)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(got, absent) {
					t.Errorf("output unexpectedly contains %q:\n%s", absent, got)
				}
			}
			if !strings.HasSuffix(got, "```\n") {
				t.Errorf("output must end with the code fence, got:\n%s", got)
			}
		})
	}
}
