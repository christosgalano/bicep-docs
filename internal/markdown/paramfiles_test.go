package markdown

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// paramFilesHeader is what every non-empty parameter files section starts with.
const paramFilesHeader = "## Parameter Files\n\n" + paramFilesIntro + "\n\n"

func Test_generateParameterFilesSection(t *testing.T) {
	dir := filepath.Join("project", "infra")
	params := []types.Parameter{
		{Name: "name", Type: "string"},
		{Name: "sku", Type: "string", DefaultValue: "Standard"},
		{Name: "password", Type: "securestring", Secure: true},
	}
	file := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }
	set := func(expr string) types.ParamValue { return types.ParamValue{Expression: expr} }

	tests := []struct {
		name       string
		parameters []types.Parameter
		files      []types.ParamFile
		want       string
	}{
		{name: "no_files", parameters: params, files: nil, want: ""},
		{
			name:       "single_file",
			parameters: params,
			files: []types.ParamFile{{
				Path:   file("dev.bicepparam"),
				Values: map[string]types.ParamValue{"name": set("'app-dev'")},
			}},
			want: paramFilesHeader +
				"| Parameter | `dev.bicepparam` |\n| --- | --- |\n" +
				"| name | `'app-dev'` |\n| sku | - |\n| password | - |\n",
		},
		{
			name:       "headers_sorted_relative_and_slash_normalized",
			parameters: params[:1],
			files: []types.ParamFile{
				{Path: file("prod", "b.bicepparam"), Values: map[string]types.ParamValue{"name": set("'b'")}},
				{Path: file("dev.bicepparam"), Values: map[string]types.ParamValue{"name": set("'dev'")}},
				{Path: file("env", "a.bicepparam"), Values: map[string]types.ParamValue{}},
			},
			want: paramFilesHeader +
				"| Parameter | `dev.bicepparam` | `env/a.bicepparam` | `prod/b.bicepparam` |\n| --- | --- | --- | --- |\n" +
				"| name | `'dev'` | - | `'b'` |\n",
		},
		{
			name:       "file_above_the_template_directory",
			parameters: params[:1],
			files: []types.ParamFile{
				{Path: filepath.Join("project", "params", "x.bicepparam"), Values: map[string]types.ParamValue{"name": set("'x'")}},
			},
			want: paramFilesHeader +
				"| Parameter | `../params/x.bicepparam` |\n| --- | --- |\n" +
				"| name | `'x'` |\n",
		},
		{
			name:       "parameters_follow_the_template_order_and_unknown_parameters_are_ignored",
			parameters: params[:2],
			files: []types.ParamFile{{
				Path:   file("a.bicepparam"),
				Values: map[string]types.ParamValue{"zzz": set("1"), "sku": set("'Premium'"), "name": set("'n'")},
			}},
			want: paramFilesHeader +
				"| Parameter | `a.bicepparam` |\n| --- | --- |\n" +
				"| name | `'n'` |\n| sku | `'Premium'` |\n",
		},
		{
			name:       "pipes_are_escaped",
			parameters: params[:1],
			files: []types.ParamFile{{
				Path:   file("a|b.bicepparam"),
				Values: map[string]types.ParamValue{"name": set("'a' || 'b'")},
			}},
			want: paramFilesHeader +
				"| Parameter | `a\\|b.bicepparam` |\n| --- | --- |\n" +
				"| name | `'a' \\|\\| 'b'` |\n",
		},
		{
			name:       "newlines_collapse_into_spaces",
			parameters: params[:1],
			files: []types.ParamFile{{
				Path:   file("a.bicepparam"),
				Values: map[string]types.ParamValue{"name": set("'''line1\r\nline2\nline3\rline4'''")},
			}},
			want: paramFilesHeader +
				"| Parameter | `a.bicepparam` |\n| --- | --- |\n" +
				"| name | `'''line1 line2 line3 line4'''` |\n",
		},
		{
			name:       "backticks_in_values_extend_the_code_span",
			parameters: params[:1],
			files: []types.ParamFile{{
				Path:   file("a.bicepparam"),
				Values: map[string]types.ParamValue{"name": set("'a`b'")},
			}},
			want: paramFilesHeader +
				"| Parameter | `a.bicepparam` |\n| --- | --- |\n" +
				"| name | ``'a`b'`` |\n",
		},
		{
			name:       "secure_values_are_masked",
			parameters: params,
			files: []types.ParamFile{
				{Path: file("dev.bicepparam"), Values: map[string]types.ParamValue{"password": set("readEnvironmentVariable('PASSWORD')")}},
				{Path: file("prod.bicepparam"), Values: map[string]types.ParamValue{
					"password": set("az.getSecret('sub', 'rg', 'kv', 'pw')"),
					"name":     set("'prod'"),
				}},
				{Path: file("test.bicepparam"), Values: map[string]types.ParamValue{}},
			},
			want: paramFilesHeader +
				"| Parameter | `dev.bicepparam` | `prod.bicepparam` | `test.bicepparam` |\n| --- | --- | --- | --- |\n" +
				"| name | - | `'prod'` | - |\n| sku | - | - | - |\n| password | (secure) | (secure) | - |\n",
		},
		{
			name:       "inherited_values_have_a_footnote_per_base_file",
			parameters: params,
			files: []types.ParamFile{
				{Path: file("env", "dev.bicepparam"), Values: map[string]types.ParamValue{
					"name": set("'dev'"),
					"sku":  {Expression: "'Basic'", InheritedFrom: file("shared", "base.bicepparam")},
				}},
				{Path: file("env", "prod.bicepparam"), Values: map[string]types.ParamValue{
					"name":     {Expression: "'x'", InheritedFrom: file("shared", "alpha.bicepparam")},
					"sku":      {Expression: "'Basic'", InheritedFrom: file("shared", "base.bicepparam")},
					"password": {Expression: "'secret'", InheritedFrom: file("shared", "base.bicepparam")},
				}},
			},
			want: paramFilesHeader +
				"| Parameter | `env/dev.bicepparam` | `env/prod.bicepparam` |\n| --- | --- | --- |\n" +
				"| name | `'dev'` | `'x'`† |\n| sku | `'Basic'`† | `'Basic'`† |\n| password | - | (secure)† |\n" +
				"\n† Inherited from `shared/alpha.bicepparam`\n" +
				"\n† Inherited from `shared/base.bicepparam`\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateParameterFilesSection(&types.Template{
				FileName:   filepath.Join(dir, "main.bicep"),
				Parameters: tt.parameters,
				ParamFiles: tt.files,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			if strings.Contains(got, "secret") || strings.Contains(got, "PASSWORD") || strings.Contains(got, "getSecret") {
				t.Errorf("secure value leaked:\n%s", got)
			}
		})
	}
}

func Test_truncateExpression(t *testing.T) {
	long := strings.Repeat("a", paramMaxRunes)
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "short", input: "'abc'", want: "'abc'"},
		{name: "exactly_the_limit", input: long, want: long},
		{name: "one_over_the_limit", input: long + "b", want: long + "…"},
		{name: "multibyte_runes_are_not_split", input: strings.Repeat("é", paramMaxRunes+5), want: strings.Repeat("é", paramMaxRunes) + "…"},
		{name: "multibyte_within_the_limit", input: strings.Repeat("日", paramMaxRunes), want: strings.Repeat("日", paramMaxRunes)},
		{name: "newlines_count_as_one_space_each", input: "a\nb", want: "a b"},
		{name: "newline_collapsed_before_truncation", input: "x\r\n" + long, want: "x " + long[:paramMaxRunes-2] + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateExpression(tt.input); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_generateParameterFilesSection_truncatesInsideTheCodeSpan(t *testing.T) {
	expr := "'" + strings.Repeat("ü", 70) + "'"
	got, err := generateParameterFilesSection(&types.Template{
		FileName:   "main.bicep",
		Parameters: []types.Parameter{{Name: "p"}},
		ParamFiles: []types.ParamFile{{Path: "a.bicepparam", Values: map[string]types.ParamValue{"p": {Expression: expr}}}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "| p | `'" + strings.Repeat("ü", paramMaxRunes-1) + "…` |\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("got %q, want suffix %q", got, want)
	}
}

func Test_codeSpan(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain", input: "abc", want: "`abc`"},
		{name: "inner_backtick", input: "a`b", want: "``a`b``"},
		{name: "inner_double_backtick", input: "a``b`c", want: "```a``b`c```"},
		{name: "leading_backtick", input: "`a", want: "`` `a ``"},
		{name: "trailing_backtick", input: "a`", want: "`` a` ``"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codeSpan(tt.input); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
