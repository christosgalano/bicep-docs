package types

import (
	"reflect"
	"testing"
)

const secureObjectARMType = "secureObject" // ARM JSON uses mixed-case "secureObject"

func TestUnmarshalTypeOrRef(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		expected string
		wantErr  bool
	}{
		{
			name:     "type field present",
			input:    []byte(`{"type": "string"}`),
			expected: "string",
			wantErr:  false,
		},
		{
			name:     "$ref field present",
			input:    []byte(`{"$ref": "#/definitions/myType"}`),
			expected: "#/definitions/myType",
			wantErr:  false,
		},
		{
			name:     "empty object - any type",
			input:    []byte(`{}`),
			expected: "any",
			wantErr:  false,
		},
		{
			name:     "empty object with whitespace - any type",
			input:    []byte(`  {}  `),
			expected: "any",
			wantErr:  false,
		},
		{
			name:     "object with metadata but no type or $ref - any type",
			input:    []byte(`{"metadata": {"description": "test"}}`),
			expected: "any",
			wantErr:  false,
		},
		{
			name:     "object with other fields but no type or $ref - any type",
			input:    []byte(`{"other": "value"}`),
			expected: "any",
			wantErr:  false,
		},
		{
			name:     "object with nullable but no type or $ref - any type",
			input:    []byte(`{"nullable": true}`),
			expected: "any",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := unmarshalTypeOrRef(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("unmarshalTypeOrRef() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if result != tt.expected {
				t.Errorf("unmarshalTypeOrRef() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestParameter_UnmarshalJSON_AnyType(t *testing.T) {
	// Test unmarshaling a parameter with 'any' type (empty object {})
	input := []byte(`{}`)
	var param Parameter
	err := param.UnmarshalJSON(input)
	if err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}
	if param.Type != "any" {
		t.Errorf("Expected Type to be 'any', got %v", param.Type)
	}
}

func TestParameter_UnmarshalJSON_Secure(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		expectedType   string
		expectedSecure bool
	}{
		{
			name:           "securestring param",
			input:          []byte(`{"type":"securestring","metadata":{"description":"admin password"}}`),
			expectedType:   secureStringType,
			expectedSecure: true,
		},
		{
			name:           "secureObject param",
			input:          []byte(`{"type":"secureObject","metadata":{"description":"secret config"}}`),
			expectedType:   secureObjectARMType,
			expectedSecure: true,
		},
		{
			name:           "regular string param",
			input:          []byte(`{"type":"string","defaultValue":"westus"}`),
			expectedType:   "string",
			expectedSecure: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var param Parameter
			if err := param.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if param.Type != tt.expectedType {
				t.Errorf("Type: got %q, want %q", param.Type, tt.expectedType)
			}
			if param.Secure != tt.expectedSecure {
				t.Errorf("Secure: got %v, want %v", param.Secure, tt.expectedSecure)
			}
		})
	}
}

func TestOutput_UnmarshalJSON_Secure(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		expectedType   string
		expectedSecure bool
	}{
		{
			name:           "securestring output",
			input:          []byte(`{"type":"securestring","value":"[parameters('adminPassword')]"}`),
			expectedType:   secureStringType,
			expectedSecure: true,
		},
		{
			name:           "secureObject output",
			input:          []byte(`{"type":"secureObject","value":"[parameters('secretConfig')]"}`),
			expectedType:   secureObjectARMType,
			expectedSecure: true,
		},
		{
			name:           "regular string output",
			input:          []byte(`{"type":"string","value":"westus"}`),
			expectedType:   "string",
			expectedSecure: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output Output
			if err := output.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if output.Type != tt.expectedType {
				t.Errorf("Type: got %q, want %q", output.Type, tt.expectedType)
			}
			if output.Secure != tt.expectedSecure {
				t.Errorf("Secure: got %v, want %v", output.Secure, tt.expectedSecure)
			}
		})
	}
}

func TestUserDefinedDataType_UnmarshalJSON_Sealed(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		expectedSealed bool
	}{
		{
			name: "sealed type",
			input: []byte(`{
				"type": "object",
				"properties": {"name": {"type": "string"}},
				"additionalProperties": false,
				"metadata": {"description": "a sealed type"}
			}`),
			expectedSealed: true,
		},
		{
			name: "open type - no additionalProperties",
			input: []byte(`{
				"type": "object",
				"properties": {"host": {"type": "string"}},
				"metadata": {"description": "an open type"}
			}`),
			expectedSealed: false,
		},
		{
			name: "additionalProperties as object - not sealed",
			input: []byte(`{
				"type": "object",
				"additionalProperties": {"type": "string"}
			}`),
			expectedSealed: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var uddt UserDefinedDataType
			if err := uddt.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if uddt.Sealed != tt.expectedSealed {
				t.Errorf("Sealed: got %v, want %v", uddt.Sealed, tt.expectedSealed)
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_ExportedVariables(t *testing.T) {
	tests := []struct {
		name              string
		input             []byte
		expectedVariables []Variable
	}{
		{
			name: "exported_variables_with_description",
			input: []byte(`{
				"metadata": {
					"__bicep_exported_variables!": [
						{"name": "namePrefix", "description": "A shared prefix."},
						{"name": "defaultTags"}
					]
				},
				"variables": {
					"namePrefix": "app",
					"defaultTags": {"environment": "dev"},
					"internalValue": "internal"
				}
			}`),
			expectedVariables: []Variable{
				{Name: "defaultTags", Value: map[string]any{"environment": "dev"}, Exportable: true},
				{Name: "internalValue", Value: "internal"},
				{Name: "namePrefix", Value: "app", Exportable: true, Description: "A shared prefix."},
			},
		},
		{
			name: "no_exported_variables",
			input: []byte(`{
				"variables": {
					"internalValue": "internal"
				}
			}`),
			expectedVariables: []Variable{
				{Name: "internalValue", Value: "internal"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var template Template
			if err := template.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if len(template.Variables) != len(tt.expectedVariables) {
				t.Fatalf("Variables length: got %d, want %d", len(template.Variables), len(tt.expectedVariables))
			}
			for i, want := range tt.expectedVariables {
				got := template.Variables[i]
				if got.Name != want.Name {
					t.Errorf("Variable[%d].Name: got %q, want %q", i, got.Name, want.Name)
				}
				if got.Exportable != want.Exportable {
					t.Errorf("Variable[%d].Exportable: got %v, want %v", i, got.Exportable, want.Exportable)
				}
				if got.Description != want.Description {
					t.Errorf("Variable[%d].Description: got %q, want %q", i, got.Description, want.Description)
				}
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_ExportedVariablesError(t *testing.T) {
	// A malformed "__bicep_exported_variables!" entry (non-array value) must surface an error.
	input := []byte(`{
		"metadata": {
			"__bicep_exported_variables!": "not-an-array"
		},
		"variables": {
			"namePrefix": "app"
		}
	}`)
	var template Template
	if err := template.UnmarshalJSON(input); err == nil {
		t.Error("UnmarshalJSON() error = nil, want non-nil for malformed exported variables metadata")
	}
}

func TestMetadata_ImportedSource(t *testing.T) {
	tests := []struct {
		name     string
		metadata *Metadata
		want     string
	}{
		{name: "nil_metadata", metadata: nil, want: ""},
		{name: "no_import_marker", metadata: &Metadata{}, want: ""},
		{name: "imported", metadata: &Metadata{ImportedFrom: &ImportedFrom{SourceTemplate: "types.bicep"}}, want: "types.bicep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.metadata.ImportedSource(); got != tt.want {
				t.Errorf("ImportedSource() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUserDefinedDataType_UnmarshalJSON_ImportedFrom(t *testing.T) {
	tests := []struct {
		name           string
		input          []byte
		expectedSource string
	}{
		{
			name: "imported_type",
			input: []byte(`{
				"type": "object",
				"properties": {},
				"additionalProperties": {"type": "string"},
				"metadata": {
					"description": "shared tag type",
					"__bicep_imported_from!": {"sourceTemplate": "types.bicep"}
				}
			}`),
			expectedSource: "types.bicep",
		},
		{
			name: "local_type",
			input: []byte(`{
				"type": "object",
				"properties": {"name": {"type": "string"}},
				"metadata": {"description": "a local type"}
			}`),
			expectedSource: "",
		},
		{
			name:           "no_metadata",
			input:          []byte(`{"type": "string"}`),
			expectedSource: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var uddt UserDefinedDataType
			if err := uddt.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if got := uddt.Metadata.ImportedSource(); got != tt.expectedSource {
				t.Errorf("ImportedSource: got %q, want %q", got, tt.expectedSource)
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_ImportedFrom(t *testing.T) {
	// Real compiled output: a named import (tagsT, prefixName) and a wildcard import (shared.sizeT, shared.suffixName).
	input := []byte(`{
		"definitions": {
			"localT": {"type": "object", "properties": {"name": {"type": "string"}}, "metadata": {"description": "A local type."}},
			"_1.sizeT": {
				"type": "string",
				"allowedValues": ["large", "small"],
				"metadata": {"description": "Shared size type.", "__bicep_imported_from!": {"sourceTemplate": "imports_types.bicep"}}
			},
			"tagsT": {
				"type": "object",
				"properties": {},
				"additionalProperties": {"type": "string"},
				"metadata": {"description": "Shared tag type.", "__bicep_imported_from!": {"sourceTemplate": "imports_types.bicep"}}
			}
		},
		"functions": [
			{"namespace": "__bicep", "members": {
				"localFn": {"parameters": [], "output": {"type": "string", "value": "x"}, "metadata": {"description": "A local function."}},
				"prefixName": {
					"parameters": [{"type": "string", "name": "name"}],
					"output": {"type": "string", "value": "x"},
					"metadata": {"description": "Prefixes a name.", "__bicep_imported_from!": {"sourceTemplate": "imports_types.bicep"}}
				}
			}},
			{"namespace": "_1", "members": {
				"suffixName": {
					"parameters": [{"type": "string", "name": "name"}],
					"output": {"type": "string", "value": "x"},
					"metadata": {"description": "Suffixes a name.", "__bicep_imported_from!": {"sourceTemplate": "imports_types.bicep"}}
				}
			}}
		]
	}`)

	var template Template
	if err := template.UnmarshalJSON(input); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}

	gotTypes := map[string]string{}
	for i := range template.UserDefinedDataTypes {
		gotTypes[template.UserDefinedDataTypes[i].Name] = template.UserDefinedDataTypes[i].Metadata.ImportedSource()
	}
	wantTypes := map[string]string{"localT": "", "sizeT": "imports_types.bicep", "tagsT": "imports_types.bicep"}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Errorf("UDDT sources: got %v, want %v", gotTypes, wantTypes)
	}

	gotFunctions := map[string]string{}
	for i := range template.UserDefinedFunctions {
		gotFunctions[template.UserDefinedFunctions[i].Name] = template.UserDefinedFunctions[i].Metadata.ImportedSource()
	}
	wantFunctions := map[string]string{"localFn": "", "prefixName": "imports_types.bicep", "suffixName": "imports_types.bicep"}
	if !reflect.DeepEqual(gotFunctions, wantFunctions) {
		t.Errorf("UDF sources: got %v, want %v", gotFunctions, wantFunctions)
	}
}

func TestTrimImportNamespace(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "wildcard_namespace", input: "_1.sizeT", want: "sizeT"},
		{name: "multi_digit_namespace", input: "_12.sizeT", want: "sizeT"},
		{name: "plain_name", input: "sizeT", want: "sizeT"},
		{name: "underscore_name_without_dot", input: "_1sizeT", want: "_1sizeT"},
		{name: "underscore_only_name", input: "_sizeT", want: "_sizeT"},
		{name: "namespace_not_at_start", input: "a_1.sizeT", want: "a_1.sizeT"},
		{name: "empty", input: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TrimImportNamespace(tt.input); got != tt.want {
				t.Errorf("TrimImportNamespace(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_ImportedNamespaceStripped(t *testing.T) {
	// Real compiled output: a wildcard import (import * as shared) is emitted under the compiler namespace "_1".
	// Only the definition names of imported types are stripped; $ref values are kept as emitted
	// (they are normalized when rendered) and local names are never touched.
	input := []byte(`{
		"definitions": {
			"localT": {
				"type": "object",
				"properties": {
					"size": {"$ref": "#/definitions/_1.sizeT"},
					"sizes": {"type": "array", "items": {"$ref": "#/definitions/_1.sizeT"}}
				}
			},
			"_1.sizeT": {
				"type": "string",
				"metadata": {"__bicep_imported_from!": {"sourceTemplate": "imports_types.bicep"}}
			},
			"_2.unmarked": {"type": "string"}
		},
		"parameters": {"size": {"$ref": "#/definitions/_1.sizeT"}}
	}`)

	var template Template
	if err := template.UnmarshalJSON(input); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}

	var gotNames []string
	for i := range template.UserDefinedDataTypes {
		gotNames = append(gotNames, template.UserDefinedDataTypes[i].Name)
	}
	wantNames := []string{"_2.unmarked", "localT", "sizeT"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Errorf("UDDT names: got %v, want %v", gotNames, wantNames)
	}

	if got := template.Parameters[0].Type; got != "#/definitions/_1.sizeT" {
		t.Errorf("parameter type: got %q, want %q", got, "#/definitions/_1.sizeT")
	}
}

func TestTemplate_UnmarshalJSON_ImportedNameCollisions(t *testing.T) {
	const imported = `"metadata": {"__bicep_imported_from!": {"sourceTemplate": "shared.bicep"}}`
	tests := []struct {
		name              string
		input             string
		expectedTypes     []string
		expectedRefNames  map[string]string
		expectedFunctions []string
	}{
		{
			name:             "unique_wildcard_name_is_stripped",
			input:            `{"definitions": {"localT": {"type": "object"}, "_1.sizeT": {"type": "string", ` + imported + `}}}`,
			expectedTypes:    []string{"localT", "sizeT"},
			expectedRefNames: map[string]string{"_1.sizeT": "sizeT"},
		},
		{
			name:             "wildcard_colliding_with_local_keeps_namespace",
			input:            `{"definitions": {"sizeT": {"type": "object"}, "_1.sizeT": {"type": "string", ` + imported + `}}}`,
			expectedTypes:    []string{"_1.sizeT", "sizeT"},
			expectedRefNames: nil,
		},
		{
			name:             "two_wildcards_with_same_name_keep_namespace",
			input:            `{"definitions": {"_1.sizeT": {"type": "string", ` + imported + `}, "_2.sizeT": {"type": "int", ` + imported + `}}}`,
			expectedTypes:    []string{"_1.sizeT", "_2.sizeT"},
			expectedRefNames: nil,
		},
		{
			name:             "only_colliding_names_keep_namespace",
			input:            `{"definitions": {"sizeT": {"type": "object"}, "_1.sizeT": {"type": "string", ` + imported + `}, "_1.tagsT": {"type": "object", ` + imported + `}}}`,
			expectedTypes:    []string{"_1.sizeT", "sizeT", "tagsT"},
			expectedRefNames: map[string]string{"_1.tagsT": "tagsT"},
		},
		{
			name: "functions_colliding_across_namespaces",
			input: `{"functions": [
				{"namespace": "__bicep", "members": {"suffix": {"parameters": [], "output": {"type": "string", "value": "x"}}}},
				{"namespace": "_1", "members": {
					"suffix": {"parameters": [], "output": {"type": "string", "value": "x"}, ` + imported + `},
					"prefix": {"parameters": [], "output": {"type": "string", "value": "x"}, ` + imported + `}
				}}
			]}`,
			expectedFunctions: []string{"_1.suffix", "prefix", "suffix"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Map iteration order is random: repeat to catch any nondeterminism.
			for range 20 {
				var template Template
				if err := template.UnmarshalJSON([]byte(tt.input)); err != nil {
					t.Fatalf("UnmarshalJSON() error = %v", err)
				}
				var gotTypes []string
				for i := range template.UserDefinedDataTypes {
					gotTypes = append(gotTypes, template.UserDefinedDataTypes[i].Name)
				}
				if !reflect.DeepEqual(gotTypes, tt.expectedTypes) {
					t.Fatalf("UDDT names: got %v, want %v", gotTypes, tt.expectedTypes)
				}
				if !reflect.DeepEqual(template.DefinitionNames, tt.expectedRefNames) {
					t.Fatalf("definition names: got %v, want %v", template.DefinitionNames, tt.expectedRefNames)
				}
				var gotFunctions []string
				for i := range template.UserDefinedFunctions {
					gotFunctions = append(gotFunctions, template.UserDefinedFunctions[i].Name)
				}
				if !reflect.DeepEqual(gotFunctions, tt.expectedFunctions) {
					t.Fatalf("UDF names: got %v, want %v", gotFunctions, tt.expectedFunctions)
				}
			}
		})
	}
}

func TestResourceDerivedType_BicepType(t *testing.T) {
	const stg = "Microsoft.Storage/storageAccounts@2023-05-01"
	tests := []struct {
		name   string
		source string
		output bool
		want   string
	}{
		{name: "properties", source: stg + "#properties/properties", want: "resourceInput<'" + stg + "'>.properties"},
		{name: "properties_output", source: stg + "#properties/properties", output: true, want: "resourceOutput<'" + stg + "'>.properties"},
		{name: "top_level_property", source: stg + "#properties/kind", want: "resourceInput<'" + stg + "'>.kind"},
		{name: "nested_property", source: stg + "#properties/properties/properties/networkAcls", want: "resourceInput<'" + stg + "'>.properties.networkAcls"},
		{name: "sku_name", source: stg + "#properties/sku/properties/name", want: "resourceInput<'" + stg + "'>.sku.name"},
		{
			name:   "array_items",
			source: stg + "#properties/properties/properties/networkAcls/properties/ipRules/items",
			want:   "resourceInput<'" + stg + "'>.properties.networkAcls.ipRules[*]",
		},
		{
			name:   "array_items_property",
			source: stg + "#properties/properties/properties/networkAcls/properties/ipRules/items/properties/action",
			want:   "resourceInput<'" + stg + "'>.properties.networkAcls.ipRules[*].action",
		},
		{name: "additional_properties", source: stg + "#properties/tags/additionalProperties", want: "resourceInput<'" + stg + "'>.tags.*"},
		{
			name:   "additional_properties_nested",
			source: stg + "#properties/identity/properties/userAssignedIdentities/additionalProperties",
			output: true,
			want:   "resourceOutput<'" + stg + "'>.identity.userAssignedIdentities.*",
		},
		{name: "extension_version", source: "Microsoft.Graph/groups@v1.0#properties/displayName", want: "resourceInput<'Microsoft.Graph/groups@v1.0'>.displayName"},
		{name: "no_pointer", source: stg, want: ""},
		{name: "unknown_token", source: stg + "#properties/foo/oneOf/0", want: ""},
		{name: "dangling_properties_token", source: stg + "#properties", want: ""},
		{name: "empty_path", source: stg + "#", want: ""},
		{name: "empty_source", source: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			derived := &ResourceDerivedType{Source: tt.source, Output: tt.output}
			if got := derived.BicepType(); got != tt.want {
				t.Errorf("BicepType() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResourceDerivedType_BicepType_Nil(t *testing.T) {
	var derived *ResourceDerivedType
	if got := derived.BicepType(); got != "" {
		t.Errorf("BicepType() = %q, want empty", got)
	}
}

func TestParameter_UnmarshalJSON_ResourceDerivedType(t *testing.T) {
	const stg = "Microsoft.Storage/storageAccounts@2023-05-01"
	tests := []struct {
		name          string
		input         []byte
		expectedType  string
		expectedItems string
		expectNull    bool
	}{
		{
			name:         "properties",
			input:        []byte(`{"type":"object","metadata":{"__bicep_resource_derived_type!":{"source":"` + stg + `#properties/properties"}}}`),
			expectedType: "resourceInput<'" + stg + "'>.properties",
		},
		{
			name:         "optional_properties",
			input:        []byte(`{"type":"object","nullable":true,"metadata":{"__bicep_resource_derived_type!":{"source":"` + stg + `#properties/properties"}}}`),
			expectedType: "resourceInput<'" + stg + "'>.properties",
			expectNull:   true,
		},
		{
			name: "nested_with_description",
			input: []byte(`{"type":"object","metadata":{"description":"acls","__bicep_resource_derived_type!":` +
				`{"source":"` + stg + `#properties/properties/properties/networkAcls"}}}`),
			expectedType: "resourceInput<'" + stg + "'>.properties.networkAcls",
		},
		{
			name: "array_of_derived_items",
			input: []byte(`{"type":"array","items":{"type":"object","metadata":{"__bicep_resource_derived_type!":` +
				`{"source":"` + stg + `#properties/properties/properties/networkAcls/properties/ipRules/items"}}}}`),
			expectedType:  "array",
			expectedItems: "resourceInput<'" + stg + "'>.properties.networkAcls.ipRules[*]",
		},
		{
			name:         "plain_object_unchanged",
			input:        []byte(`{"type":"object","metadata":{"description":"plain"}}`),
			expectedType: "object",
		},
		{
			name:         "unparsable_source_keeps_type",
			input:        []byte(`{"type":"object","metadata":{"__bicep_resource_derived_type!":{"source":"` + stg + `#properties/foo/oneOf/0"}}}`),
			expectedType: "object",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var param Parameter
			if err := param.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if param.Type != tt.expectedType {
				t.Errorf("Type: got %q, want %q", param.Type, tt.expectedType)
			}
			if param.Nullable != tt.expectNull {
				t.Errorf("Nullable: got %v, want %v", param.Nullable, tt.expectNull)
			}
			if tt.expectedItems != "" && (param.Items == nil || param.Items.Type == nil || *param.Items.Type != tt.expectedItems) {
				t.Errorf("Items.Type: got %+v, want %q", param.Items, tt.expectedItems)
			}
		})
	}
}

func TestOutput_UnmarshalJSON_ResourceDerivedType(t *testing.T) {
	const stg = "Microsoft.Storage/storageAccounts@2023-05-01"
	tests := []struct {
		name         string
		input        []byte
		expectedType string
	}{
		{
			name:         "resource_output",
			input:        []byte(`{"type":"object","metadata":{"__bicep_resource_derived_type!":{"source":"` + stg + `#properties/properties","output":true}},"value":"[reference('stg')]"}`),
			expectedType: "resourceOutput<'" + stg + "'>.properties",
		},
		{
			name:         "resource_output_sku_name",
			input:        []byte(`{"type":"string","metadata":{"__bicep_resource_derived_type!":{"source":"` + stg + `#properties/sku/properties/name","output":true}}}`),
			expectedType: "resourceOutput<'" + stg + "'>.sku.name",
		},
		{
			name:         "plain_output_unchanged",
			input:        []byte(`{"type":"object","value":"x"}`),
			expectedType: "object",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output Output
			if err := output.UnmarshalJSON(tt.input); err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if output.Type != tt.expectedType {
				t.Errorf("Type: got %q, want %q", output.Type, tt.expectedType)
			}
		})
	}
}

func TestUserDefinedDataType_UnmarshalJSON_ResourceDerivedType(t *testing.T) {
	// Real compiled output: a type with resource-derived properties, and a resource-derived type alias.
	input := []byte(`{
		"definitions": {
			"derivedT": {
				"type": "object",
				"properties": {
					"sku": {
						"type": "object",
						"metadata": {"__bicep_resource_derived_type!": {"source": "Microsoft.Storage/storageAccounts@2023-05-01#properties/sku"}}
					},
					"acls": {
						"type": "object",
						"nullable": true,
						"metadata": {"__bicep_resource_derived_type!": {
							"source": "Microsoft.Storage/storageAccounts@2023-05-01#properties/properties/properties/networkAcls"
						}}
					},
					"rules": {
						"type": "array",
						"items": {
							"type": "object",
							"metadata": {"__bicep_resource_derived_type!": {
								"source": "Microsoft.Storage/storageAccounts@2023-05-01#properties/properties/properties/networkAcls/properties/ipRules/items"
							}}
						}
					},
					"plain": {"type": "object"}
				}
			},
			"kindT": {
				"type": "string",
				"metadata": {"__bicep_resource_derived_type!": {"source": "Microsoft.Storage/storageAccounts@2023-05-01#properties/kind"}}
			}
		}
	}`)

	var template Template
	if err := template.UnmarshalJSON(input); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}

	got := map[string]string{}
	for i := range template.UserDefinedDataTypes {
		dataType := &template.UserDefinedDataTypes[i]
		got[dataType.Name] = dataType.Type
		for j := range dataType.Properties {
			property := &dataType.Properties[j]
			got[dataType.Name+"."+property.Name] = property.Type
			if property.Items != nil && property.Items.Type != nil {
				got[dataType.Name+"."+property.Name+"[]"] = *property.Items.Type
			}
		}
	}
	want := map[string]string{
		"kindT":            "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.kind",
		"derivedT":         "object",
		"derivedT.sku":     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku",
		"derivedT.acls":    "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls",
		"derivedT.rules":   "array",
		"derivedT.rules[]": "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*]",
		"derivedT.plain":   "object",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("types: got %v, want %v", got, want)
	}
}

func TestTemplate_UnmarshalJSON_Extensions(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		expected []Extension
	}{
		{
			// Real compiled output of "extension microsoftGraphV1".
			name:  "single_extension",
			input: []byte(`{"imports": {"microsoftGraphV1": {"provider": "MicrosoftGraph", "version": "1.0.0"}}}`),
			expected: []Extension{
				{Alias: "microsoftGraphV1", Provider: "MicrosoftGraph", Version: "1.0.0"},
			},
		},
		{
			name: "sorted_by_alias",
			input: []byte(`{"imports": {
				"zeta": {"provider": "Kubernetes", "version": "1.0.0"},
				"alpha": {"provider": "MicrosoftGraph", "version": "1.0.0"}
			}}`),
			expected: []Extension{
				{Alias: "alpha", Provider: "MicrosoftGraph", Version: "1.0.0"},
				{Alias: "zeta", Provider: "Kubernetes", Version: "1.0.0"},
			},
		},
		{name: "no_imports", input: []byte(`{"parameters": {}}`), expected: nil},
		{name: "empty_imports", input: []byte(`{"imports": {}}`), expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var template Template
			if err := json.Unmarshal(tt.input, &template); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(template.Extensions, tt.expected) {
				t.Errorf("Extensions: got %v, want %v", template.Extensions, tt.expected)
			}
		})
	}
}
