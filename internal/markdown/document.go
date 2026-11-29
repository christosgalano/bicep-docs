package markdown

import (
	"bytes"
	stdjson "encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	json "github.com/json-iterator/go"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// definitionsPrefix is the prefix of a reference to a user-defined type in an ARM template.
const definitionsPrefix = "#/definitions/"

// jsonIndent is the indentation of the JSON output.
const jsonIndent = "  "

// documentSections maps every section to the function that populates the corresponding part of the document.
var documentSections = map[types.Section]func(*types.Document, *types.Template){
	types.DescriptionSection:          fillDescription,
	types.UsageSection:                fillUsage,
	types.ModulesSection:              fillModules,
	types.ResourcesSection:            fillResources,
	types.DependenciesSection:         fillDependencies,
	types.ExtensionsSection:           fillExtensions,
	types.ParametersSection:           fillParameters,
	types.ParameterFilesSection:       fillParameterFiles,
	types.UserDefinedDataTypesSection: fillTypes,
	types.UserDefinedFunctionsSection: fillFunctions,
	types.VariablesSection:            fillVariables,
	types.OutputsSection:              fillOutputs,
}

// BuildDocument builds the documentation model of a template (see types.Document).
//
// Only the sections listed in opts.Sections are populated, and only if they have content, exactly as the
// Markdown rendering shows them; opts.NoTitle leaves the title empty. A nil opts is treated as the zero Options.
// Returns an error if the template is nil or a section is invalid.
func BuildDocument(t *types.Template, opts *types.Options) (*types.Document, error) {
	if t == nil {
		return nil, ErrNilTemplate
	}
	if opts == nil {
		opts = &types.Options{}
	}

	doc := &types.Document{SchemaVersion: types.SchemaVersion}
	if !opts.NoTitle {
		doc.Title = templateTitle(t, opts.TitleBase)
	}
	for _, section := range opts.Sections {
		fill, ok := documentSections[section]
		if !ok {
			return nil, fmt.Errorf("invalid section: %s", section)
		}
		fill(doc, t)
	}
	return doc, nil
}

// RenderJSON renders the document as JSON indented by two spaces, with a trailing line break.
// Fields appear in the order of the declaration of the types and map keys are sorted, so the output is deterministic.
// Characters such as '<' and '>' are not escaped, so that Bicep expressions stay readable.
//
// The document is encoded compactly and indented afterwards: json-iterator does not indent the arrays and objects
// nested in an interface value (the default of a parameter) correctly.
func RenderJSON(doc *types.Document) (string, error) {
	var compact bytes.Buffer
	encoder := json.ConfigCompatibleWithStandardLibrary.NewEncoder(&compact)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(doc); err != nil {
		return "", fmt.Errorf("failed to encode JSON: %w", err)
	}

	var indented bytes.Buffer
	if err := stdjson.Indent(&indented, bytes.TrimSuffix(compact.Bytes(), []byte("\n")), "", jsonIndent); err != nil {
		return "", fmt.Errorf("failed to indent JSON: %w", err)
	}
	indented.WriteByte('\n')
	return indented.String(), nil
}

func fillDescription(doc *types.Document, t *types.Template) {
	if t.Metadata != nil && t.Metadata.Description != nil {
		doc.Description = *t.Metadata.Description
	}
}

func fillUsage(doc *types.Document, t *types.Template) {
	snippet, notes := usageExample(t)
	for i := range notes {
		notes[i] = strings.TrimPrefix(notes[i], usageNotePrefix)
	}
	doc.Usage = &types.DocUsage{Snippet: snippet, Notes: notes}
}

func fillModules(doc *types.Document, t *types.Template) {
	for _, m := range t.Modules {
		doc.Modules = append(doc.Modules, types.DocModule(m))
	}
}

func fillResources(doc *types.Document, t *types.Template) {
	for i := range t.Resources {
		r := &t.Resources[i]
		doc.Resources = append(doc.Resources, types.DocResource{
			SymbolicName: r.SymbolicName, Type: r.Type, APIVersion: r.APIVersion, DocsURL: resourceDocsURL(r),
			Existing: r.Existing, NullIfNotFound: r.NullIfNotFound, BatchSize: r.BatchSize, Condition: r.Condition,
			RetryOn: r.RetryOn, OnlyIfNotExists: r.OnlyIfNotExists, Description: r.Description,
		})
	}
}

// fillDependencies sets the deployment graph like the dependencies section does: only the nodes that take part in an edge,
// and nothing if there is no edge.
func fillDependencies(doc *types.Document, t *types.Template) {
	if t.Graph == nil {
		return
	}
	edges := sortedEdges(t.Graph.Edges)
	if len(edges) == 0 {
		return
	}

	deps := &types.DocDependencies{}
	for _, n := range edgeNodes(t.Graph.Nodes, edges) {
		deps.Nodes = append(deps.Nodes, types.DocNode{Name: n.Name, Type: n.Type, Module: n.Module, Existing: n.Existing, Source: n.Source})
	}
	for _, e := range edges {
		deps.Edges = append(deps.Edges, types.DocEdge(e))
	}
	doc.Dependencies = deps
}

func fillExtensions(doc *types.Document, t *types.Template) {
	for _, e := range t.Extensions {
		doc.Extensions = append(doc.Extensions, types.DocExtension(e))
	}
}

func fillParameters(doc *types.Document, t *types.Template) {
	for i := range t.Parameters {
		p := &t.Parameters[i]
		value, bicep := parameterDefault(p)
		allowed := p.AllowedValues
		if p.Secure {
			allowed = nil // The allowed values of a secure parameter are values it may have.
		}
		doc.Parameters = append(doc.Parameters, types.DocParameter{
			Name: p.Name, Type: documentType(p.Type, p.Items, t.DefinitionNames), Required: p.IsRequired(), Nullable: p.Nullable,
			Secure: p.Secure, Description: rawDescription(p.Metadata), DefaultValue: value, DefaultBicep: bicep,
			AllowedValues: allowed, MinLength: p.MinLength, MaxLength: p.MaxLength, MinValue: p.MinValue, MaxValue: p.MaxValue,
		})
	}
}

// parameterDefault returns the default of a parameter as a decoded JSON value and in Bicep syntax.
// A required parameter has none; a nullable parameter without a default value defaults to null.
// The default of a secure parameter is never returned.
func parameterDefault(p *types.Parameter) (value any, bicep string) {
	switch {
	case hidesDefault(p):
		return nil, ""
	case p.DefaultValue != nil:
		return p.DefaultValue, toBicepLiteral(p.DefaultValue, 0)
	case p.Nullable:
		return nil, nullLiteral
	default:
		return nil, ""
	}
}

// fillParameterFiles lists the values the parameter files assign to the parameters of the template.
// The expression of a secure parameter (one that is or contains a secure value) is never copied (see paramCell).
func fillParameterFiles(doc *types.Document, t *types.Template) {
	if len(t.ParamFiles) == 0 {
		return
	}

	dir := filepath.Dir(t.FileName)
	columns := paramColumns(t)
	files := &types.DocParamFiles{Files: make([]string, len(columns))}
	for i, c := range columns {
		files.Files[i] = c.path
	}
	for i := range t.Parameters {
		p := &t.Parameters[i]
		row := types.DocParamFileRow{Name: p.Name}
		for _, c := range columns {
			v, ok := c.values[p.Name]
			if !ok {
				continue
			}
			value := types.DocParamFileValue{File: c.path, Secure: p.Secure}
			if !p.Secure {
				value.Value = v.Expression
			}
			if v.InheritedFrom != "" {
				value.InheritedFrom = relSlashPath(dir, v.InheritedFrom)
			}
			row.Values = append(row.Values, value)
		}
		files.Parameters = append(files.Parameters, row)
	}
	doc.ParameterFiles = files
}

func fillTypes(doc *types.Document, t *types.Template) {
	for i := range t.UserDefinedDataTypes {
		u := &t.UserDefinedDataTypes[i]
		dt := types.DocType{
			Name: u.Name, Type: documentType(u.Type, u.Items, t.DefinitionNames), Description: rawDescription(u.Metadata),
			Nullable: u.Nullable, Sealed: u.Sealed, Exportable: u.IsExportable(), Source: u.Metadata.ImportedSource(),
			MinLength: u.MinLength, MaxLength: u.MaxLength, MinValue: u.MinValue, MaxValue: u.MaxValue,
		}
		for j := range u.Properties {
			p := &u.Properties[j]
			dt.Properties = append(dt.Properties, types.DocProperty{
				Name: p.Name, Type: documentType(p.Type, p.Items, t.DefinitionNames), Description: rawDescription(p.Metadata),
				Nullable: p.Nullable, AllowedValues: p.AllowedValues,
				MinLength: p.MinLength, MaxLength: p.MaxLength, MinValue: p.MinValue, MaxValue: p.MaxValue,
			})
		}
		doc.UserDefinedTypes = append(doc.UserDefinedTypes, dt)
	}
}

func fillFunctions(doc *types.Document, t *types.Template) {
	for i := range t.UserDefinedFunctions {
		f := &t.UserDefinedFunctions[i]
		df := types.DocFunction{
			Name: f.Name, Description: rawDescription(f.Metadata), Exportable: f.IsExportable(), Source: f.Metadata.ImportedSource(),
			OutputType: documentType(f.Output.Type, f.Output.Items, t.DefinitionNames),
		}
		for j := range f.Parameters {
			p := &f.Parameters[j]
			name := ""
			if p.Metadata != nil && p.Metadata.Name != nil {
				name = *p.Metadata.Name
			}
			df.Parameters = append(df.Parameters, types.DocFunctionParam{Name: name, Type: documentType(p.Type, p.Items, t.DefinitionNames)})
		}
		doc.UserDefinedFunctions = append(doc.UserDefinedFunctions, df)
	}
}

func fillVariables(doc *types.Document, t *types.Template) {
	for _, v := range t.Variables {
		doc.Variables = append(doc.Variables, types.DocVariable{Name: v.Name, Description: v.Description, Exportable: v.Exportable})
	}
}

func fillOutputs(doc *types.Document, t *types.Template) {
	for i := range t.Outputs {
		o := &t.Outputs[i]
		doc.Outputs = append(doc.Outputs, types.DocOutput{
			Name: o.Name, Type: documentType(o.Type, o.Items, t.DefinitionNames), Nullable: o.Nullable, Secure: o.Secure,
			Description: rawDescription(o.Metadata),
			MinLength:   o.MinLength, MaxLength: o.MaxLength, MinValue: o.MinValue, MaxValue: o.MaxValue,
		})
	}
}

// rawDescription returns the description of the metadata as is (the Markdown tables replace line breaks).
func rawDescription(metadata *types.Metadata) string {
	if metadata == nil || metadata.Description == nil {
		return ""
	}
	return *metadata.Description
}

// documentType returns the type as the document expresses it: like extractType, but plain text.
// The security flag is dropped (it is a field of its own), a user-defined type is its name without the "(uddt)" tag,
// and an array is the type of its items followed by "[]".
func documentType(t string, items *types.Items, definitionNames map[string]string) string {
	switch strings.ToLower(t) {
	case secureStringType:
		return stringType
	case secureObjectType:
		return objectType
	}
	if name, ok := referencedType(t, definitionNames); ok {
		return name
	}
	if t == arrayType && items != nil {
		switch {
		case items.Type != nil:
			return *items.Type + "[]"
		case items.Ref != nil:
			name, _ := referencedType(*items.Ref, definitionNames)
			if name == "" {
				name = *items.Ref
			}
			return name + "[]"
		}
	}
	return t
}

// referencedType returns the display name of the user-defined type that ref ("#/definitions/<name>") refers to.
// It reports ok as false if ref is not such a reference.
func referencedType(ref string, definitionNames map[string]string) (name string, ok bool) {
	if !strings.HasPrefix(ref, definitionsPrefix) {
		return "", false
	}
	return definitionName(ref[strings.LastIndex(ref, "/")+1:], definitionNames), true
}
