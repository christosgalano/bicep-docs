package markdown

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const (
	// The sentence (paramFilesIntro) under the heading of the parameter files section.
	paramFilesIntro = "Values are the source text of the `.bicepparam` files that use this template; they are not evaluated. " +
		"`-` means that a file does not set the parameter, and the values of secure parameters are hidden."
	paramNotSet       = "-"
	paramSecureValue  = "(secure)"
	paramInheritedTag = "†"
	paramEllipsis     = "…"
	paramMaxRunes     = 60 // Maximum length of an expression in a cell, in runes, not counting the ellipsis.
)

// paramColumn is a parameter file as shown in the table: the path relative to the template and its values.
type paramColumn struct {
	path   string
	values map[string]types.ParamValue
}

// generateParameterFilesSection renders a table with the values that the .bicepparam files targeting the
// template assign to its parameters: one row per template parameter (in the order of the parameters section)
// and one column per file. It returns an empty string if there are no parameter files.
//
// A value is the source text of the assignment in a code span, truncated to paramMaxRunes runes.
// The value of a secure parameter is never shown, only "(secure)". A value that comes from an extended file
// is followed by "†" and a note naming that file.
func generateParameterFilesSection(template *types.Template) (string, error) {
	if len(template.ParamFiles) == 0 {
		return "", nil
	}

	dir := filepath.Dir(template.FileName)
	columns := paramColumns(template)

	headers := make([]string, 0, len(columns)+1)
	headers = append(headers, "Parameter")
	for _, c := range columns {
		headers = append(headers, codeSpan(escapePipes(c.path)))
	}

	inherited := make(map[string]struct{})
	var sb strings.Builder
	sb.WriteString("## Parameter Files\n\n")
	sb.WriteString(paramFilesIntro + "\n\n")
	sb.WriteString(generateTableHeaders(headers))
	for i := range template.Parameters {
		p := &template.Parameters[i]
		row := make([]string, 0, len(columns)+1)
		row = append(row, p.Name)
		for _, c := range columns {
			v, ok := c.values[p.Name]
			if ok && v.InheritedFrom != "" {
				inherited[relSlashPath(dir, v.InheritedFrom)] = struct{}{}
			}
			row = append(row, paramCell(p, v, ok))
		}
		sb.WriteString(generateTableRow(row))
	}

	bases := make([]string, 0, len(inherited))
	for b := range inherited {
		bases = append(bases, b)
	}
	slices.Sort(bases)
	for _, b := range bases {
		sb.WriteString("\n" + paramInheritedTag + " Inherited from " + codeSpan(b) + "\n")
	}
	return sb.String(), nil
}

// paramColumns returns the parameter files of the template as columns, sorted by their path relative to the template.
func paramColumns(template *types.Template) []paramColumn {
	dir := filepath.Dir(template.FileName)
	columns := make([]paramColumn, len(template.ParamFiles))
	for i, pf := range template.ParamFiles {
		columns[i] = paramColumn{path: relSlashPath(dir, pf.Path), values: pf.Values}
	}
	slices.SortStableFunc(columns, func(a, b paramColumn) int { return strings.Compare(a.path, b.path) })
	return columns
}

// paramCell renders the value of parameter p in a parameter file; set is false if the file does not set it.
func paramCell(p *types.Parameter, v types.ParamValue, set bool) string {
	if !set {
		return paramNotSet
	}
	cell := paramSecureValue
	if !p.Secure {
		cell = codeSpan(escapePipes(truncateExpression(v.Expression)))
	}
	if v.InheritedFrom != "" {
		cell += paramInheritedTag
	}
	return cell
}

// truncateExpression replaces line breaks of expression by spaces and shortens it to paramMaxRunes runes,
// appending an ellipsis if anything was cut off.
func truncateExpression(expression string) string {
	expression = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(expression)
	if utf8.RuneCountInString(expression) <= paramMaxRunes {
		return expression
	}
	return string([]rune(expression)[:paramMaxRunes]) + paramEllipsis
}

// escapePipes escapes the pipes of text, which would otherwise end a table cell.
func escapePipes(text string) string {
	return strings.ReplaceAll(text, "|", `\|`)
}

// codeSpan wraps text in a Markdown code span. The delimiter is longer than any run of backticks in text,
// and text that starts or ends with a backtick is padded with spaces, so that the span is always well formed.
func codeSpan(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return fence + text + fence
}

// relSlashPath returns path relative to dir with forward slashes, so that the result does not depend on the
// operating system. If no relative path can be computed, path itself is returned (also with forward slashes).
func relSlashPath(dir, path string) string {
	fallback := filepath.ToSlash(path)
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fallback
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fallback
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil {
		return fallback
	}
	return filepath.ToSlash(rel)
}
