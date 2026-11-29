package markdown

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	json "github.com/json-iterator/go"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// update rewrites the golden files of this package (go test ./internal/markdown -run Test_RenderJSON_golden -update).
var update = flag.Bool("update", false, "rewrite the golden files")

func strP(s string) *string { return &s }
func intP(i int) *int       { return &i }
func boolP(b bool) *bool    { return &b }

// documentFixture is a template that uses every part of the documentation model.
func documentFixture() *types.Template {
	dir := filepath.Join("project", "infra")
	return &types.Template{
		FileName: filepath.Join(dir, "main.bicep"),
		Metadata: &types.Metadata{Name: strP("storage"), Description: strP("Deploys a storage account.\nSecond line.")},
		Modules: []types.Module{
			{SymbolicName: "network", Source: "./modules/network.bicep", Condition: "deployNetwork", BatchSize: "2", Description: "Network."},
		},
		Resources: []types.Resource{
			{
				SymbolicName: "account", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", Condition: "enabled",
				RetryOn: "['Conflict'], 2", OnlyIfNotExists: true, Description: "The account.",
			},
			{SymbolicName: "vnet", Type: "Microsoft.Network/virtualNetworks", APIVersion: "2023-05-01", Existing: true, NullIfNotFound: true, BatchSize: "3"},
			{SymbolicName: "group", Type: "Microsoft.Graph/groups", APIVersion: "v1.0"},
			{SymbolicName: "custom", Type: "Custom", APIVersion: "1"},
		},
		Extensions: []types.Extension{{Alias: "graph", Provider: "MicrosoftGraph", Version: "1.0.0"}},
		Parameters: []types.Parameter{
			{Name: "count", Type: "int", DefaultValue: float64(0), MinValue: intP(0), MaxValue: intP(10)},
			{Name: "enabled", Type: "bool", DefaultValue: false},
			{
				Name: "location", Type: "string", DefaultValue: "westeurope", AllowedValues: []any{"westeurope", "northeurope"},
				MinLength: intP(3), MaxLength: intP(20), Metadata: &types.Metadata{Description: strP("The location.")},
			},
			{Name: "optional", Type: "string", Nullable: true},
			{Name: "password", Type: "securestring", Secure: true},
			{Name: "settings", Type: "object", DefaultValue: map[string]any{"b": []any{"x", float64(2)}, "a": "<tag>"}},
			{Name: "sizes", Type: "array", Items: &types.Items{Ref: strP("#/definitions/sizeT")}, DefaultValue: []any{}},
		},
		ParamFiles: []types.ParamFile{
			{
				Path: filepath.Join(dir, "env", "prod.bicepparam"),
				Values: map[string]types.ParamValue{
					"location": {Expression: "'northeurope'", InheritedFrom: filepath.Join(dir, "shared", "base.bicepparam")},
					"password": {Expression: "readEnvironmentVariable('SECRET')"},
				},
			},
			{Path: filepath.Join(dir, "dev.bicepparam"), Values: map[string]types.ParamValue{"count": {Expression: "1"}}},
		},
		UserDefinedDataTypes: []types.UserDefinedDataType{
			{
				Name: "sizeT", Type: "object", Sealed: true, Metadata: &types.Metadata{Description: strP("A size."), Export: boolP(true)},
				Properties: []types.UserDefinedDataTypeProperty{
					{Name: "name", Type: "string", MinLength: intP(1), Metadata: &types.Metadata{Description: strP("The name.")}},
					{Name: "tier", Type: "string", Nullable: true, AllowedValues: []any{"a", "b"}},
				},
			},
			{Name: "imported", Type: "string", Metadata: &types.Metadata{ImportedFrom: &types.ImportedFrom{SourceTemplate: "types.bicep"}}},
		},
		UserDefinedFunctions: []types.UserDefinedFunction{
			{
				Name: "join", Metadata: &types.Metadata{Description: strP("Joins."), Export: boolP(true)},
				Parameters: []types.Parameter{{Type: "string", Metadata: &types.Metadata{Name: strP("left")}}, {Type: "array", Items: &types.Items{Type: strP("string")}}},
				Output:     types.Output{Type: "string"},
			},
			{Name: "fromFile", Metadata: &types.Metadata{ImportedFrom: &types.ImportedFrom{SourceTemplate: "funcs.bicep"}}, Output: types.Output{Type: "int"}},
		},
		Variables: []types.Variable{{Name: "prefix", Description: "The prefix.", Exportable: true}, {Name: "suffix"}},
		Outputs: []types.Output{
			{Name: "id", Type: "string", Metadata: &types.Metadata{Description: strP("The ID.")}},
			{Name: "key", Type: "securestring", Secure: true},
			{Name: "limited", Type: "int", Nullable: true, MinValue: intP(1)},
		},
		Graph: &types.DeploymentGraph{
			Nodes: []types.GraphNode{
				{Name: "account", Type: "Microsoft.Storage/storageAccounts"},
				{Name: "network", Type: "<module>", Module: true, Source: "./modules/network.bicep"},
				{Name: "unrelated", Type: "Microsoft.Storage/storageAccounts"},
				{Name: "vnet", Type: "Microsoft.Network/virtualNetworks", Existing: true},
			},
			Edges: []types.GraphEdge{{From: "vnet", To: "network"}, {From: "account", To: "network"}, {From: "vnet", To: "network"}},
		},
		DefinitionNames: map[string]string{},
	}
}

func Test_RenderJSON_golden(t *testing.T) {
	tests := []struct {
		name   string
		golden string
		opts   types.Options
	}{
		{name: "all_sections", golden: "document.json", opts: types.Options{Sections: defaultSections}},
		{
			name: "filtered_and_untitled", golden: "document_filtered.json",
			opts: types.Options{Sections: []types.Section{types.ParametersSection, types.OutputsSection}, NoTitle: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := BuildDocument(documentFixture(), &tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			got, err := RenderJSON(doc)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", tt.golden)
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// A checkout with autocrlf converts the golden file.
			if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("JSON differs from %s (rerun with -update to accept):\n%s", path, got)
			}
		})
	}
}

func TestBuildDocument(t *testing.T) {
	tests := []struct {
		name          string
		template      *types.Template
		opts          *types.Options
		check         func(t *testing.T, doc *types.Document)
		expectedError error
	}{
		{name: "nil_template", template: nil, opts: &types.Options{}, expectedError: ErrNilTemplate},
		{name: "no_sections_only_title_and_version", template: documentFixture(), opts: &types.Options{}, check: checkOnlyTitle},
		{name: "nil_options", template: documentFixture(), opts: nil, check: checkOnlyTitle},
		{
			name:     "title_from_path_relative_to_base",
			template: &types.Template{FileName: filepath.Join("project", "infra", "main.bicep")},
			opts:     &types.Options{TitleBase: "project"},
			check:    checkTitle("infra/main.bicep"),
		},
		{
			name:     "no_title",
			template: documentFixture(),
			opts:     &types.Options{NoTitle: true, Sections: []types.Section{types.DescriptionSection}},
			check:    checkNoTitleButDescription,
		},
		{
			name:     "only_selected_sections_are_populated",
			template: documentFixture(),
			opts:     &types.Options{Sections: []types.Section{types.ModulesSection, types.VariablesSection}},
			check:    checkOnlySelectedSections,
		},
		{name: "parameter_defaults", template: documentFixture(), opts: sections(types.ParametersSection), check: checkParameterDefaults},
		{name: "dependencies_edge_nodes_sorted_deduplicated", template: documentFixture(), opts: sections(types.DependenciesSection), check: checkDependencies},
		{
			name:     "dependencies_without_edges_omitted",
			template: &types.Template{Graph: &types.DeploymentGraph{Nodes: []types.GraphNode{{Name: "a"}}}},
			opts:     sections(types.DependenciesSection),
			check:    checkNoDependencies,
		},
		{name: "resources_docs_url", template: documentFixture(), opts: sections(types.ResourcesSection), check: checkDocsURLs},
		{
			name:     "usage_snippet_and_notes",
			template: &types.Template{Parameters: []types.Parameter{{Name: "a", Type: "string"}, {Name: "when", Type: "string", DefaultValue: "[utcNow()]"}}},
			opts:     sections(types.UsageSection),
			check:    checkUsage,
		},
		{
			name:     "types_and_functions_with_sources",
			template: documentFixture(),
			opts:     sections(types.UserDefinedDataTypesSection, types.UserDefinedFunctionsSection),
			check:    checkTypesAndFunctions,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := BuildDocument(tt.template, tt.opts)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error = %v, want %v", err, tt.expectedError)
			}
			if tt.check != nil {
				tt.check(t, doc)
			}
		})
	}
}

func TestBuildDocument_invalidSection(t *testing.T) {
	if _, err := BuildDocument(documentFixture(), sections("bogus")); err == nil {
		t.Error("expected an error for an unknown section")
	}
}

// sections returns options that select the given sections.
func sections(selected ...types.Section) *types.Options {
	return &types.Options{Sections: selected}
}

func checkNoDependencies(t *testing.T, doc *types.Document) {
	t.Helper()
	if doc.Dependencies != nil {
		t.Errorf("dependencies = %+v, want none", doc.Dependencies)
	}
}

func checkOnlyTitle(t *testing.T, doc *types.Document) {
	t.Helper()
	if want := (&types.Document{SchemaVersion: 1, Title: "storage"}); !reflect.DeepEqual(doc, want) {
		t.Errorf("document = %+v, want %+v", doc, want)
	}
}

func checkTitle(want string) func(t *testing.T, doc *types.Document) {
	return func(t *testing.T, doc *types.Document) {
		t.Helper()
		if doc.Title != want {
			t.Errorf("title = %q, want %q", doc.Title, want)
		}
	}
}

func checkNoTitleButDescription(t *testing.T, doc *types.Document) {
	t.Helper()
	if doc.Title != "" || doc.Description != "Deploys a storage account.\nSecond line." {
		t.Errorf("title = %q, description = %q", doc.Title, doc.Description)
	}
}

func checkOnlySelectedSections(t *testing.T, doc *types.Document) {
	t.Helper()
	if len(doc.Modules) != 1 || len(doc.Variables) != 2 {
		t.Errorf("modules = %v, variables = %v", doc.Modules, doc.Variables)
	}
	if doc.Parameters != nil || doc.Outputs != nil || doc.Resources != nil || doc.Usage != nil || doc.Dependencies != nil {
		t.Errorf("unselected sections are populated: %+v", doc)
	}
}

func checkDependencies(t *testing.T, doc *types.Document) {
	t.Helper()
	want := &types.DocDependencies{
		Nodes: []types.DocNode{
			{Name: "account", Type: "Microsoft.Storage/storageAccounts"},
			{Name: "network", Type: "<module>", Module: true, Source: "./modules/network.bicep"},
			{Name: "vnet", Type: "Microsoft.Network/virtualNetworks", Existing: true},
		},
		Edges: []types.DocEdge{{From: "account", To: "network"}, {From: "vnet", To: "network"}},
	}
	if !reflect.DeepEqual(doc.Dependencies, want) {
		t.Errorf("dependencies = %+v, want %+v", doc.Dependencies, want)
	}
}

func checkDocsURLs(t *testing.T, doc *types.Document) {
	t.Helper()
	urls := []string{}
	for _, r := range doc.Resources {
		urls = append(urls, r.DocsURL)
	}
	want := []string{
		"https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts",
		"https://learn.microsoft.com/en-us/azure/templates/microsoft.network/virtualnetworks",
		"https://learn.microsoft.com/graph/templates/bicep/reference/groups?view=graph-bicep-1.0",
		"",
	}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("docs URLs = %q, want %q", urls, want)
	}
}

func checkUsage(t *testing.T, doc *types.Document) {
	t.Helper()
	snippet := doc.Usage.Snippet
	if !strings.HasPrefix(snippet, "module reference_name ") || strings.HasSuffix(snippet, "\n") || strings.Contains(snippet, "```") {
		t.Errorf("unexpected snippet %q", snippet)
	}
	if len(doc.Usage.Notes) != 1 || !strings.HasPrefix(doc.Usage.Notes[0], "Commented-out parameters") {
		t.Errorf("notes = %q", doc.Usage.Notes)
	}
}

func checkTypesAndFunctions(t *testing.T, doc *types.Document) {
	t.Helper()
	if got := doc.UserDefinedTypes[1].Source; got != "types.bicep" {
		t.Errorf("type source = %q", got)
	}
	if got := doc.UserDefinedFunctions[1].Source; got != "funcs.bicep" {
		t.Errorf("function source = %q", got)
	}
	sized := doc.UserDefinedTypes[0]
	if !sized.Sealed || !sized.Exportable || len(sized.Properties) != 2 {
		t.Errorf("unexpected type %+v", sized)
	}
	join := doc.UserDefinedFunctions[0]
	if !join.Exportable || join.OutputType != "string" || join.Parameters[0].Name != "left" || join.Parameters[1].Type != "string[]" {
		t.Errorf("unexpected function %+v", join)
	}
}

func checkParameterDefaults(t *testing.T, doc *types.Document) {
	t.Helper()
	byName := map[string]types.DocParameter{}
	for _, p := range doc.Parameters {
		byName[p.Name] = p
	}
	tests := []struct {
		name         string
		wantRequired bool
		wantValue    any // nil: no default value
		wantBicep    string
		wantType     string
		wantSecure   bool
		wantNullable bool
	}{
		{name: "count", wantValue: float64(0), wantBicep: "0", wantType: "int"},
		{name: "enabled", wantValue: false, wantBicep: "false", wantType: "bool"},
		{name: "optional", wantBicep: "null", wantType: "string", wantNullable: true},
		{name: "password", wantRequired: true, wantType: "string", wantSecure: true},
		{name: "sizes", wantValue: []any{}, wantBicep: "[]", wantType: "sizeT[]"},
		{name: "location", wantValue: "westeurope", wantBicep: "'westeurope'", wantType: "string"},
	}
	for _, tt := range tests {
		p := byName[tt.name]
		if p.Required != tt.wantRequired || p.Secure != tt.wantSecure || p.Nullable != tt.wantNullable || p.Type != tt.wantType || p.DefaultBicep != tt.wantBicep {
			t.Errorf("%s: got %+v", tt.name, p)
		}
		if !reflect.DeepEqual(p.DefaultValue, tt.wantValue) {
			t.Errorf("%s: default value = %#v, want %#v", tt.name, p.DefaultValue, tt.wantValue)
		}
	}

	// A default that is false or 0 must survive omitempty.
	data, err := RenderJSON(&types.Document{SchemaVersion: 1, Parameters: []types.DocParameter{byName["count"], byName["enabled"]}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(data, `"defaultValue"`) != 2 {
		t.Errorf("falsy defaults were dropped:\n%s", data)
	}
}

func Test_fillParameterFiles(t *testing.T) {
	tests := []struct {
		name  string
		files []types.ParamFile
		want  *types.DocParamFiles
	}{
		{name: "no_files", files: nil, want: nil},
		{
			name:  "columns_sorted_values_per_parameter_and_secure_masked",
			files: documentFixture().ParamFiles,
			want: &types.DocParamFiles{
				Files: []string{"dev.bicepparam", "env/prod.bicepparam"},
				Parameters: []types.DocParamFileRow{
					{Name: "count", Values: []types.DocParamFileValue{{File: "dev.bicepparam", Value: "1"}}},
					{Name: "enabled"},
					{Name: "location", Values: []types.DocParamFileValue{{File: "env/prod.bicepparam", Value: "'northeurope'", InheritedFrom: "shared/base.bicepparam"}}},
					{Name: "optional"},
					{Name: "password", Values: []types.DocParamFileValue{{File: "env/prod.bicepparam", Secure: true}}},
					{Name: "settings"},
					{Name: "sizes"},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl := documentFixture()
			tmpl.ParamFiles = tt.files
			doc, err := BuildDocument(tmpl, &types.Options{Sections: []types.Section{types.ParameterFilesSection}})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc.ParameterFiles, tt.want) {
				t.Errorf("parameter files = %+v, want %+v", doc.ParameterFiles, tt.want)
			}
		})
	}
}

func Test_RenderJSON_secureValueNeverLeaks(t *testing.T) {
	doc, err := BuildDocument(documentFixture(), &types.Options{Sections: defaultSections})
	if err != nil {
		t.Fatal(err)
	}
	out, err := RenderJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "SECRET") {
		t.Errorf("the expression of a secure parameter is in the output:\n%s", out)
	}
}

func Test_RenderJSON_format(t *testing.T) {
	doc := &types.Document{SchemaVersion: 1, Title: "a<b>&c"}
	got, err := RenderJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"schemaVersion\": 1,\n  \"title\": \"a<b>&c\"\n}\n"; got != want {
		t.Errorf("RenderJSON() = %q, want %q", got, want)
	}
	if !json.Valid([]byte(got)) {
		t.Errorf("not valid JSON: %s", got)
	}
}

func Test_documentType(t *testing.T) {
	tests := []struct {
		name  string
		typ   string
		items *types.Items
		want  string
	}{
		{name: "primitive", typ: "string", want: "string"},
		{name: "secure_string", typ: "securestring", want: "string"},
		{name: "secure_object", typ: "secureObject", want: "object"},
		{name: "reference", typ: "#/definitions/sizeT", want: "sizeT"},
		{name: "renamed_reference", typ: "#/definitions/_1.sizeT", want: "sizeT"},
		{name: "array_of_primitive", typ: "array", items: &types.Items{Type: strP("int")}, want: "int[]"},
		{name: "array_of_reference", typ: "array", items: &types.Items{Ref: strP("#/definitions/sizeT")}, want: "sizeT[]"},
		{name: "array_of_other_reference", typ: "array", items: &types.Items{Ref: strP("other")}, want: "other[]"},
		{name: "array_without_items", typ: "array", want: "array"},
		{name: "derived", typ: "resourceInput<'A/b@1'>.properties.x", want: "resourceInput<'A/b@1'>.properties.x"},
	}
	names := map[string]string{"_1.sizeT": "sizeT"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := documentType(tt.typ, tt.items, names); got != tt.want {
				t.Errorf("documentType() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSchemaVersion(t *testing.T) {
	doc, err := BuildDocument(&types.Template{}, &types.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != 1 {
		t.Errorf("schemaVersion = %d, want 1", doc.SchemaVersion)
	}
}
