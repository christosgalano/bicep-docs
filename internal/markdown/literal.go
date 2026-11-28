package markdown

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	literalIndent = "  "   // Indentation added per nesting level of a Bicep literal.
	nullLiteral   = "null" // Bicep representation of a JSON null.
)

var (
	// Matches object keys that can be written without quotes in Bicep.
	identifierRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// Matches references to parameters and variables inside an ARM expression.
	armReferenceRegex = regexp.MustCompile(`\b(?:parameters|variables)\('([^']*)'\)`)

	// Matches the compiler namespace prefix of user-defined function calls (e.g. "__bicep.fn(").
	bicepFunctionNamespaceRegex = regexp.MustCompile(`\b__bicep\.`)

	// Escapes the characters that are special inside a single-quoted Bicep string.
	bicepStringEscaper = strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
		"${", `\${`,
	)
)

// toBicepLiteral renders a decoded JSON value in Bicep syntax.
// The indent argument is the nesting level at which the literal is placed; nested lines of arrays
// and objects are indented by two spaces per level.
// Strings that are ARM expressions (e.g. "[resourceGroup().location]") are rendered as raw Bicep expressions,
// with parameters('x') and variables('x') replaced by the bare symbol x.
func toBicepLiteral(v any, indent int) string {
	switch val := v.(type) {
	case nil:
		return nullLiteral
	case bool:
		return strconv.FormatBool(val)
	case string:
		return bicepString(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case int:
		return strconv.Itoa(val)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case int64:
		return strconv.FormatInt(val, 10)
	case json.Number:
		return val.String()
	case []any:
		return bicepArray(val, indent)
	case map[string]any:
		return bicepObject(val, indent)
	default:
		return bicepFallback(v, indent)
	}
}

// bicepFallback renders values of types not handled by toBicepLiteral by round-tripping them through JSON.
func bicepFallback(v any, indent int) string {
	data, err := json.Marshal(v)
	if err != nil {
		return nullLiteral
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nullLiteral
	}
	return toBicepLiteral(decoded, indent)
}

// isARMExpression reports whether s is an ARM template expression, i.e. it is wrapped in square brackets
// and does not start with "[[", which is the escape for a literal leading bracket.
func isARMExpression(s string) bool {
	return len(s) >= 2 && strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") && !strings.HasPrefix(s, "[[")
}

// bicepString renders a string as a Bicep expression or as a single-quoted Bicep string literal.
func bicepString(s string) string {
	if isARMExpression(s) {
		expression := armReferenceRegex.ReplaceAllString(s[1:len(s)-1], "$1")
		return bicepFunctionNamespaceRegex.ReplaceAllString(expression, "")
	}
	// A leading "[[" is the ARM escape for a literal "[".
	if strings.HasPrefix(s, "[[") {
		s = s[1:]
	}
	return "'" + bicepStringEscaper.Replace(s) + "'"
}

// bicepArray renders an array with one item per line.
func bicepArray(items []any, indent int) string {
	if len(items) == 0 {
		return "[]"
	}
	var sb strings.Builder
	sb.WriteString("[\n")
	for _, item := range items {
		sb.WriteString(strings.Repeat(literalIndent, indent+1))
		sb.WriteString(toBicepLiteral(item, indent+1))
		sb.WriteString("\n")
	}
	sb.WriteString(strings.Repeat(literalIndent, indent))
	sb.WriteString("]")
	return sb.String()
}

// bicepObject renders an object with one key per line, sorted by key for deterministic output.
func bicepObject(object map[string]any, indent int) string {
	if len(object) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString("{\n")
	for _, key := range keys {
		sb.WriteString(strings.Repeat(literalIndent, indent+1))
		sb.WriteString(bicepKey(key))
		sb.WriteString(": ")
		sb.WriteString(toBicepLiteral(object[key], indent+1))
		sb.WriteString("\n")
	}
	sb.WriteString(strings.Repeat(literalIndent, indent))
	sb.WriteString("}")
	return sb.String()
}

// bicepKey renders an object key, quoting it unless it is a valid Bicep identifier.
func bicepKey(key string) string {
	if identifierRegex.MatchString(key) {
		return key
	}
	return "'" + bicepStringEscaper.Replace(key) + "'"
}
