package markdown

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	literalIndent = "  "    // Indentation added per nesting level of a Bicep literal.
	nullLiteral   = "null"  // Bicep representation of a JSON null.
	trueLiteral   = "true"  // Bicep representation of the boolean true.
	falseLiteral  = "false" // Bicep representation of the boolean false.
	emptyArray    = "[]"    // Bicep representation of an empty array.
	emptyObject   = "{}"    // Bicep representation of an empty object.
)

var (
	// Matches object keys that can be written without quotes in Bicep.
	identifierRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// Escapes the characters that are special inside a single-quoted Bicep string.
	bicepStringEscaper = strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
		"${", `\${`,
	)

	// Bicep object keys that are literals, and therefore cannot be written as bare identifiers.
	bicepLiteralKeys = map[string]struct{}{trueLiteral: {}, falseLiteral: {}, nullLiteral: {}}
)

// toBicepLiteral renders a decoded JSON value in Bicep syntax.
// The indent argument is the nesting level at which the literal is placed; nested lines of arrays
// and objects are indented by two spaces per level.
// Strings that are ARM expressions (e.g. "[if(equals(parameters('a'), 'b'), 1, 2)]") are rendered as the Bicep expression
// that compiles to them (a == 'b' ? 1 : 2), as long as there is one (see armToBicep);
// otherwise they are rendered as the quoted ARM string.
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

// armToBicep converts an ARM template expression (including the square brackets) to the Bicep expression that compiles to it.
// The conversion fails (ok is false) if the expression is not well-formed or uses something Bicep cannot express,
// such as the float function (see convertARMExpression).
func armToBicep(s string) (expression string, ok bool) {
	expression, err := convertARMExpression(s[1 : len(s)-1])
	return expression, err == nil
}

// isBicepConvertible reports whether the string is rendered as a Bicep expression or plain literal,
// that is, it is not an ARM expression that armToBicep cannot convert.
func isBicepConvertible(s string) bool {
	if !isARMExpression(s) {
		return true
	}
	_, ok := armToBicep(s)
	return ok
}

// hasUnconvertibleExpression reports whether rendering v with toBicepLiteral leaves an ARM expression
// as a quoted string, because it cannot be converted to Bicep.
func hasUnconvertibleExpression(v any) bool {
	return anyString(v, func(s string) bool { return !isBicepConvertible(s) })
}

// defaultOnlyFunctions are the (lower-cased) functions that Bicep only allows in parameter default values.
var defaultOnlyFunctions = map[string]struct{}{"utcnow": {}, "newguid": {}}

// usesDefaultOnlyFunction reports whether v contains an ARM expression that calls a function Bicep only
// allows in parameter default values (utcNow, newGuid), so the value cannot be passed to the module as is.
// The calls are looked up in the parsed expression: the names inside string literals and the functions of the
// user-defined namespace (__bicep.utcNow) do not count. An expression that cannot be parsed is not rendered
// as an expression at all (see bicepString), so it does not count either.
func usesDefaultOnlyFunction(v any) bool {
	return anyString(v, func(s string) bool {
		if !isARMExpression(s) {
			return false
		}
		node, err := parseARMExpression(s[1 : len(s)-1])
		return err == nil && callsDefaultOnlyFunction(node)
	})
}

// callsDefaultOnlyFunction reports whether the expression calls a function of defaultOnlyFunctions.
func callsDefaultOnlyFunction(n *armNode) bool {
	if n == nil {
		return false
	}
	if n.kind == armCall {
		if _, found := defaultOnlyFunctions[strings.ToLower(n.text)]; found {
			return true
		}
	}
	for _, arg := range n.args {
		if callsDefaultOnlyFunction(arg) {
			return true
		}
	}
	return false
}

// anyString reports whether match is true for any string in v, searching arrays and objects recursively.
func anyString(v any, match func(string) bool) bool {
	switch val := v.(type) {
	case string:
		return match(val)
	case []any:
		for _, item := range val {
			if anyString(item, match) {
				return true
			}
		}
	case map[string]any:
		for _, item := range val {
			if anyString(item, match) {
				return true
			}
		}
	}
	return false
}

// bicepString renders a string as a Bicep expression or as a single-quoted Bicep string literal.
// ARM expressions that cannot be converted to Bicep are rendered as the quoted ARM string, brackets included.
func bicepString(s string) string {
	if isARMExpression(s) {
		if expression, ok := armToBicep(s); ok {
			return expression
		}
	}
	// A leading "[[" is the ARM escape for a literal "[", but only when the string also ends with "]":
	// otherwise the string is not an expression and the brackets are literal.
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]") {
		s = s[1:]
	}
	return quoteBicepString(s)
}

// quoteBicepString renders a string as a single-quoted Bicep string literal.
func quoteBicepString(s string) string {
	return "'" + bicepStringEscaper.Replace(s) + "'"
}

// bicepArray renders an array with one item per line.
func bicepArray(items []any, indent int) string {
	if len(items) == 0 {
		return emptyArray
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
		return emptyObject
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

// bicepKey renders an object key, quoting it unless it is a valid Bicep identifier
// that is not a literal (true, false, null), which Bicep rejects as bare keys.
func bicepKey(key string) string {
	if _, literal := bicepLiteralKeys[key]; !literal && identifierRegex.MatchString(key) {
		return key
	}
	return quoteBicepString(key)
}
