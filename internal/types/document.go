package types

// SchemaVersion is the version of the Document model.
//
// Within a schema version, changes are additive only: fields may be added, but none is renamed, removed or
// changes its meaning. Such a change bumps the version.
const SchemaVersion = 1

// Document is the versioned documentation model of a template. It is what `--format json` prints and
// what custom templates (`--template`) are executed with, so both see the same field names (the JSON keys).
//
// It mirrors the sections of the Markdown documentation: only the sections that were selected (and that have
// content) are populated, the others are omitted. Fields appear in the order of the declaration below and
// slices keep the order of the Markdown tables, so that the output is deterministic.
type Document struct {
	SchemaVersion int `json:"schemaVersion"`
	// Title is the metadata name of the template or else its file path; it is empty if titles are disabled (--no-title).
	Title                string           `json:"title,omitempty"`
	Description          string           `json:"description,omitempty"`
	Usage                *DocUsage        `json:"usage,omitempty"`
	Modules              []DocModule      `json:"modules,omitempty"`
	Resources            []DocResource    `json:"resources,omitempty"`
	Dependencies         *DocDependencies `json:"dependencies,omitempty"`
	Extensions           []DocExtension   `json:"extensions,omitempty"`
	Parameters           []DocParameter   `json:"parameters,omitempty"`
	ParameterFiles       *DocParamFiles   `json:"parameterFiles,omitempty"`
	UserDefinedTypes     []DocType        `json:"userDefinedTypes,omitempty"`
	UserDefinedFunctions []DocFunction    `json:"userDefinedFunctions,omitempty"`
	Variables            []DocVariable    `json:"variables,omitempty"`
	Outputs              []DocOutput      `json:"outputs,omitempty"`
}

// DocUsage is the usage example of a template.
// Snippet is the Bicep code of a module declaration that uses the template (without a code fence);
// Notes are the remarks that go with it in the Markdown documentation.
type DocUsage struct {
	Snippet string   `json:"snippet"`
	Notes   []string `json:"notes,omitempty"`
}

// DocModule is a module of the template. See Module for the meaning of the fields.
type DocModule struct {
	SymbolicName string `json:"symbolicName"`
	Source       string `json:"source"`
	Condition    string `json:"condition,omitempty"`
	BatchSize    string `json:"batchSize,omitempty"`
	Description  string `json:"description,omitempty"`
}

// DocResource is a resource of the template. See Resource for the meaning of the fields.
// DocsURL is the link to the reference documentation of the resource type, if there is one.
type DocResource struct {
	SymbolicName    string `json:"symbolicName"`
	Type            string `json:"type"`
	APIVersion      string `json:"apiVersion,omitempty"`
	DocsURL         string `json:"docsUrl,omitempty"`
	Existing        bool   `json:"existing,omitempty"`
	NullIfNotFound  bool   `json:"nullIfNotFound,omitempty"`
	BatchSize       string `json:"batchSize,omitempty"`
	Condition       string `json:"condition,omitempty"`
	RetryOn         string `json:"retryOn,omitempty"`
	OnlyIfNotExists bool   `json:"onlyIfNotExists,omitempty"`
	Description     string `json:"description,omitempty"`
}

// DocDependencies is the deployment graph of the template: the nodes that take part in an edge, sorted by name,
// and the edges, sorted by (from, to). An edge points from a dependency to its dependent, i.e. in deployment order.
type DocDependencies struct {
	Nodes []DocNode `json:"nodes"`
	Edges []DocEdge `json:"edges"`
}

// DocNode is a resource or module of the deployment graph. See GraphNode.
type DocNode struct {
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Module   bool   `json:"module,omitempty"`
	Existing bool   `json:"existing,omitempty"`
	Source   string `json:"source,omitempty"`
}

// DocEdge is a dependency of the deployment graph. See GraphEdge.
type DocEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// DocExtension is a Bicep extension of the template. See Extension.
type DocExtension struct {
	Alias    string `json:"alias"`
	Provider string `json:"provider"`
	Version  string `json:"version"`
}

// DocParameter is a parameter of the template.
//
// Type is the Bicep type without the security flag (the ARM types "securestring" and "secureObject" are
// "string" and "object" with Secure set): a primitive type, the name of a user-defined type, or an array
// ("string[]", "myType[]"). Required parameters have no default. For the others, DefaultValue is the default
// as a decoded JSON value and DefaultBicep the same in Bicep syntax; a nullable parameter without a default
// has no DefaultValue and the DefaultBicep "null".
//
// Secure is also set if the type contains a secure value (a user-defined type with a secure property, an array
// of secure items, ...). The default of a secure parameter is never included: it has neither DefaultValue nor DefaultBicep.
type DocParameter struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Required      bool   `json:"required"`
	Nullable      bool   `json:"nullable,omitempty"`
	Secure        bool   `json:"secure,omitempty"`
	Description   string `json:"description,omitempty"`
	DefaultValue  any    `json:"defaultValue,omitempty"`
	DefaultBicep  string `json:"defaultBicep,omitempty"`
	AllowedValues []any  `json:"allowedValues,omitempty"`
	MinLength     *int   `json:"minLength,omitempty"`
	MaxLength     *int   `json:"maxLength,omitempty"`
	MinValue      *int   `json:"minValue,omitempty"`
	MaxValue      *int   `json:"maxValue,omitempty"`
}

// DocParamFiles are the parameter files that target the template.
// Files are their paths relative to the template (forward slashes), sorted; Parameters has one row per
// parameter of the template, in the order of the parameters.
type DocParamFiles struct {
	Files      []string          `json:"files"`
	Parameters []DocParamFileRow `json:"parameters"`
}

// DocParamFileRow lists the values that the parameter files assign to a parameter, in the order of Files.
// Files that do not set the parameter are not listed.
type DocParamFileRow struct {
	Name   string              `json:"name"`
	Values []DocParamFileValue `json:"values,omitempty"`
}

// DocParamFileValue is the assignment of a parameter in a parameter file.
//
// Value is the source text of the assignment (not evaluated). The value of a secure parameter is never
// included: Secure is set instead. InheritedFrom is the extended file the assignment comes from (relative to the template).
type DocParamFileValue struct {
	File          string `json:"file"`
	Value         string `json:"value,omitempty"`
	Secure        bool   `json:"secure,omitempty"`
	InheritedFrom string `json:"inheritedFrom,omitempty"`
}

// DocType is a user-defined type. Type is expressed like DocParameter.Type.
// Source is the template the type was imported from; it is empty for types declared in the template itself.
type DocType struct {
	Name        string        `json:"name"`
	Type        string        `json:"type"`
	Description string        `json:"description,omitempty"`
	Nullable    bool          `json:"nullable,omitempty"`
	Sealed      bool          `json:"sealed,omitempty"`
	Exportable  bool          `json:"exportable,omitempty"`
	Source      string        `json:"source,omitempty"`
	MinLength   *int          `json:"minLength,omitempty"`
	MaxLength   *int          `json:"maxLength,omitempty"`
	MinValue    *int          `json:"minValue,omitempty"`
	MaxValue    *int          `json:"maxValue,omitempty"`
	Properties  []DocProperty `json:"properties,omitempty"`
}

// DocProperty is a property of an object user-defined type.
type DocProperty struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Description   string `json:"description,omitempty"`
	Nullable      bool   `json:"nullable,omitempty"`
	AllowedValues []any  `json:"allowedValues,omitempty"`
	MinLength     *int   `json:"minLength,omitempty"`
	MaxLength     *int   `json:"maxLength,omitempty"`
	MinValue      *int   `json:"minValue,omitempty"`
	MaxValue      *int   `json:"maxValue,omitempty"`
}

// DocFunction is a user-defined function. Source is the template the function was imported from; it is empty
// for functions declared in the template itself.
type DocFunction struct {
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	Exportable  bool               `json:"exportable,omitempty"`
	Source      string             `json:"source,omitempty"`
	Parameters  []DocFunctionParam `json:"parameters,omitempty"`
	OutputType  string             `json:"outputType"`
}

// DocFunctionParam is a parameter of a user-defined function. Name is empty if the compiler did not report it.
type DocFunctionParam struct {
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
}

// DocVariable is a variable of the template.
type DocVariable struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Exportable  bool   `json:"exportable,omitempty"`
}

// DocOutput is an output of the template. Type is expressed like DocParameter.Type.
type DocOutput struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Nullable    bool   `json:"nullable,omitempty"`
	Secure      bool   `json:"secure,omitempty"`
	Description string `json:"description,omitempty"`
	MinLength   *int   `json:"minLength,omitempty"`
	MaxLength   *int   `json:"maxLength,omitempty"`
	MinValue    *int   `json:"minValue,omitempty"`
	MaxValue    *int   `json:"maxValue,omitempty"`
}
