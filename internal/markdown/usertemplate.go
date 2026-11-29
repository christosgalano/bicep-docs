package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"text/template"

	json "github.com/json-iterator/go"

	"github.com/christosgalano/bicep-docs/internal/types"
)

var (
	// ErrTemplateWithJSON is returned when a custom template is combined with the JSON format.
	ErrTemplateWithJSON = errors.New("--template cannot be used with --format json")
	// ErrModeWithJSON is returned when the inject mode is combined with the JSON format: JSON has no markers to inject into.
	ErrModeWithJSON = errors.New("--mode inject cannot be used with --format json")
)

// funcJoin is the name of the join function, which is also used in its error messages.
const funcJoin = "join"

// templateFuncs are the functions available to custom templates.
// Functions that take a fallback or a separator take it first, so that they work in a pipeline
// ({{ .Description | default "none" }}).
var templateFuncs = template.FuncMap{
	funcJoin:       joinValues,
	"code":         inlineCode,
	"mdEscape":     escapeCell,
	"default":      defaultValue,
	"toJSON":       toJSON,
	"bicepLiteral": func(v any) string { return toBicepLiteral(v, 0) },
	"lower":        strings.ToLower,
	"upper":        strings.ToUpper,
	"trim":         strings.TrimSpace,
}

// ValidateOptions reports combinations of options that make no sense: a custom template or the inject mode with the JSON format.
func ValidateOptions(opts *types.Options) error {
	if opts == nil || opts.Format != types.FormatJSON {
		return nil
	}
	if opts.Template != "" {
		return ErrTemplateWithJSON
	}
	if opts.Mode == types.ModeInject {
		return ErrModeWithJSON
	}
	return nil
}

// ValidateTemplate reports whether the custom template at path can be read and parsed.
// The error names the file (and, for a syntax error, the line).
func ValidateTemplate(path string) error {
	_, err := parseTemplate(path)
	return err
}

// parseTemplate reads and parses the custom template at path. The template is named after its path,
// so that errors read "template: <path>:<line>: ...".
func parseTemplate(path string) (*template.Template, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read template %q: %w", path, err)
	}
	tmpl, err := template.New(path).Funcs(templateFuncs).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("invalid custom template: %w", err)
	}
	return tmpl, nil
}

// executeTemplate renders the document with the custom template at path.
// The output is normalized like the built-in Markdown: LF line endings and exactly one line break at the end.
func executeTemplate(path string, doc *types.Document) (string, error) {
	tmpl, err := parseTemplate(path)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, doc); err != nil {
		return "", fmt.Errorf("failed to execute custom template: %w", err)
	}
	out := strings.ReplaceAll(buf.String(), eolCRLF, eolLF)
	return strings.TrimRight(out, eolLF) + eolLF, nil
}

// joinValues joins the elements of a slice (strings, or any other values formatted with %v) with sep.
func joinValues(sep string, elems any) (string, error) {
	v := reflect.ValueOf(elems)
	if !v.IsValid() {
		return "", nil
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return "", fmt.Errorf("%s: want a slice, got %T", funcJoin, elems)
	}
	parts := make([]string, v.Len())
	for i := range parts {
		parts[i] = fmt.Sprint(v.Index(i).Interface())
	}
	return strings.Join(parts, sep), nil
}

// inlineCode renders text as a Markdown code span that survives backticks in the text.
// Line breaks are replaced by spaces and empty text stays empty.
func inlineCode(text string) string {
	text = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text)
	if text == "" {
		return ""
	}
	return codeSpan(text)
}

// escapeCell makes text safe for a Markdown table cell: pipes are escaped and line breaks become <br>.
func escapeCell(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, eolCRLF, eolLF), eolLF, "<br>")
	return escapePipes(text)
}

// defaultValue returns value, or fallback if value is empty: nil, a zero value, or a string, slice or map without elements.
func defaultValue(fallback, value any) any {
	v := reflect.ValueOf(value)
	if !v.IsValid() {
		return fallback
	}
	switch v.Kind() {
	case reflect.String, reflect.Slice, reflect.Map, reflect.Array:
		if v.Len() == 0 {
			return fallback
		}
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return fallback
		}
	default:
		if v.IsZero() {
			return fallback
		}
	}
	return value
}

// toJSON renders the value as compact JSON (HTML characters are not escaped).
func toJSON(value any) (string, error) {
	var buf bytes.Buffer
	encoder := json.ConfigCompatibleWithStandardLibrary.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", fmt.Errorf("toJSON: %w", err)
	}
	return strings.TrimSuffix(buf.String(), eolLF), nil
}
