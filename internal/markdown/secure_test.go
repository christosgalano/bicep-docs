package markdown

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const (
	secretDefault = "HUNTER2-default"
	secretValue   = "HUNTER2-value"
	plainValue    = "visible-value"
)

// secureParameters are parameters whose value is or contains a secure value: the ARM type itself and the shapes that
// only reference a user-defined type (Parameter.Secure is set by the template parser for them).
func secureParameters() []types.Parameter {
	creds := map[string]any{"user": "u", "pw": secretDefault}
	return []types.Parameter{
		{Name: "plain", Type: "string", DefaultValue: "visible"},
		{Name: "direct", Type: "securestring", Secure: true, DefaultValue: secretDefault},
		{Name: "token", Type: "#/definitions/secretString", Secure: true, DefaultValue: secretDefault},
		{Name: "creds", Type: "#/definitions/creds", Secure: true, DefaultValue: creds},
		{Name: "list", Type: "array", Items: &types.Items{Ref: strP("#/definitions/secretString")}, Secure: true, DefaultValue: []any{secretDefault}},
		{Name: "nested", Type: "object", Secure: true, DefaultValue: map[string]any{"inner": creds}},
		{Name: "nullable", Type: "#/definitions/secretString", Secure: true, Nullable: true, DefaultValue: secretDefault},
		{Name: "required", Type: "#/definitions/secretString", Secure: true},
		{Name: "optional", Type: "#/definitions/secretString", Secure: true, Nullable: true},
	}
}

func Test_generateParametersSection_secureDefaultsAreHidden(t *testing.T) {
	got, err := generateParametersSection(&types.Template{Parameters: secureParameters()}, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, secretDefault) {
		t.Errorf("a secure default is in the table:\n%s", got)
	}

	cells := map[string]string{}
	for _, line := range strings.Split(got, "\n") {
		fields := strings.Split(line, " | ")
		if len(fields) > 5 {
			cells[strings.TrimPrefix(fields[0], "| ")] = fields[4]
		}
	}
	want := map[string]string{
		"plain": `"visible"`, "direct": paramSecureValue, "token": paramSecureValue, "creds": paramSecureValue, "list": paramSecureValue,
		"nested": paramSecureValue, "nullable": paramSecureValue, "required": "", "optional": nullLiteral,
	}
	for name, cell := range want {
		if cells[name] != cell {
			t.Errorf("default of %s = %q, want %q", name, cells[name], cell)
		}
	}
}

func Test_generateUsageSection_secureDefaultsAreHidden(t *testing.T) {
	tests := []struct {
		name         string
		parameters   []types.Parameter
		wantContains []string
	}{
		{
			name:         "securestring_default",
			parameters:   []types.Parameter{{Name: "pw", Type: "securestring", Secure: true, DefaultValue: secretDefault}},
			wantContains: []string{"    // pw: (secure default hidden)\n"},
		},
		{
			name:         "user_defined_secure_type_default",
			parameters:   []types.Parameter{{Name: "token", Type: "#/definitions/secretString", Secure: true, DefaultValue: secretDefault}},
			wantContains: []string{"    // token: (secure default hidden)\n"},
		},
		{
			name: "object_with_secure_property_default",
			parameters: []types.Parameter{
				{Name: "creds", Type: "#/definitions/creds", Secure: true, DefaultValue: map[string]any{"user": "u", "pw": secretDefault}},
			},
			wantContains: []string{"    // creds: (secure default hidden)\n"},
		},
		{
			name:         "required_secure_parameter_stays_required",
			parameters:   []types.Parameter{{Name: "pw", Type: "securestring", Secure: true}},
			wantContains: []string{"    // Required parameters\n    pw:\n"},
		},
		{
			name:         "secure_nullable_without_default_is_null",
			parameters:   []types.Parameter{{Name: "pw", Type: "securestring", Secure: true, Nullable: true}},
			wantContains: []string{"    pw: null\n"},
		},
		{
			name: "other_parameters_keep_their_default",
			parameters: []types.Parameter{
				{Name: "pw", Type: "securestring", Secure: true, DefaultValue: secretDefault},
				{Name: "kind", Type: "string", DefaultValue: "StorageV2"},
			},
			wantContains: []string{"    // pw: (secure default hidden)\n    kind: 'StorageV2'\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateUsageSection(&types.Template{Parameters: tt.parameters})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, secretDefault) {
				t.Errorf("a secure default is in the usage example:\n%s", got)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q:\n%s", want, got)
				}
			}
			if strings.Contains(got, "Note:") {
				t.Errorf("a hidden default must not add a note:\n%s", got)
			}
		})
	}
}

// checkDocParameter checks the secure flag and the default of a parameter of secureParameters in the document.
func checkDocParameter(t *testing.T, p *types.DocParameter) {
	t.Helper()
	wantSecure := p.Name != "plain"
	if p.Secure != wantSecure {
		t.Errorf("%s: Secure = %v, want %v", p.Name, p.Secure, wantSecure)
	}
	hidden := p.Secure && p.Name != "optional"
	if hidden && (p.DefaultValue != nil || p.DefaultBicep != "") {
		t.Errorf("%s: default = %#v / %q, want none", p.Name, p.DefaultValue, p.DefaultBicep)
	}
	if !p.Secure && (p.DefaultValue != "visible" || p.DefaultBicep != "'visible'") {
		t.Errorf("%s: default = %#v / %q, want it kept", p.Name, p.DefaultValue, p.DefaultBicep)
	}
}

func Test_BuildDocument_secureDefaultsAreHidden(t *testing.T) {
	tmpl := &types.Template{FileName: filepath.Join("infra", "main.bicep"), Parameters: secureParameters()}
	doc, err := BuildDocument(tmpl, &types.Options{Sections: []types.Section{types.UsageSection, types.ParametersSection}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := RenderJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, secretDefault) {
		t.Errorf("a secure default is in the JSON:\n%s", out)
	}

	for i := range doc.Parameters {
		checkDocParameter(t, &doc.Parameters[i])
	}
	if !strings.Contains(doc.Usage.Snippet, "// token: (secure default hidden)") {
		t.Errorf("usage snippet does not comment out the hidden default:\n%s", doc.Usage.Snippet)
	}
}

// renderParamFiles renders the parameter files of the template as Markdown and as JSON.
func renderParamFiles(t *testing.T, tmpl *types.Template) (section, out string) {
	t.Helper()
	section, err := generateParameterFilesSection(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := BuildDocument(tmpl, &types.Options{Sections: []types.Section{types.ParameterFilesSection}})
	if err != nil {
		t.Fatal(err)
	}
	out, err = RenderJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	return section, out
}

func Test_secureParameterValuesNeverLeak(t *testing.T) {
	dir := "infra"
	values := map[string]types.ParamValue{}
	for _, p := range secureParameters() {
		values[p.Name] = types.ParamValue{Expression: "'" + secretValue + "'"}
	}
	values["plain"] = types.ParamValue{Expression: "'" + plainValue + "'"}
	tmpl := &types.Template{
		FileName:   filepath.Join(dir, "main.bicep"),
		Parameters: secureParameters(),
		ParamFiles: []types.ParamFile{{Path: filepath.Join(dir, "dev.bicepparam"), Values: values}},
	}

	section, out := renderParamFiles(t, tmpl)
	for name, output := range map[string]string{"markdown": section, "json": out} {
		if strings.Contains(output, secretValue) {
			t.Errorf("%s: a secure value is in the output:\n%s", name, output)
		}
	}
	if got := strings.Count(section, paramSecureValue); got != len(values)-1 {
		t.Errorf("markdown: %d masked cells, want %d:\n%s", got, len(values)-1, section)
	}
	// The plain parameter is the only one that shows its value.
	if !strings.Contains(section, "| plain | `'"+plainValue+"'` |") {
		t.Errorf("markdown: the plain parameter lost its value:\n%s", section)
	}

	var decoded types.Document
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatal(err)
	}
	for _, row := range decoded.ParameterFiles.Parameters {
		checkParamFileRow(t, row)
	}
}

// checkParamFileRow checks that the values of a row of secureParameters are masked, except the one of "plain".
func checkParamFileRow(t *testing.T, row types.DocParamFileRow) {
	t.Helper()
	for _, v := range row.Values {
		if v.Secure != (row.Name != "plain") || (v.Secure && v.Value != "") {
			t.Errorf("json: %s: value %+v", row.Name, v)
		}
	}
}

func Test_usesDefaultOnlyFunction(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{name: "utcNow_call", value: "[utcNow()]", want: true},
		{name: "newGuid_call", value: "[newGuid()]", want: true},
		{name: "case_insensitive_call", value: "[UTCNOW('u')]", want: true},
		{name: "nested_in_arguments", value: "[concat('a-', utcNow('u'))]", want: true},
		{name: "nested_in_member_access", value: "[newGuid().x]", want: true},
		{name: "nested_in_object", value: map[string]any{"id": "[newGuid()]"}, want: true},
		{name: "nested_in_array", value: []any{"[utcNow()]"}, want: true},
		{name: "name_inside_string_literal", value: "[concat('utcNow(', 'x')]", want: false},
		{name: "newGuid_inside_string_literal", value: "[format('{0} newGuid() {1}', 'a', 'b')]", want: false},
		{name: "user_defined_function_in_namespace", value: "[__bicep.utcNow('x')]", want: false},
		{name: "other_function", value: "[uniqueString(resourceGroup().id)]", want: false},
		{name: "plain_string_is_not_an_expression", value: "utcNow()", want: false},
		{name: "escaped_bracket_is_not_an_expression", value: "[[utcNow()]", want: false},
		{name: "unparsable_expression", value: "[utcNow(]", want: false},
		{name: "not_a_string", value: 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usesDefaultOnlyFunction(tt.value); got != tt.want {
				t.Errorf("usesDefaultOnlyFunction(%#v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func Test_generateUsageSection_defaultOnlyFunctionLookalikes(t *testing.T) {
	tests := []struct {
		name       string
		value      string
		wantLine   string
		commentOut bool
	}{
		{name: "name_inside_string_literal", value: "[concat('utcNow(', 'x')]", wantLine: "    p: concat('utcNow(', 'x')\n"},
		{name: "user_defined_function", value: "[__bicep.utcNow('x')]", wantLine: "    p: utcNow('x')\n"},
		{name: "real_call", value: "[concat('a', newGuid())]", wantLine: "    // p: concat('a', newGuid())\n", commentOut: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateUsageSection(&types.Template{Parameters: []types.Parameter{{Name: "p", Type: "string", DefaultValue: tt.value}}})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, tt.wantLine) {
				t.Errorf("output missing %q:\n%s", tt.wantLine, got)
			}
			if gotNote := strings.Contains(got, usageDefaultOnlyNote); gotNote != tt.commentOut {
				t.Errorf("default-only note = %v, want %v:\n%s", gotNote, tt.commentOut, got)
			}
		})
	}
}

func Test_largeIntegersKeepTheirValue(t *testing.T) {
	const big = "9007199254740993" // 2^53 + 1, which float64 cannot represent.
	var tmpl types.Template
	input := `{"parameters": {"big": {"type": "int", "defaultValue": ` + big + `}}}`
	if err := json.Unmarshal([]byte(input), &tmpl); err != nil { // Template.UnmarshalJSON keeps integers exact.
		t.Fatal(err)
	}

	table, err := generateParametersSection(&tmpl, false)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := generateUsageSection(&tmpl)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := BuildDocument(&tmpl, &types.Options{Sections: []types.Section{types.ParametersSection}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := RenderJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	for name, output := range map[string]string{"table": table, "usage": usage, "json": out} {
		if !strings.Contains(output, big) {
			t.Errorf("%s: missing %s:\n%s", name, big, output)
		}
	}
}

func Test_secureAllowedValuesAreHidden(t *testing.T) {
	const secretAllowed = "HUNTER2-allowed"
	allowed := []any{secretAllowed, "other"}
	tests := []struct {
		name        string
		parameter   types.Parameter
		wantCell    string
		wantAllowed []any
	}{
		{name: "secure_parameter", parameter: types.Parameter{Name: "p", Type: "securestring", Secure: true, AllowedValues: allowed}, wantCell: paramSecureValue},
		{
			name:      "secure_type_through_ref",
			parameter: types.Parameter{Name: "p", Type: "#/definitions/creds", Secure: true, AllowedValues: allowed}, wantCell: paramSecureValue,
		},
		{name: "plain_parameter", parameter: types.Parameter{Name: "p", Type: "string", AllowedValues: allowed}, wantCell: "`" + secretAllowed + "`, `other`", wantAllowed: allowed},
		{name: "secure_without_allowed_values", parameter: types.Parameter{Name: "p", Type: "securestring", Secure: true}, wantCell: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl := &types.Template{Parameters: []types.Parameter{tt.parameter}}
			table, err := generateParametersSection(tmpl, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(table, secretAllowed); got != (tt.wantAllowed != nil) {
				t.Errorf("allowed value in table = %v:\n%s", got, table)
			}
			if !strings.Contains(table, "| "+tt.wantCell+" |") {
				t.Errorf("table missing allowed values cell %q:\n%s", tt.wantCell, table)
			}

			doc, err := BuildDocument(tmpl, &types.Options{Sections: []types.Section{types.ParametersSection}})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc.Parameters[0].AllowedValues, tt.wantAllowed) {
				t.Errorf("AllowedValues = %#v, want %#v", doc.Parameters[0].AllowedValues, tt.wantAllowed)
			}
			out, err := RenderJSON(doc)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out, secretAllowed); got != (tt.wantAllowed != nil) {
				t.Errorf("allowed value in JSON = %v:\n%s", got, out)
			}
		})
	}
}
