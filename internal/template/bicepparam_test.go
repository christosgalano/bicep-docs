package template

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const bom = "\xef\xbb\xbf"

func TestScanStatements(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{name: "empty", input: "", expected: nil},
		{name: "only_comments", input: "// a\n/* b\nc */\n// d", expected: nil},
		{name: "bom_lf", input: bom + "using 'a.bicep'\nparam x = 1\n", expected: []string{"using 'a.bicep'", "param x = 1"}},
		{name: "crlf", input: "using 'a.bicep'\r\n\r\nparam x = {\r\n  a: 1\r\n  b: 'x'\r\n}\r\n", expected: []string{"using 'a.bicep'", "param x = { a: 1 b: 'x' }"}},
		{name: "bom_crlf", input: bom + "using 'a.bicep'\r\nparam x = 1", expected: []string{"using 'a.bicep'", "param x = 1"}},
		{name: "no_trailing_newline", input: "param x = 1", expected: []string{"param x = 1"}},
		{name: "line_comment_trailing", input: "param x = 1 // one\nparam y = 2// two\n", expected: []string{"param x = 1", "param y = 2"}},
		{name: "line_comment_whole_line", input: "// c\nparam x = 1\n  // d\n", expected: []string{"param x = 1"}},
		{name: "block_comment_inline", input: "param x = /* c */ 1", expected: []string{"param x = 1"}},
		{name: "block_comment_multiline", input: "param x = 1 /* a\nb\nc */\nparam y = 2", expected: []string{"param x = 1", "param y = 2"}},
		{name: "block_comment_unterminated", input: "param x = 1 /* a\nb", expected: []string{"param x = 1"}},
		{name: "comment_marker_in_string_url", input: "param x = 'http://x/y' // c", expected: []string{"param x = 'http://x/y'"}},
		{name: "block_marker_in_string", input: "param x = '/* not a comment */' /* c */", expected: []string{"param x = '/* not a comment */'"}},
		{name: "equals_in_string", input: "param x = 'a=b==c'", expected: []string{"param x = 'a=b==c'"}},
		{name: "escaped_quote", input: `param x = 'it\'s // here' // c`, expected: []string{`param x = 'it\'s // here'`}},
		{name: "escaped_backslash_before_quote", input: `param x = 'a\\' // c`, expected: []string{`param x = 'a\\'`}},
		{name: "string_whitespace_preserved", input: "param x =   'a   b\t c'   ", expected: []string{"param x = 'a   b\t c'"}},
		{name: "empty_string", input: "param x = '' // c", expected: []string{"param x = ''"}},
		{name: "interpolation", input: "param x = 'a-${name}-b' // c", expected: []string{"param x = 'a-${name}-b'"}},
		{
			name:     "interpolation_nested_quotes_and_braces",
			input:    `param x = 'it\'s ${'a}'} ${(true ? 'b}' : 'c')}' // c`,
			expected: []string{`param x = 'it\'s ${'a}'} ${(true ? 'b}' : 'c')}'`},
		},
		{
			name:     "interpolation_nested_object",
			input:    "param x = '${ {a: '}'}.a }' // c\nparam y = 1",
			expected: []string{"param x = '${ {a: '}'}.a }'", "param y = 1"},
		},
		{
			name:     "interpolation_nested_interpolated_string",
			input:    "param x = '${format('{0}-${y}', 'a')}'\nparam z = 1",
			expected: []string{"param x = '${format('{0}-${y}', 'a')}'", "param z = 1"},
		},
		{
			name:     "multiline_string",
			input:    "param x = '''\nline1 // not a comment\n  line2 'quoted' ${y}\n'''\nparam y = 1",
			expected: []string{"param x = '''\nline1 // not a comment\n  line2 'quoted' ${y}\n'''", "param y = 1"},
		},
		{name: "multiline_string_with_param_text", input: "var v = '''\nparam fake = 1\n'''\nparam y = 1", expected: []string{"var v = '''\nparam fake = 1\n'''", "param y = 1"}},
		{name: "unterminated_string_ends_at_newline", input: "param x = 'abc\nparam y = 1", expected: []string{"param x = 'abc", "param y = 1"}},
		{
			name:     "multiline_object",
			input:    "param x = {\n  a: 1\n  b: 'x'\n  c: {\n    d: [\n      1\n      2\n    ]\n  }\n}\nparam y = 2",
			expected: []string{"param x = { a: 1 b: 'x' c: { d: [ 1 2 ] } }", "param y = 2"},
		},
		{name: "multiline_array", input: "param x = [\n  'a' // first\n  'b'\n]", expected: []string{"param x = [ 'a' 'b' ]"}},
		{name: "multiline_function_call", input: "param x = readEnvironmentVariable('X',\n  'd')", expected: []string{"param x = readEnvironmentVariable('X', 'd')"}},
		{name: "brackets_in_strings_ignored", input: "param x = '{[(' \nparam y = 1", expected: []string{"param x = '{[('", "param y = 1"}},
		{name: "unbalanced_closer", input: "param x = 1)\nparam y = 2", expected: []string{"param x = 1)", "param y = 2"}},
		{name: "pragma_line", input: "#disable-next-line no-hardcoded-env-urls\nparam x = 'a'", expected: []string{"param x = 'a'"}},
		{name: "pragma_inside_object", input: "param x = {\n  #disable-next-line no-hardcoded-env-urls\n  a: 'x'\n}", expected: []string{"param x = { a: 'x' }"}},
		{
			name:     "decorator_multiline",
			input:    "@allowed([\n  'a'\n  'b'\n])\n@description('d')\nparam x = 'a'",
			expected: []string{"@allowed([ 'a' 'b' ])", "@description('d')", "param x = 'a'"},
		},
		{name: "ternary_inline", input: "param x = a ? 'b' : 'c'", expected: []string{"param x = a ? 'b' : 'c'"}},
		{name: "ternary_multiline_leading_operators", input: "param x = a\n  ? 'b'\n  : 'c'\nparam y = 1", expected: []string{"param x = a ? 'b' : 'c'", "param y = 1"}},
		{name: "ternary_multiline_with_comments", input: "param x = a // c\n  // d\n  ? 'b'\n  /* e */ : 'c'", expected: []string{"param x = a ? 'b' : 'c'"}},
		{name: "using_with_config", input: "using './m.bicep' with {\n  a: 1\n}\nparam x = 1", expected: []string{"using './m.bicep' with { a: 1 }", "param x = 1"}},
		{name: "blank_lines_between_statements", input: "\n\nparam x = 1\n\n\nparam y = 2\n\n", expected: []string{"param x = 1", "param y = 2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scanStatements(tt.input)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("statements:\n got %q\nwant %q", got, tt.expected)
			}
		})
	}
}

func TestParseParamSource(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected paramSource
	}{
		{name: "empty", input: "", expected: paramSource{params: map[string]string{}}},
		{name: "using_only", input: "using './main.bicep'", expected: paramSource{using: "./main.bicep", params: map[string]string{}}},
		{name: "using_parent_dir", input: "using '../main.bicep'\n", expected: paramSource{using: "../main.bicep", params: map[string]string{}}},
		{name: "using_none", input: "using none\nparam x = 1", expected: paramSource{params: map[string]string{"x": "1"}}},
		{name: "using_registry_colon", input: "using 'br:myregistry.azurecr.io/bicep/m:v1'", expected: paramSource{params: map[string]string{}}},
		{name: "using_registry_alias", input: "using 'br/public:avm/res/storage/storage-account:0.9.1'", expected: paramSource{params: map[string]string{}}},
		{name: "using_template_spec_colon", input: "using 'ts:sub/rg/spec:1.0'", expected: paramSource{params: map[string]string{}}},
		{name: "using_template_spec_alias", input: "using 'ts/mySpecs:spec:1.0'", expected: paramSource{params: map[string]string{}}},
		{name: "using_registry_upper_case", input: "using 'BR:reg/m:v1'", expected: paramSource{params: map[string]string{}}},
		{name: "using_with_config", input: "using './m.bicep' with {\n  extensionConfig: 'x'\n}\nparam a = 1", expected: paramSource{using: "./m.bicep", params: map[string]string{"a": "1"}}},
		{name: "using_with_comments", input: "// header\nusing './m.bicep' // target\n", expected: paramSource{using: "./m.bicep", params: map[string]string{}}},
		{name: "using_escaped_quote", input: `using './it\'s/m.bicep'`, expected: paramSource{using: "./it's/m.bicep", params: map[string]string{}}},
		{name: "using_first_wins", input: "using './a.bicep'\nusing './b.bicep'", expected: paramSource{using: "./a.bicep", params: map[string]string{}}},
		{name: "using_not_a_string", input: "using ./m.bicep", expected: paramSource{params: map[string]string{}}},
		{name: "usingx_is_not_using", input: "usingx './m.bicep'", expected: paramSource{params: map[string]string{}}},
		{name: "extends", input: "using './m.bicep'\nextends './base.bicepparam'\nparam a = 1", expected: paramSource{using: "./m.bicep", extends: "./base.bicepparam", params: map[string]string{"a": "1"}}},
		{name: "extends_with_using_none", input: "using none\nextends '../base.bicepparam'", expected: paramSource{extends: "../base.bicepparam", params: map[string]string{}}},
		{
			name:  "param_names",
			input: "param a = 1\nparam _b = 2\nparam camelCase9 = 3\nparam   spaced   =   4",
			expected: paramSource{params: map[string]string{
				"a": "1", "_b": "2", "camelCase9": "3", "spaced": "4",
			}},
		},
		{name: "param_without_assignment_ignored", input: "param a\nparam b = 1", expected: paramSource{params: map[string]string{"b": "1"}}},
		{name: "param_duplicate_last_wins", input: "param a = 1\nparam a = 2", expected: paramSource{params: map[string]string{"a": "2"}}},
		{name: "param_without_spaces_around_equals", input: "param a='x'", expected: paramSource{params: map[string]string{"a": "'x'"}}},
		{name: "param_equals_in_value", input: "param a = 'x=y' == 'x=y'", expected: paramSource{params: map[string]string{"a": "'x=y' == 'x=y'"}}},
		{name: "param_comment_in_string", input: "param a = 'http://x' // c", expected: paramSource{params: map[string]string{"a": "'http://x'"}}},
		{
			name:     "expr_read_environment_variable",
			input:    "param a = readEnvironmentVariable('X', 'd')",
			expected: paramSource{params: map[string]string{"a": "readEnvironmentVariable('X', 'd')"}},
		},
		{
			name:     "expr_get_secret",
			input:    "param a = az.getSecret('sub', 'rg',\n  'kv', 'name')",
			expected: paramSource{params: map[string]string{"a": "az.getSecret('sub', 'rg', 'kv', 'name')"}},
		},
		{name: "expr_external_input", input: "param a = externalInput('sys.cli', 'x')", expected: paramSource{params: map[string]string{"a": "externalInput('sys.cli', 'x')"}}},
		{
			name:     "expr_ternary_multiline",
			input:    "param a = readEnvironmentVariable('E', 'dev') == 'prod'\n  ? 'big'\n  : 'small'",
			expected: paramSource{params: map[string]string{"a": "readEnvironmentVariable('E', 'dev') == 'prod' ? 'big' : 'small'"}},
		},
		{name: "expr_multiline_object", input: "param a = {\n  x: 1\n  y: 'z'\n}", expected: paramSource{params: map[string]string{"a": "{ x: 1 y: 'z' }"}}},
		{name: "expr_multiline_string", input: "param a = '''\nx\n  y'''\nparam b = 1", expected: paramSource{params: map[string]string{"a": "'''\nx\n  y'''", "b": "1"}}},
		{name: "expr_interpolation", input: "param a = 'x-${y}-${'z'}'", expected: paramSource{params: map[string]string{"a": "'x-${y}-${'z'}'"}}},
		{name: "expr_empty_object_and_array", input: "param a = {}\nparam b = []", expected: paramSource{params: map[string]string{"a": "{}", "b": "[]"}}},
		{
			name: "other_statements_skipped",
			input: "import 'kv.bicep' as kv\n" +
				"var v = {\n  param p = 1\n}\n" +
				"type t = {\n  a: string\n}\n" +
				"func f(a string) string => a\n" +
				"@description('d')\n" +
				"#disable-next-line no-unused-params\n" +
				"param a = 1\n" +
				"@allowed([\n  'x'\n])\n" +
				"param b = 'x'\n",
			expected: paramSource{params: map[string]string{"a": "1", "b": "'x'"}},
		},
		{
			name:     "bom_crlf_full_file",
			input:    bom + "using './m.bicep'\r\n\r\n// c\r\nparam a = {\r\n  x: 1\r\n}\r\n",
			expected: paramSource{using: "./m.bicep", params: map[string]string{"a": "{ x: 1 }"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseParamSource(tt.input)
			if !reflect.DeepEqual(*got, tt.expected) {
				t.Errorf("source:\n got %#v\nwant %#v", *got, tt.expected)
			}
		})
	}
}

func TestUnquote(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		expected   string
		expectedOK bool
	}{
		{name: "plain", input: "'a.bicep'", expected: "a.bicep", expectedOK: true},
		{name: "trailing_text_ignored", input: "'a.bicep' with { }", expected: "a.bicep", expectedOK: true},
		{name: "escaped_quote", input: `'it\'s'`, expected: "it's", expectedOK: true},
		{name: "escaped_backslash", input: `'a\\b'`, expected: `a\b`, expectedOK: true},
		{name: "other_escape_kept", input: `'a\nb'`, expected: `a\nb`, expectedOK: true},
		{name: "empty_string", input: "''", expected: "", expectedOK: true},
		{name: "unterminated", input: "'abc", expected: "", expectedOK: false},
		{name: "not_a_string", input: "none", expected: "", expectedOK: false},
		{name: "multiline_string", input: "'''a'''", expected: "", expectedOK: false},
		{name: "empty_input", input: "", expected: "", expectedOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := unquote(tt.input)
			if got != tt.expected || ok != tt.expectedOK {
				t.Errorf("got (%q, %v), want (%q, %v)", got, ok, tt.expected, tt.expectedOK)
			}
		})
	}
}

func TestResolveRelative(t *testing.T) {
	abs, err := filepath.Abs(filepath.Join("some", "dir"))
	if err != nil {
		t.Fatal(err)
	}
	from := filepath.Join("a", "env", "dev.bicepparam")
	tests := []struct {
		name     string
		ref      string
		expected string
	}{
		{name: "sibling", ref: "main.bicep", expected: filepath.Join("a", "env", "main.bicep")},
		{name: "dot_slash", ref: "./main.bicep", expected: filepath.Join("a", "env", "main.bicep")},
		{name: "parent", ref: "../main.bicep", expected: filepath.Join("a", "main.bicep")},
		{name: "subdirectory", ref: "x/y.bicep", expected: filepath.Join("a", "env", "x", "y.bicep")},
		{name: "absolute", ref: filepath.ToSlash(abs), expected: abs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveRelative(from, tt.ref); got != tt.expected {
				t.Errorf("got %q, want %q", got, tt.expected)
			}
		})
	}
}

// writeFiles creates files (keyed by slash-separated relative path) below dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindParamFiles_Fixtures(t *testing.T) {
	root := filepath.Join("testdata", "bicepparam")
	base := filepath.Join(root, "shared", "base.bicepparam")

	devValues := map[string]types.ParamValue{
		"name":          {Expression: "'app-dev'"},
		"instanceCount": {Expression: "1"},
		"adminPassword": {Expression: "readEnvironmentVariable('ADMIN_PASSWORD', 'dev-only-password')"},
		"allowedRanges": {Expression: "[ '10.0.0.0/24' '10.0.1.0/24' ]"},
	}
	prodValues := map[string]types.ParamValue{
		"name":          {Expression: "'app-prod'"},
		"sku":           {Expression: "'Premium'"},
		"instanceCount": {Expression: "readEnvironmentVariable('INSTANCE_COUNT', '3') == '3' ? 3 : 5"},
		"adminPassword": {Expression: "az.getSecret('00000000-0000-0000-0000-000000000000', 'rg-prod', 'kv-prod', 'admin-password')"},
		"tags":          {Expression: "{ owner: 'platform-team' environment: 'prod' }"},
		"location":      {Expression: "'westeurope'", InheritedFrom: base},
	}

	tests := []struct {
		name     string
		template string
		root     string
		expected []types.ParamFile
	}{
		{
			name:     "main_template_from_fixture_root",
			template: filepath.Join(root, "main.bicep"),
			root:     root,
			expected: []types.ParamFile{
				{Path: filepath.Join(root, "env", "dev.bicepparam"), Values: devValues},
				{Path: filepath.Join(root, "env", "prod.bicepparam"), Values: prodValues},
			},
		},
		{
			name:     "main_template_from_parent_root",
			template: filepath.Join(root, "main.bicep"),
			root:     "testdata",
			expected: []types.ParamFile{
				{Path: filepath.Join(root, "env", "dev.bicepparam"), Values: devValues},
				{Path: filepath.Join(root, "env", "prod.bicepparam"), Values: prodValues},
			},
		},
		{
			name:     "other_template_only_gets_its_param_file",
			template: filepath.Join(root, "other", "other.bicep"),
			root:     root,
			expected: []types.ParamFile{
				{Path: filepath.Join(root, "other", "other.bicepparam"), Values: map[string]types.ParamValue{"otherName": {Expression: "'other'"}}},
			},
		},
		{
			name:     "template_without_param_files",
			template: filepath.Join(root, "shared", "unrelated.bicep"),
			root:     root,
			expected: nil,
		},
		{
			name:     "template_path_not_normalized",
			template: filepath.Join(root, "env", "..", ".", "other", "other.bicep"),
			root:     filepath.Join(root, "other"),
			expected: []types.ParamFile{
				{Path: filepath.Join(root, "other", "other.bicepparam"), Values: map[string]types.ParamValue{"otherName": {Expression: "'other'"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindParamFiles(tt.template, tt.root)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("param files:\n got %#v\nwant %#v", got, tt.expected)
			}
		})
	}
}

func TestFindParamFiles_Discovery(t *testing.T) {
	const main = "param a string\n"
	tests := []struct {
		name     string
		files    map[string]string
		template string   // relative to the temp dir
		root     string   // relative to the temp dir
		expected []string // relative to the temp dir
	}{
		{
			name: "nested_directories_sorted",
			files: map[string]string{
				"main.bicep":               main,
				"z/main.bicepparam":        "using '../main.bicep'",
				"a/b/c/deep.bicepparam":    "using '../../../main.bicep'",
				"a/first.bicepparam":       "using '../main.bicep'",
				"m.bicepparam":             "using './main.bicep'",
				"a/b/second.bicepparam":    "using '../../main.bicep'",
				"a/b/ignored.txt":          "using '../../main.bicep'",
				"a/b/notparams.bicepparam": "// no using here",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"a/b/c/deep.bicepparam", "a/b/second.bicepparam", "a/first.bicepparam", "m.bicepparam", "z/main.bicepparam"},
		},
		{
			name: "hidden_directories_skipped",
			files: map[string]string{
				"main.bicep":                  "param a string",
				"visible/x.bicepparam":        "using '../main.bicep'",
				".git/x.bicepparam":           "using '../main.bicep'",
				"visible/.cache/y.bicepparam": "using '../../main.bicep'",
				".hidden/deep/z.bicepparam":   "using '../../main.bicep'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"visible/x.bicepparam"},
		},
		{
			name: "hidden_root_is_still_walked",
			files: map[string]string{
				".root/main.bicep":   "param a string",
				".root/x.bicepparam": "using './main.bicep'",
			},
			template: ".root/main.bicep",
			root:     ".root",
			expected: []string{".root/x.bicepparam"},
		},
		{
			name: "other_templates_excluded",
			files: map[string]string{
				"main.bicep":       main,
				"other.bicep":      main,
				"a.bicepparam":     "using './main.bicep'",
				"b.bicepparam":     "using './other.bicep'",
				"sub/c.bicepparam": "using '../other.bicep'",
				"sub/main.bicep":   main,
				"sub/d.bicepparam": "using './main.bicep'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"a.bicepparam"},
		},
		{
			name: "non_local_and_none_targets_ignored",
			files: map[string]string{
				"main.bicep":      main,
				"none.bicepparam": "using none",
				"br.bicepparam":   "using 'br:reg.azurecr.io/main:v1'",
				"bra.bicepparam":  "using 'br/public:main:v1'",
				"ts.bicepparam":   "using 'ts:sub/rg/main:1'",
				"tsa.bicepparam":  "using 'ts/specs:main:1'",
				"ok.bicepparam":   "using './main.bicep'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"ok.bicepparam"},
		},
		{
			name: "using_with_config_and_comments_matches",
			files: map[string]string{
				"main.bicep":   main,
				"a.bicepparam": bom + "// c\r\n/* d */\r\nusing './main.bicep' with {\r\n  a: 1\r\n}\r\n",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"a.bicepparam"},
		},
		{
			name: "only_param_file_extension",
			files: map[string]string{
				"main.bicep":       main,
				"a.bicepparam.bak": "using './main.bicep'",
				"b.bicep":          "using './main.bicep'",
				"c.bicepparam":     "using './main.bicep'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"c.bicepparam"},
		},
		{
			name: "base_without_using_not_reported",
			files: map[string]string{
				"main.bicep":      main,
				"base.bicepparam": "using none\nparam a = 1",
				"x.bicepparam":    "using './main.bicep'\nextends './base.bicepparam'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"x.bicepparam"},
		},
		{
			name: "base_with_own_using_reported",
			files: map[string]string{
				"main.bicep":      main,
				"base.bicepparam": "using './main.bicep'\nparam a = 1",
				"x.bicepparam":    "using './main.bicep'\nextends './base.bicepparam'",
			},
			template: "main.bicep",
			root:     ".",
			expected: []string{"base.bicepparam", "x.bicepparam"},
		},
		{
			name:     "no_param_files",
			files:    map[string]string{"main.bicep": main},
			template: "main.bicep",
			root:     ".",
			expected: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)

			got, err := FindParamFiles(filepath.Join(dir, filepath.FromSlash(tt.template)), filepath.Join(dir, filepath.FromSlash(tt.root)))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var gotPaths []string
			for _, pf := range got {
				rel, rerr := filepath.Rel(dir, pf.Path)
				if rerr != nil {
					t.Fatal(rerr)
				}
				gotPaths = append(gotPaths, filepath.ToSlash(rel))
			}
			if !reflect.DeepEqual(gotPaths, tt.expected) {
				t.Errorf("paths:\n got %q\nwant %q", gotPaths, tt.expected)
			}
		})
	}
}

func TestFindParamFiles_CaseSensitivity(t *testing.T) {
	tests := []struct {
		name          string
		windowsOnly   bool // case-insensitive match is only expected on Windows
		targetInParam string
	}{
		{name: "different_case_target", windowsOnly: true, targetInParam: "./MAIN.BICEP"},
		{name: "same_case_target", windowsOnly: false, targetInParam: "./main.bicep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"main.bicep":   "param a string",
				"x.bicepparam": "using '" + tt.targetInParam + "'",
			})
			got, err := FindParamFiles(filepath.Join(dir, "main.bicep"), dir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := 1
			if tt.windowsOnly && runtime.GOOS != windowsOS {
				want = 0
			}
			if len(got) != want {
				t.Errorf("matches: got %d, want %d (GOOS=%s)", len(got), want, runtime.GOOS)
			}
		})
	}
}

func TestFindParamFiles_CaseInsensitiveWindows(t *testing.T) {
	if runtime.GOOS != windowsOS {
		t.Skip("case-insensitive path comparison only applies on Windows")
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"Main.bicep":   "param a string",
		"x.bicepparam": "using './MAIN.bicep'",
	})
	got, err := FindParamFiles(filepath.Join(dir, "main.BICEP"), dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("matches: got %d, want 1", len(got))
	}
}

func TestFindParamFiles_Extends(t *testing.T) {
	const main = "param a string\n"
	tests := []struct {
		name     string
		files    map[string]string
		param    string // param file (relative) whose values are checked
		expected map[string]types.ParamValue
	}{
		{
			name: "override_and_inherit",
			files: map[string]string{
				"main.bicep":      main,
				"base.bicepparam": "using none\nparam a = 'base-a'\nparam b = 'base-b'",
				"x.bicepparam":    "using './main.bicep'\nextends './base.bicepparam'\nparam a = 'own-a'\nparam c = 'own-c'",
			},
			param: "x.bicepparam",
			expected: map[string]types.ParamValue{
				"a": {Expression: "'own-a'"},
				"b": {Expression: "'base-b'", InheritedFrom: "base.bicepparam"},
				"c": {Expression: "'own-c'"},
			},
		},
		{
			name: "base_in_other_directory",
			files: map[string]string{
				"main.bicep":             main,
				"shared/base.bicepparam": "using none\nparam a = {\n  x: 1\n}",
				"env/x.bicepparam":       "using '../main.bicep'\nextends '../shared/base.bicepparam'",
			},
			param: "env/x.bicepparam",
			expected: map[string]types.ParamValue{
				"a": {Expression: "{ x: 1 }", InheritedFrom: "shared/base.bicepparam"},
			},
		},
		{
			name: "chain_of_two",
			files: map[string]string{
				"main.bicep":   main,
				"c.bicepparam": "using none\nparam a = 'c-a'\nparam b = 'c-b'\nparam d = 'c-d'",
				"b.bicepparam": "using none\nextends './c.bicepparam'\nparam b = 'b-b'\nparam e = 'b-e'",
				"x.bicepparam": "using './main.bicep'\nextends './b.bicepparam'\nparam d = 'x-d'",
			},
			param: "x.bicepparam",
			expected: map[string]types.ParamValue{
				"a": {Expression: "'c-a'", InheritedFrom: "c.bicepparam"},
				"b": {Expression: "'b-b'", InheritedFrom: "b.bicepparam"},
				"d": {Expression: "'x-d'"},
				"e": {Expression: "'b-e'", InheritedFrom: "b.bicepparam"},
			},
		},
		{
			name: "diamond_free_chain_with_comments_and_crlf",
			files: map[string]string{
				"main.bicep":      main,
				"base.bicepparam": bom + "using none\r\n// c\r\nparam a = [\r\n  1\r\n  2\r\n]\r\n",
				"x.bicepparam":    "using './main.bicep'\r\nextends './base.bicepparam' // base\r\n",
			},
			param: "x.bicepparam",
			expected: map[string]types.ParamValue{
				"a": {Expression: "[ 1 2 ]", InheritedFrom: "base.bicepparam"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)

			got, err := FindParamFiles(filepath.Join(dir, "main.bicep"), dir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := make(map[string]types.ParamValue, len(tt.expected))
			for k, v := range tt.expected {
				if v.InheritedFrom != "" {
					v.InheritedFrom = filepath.Join(dir, filepath.FromSlash(v.InheritedFrom))
				}
				want[k] = v
			}
			wantPath := filepath.Join(dir, filepath.FromSlash(tt.param))
			for _, pf := range got {
				if pf.Path != wantPath {
					continue
				}
				if !reflect.DeepEqual(pf.Values, want) {
					t.Errorf("values:\n got %#v\nwant %#v", pf.Values, want)
				}
				return
			}
			t.Errorf("param file %q not found in %v", wantPath, got)
		})
	}
}

func TestFindParamFiles_Errors(t *testing.T) {
	const main = "param a string\n"
	tests := []struct {
		name          string
		files         map[string]string
		root          string // relative to the temp dir
		expectedError error
	}{
		{
			name: "cycle_two_files",
			files: map[string]string{
				"main.bicep":   main,
				"a.bicepparam": "using './main.bicep'\nextends './b.bicepparam'",
				"b.bicepparam": "using none\nextends './a.bicepparam'",
			},
			root:          ".",
			expectedError: ErrParamFileCycle,
		},
		{
			name: "cycle_three_files",
			files: map[string]string{
				"main.bicep":   main,
				"a.bicepparam": "using './main.bicep'\nextends './b.bicepparam'",
				"b.bicepparam": "using none\nextends './c.bicepparam'",
				"c.bicepparam": "using none\nextends './b.bicepparam'",
			},
			root:          ".",
			expectedError: ErrParamFileCycle,
		},
		{
			name: "cycle_self",
			files: map[string]string{
				"main.bicep":   main,
				"a.bicepparam": "using './main.bicep'\nextends './a.bicepparam'",
			},
			root:          ".",
			expectedError: ErrParamFileCycle,
		},
		{
			name: "cycle_with_different_spelling_of_same_path",
			files: map[string]string{
				"main.bicep":     main,
				"d/a.bicepparam": "using '../main.bicep'\nextends '../d/b.bicepparam'",
				"d/b.bicepparam": "using none\nextends './../d/a.bicepparam'",
			},
			root:          ".",
			expectedError: ErrParamFileCycle,
		},
		{
			name: "missing_base",
			files: map[string]string{
				"main.bicep":   main,
				"a.bicepparam": "using './main.bicep'\nextends './missing.bicepparam'",
			},
			root:          ".",
			expectedError: fs.ErrNotExist,
		},
		{
			name:          "missing_root",
			files:         map[string]string{"main.bicep": main},
			root:          "does-not-exist",
			expectedError: fs.ErrNotExist,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)

			_, err := FindParamFiles(filepath.Join(dir, "main.bicep"), filepath.Join(dir, tt.root))
			if !errors.Is(err, tt.expectedError) {
				t.Errorf("error: got %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func TestFindParamFiles_UnreadableFile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"main.bicep": "param a string"})
	if err := os.Symlink(filepath.Join(dir, "does-not-exist"), filepath.Join(dir, "broken.bicepparam")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	_, err := FindParamFiles(filepath.Join(dir, "main.bicep"), dir)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error: got %v, want %v", err, fs.ErrNotExist)
	}
}

func TestFindParamFiles_CycleInUnrelatedFileIgnored(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.bicep":    "param a string",
		"other.bicep":   "param a string",
		"a.bicepparam":  "using './other.bicep'\nextends './b.bicepparam'",
		"b.bicepparam":  "using none\nextends './a.bicepparam'",
		"ok.bicepparam": "using './main.bicep'",
	})

	got, err := FindParamFiles(filepath.Join(dir, "main.bicep"), dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Path != filepath.Join(dir, "ok.bicepparam") {
		t.Errorf("unexpected result: %#v", got)
	}
}
