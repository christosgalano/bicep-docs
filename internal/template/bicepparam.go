package template

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// ErrParamFileCycle is returned when .bicepparam files extend each other in a cycle.
var ErrParamFileCycle = errors.New("cyclic extends in parameter files")

// ErrParamFileSyntax is returned for a .bicepparam file whose structure is broken (an unclosed or unbalanced bracket,
// an unterminated string, comment or interpolation). The statements of such a file cannot be told apart reliably:
// a statement would swallow the following ones, and a value could end up in the row of another parameter.
var ErrParamFileSyntax = errors.New("malformed parameter file")

const (
	paramFileExt = ".bicepparam"
	tripleQuote  = "'''"
	blockEnd     = "*/"
	interpStart  = "${"
	utf8BOM      = "\xef\xbb\xbf"
)

// Regular expressions applied to a single normalized .bicepparam statement.
var (
	paramAssignRegex = regexp.MustCompile(`(?s)^param\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
	usingRegex       = regexp.MustCompile(`(?s)^using\s+(.*)$`)
	extendsRegex     = regexp.MustCompile(`(?s)^extends\s+(.*)$`)
)

// externalTargetPrefixes are the using targets that do not refer to a local file (registry and template specs).
var externalTargetPrefixes = []string{"br:", "br/", "ts:", "ts/"}

// paramSource is the part of a .bicepparam file that is of interest.
type paramSource struct {
	using   string            // local using target, "" if absent, "none" or external
	extends string            // extends target, "" if absent
	params  map[string]string // normalized right-hand side of every param assignment
}

// resolveValues returns the values of the file at path, merged with the values of the file it extends (recursively).
// The chain parameter holds the path keys of the files being resolved and is used to detect cycles.
func resolveValues(path string, src *paramSource, chain []string) (map[string]types.ParamValue, error) {
	values := make(map[string]types.ParamValue, len(src.params))

	if src.extends != "" {
		base := resolveRelative(path, src.extends)
		key, err := pathKey(base)
		if err != nil {
			return nil, err
		}
		if slices.Contains(chain, key) {
			return nil, fmt.Errorf("%w: %s -> %s", ErrParamFileCycle, strings.Join(chain, " -> "), key)
		}
		baseSrc, err := readParamSource(base)
		if err != nil {
			return nil, fmt.Errorf("failed to read base %q of %q: %w", base, path, err)
		}
		baseValues, err := resolveValues(base, baseSrc, append(slices.Clone(chain), key))
		if err != nil {
			return nil, err
		}
		for name, v := range baseValues {
			if v.InheritedFrom == "" {
				v.InheritedFrom = base
			}
			values[name] = v
		}
	}

	for name, expr := range src.params {
		values[name] = types.ParamValue{Expression: expr}
	}
	return values, nil
}

// readParamSource reads and scans the .bicepparam file at path.
func readParamSource(path string) (*paramSource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read parameter file: %w", err)
	}
	return parseParamSource(string(data))
}

// parseParamSource extracts the using target, the extends target and the param assignments from Bicep parameters source.
// It fails with ErrParamFileSyntax if the structure of the source is broken (see scanStatements).
func parseParamSource(src string) (*paramSource, error) {
	stmts, err := scanStatements(src)
	if err != nil {
		return nil, err
	}
	ps := &paramSource{params: make(map[string]string)}
	seenUsing, seenExtends := false, false

	for _, stmt := range stmts {
		switch {
		case !seenUsing && usingRegex.MatchString(stmt):
			seenUsing = true
			ps.using = localTarget(usingRegex.FindStringSubmatch(stmt)[1])
		case !seenExtends && extendsRegex.MatchString(stmt):
			seenExtends = true
			ps.extends, _ = unquote(extendsRegex.FindStringSubmatch(stmt)[1])
		default:
			if m := paramAssignRegex.FindStringSubmatch(stmt); m != nil {
				ps.params[m[1]] = m[2]
			}
		}
	}
	return ps, nil
}

// localTarget returns the local file referenced by the operand of a using statement,
// or "" for "none", registry and template-spec targets.
func localTarget(operand string) string {
	target, ok := unquote(operand)
	if !ok {
		return ""
	}
	lower := strings.ToLower(target)
	for _, prefix := range externalTargetPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return ""
		}
	}
	return target
}

// unquote returns the value of the single-quoted string literal at the start of s (ignoring anything after it).
// Only the escapes \' and \\ are decoded; other escape sequences are kept as written.
func unquote(s string) (string, bool) {
	if !strings.HasPrefix(s, "'") || strings.HasPrefix(s, "'''") {
		return "", false
	}
	var sb strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'':
			return sb.String(), true
		case c == '\\' && i+1 < len(s):
			i++
			if s[i] != '\'' && s[i] != '\\' {
				sb.WriteByte('\\')
			}
			sb.WriteByte(s[i])
		default:
			sb.WriteByte(c)
		}
	}
	return "", false
}

// resolveRelative resolves a (slash-separated) reference found in the parameter file at from.
func resolveRelative(from, ref string) string {
	ref = filepath.FromSlash(ref)
	if filepath.IsAbs(ref) {
		return filepath.Clean(ref)
	}
	return filepath.Join(filepath.Dir(from), ref)
}

// pathKey returns the cleaned absolute form of path used to compare paths. It is lower-cased on Windows only, whose
// file system is case-insensitive: on any other system two paths that differ in case are different files (templates
// "main.bicep" and "Main.bicep" can exist side by side), and treating them as one would attach the parameter files
// of one template to the other and mask the values with the wrong template's secure parameters.
func pathKey(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve path %q: %w", path, err)
	}
	if runtime.GOOS == goosWindows {
		return strings.ToLower(abs), nil
	}
	return abs, nil
}

// paramScanner splits Bicep parameters source into top-level statements.
//
// Each statement is returned normalized: comments are removed and whitespace outside string literals is
// collapsed to single spaces. String literals are copied verbatim. A statement ends at a newline that is
// outside strings, comments and brackets, unless the next token is the "?" or ":" of a multi-line ternary.
//
// The scan fails if the structure is broken: a closing bracket that has no opening one or does not match it,
// a bracket that is never closed, or a string, comment or interpolation that is never terminated.
type paramScanner struct {
	src       string
	pos       int
	open      []int // positions of the brackets (), [] and {} that are open
	needSpace bool  // whitespace was seen since the last emitted text
	cur       strings.Builder
	stmts     []string
	err       error // the first structural error
}

// lineBreakNormalizer converts CRLF and lone CR line breaks to LF, so that the statements (and their multi-line
// strings) are the same for files checked out with different line endings.
var lineBreakNormalizer = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// scanStatements returns the normalized top-level statements of src. Line breaks are LF in the result.
// It returns ErrParamFileSyntax (wrapped with what is wrong and where) if the structure of src is broken.
func scanStatements(src string) ([]string, error) {
	s := &paramScanner{src: lineBreakNormalizer.Replace(strings.TrimPrefix(src, utf8BOM))}
	for s.pos < len(s.src) && s.err == nil {
		s.step()
	}
	if s.err == nil && len(s.open) > 0 {
		s.failf(s.open[len(s.open)-1], "%q is never closed", s.src[s.open[len(s.open)-1]])
	}
	if s.err != nil {
		return nil, s.err
	}
	s.flush()
	return s.stmts, nil
}

// failf records the first structural error, found at pos.
func (s *paramScanner) failf(pos int, format string, args ...any) {
	if s.err == nil {
		line := 1 + strings.Count(s.src[:pos], "\n")
		s.err = fmt.Errorf("%w: line %d: %s", ErrParamFileSyntax, line, fmt.Sprintf(format, args...))
	}
}

// step consumes the next token.
func (s *paramScanner) step() {
	c := s.src[s.pos]
	rest := s.src[s.pos:]
	switch {
	case c == '\'':
		end, ok := skipString(s.src, s.pos)
		if !ok {
			s.failf(s.pos, "unterminated string")
		}
		s.emit(s.src[s.pos:end])
		s.pos = end
	case c == '#' || strings.HasPrefix(rest, "//"):
		s.pos = skipLineComment(s.src, s.pos)
		s.needSpace = true
	case strings.HasPrefix(rest, "/*"):
		end, ok := skipBlockComment(s.src, s.pos)
		if !ok {
			s.failf(s.pos, "unterminated comment")
		}
		s.pos = end
		s.needSpace = true
	case c == '\n':
		s.pos++
		if len(s.open) == 0 && !continuesTernary(s.src, s.pos) {
			s.flush()
		}
		s.needSpace = true
	case isBlank(c):
		s.pos++
		s.needSpace = true
	default:
		s.trackBrackets(c)
		s.emit(rest[:1])
		s.pos++
	}
}

// closers maps each opening bracket to its closing one.
var closers = map[byte]byte{'(': ')', '[': ']', '{': '}'}

// trackBrackets keeps the stack of open brackets, given the character c at the current position.
func (s *paramScanner) trackBrackets(c byte) {
	switch c {
	case '(', '[', '{':
		s.open = append(s.open, s.pos)
	case ')', ']', '}':
		if len(s.open) == 0 {
			s.failf(s.pos, "unexpected %q", c)
			return
		}
		opener := s.open[len(s.open)-1]
		if closers[s.src[opener]] != c {
			s.failf(s.pos, "%q does not match the %q at line %d", c, s.src[opener], 1+strings.Count(s.src[:opener], "\n"))
			return
		}
		s.open = s.open[:len(s.open)-1]
	}
}

// emit appends text to the current statement, preceded by a single space if whitespace was skipped.
func (s *paramScanner) emit(text string) {
	if s.needSpace && s.cur.Len() > 0 {
		s.cur.WriteByte(' ')
	}
	s.needSpace = false
	s.cur.WriteString(text)
}

// flush ends the current statement.
func (s *paramScanner) flush() {
	if s.cur.Len() > 0 {
		s.stmts = append(s.stmts, s.cur.String())
		s.cur.Reset()
	}
	s.needSpace = false
}

// continuesTernary reports whether the next token after pos (skipping whitespace and comments) is "?" or ":",
// i.e. the current statement continues with the next part of a multi-line ternary expression.
func continuesTernary(src string, pos int) bool {
	for pos < len(src) {
		switch rest := src[pos:]; {
		case strings.HasPrefix(rest, "//"):
			pos = skipLineComment(src, pos)
		case strings.HasPrefix(rest, "/*"):
			pos, _ = skipBlockComment(src, pos) // An unterminated comment is reported when the scanner reaches it.
		case rest[0] == '\n' || isBlank(rest[0]):
			pos++
		default:
			return rest[0] == '?' || rest[0] == ':'
		}
	}
	return false
}

// skipLineComment returns the position of the newline ending the comment that starts at pos (or len(src)).
func skipLineComment(src string, pos int) int {
	if i := strings.IndexByte(src[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(src)
}

// skipBlockComment returns the position after the block comment that starts at pos (len(src) if it is unterminated,
// in which case ok is false).
func skipBlockComment(src string, pos int) (end int, ok bool) {
	body := pos + len("/*")
	if i := strings.Index(src[body:], blockEnd); i >= 0 {
		return body + i + len(blockEnd), true
	}
	return len(src), false
}

// skipString returns the position after the string literal that starts at pos.
// It handles multi-line (triple-quoted) strings, escapes and (nested) interpolation.
// An unterminated string ends at the newline (a triple-quoted one at the end of src), and ok is false.
func skipString(src string, pos int) (end int, ok bool) {
	if strings.HasPrefix(src[pos:], tripleQuote) {
		body := pos + len(tripleQuote)
		if i := strings.Index(src[body:], tripleQuote); i >= 0 {
			return body + i + len(tripleQuote), true
		}
		return len(src), false
	}
	for i := pos + 1; i < len(src); i++ {
		switch {
		case src[i] == '\\' && i+1 < len(src) && src[i+1] != '\n':
			i++
		case src[i] == '\'':
			return i + 1, true
		case src[i] == '\n' || src[i] == '\\':
			return i, false
		case strings.HasPrefix(src[i:], interpStart):
			after, closed := skipInterpolation(src, i+len(interpStart))
			if !closed {
				return len(src), false
			}
			i = after - 1
		}
	}
	return len(src), false
}

// skipInterpolation returns the position after the "}" closing an interpolation whose body starts at pos
// (len(src) if it is never closed, in which case ok is false).
func skipInterpolation(src string, pos int) (end int, ok bool) {
	depth := 1
	for i := pos; i < len(src); i++ {
		switch src[i] {
		case '\'':
			after, closed := skipString(src, i)
			if !closed {
				return len(src), false
			}
			i = after - 1
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return len(src), false
}

// isBlank reports whether c is whitespace other than a newline.
func isBlank(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v'
}
