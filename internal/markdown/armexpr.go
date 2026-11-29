package markdown

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// This file converts the body of an ARM template expression (the text inside the outer square brackets, e.g.
// "if(equals(parameters('env'), 'prod'), 3, 1)") to the Bicep expression that compiles to it (e.g. "env == 'prod' ? 3 : 1").
// The expression is tokenized, parsed into a small tree and printed back with Bicep operators, adding parentheses only
// where Bicep's operator precedence requires them.

const (
	bicepNamespacePrefix  = "__bicep." // Namespace of the user-defined functions in a compiled template.
	maxARMExpressionDepth = 256        // Deepest nesting of an expression that is parsed.
	argumentSeparator     = ", "       // Separates the arguments of a call and the items of a one-line array or object.
	punctuation           = "()[],"    // Characters that are tokens on their own, apart from the dot.
	pairSize              = 2          // Number of arguments that make a key and its value in createObject.
	binaryArity           = 2          // Number of arguments of a function that is a binary operator, and the least of a chain.
	ternaryArity          = 3          // Number of arguments of the if function.
)

// Names of the ARM functions that are written differently in Bicep, or have no equivalent.
const (
	fnIf              = "if"
	fnNot             = "not"
	fnEquals          = "equals"
	fnLess            = "less"
	fnLessOrEquals    = "lessOrEquals"
	fnGreater         = "greater"
	fnGreaterOrEquals = "greaterOrEquals"
	fnAdd             = "add"
	fnSub             = "sub"
	fnMul             = "mul"
	fnDiv             = "div"
	fnMod             = "mod"
	fnAnd             = "and"
	fnOr              = "or"
	fnCoalesce        = "coalesce"
	fnFloat           = "float"
	fnCopyIndex       = "copyIndex"
)

// Precedence levels of Bicep expressions, from the loosest to the tightest binding.
const (
	precLambda = iota
	precTernary
	precCoalesce
	precOr
	precAnd
	precEquality
	precRelational
	precAdditive
	precMultiplicative
	precUnary
	precAtom    // Literals and interpolated strings, which cannot be followed by an access.
	precPostfix // Symbols, calls, accesses, arrays and objects.
)

var (
	// The error for text that is not a well-formed ARM expression.
	errARMSyntax = errors.New("invalid ARM expression")

	// The error for a well-formed ARM expression that cannot be written in Bicep.
	errARMUnsupported = errors.New("ARM expression has no Bicep equivalent")

	// Matches a function name, which is namespaced when it has dots (e.g. "__bicep.fn").
	armNameRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`)

	// Matches a property name, which is what follows a dot.
	armPropertyRegex = regexp.MustCompile(`^[A-Za-z0-9_$]+`)

	// Matches an integer literal, which is negative when it starts with a minus sign.
	armIntegerRegex = regexp.MustCompile(`^-?\d+`)

	// Matches a {n} placeholder at the start of a format string.
	armPlaceholderRegex = regexp.MustCompile(`^\{(\d+)\}`)

	// ARM functions that Bicep does not have, nor an operator or syntax for.
	armUnsupportedFunctions = map[string]struct{}{fnFloat: {}, fnCopyIndex: {}}

	// ARM functions with two arguments that are binary operators in Bicep.
	armBinaryOperators = map[string]armOperator{
		fnEquals:          {symbol: "==", prec: precEquality},
		fnLess:            {symbol: "<", prec: precRelational},
		fnLessOrEquals:    {symbol: "<=", prec: precRelational},
		fnGreater:         {symbol: ">", prec: precRelational},
		fnGreaterOrEquals: {symbol: ">=", prec: precRelational},
		fnAdd:             {symbol: "+", prec: precAdditive},
		fnSub:             {symbol: "-", prec: precAdditive},
		fnMul:             {symbol: "*", prec: precMultiplicative},
		fnDiv:             {symbol: "/", prec: precMultiplicative},
		fnMod:             {symbol: "%", prec: precMultiplicative},
	}

	// ARM functions with any number (at least two) of arguments that are chains of a binary operator in Bicep.
	armVariadicOperators = map[string]armOperator{
		fnAnd:      {symbol: "&&", prec: precAnd},
		fnOr:       {symbol: "||", prec: precOr},
		fnCoalesce: {symbol: "??", prec: precCoalesce},
	}

	// The operator that "not(equals(a, b))" is written with.
	notEqualsOperator = armOperator{symbol: "!=", prec: precEquality}
)

// armOperator is a Bicep binary operator.
type armOperator struct {
	symbol string
	prec   int
}

// armTokenKind is the kind of a token of an ARM expression.
type armTokenKind int

const (
	tokEOF armTokenKind = iota
	tokString
	tokInteger
	tokIdentifier
	tokPunctuation
)

// armToken is a token of an ARM expression: the text of a string is its unescaped body.
type armToken struct {
	kind armTokenKind
	text string
}

// armKind is the kind of a node of a parsed ARM expression.
type armKind int

const (
	armString  armKind = iota // text is the unescaped body of the string literal.
	armInteger                // text is the decimal value.
	armKeyword                // text is true, false or null.
	armCall                   // text is the function name and args are the arguments.
	armMember                 // text is the property name and args[0] is the target (target.text).
	armIndex                  // args[0] is the target and args[1] the index (target[index]).
)

// armNode is a node of a parsed ARM expression.
type armNode struct {
	kind armKind
	text string
	args []*armNode
}

// convertARMExpression converts the body of an ARM expression to the equivalent Bicep expression.
// It fails with errARMSyntax if the body is not a well-formed ARM expression, and with errARMUnsupported if it uses
// something that Bicep cannot express (such as the float function).
func convertARMExpression(body string) (string, error) {
	node, err := parseARMExpression(body)
	if err != nil {
		return "", err
	}
	expression, err := newARMPrinter().print(node)
	if err != nil {
		return "", err
	}
	return expression.text, nil
}

// tokenizeARM splits the body of an ARM expression into tokens, ending with a tokEOF token.
// A dotted name such as "__bicep.fn" is a single identifier token if it is the name of a call.
func tokenizeARM(body string) ([]armToken, error) {
	var tokens []armToken
	for i := 0; i < len(body); {
		if strings.IndexByte(" \t\r\n", body[i]) >= 0 {
			i++
			continue
		}
		scanned, size, err := scanARMToken(body[i:], endsWithDot(tokens))
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, scanned)
		i += size
	}
	return append(tokens, armToken{kind: tokEOF}), nil
}

// endsWithDot reports whether the last token is a dot, as opposed to a string that is a dot.
func endsWithDot(tokens []armToken) bool {
	if len(tokens) == 0 {
		return false
	}
	last := tokens[len(tokens)-1]
	return last.kind == tokPunctuation && last.text == "."
}

// scanARMToken scans the token at the start of text, which is not blank, and returns it with its length in bytes.
// The afterDot flag tells that the previous token is a dot, which is followed by a property name instead of an identifier.
func scanARMToken(text string, afterDot bool) (armToken, int, error) {
	c := text[0]
	switch {
	case afterDot:
		if name := armPropertyRegex.FindString(text); name != "" {
			return armToken{kind: tokIdentifier, text: name}, len(name), nil
		}
	case c == '\'':
		return scanARMString(text)
	case c == '.' || strings.IndexByte(punctuation, c) >= 0:
		return armToken{kind: tokPunctuation, text: text[:1]}, 1, nil
	case c == '-' || (c >= '0' && c <= '9'):
		return scanARMInteger(text)
	default:
		if name := armNameRegex.FindString(text); name != "" {
			name = trimARMName(name, text[len(name):])
			return armToken{kind: tokIdentifier, text: name}, len(name), nil
		}
	}
	return armToken{}, 0, fmt.Errorf("%w: unexpected character %q", errARMSyntax, c)
}

// trimARMName returns the name without its dotted segments unless it is a call, that is, "(" is next in rest.
// A name that is not a call is a bare keyword, which has no dots.
func trimARMName(name, rest string) string {
	if !strings.Contains(name, ".") || strings.HasPrefix(strings.TrimLeft(rest, " \t\r\n"), "(") {
		return name
	}
	first, _, _ := strings.Cut(name, ".")
	return first
}

// scanARMString scans the string literal at the start of text, which starts with a quote, where a doubled quote is an escaped one.
func scanARMString(text string) (armToken, int, error) {
	var sb strings.Builder
	for i := 1; i < len(text); i++ {
		if text[i] != '\'' {
			sb.WriteByte(text[i])
			continue
		}
		if i+1 < len(text) && text[i+1] == '\'' {
			sb.WriteByte('\'')
			i++
			continue
		}
		return armToken{kind: tokString, text: sb.String()}, i + 1, nil
	}
	return armToken{}, 0, fmt.Errorf("%w: unterminated string literal", errARMSyntax)
}

// scanARMInteger scans the integer literal at the start of text; it must fit in 64 bits and cannot be followed by a decimal point.
func scanARMInteger(text string) (armToken, int, error) {
	digits := armIntegerRegex.FindString(text)
	value, err := strconv.ParseInt(digits, 10, 64)
	if digits == "" || err != nil || strings.HasPrefix(text[len(digits):], ".") {
		return armToken{}, 0, fmt.Errorf("%w: invalid number at %q", errARMSyntax, text)
	}
	return armToken{kind: tokInteger, text: strconv.FormatInt(value, 10)}, len(digits), nil
}

// armParser is a recursive-descent parser of ARM expressions.
type armParser struct {
	tokens []armToken
	pos    int
	depth  int
}

// parseARMExpression parses the body of an ARM expression.
func parseARMExpression(body string) (*armNode, error) {
	tokens, err := tokenizeARM(body)
	if err != nil {
		return nil, err
	}
	parser := &armParser{tokens: tokens}
	node, err := parser.expression()
	if err != nil {
		return nil, err
	}
	if next := parser.peek(); next.kind != tokEOF {
		return nil, fmt.Errorf("%w: unexpected %q after the expression", errARMSyntax, next.text)
	}
	return node, nil
}

// peek returns the current token.
func (p *armParser) peek() armToken {
	return p.tokens[p.pos]
}

// accept consumes the current token if it is the given punctuation and reports whether it did.
func (p *armParser) accept(punct string) bool {
	if tok := p.peek(); tok.kind == tokPunctuation && tok.text == punct {
		p.pos++
		return true
	}
	return false
}

// expression parses a primary expression followed by any number of property and index accesses.
func (p *armParser) expression() (*armNode, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxARMExpressionDepth {
		return nil, fmt.Errorf("%w: nested too deeply", errARMSyntax)
	}

	node, err := p.primary()
	for err == nil {
		switch {
		case p.accept("."):
			node, err = p.member(node)
		case p.accept("["):
			node, err = p.index(node)
		default:
			return node, nil
		}
	}
	return nil, err
}

// member parses the property name after a dot.
func (p *armParser) member(target *armNode) (*armNode, error) {
	name := p.peek()
	if name.kind != tokIdentifier {
		return nil, fmt.Errorf("%w: expected a property name after the dot", errARMSyntax)
	}
	p.pos++
	return &armNode{kind: armMember, text: name.text, args: []*armNode{target}}, nil
}

// index parses the index expression and closing bracket after an opening bracket.
func (p *armParser) index(target *armNode) (*armNode, error) {
	key, err := p.expression()
	if err != nil {
		return nil, err
	}
	if !p.accept("]") {
		return nil, fmt.Errorf("%w: expected a closing bracket after the index", errARMSyntax)
	}
	return &armNode{kind: armIndex, args: []*armNode{target, key}}, nil
}

// primary parses a literal, a keyword or a function call.
func (p *armParser) primary() (*armNode, error) {
	tok := p.peek()
	p.pos++
	switch tok.kind {
	case tokString:
		return &armNode{kind: armString, text: tok.text}, nil
	case tokInteger:
		return &armNode{kind: armInteger, text: tok.text}, nil
	case tokIdentifier:
		if p.accept("(") {
			return p.call(tok.text)
		}
		if tok.text == trueLiteral || tok.text == falseLiteral || tok.text == nullLiteral {
			return &armNode{kind: armKeyword, text: tok.text}, nil
		}
		return nil, fmt.Errorf("%w: unexpected identifier %q", errARMSyntax, tok.text)
	case tokEOF:
		return nil, fmt.Errorf("%w: unexpected end of the expression", errARMSyntax)
	default:
		return nil, fmt.Errorf("%w: unexpected %q", errARMSyntax, tok.text)
	}
}

// call parses the arguments and closing parenthesis of a call to the named function.
func (p *armParser) call(name string) (*armNode, error) {
	node := &armNode{kind: armCall, text: name}
	if p.accept(")") {
		return node, nil
	}
	for {
		arg, err := p.expression()
		if err != nil {
			return nil, err
		}
		node.args = append(node.args, arg)
		if p.accept(")") {
			return node, nil
		}
		if !p.accept(",") {
			return nil, fmt.Errorf("%w: expected a comma or closing parenthesis in the call of %s", errARMSyntax, name)
		}
	}
}

// bicepExpr is a printed Bicep expression with its precedence.
// The safe flag marks a chain of safe dereferences (a.?b), which Bicep continues with any property access that follows.
type bicepExpr struct {
	text string
	prec int
	safe bool
}

// armHandler prints a call to an ARM function that Bicep spells differently.
type armHandler func(args []*armNode) (bicepExpr, error)

// armPrinter prints parsed ARM expressions as Bicep expressions.
type armPrinter struct {
	handlers map[string]armHandler // By ARM function name.
}

// newARMPrinter returns a printer that knows how to spell the ARM functions that Bicep has syntax for.
func newARMPrinter() *armPrinter {
	p := &armPrinter{}
	p.handlers = map[string]armHandler{
		fnIf:              p.ternary,
		fnNot:             p.not,
		trueLiteral:       p.keyword(trueLiteral),
		falseLiteral:      p.keyword(falseLiteral),
		nullLiteral:       p.keyword(nullLiteral),
		"createArray":     p.createArray,
		"createObject":    p.createObject,
		"format":          p.format,
		"tryGet":          p.tryGet,
		"indexFromEnd":    p.indexFromEnd(false),
		"tryIndexFromEnd": p.indexFromEnd(true),
		"parameters":      p.symbol,
		"variables":       p.symbol,
		"lambdaVariables": p.symbol,
		"lambda":          p.lambda,
	}
	for name, op := range armBinaryOperators {
		p.handlers[name] = p.operator(op, binaryArity)
	}
	for name, op := range armVariadicOperators {
		p.handlers[name] = p.operator(op, 0)
	}
	return p
}

// print prints a node as a Bicep expression.
func (p *armPrinter) print(n *armNode) (bicepExpr, error) {
	switch n.kind {
	case armString:
		return bicepExpr{text: quoteBicepString(n.text), prec: precAtom}, nil
	case armInteger:
		if strings.HasPrefix(n.text, "-") {
			return bicepExpr{text: n.text, prec: precUnary}, nil
		}
		return bicepExpr{text: n.text, prec: precAtom}, nil
	case armKeyword:
		return bicepExpr{text: n.text, prec: precAtom}, nil
	case armMember:
		return p.access(n.args[0], &armNode{kind: armString, text: n.text}, false)
	case armIndex:
		return p.access(n.args[0], n.args[1], false)
	default:
		return p.call(n)
	}
}

// operand prints a node, within parentheses if its precedence is lower than min.
func (p *armPrinter) operand(n *armNode, minPrec int) (string, error) {
	expression, err := p.print(n)
	if err != nil {
		return "", err
	}
	if expression.prec < minPrec {
		return "(" + expression.text + ")", nil
	}
	return expression.text, nil
}

// operands prints the nodes at the same minimum precedence.
func (p *armPrinter) operands(nodes []*armNode, minPrec int) ([]string, error) {
	texts := make([]string, len(nodes))
	for i, n := range nodes {
		text, err := p.operand(n, minPrec)
		if err != nil {
			return nil, err
		}
		texts[i] = text
	}
	return texts, nil
}

// call prints a call to a function, which is the same call in Bicep unless the function is known to be spelled differently.
// User-defined functions are in the Bicep namespace, so they never take the place of an ARM function.
func (p *armPrinter) call(n *armNode) (bicepExpr, error) {
	if name, namespaced := strings.CutPrefix(n.text, bicepNamespacePrefix); namespaced {
		return p.plainCall(name, n.args)
	}
	if handler, ok := p.handlers[n.text]; ok {
		return handler(n.args)
	}
	if _, unsupported := armUnsupportedFunctions[n.text]; unsupported {
		return bicepExpr{}, fmt.Errorf("%w: function %s", errARMUnsupported, n.text)
	}
	return p.plainCall(n.text, n.args)
}

// plainCall prints a call to the function with the same name.
func (p *armPrinter) plainCall(name string, args []*armNode) (bicepExpr, error) {
	texts, err := p.operands(args, precLambda)
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: name + "(" + strings.Join(texts, argumentSeparator) + ")", prec: precPostfix}, nil
}

// arity reports an error unless the call has the expected number of arguments.
func arity(name string, args []*armNode, want int) error {
	if len(args) != want {
		return fmt.Errorf("%w: %s takes %d arguments, got %d", errARMUnsupported, name, want, len(args))
	}
	return nil
}

// ternary prints a call to if as a conditional expression with the condition, the true branch and the false branch.
func (p *armPrinter) ternary(args []*armNode) (bicepExpr, error) {
	if err := arity(fnIf, args, ternaryArity); err != nil {
		return bicepExpr{}, err
	}
	condition, err := p.operand(args[0], precCoalesce)
	if err != nil {
		return bicepExpr{}, err
	}
	branches, err := p.operands(args[1:], precTernary)
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: condition + " ? " + branches[0] + " : " + branches[1], prec: precTernary}, nil
}

// operator returns the handler of a function that is the operator in Bicep. The function takes the given number of
// arguments (a binary operator) or, if count is 0, any number of them but at least two, which makes a chain.
func (p *armPrinter) operator(op armOperator, count int) armHandler {
	return func(args []*armNode) (bicepExpr, error) {
		if (count > 0 && len(args) != count) || len(args) < binaryArity {
			return bicepExpr{}, fmt.Errorf("%w: operator %s with %d operands", errARMUnsupported, op.symbol, len(args))
		}
		return p.chain(op, args)
	}
}

// chain prints the operands separated by the operator.
func (p *armPrinter) chain(op armOperator, args []*armNode) (bicepExpr, error) {
	first, err := p.operand(args[0], op.prec)
	if err != nil {
		return bicepExpr{}, err
	}
	rest, err := p.operands(args[1:], op.prec+1)
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: strings.Join(append([]string{first}, rest...), " "+op.symbol+" "), prec: op.prec}, nil
}

// not prints not(equals(a, b)) as a != b and not(x) as !x.
func (p *armPrinter) not(args []*armNode) (bicepExpr, error) {
	if err := arity(fnNot, args, 1); err != nil {
		return bicepExpr{}, err
	}
	if inner := args[0]; inner.kind == armCall && inner.text == fnEquals && len(inner.args) == 2 {
		return p.chain(notEqualsOperator, inner.args)
	}
	operand, err := p.operand(args[0], precAtom) // Bicep does not accept !!x, so a nested negation gets parentheses.
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: "!" + operand, prec: precUnary}, nil
}

// keyword returns the handler of a function without arguments that is a literal in Bicep.
func (p *armPrinter) keyword(literal string) armHandler {
	return func(args []*armNode) (bicepExpr, error) {
		if err := arity(literal, args, 0); err != nil {
			return bicepExpr{}, err
		}
		return bicepExpr{text: literal, prec: precAtom}, nil
	}
}

// createArray prints createArray(a, b) as [a, b].
func (p *armPrinter) createArray(args []*armNode) (bicepExpr, error) {
	texts, err := p.operands(args, precLambda)
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: "[" + strings.Join(texts, argumentSeparator) + "]", prec: precPostfix}, nil
}

// createObject prints createObject('k', v) as { k: v }; the keys must be string literals.
func (p *armPrinter) createObject(args []*armNode) (bicepExpr, error) {
	if len(args)%2 != 0 {
		return bicepExpr{}, fmt.Errorf("%w: createObject takes pairs of arguments, got %d", errARMUnsupported, len(args))
	}
	if len(args) == 0 {
		return bicepExpr{text: emptyObject, prec: precPostfix}, nil
	}
	properties := make([]string, 0, len(args)/pairSize)
	for i := 0; i < len(args); i += pairSize {
		if args[i].kind != armString {
			return bicepExpr{}, fmt.Errorf("%w: createObject with a key that is not a string literal", errARMUnsupported)
		}
		value, err := p.operand(args[i+1], precLambda)
		if err != nil {
			return bicepExpr{}, err
		}
		properties = append(properties, bicepKey(args[i].text)+": "+value)
	}
	return bicepExpr{text: "{ " + strings.Join(properties, argumentSeparator) + " }", prec: precPostfix}, nil
}

// formatPart is a part of a format string: the text (index is -1) or the {index} placeholder.
type formatPart struct {
	text  string
	index int
}

// parseFormatString splits a format string into its parts, in which "{{" and "}}" are the literal braces.
// It reports false if the string has anything else that is not plain text or a {n} placeholder.
func parseFormatString(format string) ([]formatPart, bool) {
	var parts []formatPart
	var text strings.Builder
	for rest := format; rest != ""; {
		switch {
		case strings.HasPrefix(rest, "{{"), strings.HasPrefix(rest, "}}"):
			text.WriteString(rest[:1])
			rest = rest[2:]
		case rest[0] == '{':
			match := armPlaceholderRegex.FindStringSubmatch(rest)
			if match == nil {
				return nil, false
			}
			index, err := strconv.Atoi(match[1])
			if err != nil {
				return nil, false
			}
			parts = append(parts, formatPart{text: text.String(), index: -1}, formatPart{index: index})
			text.Reset()
			rest = rest[len(match[0]):]
		case rest[0] == '}':
			return nil, false
		default:
			text.WriteByte(rest[0])
			rest = rest[1:]
		}
	}
	return append(parts, formatPart{text: text.String(), index: -1}), true
}

// usesAllArguments reports whether the placeholders refer to arguments that exist, and to every one of them.
func usesAllArguments(parts []formatPart, count int) bool {
	used := make([]bool, count)
	for _, part := range parts {
		if part.index < 0 {
			continue
		}
		if part.index >= count {
			return false
		}
		used[part.index] = true
	}
	for _, u := range used {
		if !u {
			return false
		}
	}
	return true
}

// format prints format('a{0}b', x) as the interpolated string 'a${x}b'; the text of an argument that is a string literal
// becomes part of the string. A format call that is not a literal string with plain {n} placeholders for all its arguments
// stays a call.
func (p *armPrinter) format(args []*armNode) (bicepExpr, error) {
	if len(args) == 0 || args[0].kind != armString {
		return p.plainCall("format", args)
	}
	parts, ok := parseFormatString(args[0].text)
	if !ok || !usesAllArguments(parts, len(args)-1) {
		return p.plainCall("format", args)
	}
	var sb, text strings.Builder // text is the literal text that is not escaped yet, as "$" and "{" make "${" only together.
	sb.WriteString("'")
	for _, part := range parts {
		if part.index < 0 {
			text.WriteString(part.text)
			continue
		}
		arg := args[part.index+1]
		if arg.kind == armString {
			text.WriteString(arg.text)
			continue
		}
		expression, err := p.operand(arg, precLambda)
		if err != nil {
			return bicepExpr{}, err
		}
		sb.WriteString(bicepStringEscaper.Replace(text.String()) + "${" + expression + "}")
		text.Reset()
	}
	sb.WriteString(bicepStringEscaper.Replace(text.String()) + "'")
	return bicepExpr{text: sb.String(), prec: precAtom}, nil
}

// target prints the node that a property or index access applies to.
// It needs parentheses unless it can be followed by an access; the one that is a safe dereference (a.?b) also does
// if the access is not safe, since Bicep reads a.?b.c as a single safe chain.
func (p *armPrinter) target(n *armNode, safeAccess bool) (string, error) {
	expression, err := p.print(n)
	if err != nil {
		return "", err
	}
	if expression.prec < precPostfix || (expression.safe && !safeAccess) {
		return "(" + expression.text + ")", nil
	}
	return expression.text, nil
}

// selector prints what follows the target of an access to key: .key for a property name, ['key'] for any other
// string and [key] for an expression. A safe access is .?key and [?key].
func (p *armPrinter) selector(key *armNode, safe bool) (string, error) {
	opening, dot := "[", "."
	if safe {
		opening, dot = "[?", ".?"
	}
	if key.kind != armString {
		text, err := p.operand(key, precLambda)
		return opening + text + "]", err
	}
	if _, literal := bicepLiteralKeys[key.text]; !literal && identifierRegex.MatchString(key.text) {
		return dot + key.text, nil
	}
	return opening + quoteBicepString(key.text) + "]", nil
}

// access prints the access of key on target.
func (p *armPrinter) access(target, key *armNode, safe bool) (bicepExpr, error) {
	text, err := p.target(target, safe)
	if err != nil {
		return bicepExpr{}, err
	}
	selector, err := p.selector(key, safe)
	if err != nil {
		return bicepExpr{}, err
	}
	return bicepExpr{text: text + selector, prec: precPostfix, safe: safe}, nil
}

// tryGet prints tryGet(a, 'k') as a.?k; further keys continue the chain: tryGet(a, 'k', 'l') is a.?k.l.
func (p *armPrinter) tryGet(args []*armNode) (bicepExpr, error) {
	if len(args) < binaryArity {
		return bicepExpr{}, fmt.Errorf("%w: tryGet takes at least 2 arguments, got %d", errARMUnsupported, len(args))
	}
	expression, err := p.access(args[0], args[1], true)
	if err != nil {
		return bicepExpr{}, err
	}
	for _, key := range args[2:] {
		selector, err := p.selector(key, false)
		if err != nil {
			return bicepExpr{}, err
		}
		expression.text += selector
	}
	return expression, nil
}

// indexFromEnd returns the handler that prints indexFromEnd(a, n) as a[^n] and tryIndexFromEnd(a, n) as a[?^n].
func (p *armPrinter) indexFromEnd(safe bool) armHandler {
	opening := "[^"
	if safe {
		opening = "[?^"
	}
	return func(args []*armNode) (bicepExpr, error) {
		if err := arity("indexFromEnd", args, binaryArity); err != nil {
			return bicepExpr{}, err
		}
		target, err := p.target(args[0], safe)
		if err != nil {
			return bicepExpr{}, err
		}
		index, err := p.operand(args[1], precLambda)
		if err != nil {
			return bicepExpr{}, err
		}
		return bicepExpr{text: target + opening + index + "]", prec: precPostfix, safe: safe}, nil
	}
}

// symbol prints parameters('x'), variables('x') and lambdaVariables('x') as the symbol x.
func (p *armPrinter) symbol(args []*armNode) (bicepExpr, error) {
	if len(args) != 1 || args[0].kind != armString || !identifierRegex.MatchString(args[0].text) {
		return bicepExpr{}, fmt.Errorf("%w: a reference that is not to a named symbol", errARMUnsupported)
	}
	return bicepExpr{text: args[0].text, prec: precPostfix}, nil
}

// lambda prints lambda('x', body) as x => body and lambda('x', 'y', body) as (x, y) => body.
func (p *armPrinter) lambda(args []*armNode) (bicepExpr, error) {
	if len(args) < binaryArity {
		return bicepExpr{}, fmt.Errorf("%w: lambda takes a parameter and a body", errARMUnsupported)
	}
	names := make([]string, 0, len(args)-1)
	for _, arg := range args[:len(args)-1] {
		if arg.kind != armString || !identifierRegex.MatchString(arg.text) {
			return bicepExpr{}, fmt.Errorf("%w: lambda parameter that is not a name", errARMUnsupported)
		}
		names = append(names, arg.text)
	}
	body, err := p.operand(args[len(args)-1], precLambda)
	if err != nil {
		return bicepExpr{}, err
	}
	parameters := names[0]
	if len(names) > 1 {
		parameters = "(" + strings.Join(names, argumentSeparator) + ")"
	}
	return bicepExpr{text: parameters + " => " + body, prec: precLambda}, nil
}
