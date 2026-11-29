package types

import (
	stdjson "encoding/json"
	"reflect"
	"testing"
)

// secureTemplate is the compiled form (Bicep 0.49.2) of a template whose parameters are typed with user-defined types.
const secureTemplate = `{
  "parameters": {
    "token":    {"$ref": "#/definitions/secretString"},
    "creds":    {"$ref": "#/definitions/creds"},
    "list":     {"type": "array", "items": {"$ref": "#/definitions/secretString"}},
    "list2d":   {"type": "array", "items": {"type": "array", "items": {"$ref": "#/definitions/secretString"}}},
    "credList": {"type": "array", "items": {"$ref": "#/definitions/creds"}},
    "nested":   {"type": "object", "properties": {"inner": {"$ref": "#/definitions/creds"}}},
    "nullable": {"$ref": "#/definitions/secretString", "nullable": true},
    "imported": {"$ref": "#/definitions/impSecret"},
    "secureObj": {"$ref": "#/definitions/secretObj"},
    "tuple":    {"$ref": "#/definitions/tup"},
    "dict":     {"$ref": "#/definitions/dict"},
    "union":    {"$ref": "#/definitions/unionObj"},
    "inline":   {"type": "object", "properties": {"a": {"type": "string"}, "b": {"type": "securestring"}}},
    "direct":   {"type": "securestring"},
    "cycle":    {"$ref": "#/definitions/loopA"},
    "cycleSecret": {"$ref": "#/definitions/loopSecret"},
    "missing":  {"$ref": "#/definitions/doesNotExist"},
    "foreign":  {"$ref": "other.json#/definitions/x"},
    "plainStr": {"type": "string", "defaultValue": "x"},
    "plainRef": {"$ref": "#/definitions/plain"},
    "plainList": {"type": "array", "items": {"$ref": "#/definitions/plain"}},
    "plainDict": {"$ref": "#/definitions/plainDict"},
    "anyType":  {},
    "literal":  {"$ref": "#/definitions/lit"},
    "derivedDirect": {"type": "string", "metadata": {"__bicep_resource_derived_type!": {"source": "Microsoft.Compute/virtualMachines@2024-07-01#properties/osProfile/adminPassword"}}},
    "derivedObject": {"type": "object", "metadata": {"__bicep_resource_derived_type!": {"source": "Microsoft.Compute/virtualMachines@2024-07-01#properties/properties/properties/osProfile"}}},
    "derivedInline": {"type": "object", "properties": {"os": {"type": "object", "metadata": {"__bicep_resource_derived_type!": {"source": "x#properties"}}}}},
    "derivedArray": {"type": "array", "items": {"type": "object", "metadata": {"__bicep_resource_derived_type!": {"source": "x#properties"}}}},
    "derivedViaRef": {"$ref": "#/definitions/derivedWrap"},
    "derivedArrayOfRef": {"type": "array", "items": {"$ref": "#/definitions/derivedWrap"}},
    "derivedTuple": {"type": "array", "prefixItems": [{"type": "string"}, {"type": "string", "metadata": {"__bicep_resource_derived_type!": {"source": "x#properties"}}}], "items": false},
    "derivedDict": {"type": "object", "properties": {}, "additionalProperties": {"type": "string", "metadata": {"__bicep_resource_derived_type!": {"source": "x#properties"}}}},
    "derivedUnion": {"type": "object", "discriminator": {"propertyName": "kind", "mapping": {"a": {"$ref": "#/definitions/derivedWrap"}}}},
    "plainWithMetadata": {"type": "string", "metadata": {"description": "plain"}}
  },
  "definitions": {
    "secretString": {"type": "securestring"},
    "secretObj":    {"type": "secureObject"},
    "creds":  {"type": "object", "properties": {"user": {"type": "string"}, "pw": {"type": "securestring"}}},
    "tup":    {"type": "array", "prefixItems": [{"type": "string"}, {"$ref": "#/definitions/secretString"}], "items": false},
    "dict":   {"type": "object", "properties": {}, "additionalProperties": {"$ref": "#/definitions/secretString"}},
    "da":     {"type": "object", "properties": {"kind": {"type": "string", "allowedValues": ["a"]}, "v": {"$ref": "#/definitions/secretString"}}},
    "db":     {"type": "object", "properties": {"kind": {"type": "string", "allowedValues": ["b"]}, "w": {"type": "string"}}},
    "unionObj": {"type": "object", "discriminator": {"propertyName": "kind", "mapping": {"a": {"$ref": "#/definitions/da"}, "b": {"$ref": "#/definitions/db"}}}},
    "impSecret": {"type": "securestring", "metadata": {"__bicep_imported_from!": {"sourceTemplate": "types.bicep"}}},
    "loopA":  {"type": "object", "properties": {"next": {"$ref": "#/definitions/loopB"}}},
    "loopB":  {"type": "object", "properties": {"next": {"$ref": "#/definitions/loopA"}}},
    "loopSecret": {"type": "object", "properties": {"next": {"$ref": "#/definitions/loopSecret"}, "pw": {"type": "securestring"}}},
    "plain":  {"type": "object", "properties": {"a": {"type": "string"}, "b": {"type": "int"}}},
    "plainDict": {"type": "object", "properties": {}, "additionalProperties": {"type": "string"}},
    "lit":    {"type": "string", "allowedValues": ["a", "b"]},
    "derivedWrap": {"type": "object", "properties": {"os": {"type": "object", "metadata": {"__bicep_resource_derived_type!": {"source": "x#properties"}}}}}
  }
}`

func TestTemplate_UnmarshalJSON_SecureParameters(t *testing.T) {
	tests := []struct {
		name   string
		param  string
		secure bool
	}{
		{name: "secure_type_through_ref", param: "token", secure: true},
		{name: "object_with_secure_property", param: "creds", secure: true},
		{name: "array_of_secure_items", param: "list", secure: true},
		{name: "array_of_arrays_of_secure_items", param: "list2d", secure: true},
		{name: "array_of_objects_with_secure_property", param: "credList", secure: true},
		{name: "nested_object", param: "nested", secure: true},
		{name: "nullable_secure_type", param: "nullable", secure: true},
		{name: "imported_secure_type", param: "imported", secure: true},
		{name: "secure_object_type", param: "secureObj", secure: true},
		{name: "tuple_with_secure_item", param: "tuple", secure: true},
		{name: "dictionary_of_secure_values", param: "dict", secure: true},
		{name: "discriminated_union_member", param: "union", secure: true},
		{name: "inline_object_with_secure_property", param: "inline", secure: true},
		{name: "direct_secure_type", param: "direct", secure: true},
		{name: "reference_cycle_without_secret", param: "cycle", secure: false},
		{name: "reference_cycle_with_secret", param: "cycleSecret", secure: true},
		{name: "unresolved_ref_fails_closed", param: "missing", secure: true},
		{name: "ref_outside_definitions_fails_closed", param: "foreign", secure: true},
		{name: "plain_string", param: "plainStr", secure: false},
		{name: "plain_object_ref", param: "plainRef", secure: false},
		{name: "plain_array_of_objects", param: "plainList", secure: false},
		{name: "plain_dictionary", param: "plainDict", secure: false},
		{name: "any_type", param: "anyType", secure: false},
		{name: "string_literal_union", param: "literal", secure: false},
		{name: "resource_derived_string", param: "derivedDirect", secure: true},
		{name: "resource_derived_object", param: "derivedObject", secure: true},
		{name: "resource_derived_property_of_inline_object", param: "derivedInline", secure: true},
		{name: "array_of_resource_derived_items", param: "derivedArray", secure: true},
		{name: "resource_derived_property_through_ref", param: "derivedViaRef", secure: true},
		{name: "array_of_refs_with_resource_derived_property", param: "derivedArrayOfRef", secure: true},
		{name: "tuple_with_resource_derived_item", param: "derivedTuple", secure: true},
		{name: "dictionary_of_resource_derived_values", param: "derivedDict", secure: true},
		{name: "union_member_with_resource_derived_property", param: "derivedUnion", secure: true},
		{name: "metadata_without_resource_derived_marker", param: "plainWithMetadata", secure: false},
	}

	var template Template
	if err := json.Unmarshal([]byte(secureTemplate), &template); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	got := make(map[string]bool, len(template.Parameters))
	for _, p := range template.Parameters {
		got[p.Name] = p.Secure
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secure, ok := got[tt.param]
			if !ok {
				t.Fatalf("parameter %q not found", tt.param)
			}
			if secure != tt.secure {
				t.Errorf("Secure = %v, want %v", secure, tt.secure)
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_SecureParametersWithoutDefinitions(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		secure bool
	}{
		{name: "no_definitions_section_with_ref", input: `{"parameters": {"p": {"$ref": "#/definitions/x"}}}`, secure: true},
		{name: "no_definitions_section_plain", input: `{"parameters": {"p": {"type": "string"}}}`, secure: false},
		{name: "no_definitions_section_securestring", input: `{"parameters": {"p": {"type": "securestring"}}}`, secure: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var template Template
			if err := json.Unmarshal([]byte(tt.input), &template); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if len(template.Parameters) != 1 || template.Parameters[0].Secure != tt.secure {
				t.Errorf("Parameters = %+v, want one parameter with Secure = %v", template.Parameters, tt.secure)
			}
		})
	}
}

func TestSecureParameters_InvalidJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "parameters_not_an_object", input: `{"parameters": 1}`},
		{name: "definitions_not_an_object", input: `{"definitions": []}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := secureParameters([]byte(tt.input)); err == nil {
				t.Error("secureParameters() error = nil, want an error")
			}
		})
	}
}

func TestTemplate_UnmarshalJSON_LargeIntegers(t *testing.T) {
	input := `{"parameters": {"big": {"type": "int", "defaultValue": 9007199254740993, "allowedValues": [9007199254740993, 1]}}}`
	var template Template
	if err := json.Unmarshal([]byte(input), &template); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	p := template.Parameters[0]
	if got := p.DefaultValue; got != stdjson.Number("9007199254740993") {
		t.Errorf("DefaultValue = %#v, want the exact integer 9007199254740993", got)
	}
	if got := p.AllowedValues[0]; got != stdjson.Number("9007199254740993") {
		t.Errorf("AllowedValues[0] = %#v, want the exact integer 9007199254740993", got)
	}
}

func TestItems_UnmarshalJSON(t *testing.T) {
	str := "string"
	ref := "#/definitions/x"
	tests := []struct {
		name  string
		input string
		want  Items
	}{
		{name: "false_for_tuple_types", input: `false`, want: Items{}},
		{name: "type", input: `{"type": "string"}`, want: Items{Type: &str}},
		{name: "ref", input: `{"$ref": "#/definitions/x"}`, want: Items{Ref: &ref}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Items
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Items = %+v, want %+v", got, tt.want)
			}
		})
	}
}
