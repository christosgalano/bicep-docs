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
		{name: "double_bracket_without_closing_is_kept", value: "[[x", want: "'[[x'"},
		{name: "double_bracket_only", value: "[[", want: "'[['"},
		{name: "double_bracket_empty_pair", value: "[[]", want: "'[]'"},
		{name: "expression_format_ref_safe", value: "[format('{0}-x', parameters('p'))]", want: "format('{0}-x', p)"},
		{name: "expression_concat_safe", value: "[concat('a', 'b')]", want: "concat('a', 'b')"},
		{name: "expression_concat_empty_literal_safe", value: "[concat('', parameters('a'))]", want: "concat('', a)"},
		{name: "expression_unique_string_safe", value: "[uniqueString(resourceGroup().id)]", want: "uniqueString(resourceGroup().id)"},
		{name: "expression_denylisted_name_inside_literal_safe", value: "[format('use if(x)')]", want: "format('use if(x)')"},
		{name: "expression_similar_function_names_safe", value: "[notify(parameters('a'))]", want: "notify(a)"},
		{
			name:  "expression_if_falls_back",
			value: "[if(empty(parameters('q')), 'a', 'b')]",
			want:  `'[if(empty(parameters(\'q\')), \'a\', \'b\')]'`,
		},
		{name: "expression_not_empty_falls_back", value: "[not(empty(parameters('q')))]", want: `'[not(empty(parameters(\'q\')))]'`},
		{name: "expression_and_falls_back", value: "[and(parameters('a'), true())]", want: `'[and(parameters(\'a\'), true())]'`},
		{name: "expression_add_falls_back", value: "[add(length(parameters('q')), 1)]", want: `'[add(length(parameters(\'q\')), 1)]'`},
		{name: "expression_coalesce_falls_back", value: "[coalesce(parameters('q'), 'x')]", want: `'[coalesce(parameters(\'q\'), \'x\')]'`},
		{name: "expression_true_call_falls_back", value: "[true()]", want: `'[true()]'`},
		{name: "expression_nested_denylisted_falls_back", value: "[concat('a', string(equals(1, 2)))]", want: `'[concat(\'a\', string(equals(1, 2)))]'`},
		{name: "expression_format_escaped_quote_falls_back", value: "[format('it''s {0}', parameters('q'))]", want: `'[format(\'it\'\'s {0}\', parameters(\'q\'))]'`},
		{name: "expression_format_backslash_falls_back", value: `[format('a\b')]`, want: `'[format(\'a\\b\')]'`},
		{name: "expression_format_newline_falls_back", value: "[format('a\nb')]", want: `'[format(\'a\nb\')]'`},
		{name: "expression_format_braces_falls_back", value: "[format('{{{0}}}', 'x')]", want: `'[format(\'{{{0}}}\', \'x\')]'`},
		{name: "expression_interpolation_literal_falls_back", value: "[concat('${x}')]", want: `'[concat(\'\${x}\')]'`},
		{name: "expression_unterminated_literal_falls_back", value: "[concat('a)]", want: `'[concat(\'a)]'`},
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
		{name: "keyword_keys_are_quoted", value: map[string]any{"true": 1, "false": 2, "null": 3, "if": 4}, want: "{\n  'false': 2\n  if: 4\n  'null': 3\n  'true': 1\n}"},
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
			name:       "no_note_without_fallback",
			parameters: []types.Parameter{{Name: "a", Type: "string", DefaultValue: "x"}, {Name: "b", Type: "string", DefaultValue: "[resourceGroup().location]"}},
			wantAbsent: []string{"Note:", "square brackets"},
		},
		{
			name:         "fallback_expression_is_quoted_and_noted",
			parameters:   []types.Parameter{{Name: "a", Type: "bool", DefaultValue: "[not(empty(parameters('x')))]"}},
			wantContains: []string{"    a: '[not(empty(parameters(\\'x\\')))]'\n", usageFallbackNote},
		},
		{
			name: "fallback_nested_in_object_is_noted",
			parameters: []types.Parameter{
				{Name: "o", Type: "object", DefaultValue: map[string]any{"k": []any{"[add(1, 2)]"}}},
			},
			wantContains: []string{"        '[add(1, 2)]'\n", usageFallbackNote},
		},
		{
			name:         "note_follows_code_fence",
			parameters:   []types.Parameter{{Name: "a", Type: "int", DefaultValue: "[add(1, 2)]"}},
			wantContains: []string{"```\n\n> Note: Default values shown as '[...]' are ARM template expressions that could not be converted to Bicep syntax.\n"},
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
			if !strings.Contains(got, "```\n") {
				t.Errorf("output must contain the closing code fence, got:\n%s", got)
			}
		})
	}
}
