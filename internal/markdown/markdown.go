package markdown

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// HeaderType represents the type of header in a Markdown document.
type HeaderType int

const (
	H1 HeaderType = iota + 1 // H1 represents a level 1 header (#)
	H2                       // H2 represents a level 2 header (##)
	H3                       // H3 represents a level 3 header (###)
)

const (
	flagYes         = "Yes"        // Shared value for all boolean flag columns (Sealed, Exportable).
	conditionHeader = "Condition"  // Header of the conditional-deployment column in the modules/resources tables.
	batchSizeHeader = "Batch Size" // Header of the @batchSize column in the modules/resources tables.

	apiVersionHeader     = "API Version"       // Header of the API version column in the resources table.
	existingHeader       = "Existing"          // Header of the existing-resource column in the resources table.
	nullIfNotFoundHeader = "Null If Not Found" // Header of the null-if-not-found column in the resources table.

	graphNamespace   = "Microsoft.Graph" // Resource type namespace of the Microsoft Graph extension.
	graphBetaVersion = "beta"            // Beta API version of Microsoft Graph, which is also the name of its reference view.
	graphV1Version   = "v1.0"            // Stable API version of Microsoft Graph.

	// ARM types that are special to the documentation.
	secureStringType = "securestring"
	secureObjectType = "secureobject" // Lower case: the type is compared case-insensitively.
	stringType       = "string"
	objectType       = "object"
	arrayType        = "array"

	usageParamsIndent = 2      // Nesting level of the parameters inside the module block of the usage example.
	usageBlockIndent  = "    " // Indentation of the parameters inside the module block of the usage example.

	// Text that replaces the default value of a secure parameter in the usage example (shown as a comment).
	usageSecureDefault = "(secure default hidden)"

	// Prefix of the notes that follow the usage example (a Markdown block quote).
	usageNotePrefix = "> Note: "

	// Note appended to the usage example when a default value is shown as a quoted ARM expression.
	usageFallbackNote = usageNotePrefix + "Default values shown as '[...]' are ARM template expressions that could not be converted to Bicep syntax."

	// Note appended to the usage example when parameters are commented out because their default uses utcNow() or newGuid().
	usageDefaultOnlyNote = usageNotePrefix + "Commented-out parameters have defaults that use utcNow() or newGuid(), " +
		"which Bicep only allows in parameter default values; omit them to use the default."
)

// graphViews maps a Microsoft Graph API version to the view of the Microsoft Graph Bicep reference.
var graphViews = map[string]string{graphV1Version: "1.0", graphBetaVersion: graphBetaVersion}

// String returns the string representation of the HeaderType.
func (h HeaderType) String() string {
	switch h {
	case H1:
		return "#"
	case H2:
		return "##" //nolint:goconst // Ignore the duplication of the return value.
	case H3:
		return "###"
	default:
		return "##" // Default to H2 if invalid
	}
}

// MarkdownTable represents a table in a Markdown document.
// It contains a title, header type, headers, and rows.
type MarkdownTable struct {
	Title      string
	HeaderType HeaderType
	Headers    []string
	Rows       [][]string
}

// NewMarkdownTable creates a new MarkdownTable with the specified title, header type, headers, and rows.
// If headerType is invalid, it defaults to H2.
// If headers is nil or empty, it returns nil.
// If rows is nil, it defaults to an empty slice.
func NewMarkdownTable(title string, headerType HeaderType, headers []string, rows [][]string) *MarkdownTable {
	if len(headers) == 0 {
		return nil
	}

	if headerType < H1 || headerType > H3 {
		headerType = H2
	}

	if rows == nil {
		rows = [][]string{}
	}

	return &MarkdownTable{
		Title:      title,
		HeaderType: headerType,
		Headers:    headers,
		Rows:       rows,
	}
}

// String returns the string representation of the MarkdownTable.
// It generates the table headers and rows and returns them as a single string.
func (table *MarkdownTable) String() string {
	var builder strings.Builder

	// Add title with proper header level
	builder.WriteString(fmt.Sprintf("%s %s\n\n", table.HeaderType.String(), table.Title))

	// Add table headers
	builder.WriteString(generateTableHeaders(table.Headers))

	// Add table rows
	for _, row := range table.Rows {
		builder.WriteString(generateTableRow(row))
	}

	return builder.String()
}

// generateTableHeaders generates the markdown table headers based on the given slice of headers.
// It returns a string containing the markdown table headers.
func generateTableHeaders(headers []string) string {
	var builder strings.Builder
	for _, header := range headers {
		builder.WriteString(fmt.Sprintf("| %s ", header))
	}
	builder.WriteString("|\n")
	for i := 0; i < len(headers); i++ {
		builder.WriteString("| --- ")
	}
	builder.WriteString("|\n")
	return builder.String()
}

// generateTableRow generates a markdown table row based on the given slice of strings.
// Each string in the slice represents a column in the table row.
// The generated table row is returned as a string.
func generateTableRow(row []string) string {
	var builder strings.Builder
	for _, column := range row {
		builder.WriteString(fmt.Sprintf("| %s ", column))
	}
	builder.WriteString("|\n")
	return builder.String()
}

// moduleColumns holds which optional columns of the modules table are shown.
type moduleColumns struct {
	condition bool
	batchSize bool
}

// newModuleColumns reports which optional columns are used by at least one of the modules.
func newModuleColumns(modules []types.Module) moduleColumns {
	var cols moduleColumns
	for i := range modules {
		cols.condition = cols.condition || modules[i].Condition != ""
		cols.batchSize = cols.batchSize || modules[i].BatchSize != ""
	}
	return cols
}

// headers returns the headers of the modules table for the shown columns.
func (c moduleColumns) headers() []string {
	headers := []string{"Symbolic Name", sourceHeader}
	if c.condition {
		headers = append(headers, conditionHeader)
	}
	if c.batchSize {
		headers = append(headers, batchSizeHeader)
	}
	return append(headers, "Description")
}

// generateModulesSection converts a template's modules into a markdown table.
// If the template has no modules, it returns an empty string.
// The table headers are "Symbolic Name", "Source", and "Description".
// "Condition" and "Batch Size" columns are added after "Source" if at least one module uses the corresponding construct.
// If an error occurs, it is returned along with an empty string.
func generateModulesSection(template *types.Template) (string, error) {
	if len(template.Modules) == 0 {
		return "", nil
	}

	cols := newModuleColumns(template.Modules)
	rows := make([][]string, len(template.Modules))
	for i := range template.Modules {
		rows[i] = moduleRow(&template.Modules[i], cols)
	}
	return NewMarkdownTable("Modules", H2, cols.headers(), rows).String(), nil
}

// moduleRow builds the markdown table row of a single module.
// The condition and batch size columns are included only when the corresponding flag is set in cols.
func moduleRow(module *types.Module, cols moduleColumns) []string {
	description := strings.ReplaceAll(module.Description, "\r\n", "\n")
	description = strings.ReplaceAll(description, "\n", "<br>")

	row := []string{module.SymbolicName, module.Source}
	if cols.condition {
		row = append(row, formatBicepExpression(module.Condition))
	}
	if cols.batchSize {
		row = append(row, module.BatchSize)
	}
	return append(row, description)
}

// resourceColumns holds which optional columns of the resources table are shown.
type resourceColumns struct {
	apiVersion      bool
	condition       bool
	retryOn         bool
	onlyIfNotExists bool
	existing        bool
	nullIfNotFound  bool
	batchSize       bool
}

// newResourceColumns reports which optional columns are used by at least one of the resources.
func newResourceColumns(resources []types.Resource) resourceColumns {
	var cols resourceColumns
	for i := range resources {
		cols.apiVersion = cols.apiVersion || resources[i].APIVersion != ""
		cols.condition = cols.condition || resources[i].Condition != ""
		cols.retryOn = cols.retryOn || resources[i].RetryOn != ""
		cols.onlyIfNotExists = cols.onlyIfNotExists || resources[i].OnlyIfNotExists
		cols.existing = cols.existing || resources[i].Existing
		cols.nullIfNotFound = cols.nullIfNotFound || resources[i].NullIfNotFound
		cols.batchSize = cols.batchSize || resources[i].BatchSize != ""
	}
	return cols
}

// headers returns the headers of the resources table for the shown columns.
func (c resourceColumns) headers() []string {
	headers := []string{"Symbolic Name", "Type"}
	optional := []struct {
		show   bool
		header string
	}{
		{c.apiVersion, apiVersionHeader},
		{c.condition, conditionHeader},
		{c.retryOn, "Retry On"},
		{c.onlyIfNotExists, "Only If Not Exists"},
		{c.existing, existingHeader},
		{c.nullIfNotFound, nullIfNotFoundHeader},
		{c.batchSize, batchSizeHeader},
	}
	for _, column := range optional {
		if column.show {
			headers = append(headers, column.header)
		}
	}
	return append(headers, "Description")
}

// generateResourcesSection converts a template's resources into a markdown table.
// If the template has no resources, it returns an empty string.
// The table headers are "Symbolic Name", "Type", and "Description".
// "API Version", "Condition", "Retry On", "Only If Not Exists", "Existing", "Null If Not Found", and "Batch Size"
// columns are added after "Type" if at least one resource uses the corresponding construct.
// If an error occurs, it is returned along with an empty string.
func generateResourcesSection(template *types.Template) (string, error) {
	if len(template.Resources) == 0 {
		return "", nil
	}

	cols := newResourceColumns(template.Resources)
	rows := make([][]string, len(template.Resources))
	for i := range template.Resources {
		rows[i] = resourceRow(&template.Resources[i], cols)
	}
	return NewMarkdownTable("Resources", H2, cols.headers(), rows).String(), nil
}

// resourceRow builds the markdown table row of a single resource.
// The API version, condition, decorator, existing, and batch size columns are included only when the corresponding flag is set in cols.
func resourceRow(resource *types.Resource, cols resourceColumns) []string {
	typeLink := resourceTypeLink(resource)
	description := strings.ReplaceAll(resource.Description, "\r\n", "\n")
	description = strings.ReplaceAll(description, "\n", "<br>")

	row := []string{resource.SymbolicName, typeLink}
	if cols.apiVersion {
		row = append(row, resource.APIVersion)
	}
	if cols.condition {
		row = append(row, formatBicepExpression(resource.Condition))
	}
	if cols.retryOn {
		row = append(row, formatBicepExpression(resource.RetryOn))
	}
	if cols.onlyIfNotExists {
		row = append(row, yesOrEmpty(resource.OnlyIfNotExists))
	}
	if cols.existing {
		row = append(row, yesOrEmpty(resource.Existing))
	}
	if cols.nullIfNotFound {
		row = append(row, yesOrEmpty(resource.NullIfNotFound))
	}
	if cols.batchSize {
		row = append(row, resource.BatchSize)
	}
	return append(row, description)
}

// resourceTypeLink renders the type of a resource as a link to its reference documentation (see resourceDocsURL).
// Types without a documentation URL are rendered as plain text.
func resourceTypeLink(resource *types.Resource) string {
	url := resourceDocsURL(resource)
	if url == "" {
		return resource.Type
	}
	return fmt.Sprintf("[%s](%s)", resource.Type, url)
}

// resourceDocsURL returns the URL of the reference documentation of the type of a resource.
// ARM resource types link to the Azure resource reference, Microsoft Graph types to the Microsoft Graph Bicep reference
// (the view depends on the API version, "v1.0" or "beta").
// Types of other extensions, which have no documentation URL pattern, have none: the result is empty.
func resourceDocsURL(resource *types.Resource) string {
	namespace, _, _ := strings.Cut(resource.Type, "/")
	if !strings.Contains(namespace, ".") {
		return ""
	}
	if !strings.EqualFold(namespace, graphNamespace) {
		return "https://learn.microsoft.com/en-us/azure/templates/" + strings.ToLower(resource.Type)
	}

	view, ok := graphViews[resource.APIVersion]
	if !ok {
		return ""
	}
	name := resource.Type[strings.LastIndex(resource.Type, "/")+1:]
	return fmt.Sprintf("https://learn.microsoft.com/graph/templates/bicep/reference/%s?view=graph-bicep-%s", strings.ToLower(name), view)
}

// generateExtensionsSection converts a template's extensions into a markdown table.
// If the template has no extensions, it returns an empty string.
// The table headers are "Alias", "Provider", and "Version".
func generateExtensionsSection(template *types.Template) (string, error) {
	if len(template.Extensions) == 0 {
		return "", nil
	}

	rows := make([][]string, len(template.Extensions))
	for i, extension := range template.Extensions {
		rows[i] = []string{extension.Alias, extension.Provider, extension.Version}
	}
	return NewMarkdownTable("Extensions", H2, []string{"Alias", "Provider", "Version"}, rows).String(), nil
}

// yesOrEmpty renders a boolean flag as "Yes" when set and as an empty cell otherwise.
func yesOrEmpty(flag bool) string {
	if flag {
		return flagYes
	}
	return ""
}

// sourceHeader is the header of the column that shows the template a user-defined type or function was imported from.
const sourceHeader = "Source"

// Positions of the "Source" column: after "Description" in the UDDT table (Name, Type, Description) and the UDF table (Name, Description).
const (
	sourceColumnIndexUDDT = 3
	sourceColumnIndexUDF  = 2
)

// hasImportedItems reports whether at least one of the given metadata items marks an imported type or function.
func hasImportedItems(metadata []*types.Metadata) bool {
	for _, m := range metadata {
		if m.ImportedSource() != "" {
			return true
		}
	}
	return false
}

// formatImportedSource renders the template an item was imported from as inline code.
// It returns an empty string for items that are not imported.
func formatImportedSource(metadata *types.Metadata) string {
	source := metadata.ImportedSource()
	if source == "" {
		return ""
	}
	return "`" + source + "`"
}

// insertAt returns a copy of items with value inserted at the given index.
func insertAt(items []string, index int, value string) []string {
	return append(items[:index:index], append([]string{value}, items[index:]...)...)
}

// formatBicepExpression formats a Bicep expression for display inside a markdown table cell.
// Non-empty expressions are rendered as inline code with pipe characters escaped,
// so that expressions containing "||" do not break the table layout.
func formatBicepExpression(expression string) string {
	if expression == "" {
		return ""
	}
	return fmt.Sprintf("`%s`", strings.ReplaceAll(expression, "|", "\\|"))
}

// generateParametersSection generates the parameters section of a template in markdown format.
// It takes a pointer to a types.Template as input and returns the generated markdown string and an error, if any.
// If the template has no parameters, it returns an empty string and a nil error.
func generateParametersSection(template *types.Template, showAllDecorators bool) (string, error) { //nolint:gocyclo // This function is complex by design.
	if len(template.Parameters) == 0 {
		return "", nil
	}

	re := regexp.MustCompile(`([^ ]):([^ ])|([^ ]),([^ ])`)

	// Base headers
	headers := []string{"Name", "Status", "Type", "Description", "Default"}

	// Add decorator columns if flag is enabled
	if showAllDecorators {
		headers = append(headers, "Allowed Values", "Min Length", "Max Length", "Min Value", "Max Value")
	}

	rows := make([][]string, len(template.Parameters))

	for i, parameter := range template.Parameters {
		var defaultValue string
		switch {
		case hidesDefault(&parameter):
			defaultValue = paramSecureValue
		case parameter.DefaultValue != nil:
			jsonValue, err := json.Marshal(parameter.DefaultValue)
			if err != nil {
				return "", fmt.Errorf("failed to marshal default value: %w", err)
			}
			defaultValue = string(jsonValue)
			defaultValue = re.ReplaceAllStringFunc(defaultValue, func(s string) string {
				if strings.Contains(s, ":") {
					return strings.Replace(s, ":", ": ", 1)
				} else if strings.Contains(s, ",") {
					return strings.Replace(s, ",", ", ", 1)
				}
				return s
			})
			defaultValue = strings.ReplaceAll(defaultValue, "\r\n", "\n")
			defaultValue = strings.ReplaceAll(defaultValue, "\n", "<br>")
		case parameter.Nullable:
			defaultValue = nullLiteral
		default:
			defaultValue = ""
		}

		parameterStatus := parameter.GetStatus()
		parameterType := extractType(parameter.Type, parameter.Items, template.DefinitionNames)
		description := extractDescription(parameter.Metadata)

		row := []string{
			parameter.Name,
			parameterStatus.String(),
			parameterType,
			description,
			defaultValue,
		}

		// Add decorator columns if flag is enabled
		if showAllDecorators {
			allowedValues := allowedValuesCell(&parameter)

			// Format constraint values
			minLength := ""
			if parameter.MinLength != nil {
				minLength = fmt.Sprintf("%d", *parameter.MinLength)
			}

			maxLength := ""
			if parameter.MaxLength != nil {
				maxLength = fmt.Sprintf("%d", *parameter.MaxLength)
			}

			minValue := ""
			if parameter.MinValue != nil {
				minValue = fmt.Sprintf("%d", *parameter.MinValue)
			}

			maxValue := ""
			if parameter.MaxValue != nil {
				maxValue = fmt.Sprintf("%d", *parameter.MaxValue)
			}

			row = append(row, allowedValues, minLength, maxLength, minValue, maxValue)
		}

		rows[i] = row
	}

	return NewMarkdownTable("Parameters", H2, headers, rows).String(), nil
}

// allowedValuesCell renders the allowed values of a parameter for the table of parameters.
// The allowed values of a secure parameter are values it may have, so they are hidden.
func allowedValuesCell(parameter *types.Parameter) string {
	if len(parameter.AllowedValues) == 0 {
		return ""
	}
	if parameter.Secure {
		return paramSecureValue
	}
	values := make([]string, len(parameter.AllowedValues))
	for i, v := range parameter.AllowedValues {
		values[i] = fmt.Sprintf("`%v`", v)
	}
	return strings.Join(values, ", ")
}

// generateOutputsSection generates the outputs section of the template markdown.
// It takes a pointer to a types.Template and returns a string representation of the outputs section and an error, if any.
// If the template has no outputs, it returns an empty string and no error.
func generateOutputsSection(template *types.Template, showAllDecorators bool) (string, error) { //nolint:unparam // Ignore the error return value; it is there for consistency.
	if len(template.Outputs) == 0 {
		return "", nil
	}

	headers := []string{"Name", "Type", "Description"}

	// Add decorator columns if flag is enabled
	if showAllDecorators {
		headers = append(headers, "Min Length", "Max Length", "Min Value", "Max Value")
	}

	rows := make([][]string, len(template.Outputs))

	for i, output := range template.Outputs {
		row := []string{
			output.Name,
			extractType(output.Type, output.Items, template.DefinitionNames),
			extractDescription(output.Metadata),
		}

		// Add decorator columns if flag is enabled
		if showAllDecorators {
			// Format constraint values
			minLength := ""
			if output.MinLength != nil {
				minLength = fmt.Sprintf("%d", *output.MinLength)
			}

			maxLength := ""
			if output.MaxLength != nil {
				maxLength = fmt.Sprintf("%d", *output.MaxLength)
			}

			minValue := ""
			if output.MinValue != nil {
				minValue = fmt.Sprintf("%d", *output.MinValue)
			}

			maxValue := ""
			if output.MaxValue != nil {
				maxValue = fmt.Sprintf("%d", *output.MaxValue)
			}

			row = append(row, minLength, maxLength, minValue, maxValue)
		}

		rows[i] = row
	}

	return NewMarkdownTable("Outputs", H2, headers, rows).String(), nil
}

// generateUserDefinedDataTypesSection generates a markdown table section for user-defined data types (UDDTs) based on the provided template.
// If there are no user-defined data types in the template, an empty string is returned.
// The table includes columns for Name, Type, Description, and conditionally Exportable and constraint information.
// Each row in the table represents a user-defined data type, with the corresponding values extracted from the template.
// The function returns the generated markdown table as a string and any error encountered during the process.
func generateUserDefinedDataTypesSection(template *types.Template, showAllDecorators bool) (string, error) { //nolint:gocyclo,unparam,funlen // This function is complex by design.
	if len(template.UserDefinedDataTypes) == 0 {
		return "", nil
	}

	// Build headers: Name, Type, Description, [Sealed, Exportable, constraints...], Properties
	var headers []string
	if showAllDecorators {
		headers = []string{"Name", "Type", "Description", "Sealed", "Exportable", "Properties", "Min Length", "Max Length", "Min Value", "Max Value"}
	} else {
		headers = []string{"Name", "Type", "Description", "Properties"}
	}

	// A "Source" column is added after "Description" if at least one data type is imported.
	dataTypeMetadata := make([]*types.Metadata, len(template.UserDefinedDataTypes))
	for i := range template.UserDefinedDataTypes {
		dataTypeMetadata[i] = template.UserDefinedDataTypes[i].Metadata
	}
	showSource := hasImportedItems(dataTypeMetadata)
	if showSource {
		headers = insertAt(headers, sourceColumnIndexUDDT, sourceHeader)
	}

	rows := make([][]string, len(template.UserDefinedDataTypes))

	for i, dataType := range template.UserDefinedDataTypes {
		propertiesColumn := ""
		if len(dataType.Properties) > 0 {
			propertiesColumn = fmt.Sprintf("[View Properties](#%s)", strings.ToLower(dataType.Name))
		}

		description := extractDescription(dataType.Metadata)

		var row []string
		if showAllDecorators {
			sealedVal := ""
			if dataType.Sealed {
				sealedVal = flagYes
			}

			exportableVal := ""
			if dataType.IsExportable() {
				exportableVal = flagYes
			}

			minLength := ""
			if dataType.MinLength != nil {
				minLength = fmt.Sprintf("%d", *dataType.MinLength)
			}

			maxLength := ""
			if dataType.MaxLength != nil {
				maxLength = fmt.Sprintf("%d", *dataType.MaxLength)
			}

			minValue := ""
			if dataType.MinValue != nil {
				minValue = fmt.Sprintf("%d", *dataType.MinValue)
			}

			maxValue := ""
			if dataType.MaxValue != nil {
				maxValue = fmt.Sprintf("%d", *dataType.MaxValue)
			}

			row = []string{
				dataType.Name, extractType(dataType.Type, dataType.Items, template.DefinitionNames),
				description, sealedVal, exportableVal, propertiesColumn, minLength, maxLength, minValue, maxValue,
			}
		} else {
			row = []string{dataType.Name, extractType(dataType.Type, dataType.Items, template.DefinitionNames), description, propertiesColumn}
		}

		if showSource {
			row = insertAt(row, sourceColumnIndexUDDT, formatImportedSource(dataType.Metadata))
		}
		rows[i] = row
	}

	table := NewMarkdownTable("User Defined Data Types (UDDTs)", H2, headers, rows).String()

	// Sub-tables for properties with conditional decorator columns
	propertyHeaders := []string{"Name", "Type", "Description"}

	// Add decorator columns if flag is enabled
	if showAllDecorators {
		propertyHeaders = append(propertyHeaders, "Allowed Values", "Min Length", "Max Length", "Min Value", "Max Value")
	}

	for _, dataType := range template.UserDefinedDataTypes {
		if len(dataType.Properties) == 0 {
			continue
		}
		propertyRows := make([][]string, len(dataType.Properties))
		for i, property := range dataType.Properties {
			// Base row
			row := []string{
				property.Name,
				extractType(property.Type, property.Items, template.DefinitionNames),
				extractDescription(property.Metadata),
			}

			// Add decorator columns if flag is enabled
			if showAllDecorators {
				// Format allowed values
				allowedValues := ""
				if len(property.AllowedValues) > 0 {
					values := make([]string, len(property.AllowedValues))
					for j, v := range property.AllowedValues {
						values[j] = fmt.Sprintf("`%v`", v)
					}
					allowedValues = strings.Join(values, ", ")
				}

				// Format constraint values
				minLength := ""
				if property.MinLength != nil {
					minLength = fmt.Sprintf("%d", *property.MinLength)
				}

				maxLength := ""
				if property.MaxLength != nil {
					maxLength = fmt.Sprintf("%d", *property.MaxLength)
				}

				minValue := ""
				if property.MinValue != nil {
					minValue = fmt.Sprintf("%d", *property.MinValue)
				}

				maxValue := ""
				if property.MaxValue != nil {
					maxValue = fmt.Sprintf("%d", *property.MaxValue)
				}

				row = append(row, allowedValues, minLength, maxLength, minValue, maxValue)
			}

			propertyRows[i] = row
		}
		table += "\n" + NewMarkdownTable(dataType.Name, H3, propertyHeaders, propertyRows).String()
	}

	return table, nil
}

// generateUserDefinedFunctionsSection converts a template's user-defined functions into a markdown table.
// If the template has no user-defined functions, it returns an empty string.
// The table headers conditionally include "Name", "Description", "Exportable", and "Output Type".
// If an error occurs, it is returned along with an empty string.
func generateUserDefinedFunctionsSection(template *types.Template, showAllDecorators bool) (string, error) { //nolint:unparam // Ignore the error return value; it is there for consistency.
	if len(template.UserDefinedFunctions) == 0 {
		return "", nil
	}

	// Base headers
	headers := []string{"Name", "Description", "Output Type"}

	// Add Exportable column if flag is enabled
	if showAllDecorators {
		headers = []string{"Name", "Description", "Exportable", "Output Type"}
	}

	// A "Source" column is added after "Description" if at least one function is imported.
	functionMetadata := make([]*types.Metadata, len(template.UserDefinedFunctions))
	for i := range template.UserDefinedFunctions {
		functionMetadata[i] = template.UserDefinedFunctions[i].Metadata
	}
	showSource := hasImportedItems(functionMetadata)
	if showSource {
		headers = insertAt(headers, sourceColumnIndexUDF, sourceHeader)
	}

	rows := make([][]string, len(template.UserDefinedFunctions))

	for i, function := range template.UserDefinedFunctions {
		// Base row
		row := []string{
			function.Name,
			extractDescription(function.Metadata),
		}
		if showSource {
			row = append(row, formatImportedSource(function.Metadata))
		}

		// Add Exportable column if flag is enabled
		if showAllDecorators {
			exportableVal := ""
			if function.IsExportable() {
				exportableVal = flagYes
			}
			row = append(row, exportableVal)
		}

		// Add Output Type
		row = append(row, extractType(function.Output.Type, function.Output.Items, template.DefinitionNames))
		rows[i] = row
	}

	return NewMarkdownTable("User Defined Functions (UDFs)", H2, headers, rows).String(), nil
}

// generateVariablesSection generates the variables section of the markdown document based on the provided template.
// If the template has no variables, it returns an empty string.
// Otherwise, it creates a markdown table with the variable names and descriptions.
// An "Exportable" column is added if the showAllDecorators flag is enabled.
func generateVariablesSection(template *types.Template, showAllDecorators bool) (string, error) { //nolint:unparam // Ignore the error return value; it is there for consistency.
	if len(template.Variables) == 0 {
		return "", nil
	}

	headers := []string{"Name", "Description"}
	if showAllDecorators {
		headers = []string{"Name", "Description", "Exportable"}
	}

	rows := make([][]string, len(template.Variables))
	for i, variable := range template.Variables {
		row := []string{variable.Name, variable.Description}
		if showAllDecorators {
			exportableVal := ""
			if variable.Exportable {
				exportableVal = flagYes
			}
			row = append(row, exportableVal)
		}
		rows[i] = row
	}
	return NewMarkdownTable("Variables", H2, headers, rows).String(), nil
}

// generateUsageSection generates the usage section for the Bicep module.
// It takes a pointer to a types.Template object as input and returns a string containing the generated usage section.
// The usage section includes a basic example of how to use the Bicep module, including both required and optional parameters.
// The default values of the optional parameters are rendered in Bicep syntax (see toBicepLiteral);
// if any of them is an ARM expression that cannot be converted, usageFallbackNote follows the code block.
func generateUsageSection(template *types.Template) (string, error) {
	snippet, notes := usageExample(template)

	var builder strings.Builder
	builder.WriteString("## Usage\n\n")
	builder.WriteString("Here is a basic example of how to use this Bicep module:\n\n")
	builder.WriteString("```bicep\n")
	builder.WriteString(snippet + "\n")
	builder.WriteString("```\n")
	for _, note := range notes {
		builder.WriteString("\n" + usageNotePrefix + note + "\n")
	}
	return builder.String(), nil
}

// hidesDefault reports whether the default value of the parameter must not be shown, because it is secure.
func hidesDefault(p *types.Parameter) bool {
	return p.Secure && p.DefaultValue != nil
}

// usageExample returns the Bicep code of the usage example of the template (without a trailing line break)
// and the notes that go with it, in the order they are shown.
func usageExample(template *types.Template) (snippet string, notes []string) {
	var builder strings.Builder
	builder.WriteString("module reference_name 'path_to_module | container_registry_reference' = {\n")
	builder.WriteString("  name: 'deployment_name'\n")
	builder.WriteString("  params: {\n")

	// Required parameters (without a default value).
	builder.WriteString("    // Required parameters\n")
	for _, parameter := range template.Parameters {
		if parameter.IsRequired() {
			builder.WriteString(fmt.Sprintf("    %s:\n", parameter.Name))
		}
	}

	// Optional parameters (with a default value).
	builder.WriteString("\n    // Optional parameters\n")
	hasFallback, hasDefaultOnly := false, false
	for _, parameter := range template.Parameters {
		if parameter.IsRequired() {
			continue
		}
		if hidesDefault(&parameter) {
			builder.WriteString(usageBlockIndent + "// " + parameter.Name + ": " + usageSecureDefault + "\n")
			continue
		}
		hasFallback = hasFallback || hasUnconvertibleExpression(parameter.DefaultValue)
		line := fmt.Sprintf("%s: %s", parameter.Name, toBicepLiteral(parameter.DefaultValue, usageParamsIndent))
		if usesDefaultOnlyFunction(parameter.DefaultValue) {
			// Passing the value would not compile (BCP065), so show it as a comment.
			hasDefaultOnly = true
			// Nested lines already carry the block indentation, which moves after the comment marker.
			line = "// " + strings.ReplaceAll(line, "\n"+usageBlockIndent, "\n"+usageBlockIndent+"// ")
		}
		builder.WriteString(usageBlockIndent + line + "\n")
	}
	builder.WriteString("  }\n")
	builder.WriteString("}")

	if hasFallback {
		notes = append(notes, strings.TrimPrefix(usageFallbackNote, usageNotePrefix))
	}
	if hasDefaultOnly {
		notes = append(notes, strings.TrimPrefix(usageDefaultOnlyNote, usageNotePrefix))
	}
	return builder.String(), notes
}

// generateDescriptionSection generates the description section of a template.
// It takes a pointer to a types.Template as input and returns the generated description section as a string.
// If the template has a non-empty description in its metadata, it will be included in the generated section.
// Otherwise, an empty string will be returned.
func generateDescriptionSection(template *types.Template) (string, error) {
	var builder strings.Builder
	if template.Metadata != nil && template.Metadata.Description != nil && *template.Metadata.Description != "" {
		builder.WriteString(fmt.Sprintf("## Description\n\n%s\n", *template.Metadata.Description))
	} else {
		builder.WriteString("")
	}
	return builder.String(), nil
}

// checkFileExists checks if a file exists and is not a directory.
// It returns true if the file exists, false otherwise, along with any error encountered.
func checkFileExists(filename string) (bool, error) {
	f, err := os.Stat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to stat file %q: %w", filename, err)
	}
	if f.IsDir() {
		return false, fmt.Errorf("output %q is a directory", filename)
	}
	return true, nil
}

// readFileContent reads the content of a file and returns it as a string.
// It takes a filename as input and returns the file content and any error encountered.
func readFileContent(filename string) (string, error) {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		return "", fmt.Errorf("failed to read file %q: %w", filename, err)
	}
	return string(bytes), nil
}

// isResourceDerivedType reports whether the type string is a resource-derived type in Bicep syntax.
func isResourceDerivedType(t string) bool {
	return strings.HasPrefix(t, "resourceInput<") || strings.HasPrefix(t, "resourceOutput<")
}

// extractType extracts the type from a type string.
// If the type is a user defined data type, it returns the name it is displayed under: the name in
// definitionNames (see types.Template.DefinitionNames) if present, otherwise the name in the reference
// (so a wildcard-imported type whose namespace was kept, e.g. "_1.sizeT", is shown as such).
// If the type is array and items are provided, it returns the proper array type notation.
// Secure ARM types encode the security flag in the display string itself.
// Resource-derived types (resourceInput<'...'>.path | resourceOutput<'...'>.path) are rendered as inline code,
// so that characters such as "<" and "*" are not interpreted as markdown.
func extractType(t string, items *types.Items, definitionNames map[string]string) string {
	if isResourceDerivedType(t) {
		return "`" + t + "`"
	}

	switch strings.ToLower(t) {
	case secureStringType:
		return stringType + " (secure)"
	case secureObjectType:
		return objectType + " (secure)"
	}

	// Handle UDDTs
	if strings.HasPrefix(t, "#/definitions/") {
		split := strings.Split(t, "/")
		return definitionName(split[len(split)-1], definitionNames) + " (uddt)"
	}

	// Handle arrays with item type info
	if t == arrayType && items != nil {
		// Handle items with type
		if items.Type != nil {
			if isResourceDerivedType(*items.Type) {
				return "`" + *items.Type + "[]`"
			}
			return *items.Type + "[]"
		}

		// Handle items with ref (UDDT)
		if items.Ref != nil {
			ref := *items.Ref
			if strings.HasPrefix(ref, "#/definitions/") {
				split := strings.Split(ref, "/")
				return definitionName(split[len(split)-1], definitionNames) + "[] (uddt)"
			}
			return ref + "[]"
		}
	}

	return t
}

// definitionName returns the display name of the definition with the given original name.
func definitionName(original string, definitionNames map[string]string) string {
	if display, ok := definitionNames[original]; ok {
		return display
	}
	return original
}

// extractDescription extracts the description from the given metadata and returns it.
// If the metadata or the description is nil, an empty string is returned.
func extractDescription(metadata *types.Metadata) string {
	description := ""
	if metadata != nil && metadata.Description != nil {
		description = strings.ReplaceAll(*metadata.Description, "\r\n", "<br>")
		description = strings.ReplaceAll(description, "\n", "<br>")
	}
	return description
}
