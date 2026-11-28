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
