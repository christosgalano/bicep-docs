/*
Package types provides shared types used by multiple packages in the "bicep-docs" application.

It also provides custom UnmarshalJSON and Sort functions for some of those types.
*/
package types

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalidSection is returned when a string does not name a documentation section.
var ErrInvalidSection = errors.New("invalid section")

// Metadata is a struct that contains the metadata part of a parameter, an output, or the template itself.
// The metadata part consists of three optional fields: name, description, and export flag.
//
// A name can be either a metadata item (metadata name = '...') for the template, or a parameter/output name.
//
// A description can be either an annotation (@description('...') | @sys.description('...'))
// or a metadata item (metadata description = '...').
//
// The export flag can be set using the @export() annotation or the metadata item (metadata __bicep_export! = true).
//
// Imported user-defined types and functions carry the metadata item "__bicep_imported_from!",
// which records the template they were imported from.
type Metadata struct {
	Name         *string       `json:"name"`
	Description  *string       `json:"description"`
	Export       *bool         `json:"__bicep_export!,omitempty"`
	ImportedFrom *ImportedFrom `json:"__bicep_imported_from!,omitempty"`

	// ResourceDerivedType is set for types derived from a resource (resourceInput<'...'> | resourceOutput<'...'>).
	ResourceDerivedType *ResourceDerivedType `json:"__bicep_resource_derived_type!,omitempty"`
}

// ResourceDerivedType is a struct that contains the origin of a resource-derived type.
// Source is the resource type with its API version followed by a JSON pointer into the resource body schema
// (e.g. "Microsoft.Storage/storageAccounts@2023-05-01#properties/properties").
// Output is true for types derived with resourceOutput<'...'> and omitted for resourceInput<'...'>.
type ResourceDerivedType struct {
	Source string `json:"source"`
	Output bool   `json:"output,omitempty"`
}

// BicepType renders the resource-derived type in Bicep syntax,
// e.g. "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls".
//
// The JSON pointer after "#" is a path through the resource body schema:
// "properties/<name>" is the property access ".<name>", "items" is the array item access "[*]",
// and "additionalProperties" is the dictionary value access ".*".
// It returns an empty string if the source cannot be translated (no path, or an unsupported schema keyword).
func (r *ResourceDerivedType) BicepType() string {
	if r == nil {
		return ""
	}
	resource, pointer, found := strings.Cut(r.Source, "#")
	if !found || resource == "" || pointer == "" {
		return ""
	}

	var path strings.Builder
	tokens := strings.Split(pointer, "/")
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case propertiesKeyword:
			if i+1 >= len(tokens) {
				return ""
			}
			i++
			path.WriteString("." + tokens[i])
		case itemsKeyword:
			path.WriteString("[*]")
		case additionalPropertiesKeyword:
			path.WriteString(".*")
		default:
			return ""
		}
	}

	keyword := "resourceInput"
	if r.Output {
		keyword = "resourceOutput"
	}
	return keyword + "<'" + resource + "'>" + path.String()
}

// ImportedFrom is a struct that contains the origin of an imported user-defined type or function.
// SourceTemplate is the template the item was imported from (e.g. "types.bicep").
type ImportedFrom struct {
	SourceTemplate string `json:"sourceTemplate"`
}

// ImportedSource returns the template the item was imported from.
// It returns an empty string if the metadata is nil or the item is not imported.
func (m *Metadata) ImportedSource() string {
	if m == nil || m.ImportedFrom == nil {
		return ""
	}
	return m.ImportedFrom.SourceTemplate
}

// Items represents the array item type information.
// The type field can be either a type or a $ref.
type Items struct {
	Type     *string   `json:"type"`
	Ref      *string   `json:"$ref"`
	Metadata *Metadata `json:"metadata,omitempty"`
}

// Module is a struct that contains the information about a module.
// A module has a symbolic name, a source, an optional condition, an optional batch size, and an optional description.
//
// The symbolic name is the name of the module that is used to reference the module.
// The source is either the path to the module file or the URL of the remote module.
// The condition is the Bicep expression of a conditional deployment (module ... = if (condition) {...}).
// BatchSize holds the argument of the @batchSize decorator of a module loop (e.g. "2").
// The description is an optional description of the module.
//
// Example:
// module network './modules/network/main.bicep'
//
// In the example above, the symbolic name is "network" and the source is "./modules/network/main.bicep".
type Module struct {
	SymbolicName string
	Source       string
	Condition    string
	BatchSize    string
	Description  string
}

// Resource is a struct that contains the information about a resource.
// A resource has a symbolic name, a type, an optional condition,
// an optional API version, optional decorators (@retryOn, @onlyIfNotExists, @nullIfNotFound, @batchSize), and an optional description.
//
// The symbolic name is the name of the resource that is used to reference the resource.
// The type is the type of the resource (e.g. "Microsoft.Network/virtualNetworks").
// APIVersion is the version of the resource type taken from the type string (e.g. "2023-05-01" or "v1.0").
// The condition is the Bicep expression of a conditional deployment (resource ... = if (condition) {...}).
// RetryOn holds the arguments of the @retryOn decorator (e.g. "['ServerError'], 3").
// OnlyIfNotExists indicates whether the resource is annotated with @onlyIfNotExists().
// Existing indicates whether the resource is a reference to an existing resource (declared with the existing keyword).
// NullIfNotFound indicates whether the resource is annotated with @nullIfNotFound().
// BatchSize holds the argument of the @batchSize decorator of a resource loop (e.g. "2").
// The description is an optional description of the resource.
type Resource struct {
	SymbolicName    string
	Type            string
	APIVersion      string
	Condition       string
	RetryOn         string
	OnlyIfNotExists bool
	Existing        bool
	NullIfNotFound  bool
	BatchSize       string
	Description     string
}

// Extension is a struct that contains the information about a Bicep extension (e.g. Microsoft Graph or Kubernetes).
// Alias is the name the extension is declared with in the template ("extension <alias>"),
// Provider is the extension provider (e.g. "MicrosoftGraph"), and Version is the extension version (e.g. "1.0.0").
type Extension struct {
	Alias    string
	Provider string
	Version  string
}

// ParameterStatus is an enum that represents the status of a parameter.
// The status can be either "Required" or "Optional".
type ParameterStatus string

const (
	RequiredParameterStatus ParameterStatus = "Required" // Required indicates that the parameter is required
	OptionalParameterStatus ParameterStatus = "Optional" // Optional indicates that the parameter is optional
)

func (ps ParameterStatus) String() string {
	return string(ps)
}

// Parameter is a struct that contains the information about a parameter.
// A parameter has a name, type, an optional default value, items (for array types), nullable flag,
// optional constraints (allowed values, minLength, maxLength, minValue, maxValue),
// a secure flag, and an optional metadata part.
//
// Secure is set if the parameter is of the ARM type "securestring"/"secureObject" or if its type contains a secure
// value: a user-defined type (also an imported one) that is secure or has a secure property or item, an array of such
// a type, an object with a secure property, and so on. It is also set if the type, or a type it is built from, is derived
// from a resource (resourceInput<'...'>): the compiled template does not say which parts of the resource schema are secret.
// Neither a value nor a default of such a parameter is ever shown.
type Parameter struct {
	Name          string    `json:"-"`
	Type          string    `json:"-"`
	Secure        bool      `json:"-"`
	DefaultValue  any       `json:"defaultValue"`
	Items         *Items    `json:"items"`
	Nullable      bool      `json:"nullable"`
	AllowedValues []any     `json:"allowedValues,omitempty"`
	MinLength     *int      `json:"minLength,omitempty"`
	MaxLength     *int      `json:"maxLength,omitempty"`
	MinValue      *int      `json:"minValue,omitempty"`
	MaxValue      *int      `json:"maxValue,omitempty"`
	Metadata      *Metadata `json:"metadata"`
}

// IsRequired checks if the parameter is required.
// A parameter is considered required if it has no default value and is not nullable.
func (p *Parameter) IsRequired() bool {
	return p.DefaultValue == nil && !p.Nullable
}

// GetStatus returns the status of the parameter.
// If the parameter is required, it returns RequiredParameterStatus.
// If the parameter is optional, it returns OptionalParameterStatus.
func (p *Parameter) GetStatus() ParameterStatus {
	if p.IsRequired() {
		return RequiredParameterStatus
	}
	return OptionalParameterStatus
}

// HasConstraints returns true if the parameter has any constraint decorators.
func (p *Parameter) HasConstraints() bool {
	return len(p.AllowedValues) > 0 ||
		p.MinLength != nil ||
		p.MaxLength != nil ||
		p.MinValue != nil ||
		p.MaxValue != nil
}

// GetDescription returns the description from metadata.
func (p *Parameter) GetDescription() string {
	if p.Metadata != nil && p.Metadata.Description != nil {
		return *p.Metadata.Description
	}
	return ""
}

// UserDefinedDataType (UDDT) is a struct that contains the information about a user defined data type.
// A user defined data type has a name, type, items (for array types), properties, nullable flag,
// optional constraints (minLength, maxLength, minValue, maxValue), export flag,
// a sealed flag (derived from "additionalProperties": false in the ARM definition),
// and an optional metadata part.
type UserDefinedDataType struct {
	Name       string                        `json:"-"`
	Type       string                        `json:"-"`
	Sealed     bool                          `json:"-"`
	Items      *Items                        `json:"items"`
	Properties []UserDefinedDataTypeProperty `json:"-"`
	Nullable   bool                          `json:"nullable"`
	MinLength  *int                          `json:"minLength,omitempty"`
	MaxLength  *int                          `json:"maxLength,omitempty"`
	MinValue   *int                          `json:"minValue,omitempty"`
	MaxValue   *int                          `json:"maxValue,omitempty"`
	Exportable bool                          `json:"-"`
	Metadata   *Metadata                     `json:"metadata"`
}

// IsExportable returns true if the user-defined data type is marked as exportable.
func (u *UserDefinedDataType) IsExportable() bool {
	return u.Metadata != nil && u.Metadata.Export != nil && *u.Metadata.Export
}

// UserDefinedDataTypeProperty is a struct that contains the information about a property of a user defined data type.
// A property has a name, type, an optional default value, items (for array types), nullable flag,
// optional constraints (allowed values, minLength, maxLength, minValue, maxValue)
// and an optional metadata part.
type UserDefinedDataTypeProperty struct {
	Name          string    `json:"-"`
	Type          string    `json:"-"`
	Items         *Items    `json:"items"`
	Nullable      bool      `json:"nullable"`
	AllowedValues []any     `json:"allowedValues,omitempty"`
	MinLength     *int      `json:"minLength,omitempty"`
	MaxLength     *int      `json:"maxLength,omitempty"`
	MinValue      *int      `json:"minValue,omitempty"`
	MaxValue      *int      `json:"maxValue,omitempty"`
	Metadata      *Metadata `json:"metadata"`
}

// UserDefinedFunction (UDF) is a struct that contains the information about a user defined function.
// A user defined function has a name, a list of parameters, an output, an export flag,
// and an optional metadata part.
type UserDefinedFunction struct {
	Name       string      `json:"-"`
	Parameters []Parameter `json:"parameters"`
	Output     Output      `json:"output"`
	Exportable bool        `json:"-"`
	Metadata   *Metadata   `json:"metadata"`
}

// IsExportable returns true if the user-defined function is marked as exportable.
func (u *UserDefinedFunction) IsExportable() bool {
	return u.Metadata != nil && u.Metadata.Export != nil && *u.Metadata.Export
}

// Variable is a struct that contains the information about a variable.
// A variable has a name, a value, an export flag, and an optional description.
//
// The name is the name of the variable.
// The value is the value of the variable.
// The export flag is derived from the template-level metadata item "__bicep_exported_variables!",
// which lists the variables annotated with @export().
// The description is an optional description of the variable.
type Variable struct {
	Name        string `json:"-"`
	Value       any    `json:"-"`
	Exportable  bool   `json:"-"`
	Description string `json:"-"`
}

// Output is a struct that contains the information about an output.
// An output has a name, type, items (for array types), nullable flag,
// optional constraints (minLength, maxLength, minValue, maxValue),
// a secure flag (derived from the ARM type "securestring"/"secureObject"),
// and an optional metadata part.
type Output struct {
	Name      string    `json:"-"`
	Type      string    `json:"-"`
	Secure    bool      `json:"-"`
	Items     *Items    `json:"items"`
	Nullable  bool      `json:"nullable"`
	MinLength *int      `json:"minLength,omitempty"`
	MaxLength *int      `json:"maxLength,omitempty"`
	MinValue  *int      `json:"minValue,omitempty"`
	MaxValue  *int      `json:"maxValue,omitempty"`
	Metadata  *Metadata `json:"metadata"`
}

// Template is a struct that contains the information about a Bicep template.
//
// A template has a list of: modules, resources, parameters, user defined data types,
// user defined functions, variables, outputs and an optional metadata part.
type Template struct {
	FileName             string                `json:"-"`
	Modules              []Module              `json:"-"`
	Resources            []Resource            `json:"-"`
	Extensions           []Extension           `json:"-"`
	Parameters           []Parameter           `json:"-"`
	UserDefinedDataTypes []UserDefinedDataType `json:"-"`
	UserDefinedFunctions []UserDefinedFunction `json:"-"`
	Variables            []Variable            `json:"-"`
	Outputs              []Output              `json:"-"`
	Metadata             *Metadata             `json:"metadata"`
	// Graph is the deployment graph of the template. It is nil unless the dependencies section was requested
	// and the engine could provide it.
	Graph *DeploymentGraph `json:"-"`
	// ParamFiles are the .bicepparam files that target the template. It is only filled if the parameter-files section was requested.
	ParamFiles []ParamFile `json:"-"`
	// DefinitionNames maps the original name of a definition (the key under "definitions", e.g. "_1.sizeT")
	// to the name it is displayed under (e.g. "sizeT") for the definitions whose compiler namespace was stripped.
	// It is nil if no definition was renamed. References to definitions that are not listed keep their original name.
	DefinitionNames map[string]string `json:"-"`
}

// Section is an enum that represents the different sections of the generated Markdown file.
type Section string

const (
	DescriptionSection          Section = "description"
	UsageSection                Section = "usage"
	ModulesSection              Section = "modules"
	ResourcesSection            Section = "resources"
	DependenciesSection         Section = "dependencies"
	ExtensionsSection           Section = "extensions"
	ParametersSection           Section = "parameters"
	ParameterFilesSection       Section = "parameter-files"
	UserDefinedDataTypesSection Section = "uddts"
	UserDefinedFunctionsSection Section = "udfs"
	VariablesSection            Section = "variables"
	OutputsSection              Section = "outputs"
)

// The JSON schema keywords that the types package looks at: object properties, array items and dictionary values.
const (
	propertiesKeyword           = "properties"
	itemsKeyword                = "items"
	additionalPropertiesKeyword = "additionalProperties"
)

// allSections lists every valid Section.
var allSections = []Section{
	DescriptionSection,
	UsageSection,
	ModulesSection,
	ResourcesSection,
	DependenciesSection,
	ExtensionsSection,
	ParametersSection,
	ParameterFilesSection,
	UserDefinedDataTypesSection,
	UserDefinedFunctionsSection,
	VariablesSection,
	OutputsSection,
}

// ParseSectionFromString converts a string to its corresponding Section enum value.
func ParseSectionFromString(str string) (Section, error) {
	section := Section(strings.ToLower(str))
	if !slices.Contains(allSections, section) {
		return "", fmt.Errorf("%w: %q", ErrInvalidSection, str)
	}
	return section, nil
}

// String returns the string representation of a Section.
func (s Section) String() string {
	return string(s)
}
