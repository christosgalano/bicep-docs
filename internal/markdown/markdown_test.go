package markdown

import (
	"reflect"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const storageLink = "[Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts)"

func Test_generateResourcesSection(t *testing.T) {
	tests := []struct {
		name         string
		resources    []types.Resource
		wantHeader   string
		wantRows     []string
		wantNoHeader []string
	}{
		{
			name:       "no_existing_columns_omitted",
			resources:  []types.Resource{{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."}},
			wantHeader: "| Symbolic Name | Type | Description |",
			wantRows:   []string{"| plain | " + storageLink + " | Plain. |"},
			wantNoHeader: []string{
				"Existing", "Null If Not Found",
			},
		},
		{
			name: "existing_column_shown",
			resources: []types.Resource{
				{SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Existing: true, Description: "Existing."},
				{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Type | Existing | Description |",
			wantRows: []string{
				"| ex | " + storageLink + " | Yes | Existing. |",
				"| plain | " + storageLink + " |  | Plain. |",
			},
			wantNoHeader: []string{"Null If Not Found"},
		},
		{
			name: "null_if_not_found_column_shown",
			resources: []types.Resource{
				{SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Existing: true, NullIfNotFound: true, Description: "Nullable."},
				{SymbolicName: "ex2", Type: "Microsoft.Storage/storageAccounts", Existing: true, Description: "Strict."},
			},
			wantHeader: "| Symbolic Name | Type | Existing | Null If Not Found | Description |",
			wantRows: []string{
				"| ex | " + storageLink + " | Yes | Yes | Nullable. |",
				"| ex2 | " + storageLink + " | Yes |  | Strict. |",
			},
		},
		{
			name: "existing_and_conditional_and_decorators_order",
			resources: []types.Resource{
				{
					SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Condition: "deploy", RetryOn: "['Conflict'], 2",
					OnlyIfNotExists: true, Existing: true, NullIfNotFound: true, Description: "All.",
				},
			},
			wantHeader: "| Symbolic Name | Type | Condition | Retry On | Only If Not Exists | Existing | Null If Not Found | Description |",
			wantRows:   []string{"| ex | " + storageLink + " | `deploy` | `['Conflict'], 2` | Yes | Yes | Yes | All. |"},
		},
		{
			name: "api_version_column_after_type",
			resources: []types.Resource{
				{SymbolicName: "sa", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", Description: "Storage."},
				{SymbolicName: "grp", Type: "Microsoft.Graph/groups", APIVersion: "v1.0", Description: "Group."},
				{SymbolicName: "noversion", Type: "Microsoft.Web/serverfarms", Description: "No version."},
			},
			wantHeader: "| Symbolic Name | Type | API Version | Description |",
			wantRows: []string{
				"| sa | " + storageLink + " | 2023-05-01 | Storage. |",
				"| grp | [Microsoft.Graph/groups](https://learn.microsoft.com/graph/templates/bicep/reference/groups?view=graph-bicep-1.0) | v1.0 | Group. |",
				"| noversion | [Microsoft.Web/serverfarms](https://learn.microsoft.com/en-us/azure/templates/microsoft.web/serverfarms) |  | No version. |",
			},
			wantNoHeader: []string{"Batch Size"},
		},
		{
			name: "batch_size_column_shown",
			resources: []types.Resource{
				{SymbolicName: "loop", Type: "Microsoft.Storage/storageAccounts", BatchSize: "2", Description: "Loop."},
				{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Type | Batch Size | Description |",
			wantRows: []string{
				"| loop | " + storageLink + " | 2 | Loop. |",
				"| plain | " + storageLink + " |  | Plain. |",
			},
			wantNoHeader: []string{"API Version"},
		},
		{
			name: "all_columns_order",
			resources: []types.Resource{
				{
					SymbolicName: "all", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", Condition: "deploy", RetryOn: "['Conflict'], 2",
					OnlyIfNotExists: true, Existing: true, NullIfNotFound: true, BatchSize: "3", Description: "All.",
				},
			},
			wantHeader: "| Symbolic Name | Type | API Version | Condition | Retry On | Only If Not Exists | Existing | Null If Not Found | Batch Size | Description |",
			wantRows:   []string{"| all | " + storageLink + " | 2023-05-01 | `deploy` | `['Conflict'], 2` | Yes | Yes | Yes | 3 | All. |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateResourcesSection(&types.Template{Resources: tt.resources})
			if err != nil {
				t.Fatalf("generateResourcesSection() error = %v", err)
			}
			if !strings.Contains(got, tt.wantHeader+"\n") {
				t.Errorf("header %q not found in:\n%s", tt.wantHeader, got)
			}
			for _, row := range tt.wantRows {
				if !strings.Contains(got, row+"\n") {
					t.Errorf("row %q not found in:\n%s", row, got)
				}
			}
			for _, header := range tt.wantNoHeader {
				if strings.Contains(got, header) {
					t.Errorf("unexpected column %q in:\n%s", header, got)
				}
			}
		})
	}
}

func Test_resourceRow(t *testing.T) {
	resource := &types.Resource{
		SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", BatchSize: "4", Existing: true, NullIfNotFound: true, Description: "Desc.",
	}
	tests := []struct {
		name string
		cols resourceColumns
		want []string
	}{
		{name: "no_optional_columns", cols: resourceColumns{}, want: []string{"ex", storageLink, "Desc."}},
		{name: "existing_only", cols: resourceColumns{existing: true}, want: []string{"ex", storageLink, "Yes", "Desc."}},
		{name: "null_if_not_found_only", cols: resourceColumns{nullIfNotFound: true}, want: []string{"ex", storageLink, "Yes", "Desc."}},
		{name: "both", cols: resourceColumns{existing: true, nullIfNotFound: true}, want: []string{"ex", storageLink, "Yes", "Yes", "Desc."}},
		{name: "api_version_only", cols: resourceColumns{apiVersion: true}, want: []string{"ex", storageLink, "2023-05-01", "Desc."}},
		{name: "batch_size_only", cols: resourceColumns{batchSize: true}, want: []string{"ex", storageLink, "4", "Desc."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resourceRow(resource, tt.cols); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resourceRow() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_generateModulesSection(t *testing.T) {
	tests := []struct {
		name         string
		modules      []types.Module
		wantHeader   string
		wantRows     []string
		wantNoHeader []string
	}{
		{
			name:         "batch_size_column_omitted",
			modules:      []types.Module{{SymbolicName: "plain", Source: "./plain.bicep", Description: "Plain."}},
			wantHeader:   "| Symbolic Name | Source | Description |",
			wantRows:     []string{"| plain | ./plain.bicep | Plain. |"},
			wantNoHeader: []string{"Batch Size"},
		},
		{
			name: "batch_size_column_shown",
			modules: []types.Module{
				{SymbolicName: "loop", Source: "./loop.bicep", BatchSize: "2", Description: "Loop."},
				{SymbolicName: "plain", Source: "./plain.bicep", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Source | Batch Size | Description |",
			wantRows: []string{
				"| loop | ./loop.bicep | 2 | Loop. |",
				"| plain | ./plain.bicep |  | Plain. |",
			},
		},
		{
			name: "condition_and_batch_size_order",
			modules: []types.Module{
				{SymbolicName: "loop", Source: "./loop.bicep", Condition: "deploy", BatchSize: "2", Description: "Loop."},
			},
			wantHeader: "| Symbolic Name | Source | Condition | Batch Size | Description |",
			wantRows:   []string{"| loop | ./loop.bicep | `deploy` | 2 | Loop. |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateModulesSection(&types.Template{Modules: tt.modules})
			if err != nil {
				t.Fatalf("generateModulesSection() error = %v", err)
			}
			if !strings.Contains(got, tt.wantHeader+"\n") {
				t.Errorf("header %q not found in:\n%s", tt.wantHeader, got)
			}
			for _, row := range tt.wantRows {
				if !strings.Contains(got, row+"\n") {
					t.Errorf("row %q not found in:\n%s", row, got)
				}
			}
			for _, header := range tt.wantNoHeader {
				if strings.Contains(got, header) {
					t.Errorf("unexpected column %q in:\n%s", header, got)
				}
			}
		})
	}
}

func importedMetadata(description, source string) *types.Metadata {
	return &types.Metadata{Description: &description, ImportedFrom: &types.ImportedFrom{SourceTemplate: source}}
}

func localMetadata(description string) *types.Metadata {
	return &types.Metadata{Description: &description}
}

func Test_generateUserDefinedDataTypesSection_source(t *testing.T) {
	tests := []struct {
		name              string
		dataTypes         []types.UserDefinedDataType
		showAllDecorators bool
		wantHeader        string
		wantRows          []string
		wantNoHeader      []string
	}{
		{
			name:         "no_imported_source_column_omitted",
			dataTypes:    []types.UserDefinedDataType{{Name: "localT", Type: "string", Metadata: localMetadata("Local.")}},
			wantHeader:   "| Name | Type | Description | Properties |",
			wantRows:     []string{"| localT | string | Local. |  |"},
			wantNoHeader: []string{"Source"},
		},
		{
			name: "imported_source_column_shown",
			dataTypes: []types.UserDefinedDataType{
				{Name: "localT", Type: "string", Metadata: localMetadata("Local.")},
				{Name: "tagsT", Type: "object", Metadata: importedMetadata("Shared tags.", "types.bicep")},
			},
			wantHeader: "| Name | Type | Description | Source | Properties |",
			wantRows: []string{
				"| localT | string | Local. |  |  |",
				"| tagsT | object | Shared tags. | `types.bicep` |  |",
			},
		},
		{
			name: "imported_source_column_with_all_decorators",
			dataTypes: []types.UserDefinedDataType{
				{Name: "tagsT", Type: "object", Metadata: importedMetadata("Shared tags.", "types.bicep")},
			},
			showAllDecorators: true,
			wantHeader:        "| Name | Type | Description | Source | Sealed | Exportable | Properties | Min Length | Max Length | Min Value | Max Value |",
			wantRows:          []string{"| tagsT | object | Shared tags. | `types.bicep` |  |  |  |  |  |  |  |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateUserDefinedDataTypesSection(&types.Template{UserDefinedDataTypes: tt.dataTypes}, tt.showAllDecorators)
			if err != nil {
				t.Fatalf("generateUserDefinedDataTypesSection() error = %v", err)
			}
			assertTable(t, got, tt.wantHeader, tt.wantRows, tt.wantNoHeader)
		})
	}
}

func Test_generateUserDefinedFunctionsSection_source(t *testing.T) {
	output := types.Output{Type: "string"}
	tests := []struct {
		name              string
		functions         []types.UserDefinedFunction
		showAllDecorators bool
		wantHeader        string
		wantRows          []string
		wantNoHeader      []string
	}{
		{
			name:         "no_imported_source_column_omitted",
			functions:    []types.UserDefinedFunction{{Name: "localFn", Output: output, Metadata: localMetadata("Local.")}},
			wantHeader:   "| Name | Description | Output Type |",
			wantRows:     []string{"| localFn | Local. | string |"},
			wantNoHeader: []string{"Source"},
		},
		{
			name: "imported_source_column_shown",
			functions: []types.UserDefinedFunction{
				{Name: "localFn", Output: output, Metadata: localMetadata("Local.")},
				{Name: "prefixName", Output: output, Metadata: importedMetadata("Prefixes.", "../shared/funcs.bicep")},
			},
			wantHeader: "| Name | Description | Source | Output Type |",
			wantRows: []string{
				"| localFn | Local. |  | string |",
				"| prefixName | Prefixes. | `../shared/funcs.bicep` | string |",
			},
		},
		{
			name: "imported_source_column_with_all_decorators",
			functions: []types.UserDefinedFunction{
				{Name: "prefixName", Output: output, Metadata: importedMetadata("Prefixes.", "types.bicep")},
			},
			showAllDecorators: true,
			wantHeader:        "| Name | Description | Source | Exportable | Output Type |",
			wantRows:          []string{"| prefixName | Prefixes. | `types.bicep` |  | string |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateUserDefinedFunctionsSection(&types.Template{UserDefinedFunctions: tt.functions}, tt.showAllDecorators)
			if err != nil {
				t.Fatalf("generateUserDefinedFunctionsSection() error = %v", err)
			}
			assertTable(t, got, tt.wantHeader, tt.wantRows, tt.wantNoHeader)
		})
	}
}

func assertTable(t *testing.T, got, wantHeader string, wantRows, wantNoHeader []string) {
	t.Helper()
	if !strings.Contains(got, wantHeader+"\n") {
		t.Errorf("header %q not found in:\n%s", wantHeader, got)
	}
	for _, row := range wantRows {
		if !strings.Contains(got, row+"\n") {
			t.Errorf("row %q not found in:\n%s", row, got)
		}
	}
	for _, header := range wantNoHeader {
		if strings.Contains(got, header) {
			t.Errorf("unexpected column %q in:\n%s", header, got)
		}
	}
}

func Test_extractType_importNamespace(t *testing.T) {
	ref := func(s string) *string { return &s }
	names := map[string]string{"_1.sizeT": "sizeT"}
	tests := []struct {
		name  string
		t     string
		items *types.Items
		names map[string]string
		want  string
	}{
		{name: "local_ref", t: "#/definitions/localT", want: "localT (uddt)"},
		{name: "named_import_ref", t: "#/definitions/tagsT", want: "tagsT (uddt)"},
		{name: "renamed_wildcard_import_ref", t: "#/definitions/_1.sizeT", names: names, want: "sizeT (uddt)"},
		{name: "renamed_wildcard_import_items_ref", t: "array", items: &types.Items{Ref: ref("#/definitions/_1.sizeT")}, names: names, want: "sizeT[] (uddt)"},
		{name: "not_renamed_wildcard_import_ref", t: "#/definitions/_1.sizeT", want: "_1.sizeT (uddt)"},
		{name: "not_renamed_wildcard_import_items_ref", t: "array", items: &types.Items{Ref: ref("#/definitions/_1.sizeT")}, want: "_1.sizeT[] (uddt)"},
		{name: "local_ref_with_names", t: "#/definitions/sizeT", names: map[string]string{"_2.other": "other"}, want: "sizeT (uddt)"},
		{name: "local_items_ref", t: "array", items: &types.Items{Ref: ref("#/definitions/localT")}, want: "localT[] (uddt)"},
		{name: "primitive", t: "string", want: "string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractType(tt.t, tt.items, tt.names); got != tt.want {
				t.Errorf("extractType() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_generateUserDefinedDataTypesSection_importNameCollision(t *testing.T) {
	// A local "sizeT" and a wildcard-imported "_1.sizeT" are two distinct types and must stay distinguishable.
	input := []byte(`{
		"definitions": {
			"sizeT": {"type": "object"},
			"_1.sizeT": {"type": "string", "metadata": {"__bicep_imported_from!": {"sourceTemplate": "shared.bicep"}}},
			"_1.tagsT": {"type": "object", "metadata": {"__bicep_imported_from!": {"sourceTemplate": "shared.bicep"}}}
		},
		"parameters": {
			"local": {"$ref": "#/definitions/sizeT"},
			"shared": {"$ref": "#/definitions/_1.sizeT"},
			"tags": {"$ref": "#/definitions/_1.tagsT"}
		}
	}`)

	var first string
	for i := range 20 {
		var template types.Template
		if err := template.UnmarshalJSON(input); err != nil {
			t.Fatal(err)
		}
		uddts, err := generateUserDefinedDataTypesSection(&template, false)
		if err != nil {
			t.Fatal(err)
		}
		params, err := generateParametersSection(&template, false)
		if err != nil {
			t.Fatal(err)
		}
		got := uddts + params
		if i == 0 {
			first = got
		} else if got != first {
			t.Fatalf("run %d is not deterministic:\n%s\n---\n%s", i, got, first)
		}
	}

	for _, row := range []string{
		"| _1.sizeT | string |",
		"| sizeT | object |",
		"| tagsT | object |",
		"| local | Required | sizeT (uddt) |",
		"| shared | Required | _1.sizeT (uddt) |",
		"| tags | Required | tagsT (uddt) |",
	} {
		if !strings.Contains(first, row) {
			t.Errorf("row %q not found in:\n%s", row, first)
		}
	}
}

func Test_extractType_resourceDerived(t *testing.T) {
	const input = "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls"
	const output = "resourceOutput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku.name"
	const wildcard = "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.tags.*"
	const items = "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*]"
	itemsType := items
	tests := []struct {
		name  string
		t     string
		items *types.Items
		want  string
	}{
		{name: "resource_input", t: input, want: "`" + input + "`"},
		{name: "resource_output", t: output, want: "`" + output + "`"},
		{name: "wildcard_not_treated_as_markup", t: wildcard, want: "`" + wildcard + "`"},
		{name: "array_of_derived_items", t: "array", items: &types.Items{Type: &itemsType}, want: "`" + items + "[]`"},
		{name: "array_of_plain_items", t: "array", items: &types.Items{Type: func() *string { s := "string"; return &s }()}, want: "string[]"},
		{name: "plain_object", t: "object", want: "object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractType(tt.t, tt.items, nil); got != tt.want {
				t.Errorf("extractType() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_resourceTypeLink(t *testing.T) {
	const graph = "https://learn.microsoft.com/graph/templates/bicep/reference/"
	tests := []struct {
		name     string
		resource types.Resource
		want     string
	}{
		{name: "arm_type", resource: types.Resource{Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01"}, want: storageLink},
		{name: "arm_type_without_api_version", resource: types.Resource{Type: "Microsoft.Storage/storageAccounts"}, want: storageLink},
		{
			name:     "graph_v1",
			resource: types.Resource{Type: "Microsoft.Graph/groups", APIVersion: "v1.0"},
			want:     "[Microsoft.Graph/groups](" + graph + "groups?view=graph-bicep-1.0)",
		},
		{
			name:     "graph_beta",
			resource: types.Resource{Type: "Microsoft.Graph/groups", APIVersion: "beta"},
			want:     "[Microsoft.Graph/groups](" + graph + "groups?view=graph-bicep-beta)",
		},
		{
			name:     "graph_child_type",
			resource: types.Resource{Type: "Microsoft.Graph/applications/federatedIdentityCredentials", APIVersion: "v1.0"},
			want:     "[Microsoft.Graph/applications/federatedIdentityCredentials](" + graph + "federatedidentitycredentials?view=graph-bicep-1.0)",
		},
		{name: "graph_unknown_api_version", resource: types.Resource{Type: "Microsoft.Graph/groups", APIVersion: "v2"}, want: "Microsoft.Graph/groups"},
		{name: "graph_missing_api_version", resource: types.Resource{Type: "Microsoft.Graph/groups"}, want: "Microsoft.Graph/groups"},
		{name: "kubernetes_extension_type", resource: types.Resource{Type: "core/Pod", APIVersion: "v1"}, want: "core/Pod"},
		{name: "type_without_namespace", resource: types.Resource{Type: "widgets"}, want: "widgets"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resourceTypeLink(&tt.resource); got != tt.want {
				t.Errorf("resourceTypeLink() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_generateExtensionsSection(t *testing.T) {
	tests := []struct {
		name       string
		extensions []types.Extension
		want       string
	}{
		{name: "no_extensions_omitted", extensions: nil, want: ""},
		{
			name: "rows_in_given_order",
			extensions: []types.Extension{
				{Alias: "graph", Provider: "MicrosoftGraph", Version: "1.0.0"},
				{Alias: "k8s", Provider: "Kubernetes", Version: "1.0.0"},
			},
			want: "## Extensions\n\n| Alias | Provider | Version |\n| --- | --- | --- |\n" +
				"| graph | MicrosoftGraph | 1.0.0 |\n| k8s | Kubernetes | 1.0.0 |\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateExtensionsSection(&types.Template{Extensions: tt.extensions})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_estimateMarkdownSize_extensions(t *testing.T) {
	template := &types.Template{Extensions: []types.Extension{{Alias: "a"}, {Alias: "b"}}}
	with := estimateMarkdownSize(template, []types.Section{types.ExtensionsSection})
	without := estimateMarkdownSize(template, nil)
	if with <= without {
		t.Errorf("estimate with extensions section = %d, want more than %d", with, without)
	}
}
