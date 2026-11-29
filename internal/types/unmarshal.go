package types

import (
	"bytes"
	"regexp"
	"sort"
	"strings"

	jsoniter "github.com/json-iterator/go"
)

// json is the decoder of the compiled template. Numbers inside values of type any (defaults, allowed values)
// are decoded as json.Number, so that integers beyond 2^53 keep their exact value.
var json = jsoniter.Config{EscapeHTML: true, SortMapKeys: true, ValidateJsonRawMessage: true, UseNumber: true}.Froze()

// importNamespaceRegex matches the compiler-generated namespace (e.g. "_1.") that prefixes the definitions
// of types imported through a wildcard import (import * as alias from '...').
var importNamespaceRegex = regexp.MustCompile(`^_\d+\.`)

// TrimImportNamespace removes the compiler-generated namespace prefix (e.g. "_1.") from a definition name.
// Bicep identifiers cannot contain dots, so a name with such a prefix always denotes an imported type.
func TrimImportNamespace(name string) string {
	return importNamespaceRegex.ReplaceAllString(name, "")
}

// functionNamespace is an entry of the functions section: the functions (members) of one namespace.
// Local functions and named imports are in "__bicep"; each wildcard import has its own "_N" namespace.
type functionNamespace struct {
	Namespace string                         `json:"namespace"`
	Functions map[string]UserDefinedFunction `json:"members"`
}

// displayNames chooses the name to display for each entry, given as a pair (full, bare) of the original name
// and the name without its compiler namespace. The bare name is used if it is unique among all bare names;
// otherwise the full name is kept, so that distinct items never end up with the same name.
func displayNames(full, bare []string) []string {
	counts := make(map[string]int, len(bare))
	for _, b := range bare {
		counts[b]++
	}
	names := make([]string, len(full))
	for i := range full {
		names[i] = full[i]
		if counts[bare[i]] == 1 {
			names[i] = bare[i]
		}
	}
	return names
}

// sortedKeys returns the keys of m in ascending order, so that processing a map is deterministic.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

const (
	secureStringType = "securestring"
	secureObjectType = "secureobject"
)

// unmarshalTypeOrRef unmarshals a JSON object into a type or a $ref.
//
// Bicep v0.38.3 introduced the 'any' type, which disables compile-time
// checking in Bicep but does not emit a corresponding "type" field
// in the compiled ARM template. In ARM JSON, parameters with type 'any'
// are emitted as empty objects {}, with no "type" or "$ref" fields.
func unmarshalTypeOrRef(data []byte) (string, error) {
	var result struct {
		Type string `json:"type"`
		Ref  string `json:"$ref"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", err
	}

	// If type is present, return it
	if result.Type != "" {
		return result.Type, nil
	}

	// If $ref is present, return it
	if result.Ref != "" {
		return result.Ref, nil
	}

	// If neither type nor $ref is present, this represents the Bicep 'any' type.
	// In ARM JSON, 'any' type is emitted without a "type" or "$ref" field.
	// It may be an empty object {} or may contain other fields like metadata.
	return "any", nil
}

// applyResourceDerivedType replaces the plain ARM type of a resource-derived type with its Bicep syntax
// (e.g. "object" becomes "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties").
// The marker can be on the type itself or on the items of an array type; in the latter case the item type is replaced.
// Types without a marker, or with a marker that cannot be translated, are left unchanged.
func applyResourceDerivedType(typ *string, items *Items, metadata *Metadata) {
	if metadata != nil {
		if derived := metadata.ResourceDerivedType.BicepType(); derived != "" {
			*typ = derived
			return
		}
	}
	if items != nil && items.Metadata != nil {
		if derived := items.Metadata.ResourceDerivedType.BicepType(); derived != "" {
			items.Type = &derived
		}
	}
}

// UnmarshalJSON unmarshals the items of an array type. The compiler emits "items": false for tuple types
// (the extra items are forbidden), which carries no item type: it is decoded as empty Items.
func (i *Items) UnmarshalJSON(data []byte) error {
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && (trimmed[0] == 't' || trimmed[0] == 'f') { // true or false.
		*i = Items{}
		return nil
	}
	type Alias Items
	return json.Unmarshal(data, (*Alias)(i))
}

// UnmarshalJSON unmarshals a JSON object into a Parameter.
// The type field can be either a type or a $ref.
// Secure is derived from the ARM type: "securestring" and "secureObject" map to Secure=true.
// (Template.UnmarshalJSON also sets it for parameters whose user-defined type contains a secure value.)
func (p *Parameter) UnmarshalJSON(data []byte) error {
	type Alias Parameter
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	tr, err := unmarshalTypeOrRef(data)
	if err != nil {
		return err
	}
	p.Type = tr

	lowerType := strings.ToLower(p.Type)
	p.Secure = lowerType == secureStringType || lowerType == secureObjectType
	applyResourceDerivedType(&p.Type, p.Items, p.Metadata)

	return nil
}

// UnmarshalJSON unmarshals a JSON object into an Output.
// The type field can be either a type or a $ref.
// Secure is derived from the ARM type: "securestring" and "secureObject" map to Secure=true.
func (o *Output) UnmarshalJSON(data []byte) error {
	type Alias Output
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(o),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Process type or $ref
	tr, err := unmarshalTypeOrRef(data)
	if err != nil {
		return err
	}
	o.Type = tr

	lowerType := strings.ToLower(o.Type)
	o.Secure = lowerType == secureStringType || lowerType == secureObjectType
	applyResourceDerivedType(&o.Type, o.Items, o.Metadata)

	return nil
}

// UnmarshalJSON unmarshals a JSON object into a UserDefinedDataType.
// The type field can be either a type or a $ref.
// Sealed is derived from "additionalProperties": false in the ARM definition.
func (u *UserDefinedDataType) UnmarshalJSON(data []byte) error {
	type Alias UserDefinedDataType
	aux := &struct {
		Properties map[string]UserDefinedDataTypeProperty `json:"properties"`
		*Alias
	}{
		Alias: (*Alias)(u),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	tr, err := unmarshalTypeOrRef(data)
	if err != nil {
		return err
	}
	u.Type = tr
	applyResourceDerivedType(&u.Type, u.Items, u.Metadata)

	// Derive Sealed: additionalProperties=false means no extra properties are allowed.
	// Parse separately to avoid struct field alignment issues with the composite aux struct.
	var sealedCheck struct {
		AdditionalProperties any `json:"additionalProperties"`
	}
	if err := json.Unmarshal(data, &sealedCheck); err != nil {
		return err
	}
	if boolVal, ok := sealedCheck.AdditionalProperties.(bool); ok {
		u.Sealed = !boolVal
	}

	for _, name := range sortedKeys(aux.Properties) {
		property := aux.Properties[name]
		property.Name = name
		u.Properties = append(u.Properties, property)
	}

	return nil
}

// UnmarshalJSON unmarshals a JSON object into a UserDefinedDataTypeProperty.
// The type field can be either a type or a $ref.
func (p *UserDefinedDataTypeProperty) UnmarshalJSON(data []byte) error {
	type Alias UserDefinedDataTypeProperty
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	tr, err := unmarshalTypeOrRef(data)
	if err != nil {
		return err
	}
	p.Type = tr
	applyResourceDerivedType(&p.Type, p.Items, p.Metadata)

	return nil
}

// unmarshalExportedVariables extracts the exported variables from the template-level
// "__bicep_exported_variables!" metadata item, which lists the variables annotated with @export().
// It returns a map of variable names to their (possibly empty) descriptions.
func unmarshalExportedVariables(data []byte) (map[string]string, error) {
	var aux struct {
		Metadata struct {
			ExportedVariables []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"__bicep_exported_variables!"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return nil, err
	}

	exported := make(map[string]string, len(aux.Metadata.ExportedVariables))
	for _, variable := range aux.Metadata.ExportedVariables {
		exported[variable.Name] = variable.Description
	}
	return exported, nil
}

// UnmarshalJSON unmarshals a JSON object into a Template.
//
// The parameters, data types, variables, outputs, functions, and imports (extensions) are unmarshalled
// into slices of Parameter, UserDefinedDataType, Variable, Output, UserDefinedFunction, and Extension,
// respectively.
//
// The slices are then sorted by name.
func (t *Template) UnmarshalJSON(data []byte) error { //nolint:gocyclo // Complexity due to handling multiple template sections (parameters, variables, functions, etc.)
	// copyOperation represents a copy operation in the variables section of a Bicep file
	type copyOperation struct {
		Name  string `json:"name"`
		Count string `json:"count"`
		Input any    `json:"input"`
	}

	// extension represents an entry of the imports section, which holds the extensions declared in the template
	type extension struct {
		Provider string `json:"provider"`
		Version  string `json:"version"`
	}

	type Alias Template
	aux := &struct {
		Parameters map[string]Parameter           `json:"parameters"`
		DataTypes  map[string]UserDefinedDataType `json:"definitions"`
		Variables  map[string]any                 `json:"variables"`
		Outputs    map[string]Output              `json:"outputs"`
		Functions  []functionNamespace            `json:"functions"`
		Imports    map[string]extension           `json:"imports"`
		*Alias
	}{
		Alias: (*Alias)(t),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Process variables section
	if aux.Variables != nil {
		// Check if variables contains a copy array
		if copyData, ok := aux.Variables["copy"]; ok {
			// Unmarshal the copy array
			var copyOps []copyOperation
			if copyBytes, err := json.Marshal(copyData); err == nil {
				if err := json.Unmarshal(copyBytes, &copyOps); err == nil {
					// Process each copy operation
					for _, copyOp := range copyOps {
						variable := Variable{
							Name:  copyOp.Name,
							Value: copyOp.Input,
						}
						t.Variables = append(t.Variables, variable)
					}
				}
			}
		}

		// Process regular variables
		for _, name := range sortedKeys(aux.Variables) {
			value := aux.Variables[name]
			if name == "copy" || strings.HasPrefix(name, "$fxv#") {
				continue
			}
			variable := Variable{
				Name:  name,
				Value: value,
			}
			t.Variables = append(t.Variables, variable)
		}
	}

	// Mark exported variables (@export()) using the template-level
	// "__bicep_exported_variables!" metadata item, which also carries their descriptions.
	exportedVariables, err := unmarshalExportedVariables(data)
	if err != nil {
		return err
	}
	if len(exportedVariables) > 0 {
		for i := range t.Variables {
			description, ok := exportedVariables[t.Variables[i].Name]
			if !ok {
				continue
			}
			t.Variables[i].Exportable = true
			if t.Variables[i].Description == "" {
				t.Variables[i].Description = description
			}
		}
	}

	// Process parameters
	secureParams, err := secureParameters(data)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(aux.Parameters) {
		param := aux.Parameters[name]
		param.Name = name
		param.Secure = param.Secure || secureParams[name]
		t.Parameters = append(t.Parameters, param)
	}

	// Process data types
	t.addDataTypes(aux.DataTypes)

	// Process functions
	t.addFunctions(aux.Functions)

	// Process extensions
	for _, alias := range sortedKeys(aux.Imports) {
		ext := aux.Imports[alias]
		t.Extensions = append(t.Extensions, Extension{Alias: alias, Provider: ext.Provider, Version: ext.Version})
	}

	// Process outputs
	for _, name := range sortedKeys(aux.Outputs) {
		output := aux.Outputs[name]
		output.Name = name
		t.Outputs = append(t.Outputs, output)
	}

	// Sort all fields
	t.Sort()

	return nil
}

// addDataTypes appends the definitions to the template's user defined data types.
//
// Imported types are emitted under a compiler namespace (e.g. "_1.sizeT" for "import * as shared"), which is
// stripped from their name only if that leaves the name unique among all definitions: a local "sizeT" and an
// imported "_1.sizeT", or "_1.sizeT" and "_2.sizeT", stay distinct. The renamed definitions are recorded in
// DefinitionNames so that references to them can be rendered with the same name.
func (t *Template) addDataTypes(definitions map[string]UserDefinedDataType) {
	keys := sortedKeys(definitions)
	bare := make([]string, len(keys))
	for i, key := range keys {
		bare[i] = key
		if definitions[key].Metadata.ImportedSource() != "" {
			bare[i] = TrimImportNamespace(key)
		}
	}

	for i, name := range displayNames(keys, bare) {
		dataType := definitions[keys[i]]
		dataType.Name = name
		t.UserDefinedDataTypes = append(t.UserDefinedDataTypes, dataType)
		if name != keys[i] {
			if t.DefinitionNames == nil {
				t.DefinitionNames = make(map[string]string)
			}
			t.DefinitionNames[keys[i]] = name
		}
	}
}

// addFunctions appends the functions (grouped by namespace) to the template's user defined functions.
//
// Functions imported through a wildcard import live in a compiler namespace (e.g. "_1"). They are named
// after the function alone, unless another function has the same name, in which case they are named "<namespace>.<name>".
func (t *Template) addFunctions(namespaces []functionNamespace) {
	var full, bare []string
	var functions []UserDefinedFunction
	for _, namespace := range namespaces {
		for _, name := range sortedKeys(namespace.Functions) {
			qualified := name
			if importNamespaceRegex.MatchString(namespace.Namespace + ".") {
				qualified = namespace.Namespace + "." + name
			}
			full, bare = append(full, qualified), append(bare, name)
			functions = append(functions, namespace.Functions[name])
		}
	}

	for i, name := range displayNames(full, bare) {
		functions[i].Name = name
		t.UserDefinedFunctions = append(t.UserDefinedFunctions, functions[i])
	}
}
