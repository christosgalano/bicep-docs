package template

import (
	"errors"
	"fmt"
	"io/fs"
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

const (
	paramFileExt = ".bicepparam"
	windowsOS    = "windows"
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

// FindParamFiles returns the .bicepparam files below root whose using target is the template at templatePath.
//
// Hidden directories (names starting with ".") are skipped. Parameter values are taken from the source text only;
// values of extended base files are merged in and marked with the file they were inherited from.
// The result is sorted by path.
func FindParamFiles(templatePath, root string) ([]types.ParamFile, error) {
	want, err := pathKey(templatePath)
	if err != nil {
		return nil, err
	}

	var found []types.ParamFile
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), paramFileExt) {
			return nil
		}
		pf, ok, perr := loadTargetingParamFile(path, want)
		if perr != nil {
			return perr
		}
		if ok {
			found = append(found, pf)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to find parameter files in %q: %w", root, err)
	}

	slices.SortFunc(found, func(a, b types.ParamFile) int { return strings.Compare(a.Path, b.Path) })
	return found, nil
}

// loadTargetingParamFile parses the file at path and, if it targets the template identified by wantKey,
// returns its (merged) values. The boolean is false when the file does not target the template.
func loadTargetingParamFile(path, wantKey string) (types.ParamFile, bool, error) {
	src, err := readParamSource(path)
	if err != nil {
		return types.ParamFile{}, false, err
	}
	if src.using == "" {
		return types.ParamFile{}, false, nil
	}
	key, err := pathKey(resolveRelative(path, src.using))
	if err != nil {
		return types.ParamFile{}, false, err
	}
	if key != wantKey {
		return types.ParamFile{}, false, nil
	}

	self, err := pathKey(path)
	if err != nil {
		return types.ParamFile{}, false, err
	}
	values, err := resolveValues(path, src, []string{self})
	if err != nil {
		return types.ParamFile{}, false, err
	}
	return types.ParamFile{Path: path, Values: values}, true, nil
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
			return nil, fmt.Errorf("failed to read base of %q: %w", path, err)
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
	return parseParamSource(string(data)), nil
}

// parseParamSource extracts the using target, the extends target and the param assignments from Bicep parameters source.
func parseParamSource(src string) *paramSource {
	ps := &paramSource{params: make(map[string]string)}
	seenUsing, seenExtends := false, false

	for _, stmt := range scanStatements(src) {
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
	return ps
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

// pathKey returns the cleaned absolute form of path used to compare paths.
// It is lower-cased on Windows, where file names are case-insensitive.
func pathKey(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve path %q: %w", path, err)
	}
	if runtime.GOOS == windowsOS {
		abs = strings.ToLower(abs)
	}
	return abs, nil
}

// paramScanner splits Bicep parameters source into top-level statements.
//
// Each statement is returned normalized: comments are removed and whitespace outside string literals is
// collapsed to single spaces. String literals are copied verbatim. A statement ends at a newline that is
// outside strings, comments and brackets, unless the next token is the "?" or ":" of a multi-line ternary.
type paramScanner struct {
	src       string
	pos       int
	depth     int  // nesting depth of (), [] and {}
	needSpace bool // whitespace was seen since the last emitted text
	cur       strings.Builder
	stmts     []string
}

// scanStatements returns the normalized top-level statements of src.
func scanStatements(src string) []string {
	s := &paramScanner{src: strings.TrimPrefix(src, utf8BOM)}
	for s.pos < len(s.src) {
		s.step()
	}
	s.flush()
	return s.stmts
}

// step consumes the next token.
func (s *paramScanner) step() {
	c := s.src[s.pos]
	rest := s.src[s.pos:]
	switch {
	case c == '\'':
		end := skipString(s.src, s.pos)
		s.emit(s.src[s.pos:end])
		s.pos = end
	case c == '#' || strings.HasPrefix(rest, "//"):
		s.pos = skipLineComment(s.src, s.pos)
		s.needSpace = true
	case strings.HasPrefix(rest, "/*"):
		s.pos = skipBlockComment(s.src, s.pos)
		s.needSpace = true
	case c == '\n':
		s.pos++
		if s.depth == 0 && !continuesTernary(s.src, s.pos) {
			s.flush()
		}
		s.needSpace = true
	case isBlank(c):
		s.pos++
		s.needSpace = true
	default:
		s.trackDepth(c)
		s.emit(rest[:1])
		s.pos++
	}
}

func (s *paramScanner) trackDepth(c byte) {
	switch c {
	case '(', '[', '{':
		s.depth++
	case ')', ']', '}':
		if s.depth > 0 {
			s.depth--
		}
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
			pos = skipBlockComment(src, pos)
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

// skipBlockComment returns the position after the block comment that starts at pos (or len(src) if unterminated).
func skipBlockComment(src string, pos int) int {
	body := pos + len("/*")
	if i := strings.Index(src[body:], blockEnd); i >= 0 {
		return body + i + len(blockEnd)
	}
	return len(src)
}

// skipString returns the position after the string literal that starts at pos.
// It handles multi-line (triple-quoted) strings, escapes and (nested) interpolation.
// An unterminated single-line string ends at the newline.
func skipString(src string, pos int) int {
	if strings.HasPrefix(src[pos:], tripleQuote) {
		body := pos + len(tripleQuote)
		if i := strings.Index(src[body:], tripleQuote); i >= 0 {
			return body + i + len(tripleQuote)
		}
		return len(src)
	}
	for i := pos + 1; i < len(src); i++ {
		switch {
		case src[i] == '\\':
			i++
		case src[i] == '\'':
			return i + 1
		case src[i] == '\n':
			return i
		case strings.HasPrefix(src[i:], interpStart):
			i = skipInterpolation(src, i+len(interpStart)) - 1
		}
	}
	return len(src)
}

// skipInterpolation returns the position after the "}" closing an interpolation whose body starts at pos.
func skipInterpolation(src string, pos int) int {
	depth := 1
	for i := pos; i < len(src); i++ {
		switch src[i] {
		case '\'':
			i = skipString(src, i) - 1
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(src)
}

// isBlank reports whether c is whitespace other than a newline.
func isBlank(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v'
}
