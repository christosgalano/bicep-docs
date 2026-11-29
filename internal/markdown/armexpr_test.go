package markdown

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func Test_tokenizeARM(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    []armToken
		wantErr error
	}{
		{name: "empty", body: "", want: []armToken{{kind: tokEOF}}},
		{name: "blank", body: " \t\r\n", want: []armToken{{kind: tokEOF}}},
		{
			name: "call_with_arguments",
			body: "add(1, 'a')",
			want: []armToken{
				{tokIdentifier, "add"}, {tokPunctuation, "("}, {tokInteger, "1"}, {tokPunctuation, ","},
				{tokString, "a"}, {tokPunctuation, ")"}, {kind: tokEOF},
			},
		},
		{name: "string_with_escaped_quote", body: "'it''s'", want: []armToken{{tokString, "it's"}, {kind: tokEOF}}},
		{name: "string_of_only_a_quote", body: "''''", want: []armToken{{tokString, "'"}, {kind: tokEOF}}},
		{name: "empty_string", body: "''", want: []armToken{{tokString, ""}, {kind: tokEOF}}},
		{name: "string_with_punctuation", body: "'(,).[]'", want: []armToken{{tokString, "(,).[]"}, {kind: tokEOF}}},
		{name: "string_that_is_a_dot_is_not_a_dot", body: "f('.', 1)", want: []armToken{
			{tokIdentifier, "f"}, {tokPunctuation, "("}, {tokString, "."}, {tokPunctuation, ","}, {tokInteger, "1"}, {tokPunctuation, ")"}, {kind: tokEOF},
		}},
		{name: "negative_integer", body: "-12", want: []armToken{{tokInteger, "-12"}, {kind: tokEOF}}},
		{name: "integer_above_32_bits", body: "5000000000", want: []armToken{{tokInteger, "5000000000"}, {kind: tokEOF}}},
		{name: "integer_is_normalized", body: "007", want: []armToken{{tokInteger, "7"}, {kind: tokEOF}}},
		{name: "namespaced_call", body: "__bicep.fn(1)", want: []armToken{
			{tokIdentifier, "__bicep.fn"}, {tokPunctuation, "("}, {tokInteger, "1"}, {tokPunctuation, ")"}, {kind: tokEOF},
		}},
		{name: "namespaced_call_with_space", body: "__bicep.fn (1)", want: []armToken{
			{tokIdentifier, "__bicep.fn"}, {tokPunctuation, "("}, {tokInteger, "1"}, {tokPunctuation, ")"}, {kind: tokEOF},
		}},
		{name: "property_access_after_call", body: "f().a.b", want: []armToken{
			{tokIdentifier, "f"}, {tokPunctuation, "("}, {tokPunctuation, ")"}, {tokPunctuation, "."}, {tokIdentifier, "a"},
			{tokPunctuation, "."}, {tokIdentifier, "b"}, {kind: tokEOF},
		}},
		{name: "property_may_start_with_digit", body: "f().0a", want: []armToken{
			{tokIdentifier, "f"}, {tokPunctuation, "("}, {tokPunctuation, ")"}, {tokPunctuation, "."}, {tokIdentifier, "0a"}, {kind: tokEOF},
		}},
		{name: "index_access", body: "f()[0]", want: []armToken{
			{tokIdentifier, "f"}, {tokPunctuation, "("}, {tokPunctuation, ")"}, {tokPunctuation, "["}, {tokInteger, "0"}, {tokPunctuation, "]"}, {kind: tokEOF},
		}},
		{name: "bare_dotted_name_is_cut_at_the_dot", body: "a.b", want: []armToken{
			{tokIdentifier, "a"}, {tokPunctuation, "."}, {tokIdentifier, "b"}, {kind: tokEOF},
		}},
		{name: "unterminated_string", body: "'abc", wantErr: errARMSyntax},
		{name: "unterminated_string_ending_in_escape", body: "'abc''", wantErr: errARMSyntax},
		{name: "unexpected_character", body: "a # b", wantErr: errARMSyntax},
		{name: "operator_is_not_arm", body: "1 + 2", wantErr: errARMSyntax},
		{name: "lone_minus", body: "-", wantErr: errARMSyntax},
		{name: "integer_overflow", body: "99999999999999999999", wantErr: errARMSyntax},
		{name: "decimal_number", body: "1.5", wantErr: errARMSyntax},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tokenizeARM(tt.body)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error: got %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_parseARMExpression(t *testing.T) {
	str := func(s string) *armNode { return &armNode{kind: armString, text: s} }
	tests := []struct {
		name    string
		body    string
		want    *armNode
		wantErr error
	}{
		{name: "string", body: "'a'", want: str("a")},
		{name: "integer", body: " -3 ", want: &armNode{kind: armInteger, text: "-3"}},
		{name: "keyword_true", body: "true", want: &armNode{kind: armKeyword, text: "true"}},
		{name: "keyword_false", body: "false", want: &armNode{kind: armKeyword, text: "false"}},
		{name: "keyword_null", body: "null", want: &armNode{kind: armKeyword, text: "null"}},
		{name: "call_without_arguments", body: "utcNow()", want: &armNode{kind: armCall, text: "utcNow"}},
		{
			name: "call_with_nested_call",
			body: "f(g(1), 'a')",
			want: &armNode{kind: armCall, text: "f", args: []*armNode{
				{kind: armCall, text: "g", args: []*armNode{{kind: armInteger, text: "1"}}}, str("a"),
			}},
		},
		{
			name: "member_chain",
			body: "f().a.b",
			want: &armNode{kind: armMember, text: "b", args: []*armNode{
				{kind: armMember, text: "a", args: []*armNode{{kind: armCall, text: "f"}}},
			}},
		},
		{
			name: "index_of_member",
			body: "f().a[1]",
			want: &armNode{kind: armIndex, args: []*armNode{
				{kind: armMember, text: "a", args: []*armNode{{kind: armCall, text: "f"}}},
				{kind: armInteger, text: "1"},
			}},
		},
		{
			name: "namespaced_function",
			body: "__bicep.fn()",
			want: &armNode{kind: armCall, text: "__bicep.fn"},
		},
		{name: "empty", body: "", wantErr: errARMSyntax},
		{name: "unknown_bare_identifier", body: "foo", wantErr: errARMSyntax},
		{name: "bare_dotted_identifier", body: "a.b", wantErr: errARMSyntax},
		{name: "trailing_tokens", body: "1 2", wantErr: errARMSyntax},
		{name: "trailing_paren", body: "f())", wantErr: errARMSyntax},
		{name: "missing_closing_paren", body: "f(1", wantErr: errARMSyntax},
		{name: "missing_comma", body: "f(1 2)", wantErr: errARMSyntax},
		{name: "trailing_comma", body: "f(1,)", wantErr: errARMSyntax},
		{name: "leading_comma", body: "f(,1)", wantErr: errARMSyntax},
		{name: "missing_closing_bracket", body: "f()[1", wantErr: errARMSyntax},
		{name: "empty_index", body: "f()[]", wantErr: errARMSyntax},
		{name: "dot_without_property", body: "f().", wantErr: errARMSyntax},
		{name: "dot_before_string", body: "f().'a'", wantErr: errARMSyntax},
		{name: "opening_paren_alone", body: "(", wantErr: errARMSyntax},
		{name: "parenthesized_expression", body: "(1)", wantErr: errARMSyntax},
		{name: "nested_too_deeply", body: strings.Repeat("f(", maxARMExpressionDepth+1) + strings.Repeat(")", maxARMExpressionDepth+1), wantErr: errARMSyntax},
		{name: "tokenizer_error", body: "f('a)", wantErr: errARMSyntax},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseARMExpression(tt.body)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error: got %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func Test_parseARMExpression_depth_limit_is_exact(t *testing.T) {
	body := strings.Repeat("f(", maxARMExpressionDepth) + strings.Repeat(")", maxARMExpressionDepth)
	if _, err := parseARMExpression(body); err != nil {
		t.Errorf("nesting of %d calls should parse, got %v", maxARMExpressionDepth, err)
	}
}

func Test_convertARMExpression(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr error
	}{
		// Ternary and the operators that compile to if/equals/not/and/or/..., as emitted by `bicep build`.
		{name: "ternary", body: "if(parameters('b'), 3, 1)", want: "b ? 3 : 1"},
		{name: "ternary_with_call_condition", body: "if(empty(parameters('p')), 'a', 'b')", want: "empty(p) ? 'a' : 'b'"},
		{name: "ternary_nested_in_true_branch", body: "if(parameters('b'), if(greater(parameters('n'), 1), 1, 2), 3)", want: "b ? n > 1 ? 1 : 2 : 3"},
		{name: "ternary_nested_in_false_branch", body: "if(parameters('b'), 1, if(greater(parameters('n'), 1), 2, 3))", want: "b ? 1 : n > 1 ? 2 : 3"},
		{name: "ternary_nested_in_condition", body: "if(if(parameters('b'), true(), false()), 'x', 'y')", want: "(b ? true : false) ? 'x' : 'y'"},
		{name: "ternary_condition_is_comparison_of_ternary", body: "if(greater(if(parameters('b'), 1, 2), 1), 4, 5)", want: "(b ? 1 : 2) > 1 ? 4 : 5"},
		{name: "ternary_as_arithmetic_operand", body: "add(if(parameters('b'), 1, 2), 1)", want: "(b ? 1 : 2) + 1"},
		{name: "ternary_as_logical_operand", body: "and(if(parameters('b'), parameters('b'), parameters('b')), parameters('b'))", want: "(b ? b : b) && b"},
		{name: "ternary_as_call_argument", body: "toLower(if(parameters('b'), 'A', 'B'))", want: "toLower(b ? 'A' : 'B')"},
		{name: "ternary_with_coalesce_branch", body: "if(parameters('b'), 1, coalesce(2, 3))", want: "b ? 1 : 2 ?? 3"},
		{name: "ternary_with_wrong_arity", body: "if(1, 2)", wantErr: errARMUnsupported},
		{name: "equals", body: "equals(parameters('p'), 'x')", want: "p == 'x'"},
		{name: "not_equals", body: "not(equals(parameters('p'), 'x'))", want: "p != 'x'"},
		{name: "case_insensitive_equals_stays_calls", body: "equals(toLower(parameters('p')), toLower('x'))", want: "toLower(p) == toLower('x')"},
		{name: "not_not_equals", body: "not(not(equals(parameters('p'), 'x')))", want: "!(p != 'x')"},
		{name: "not_with_wrong_arity", body: "not(1, 2)", wantErr: errARMUnsupported},
		{name: "not", body: "not(parameters('b'))", want: "!b"},
		{name: "not_of_call", body: "not(empty(parameters('p')))", want: "!empty(p)"},
		{name: "not_of_and", body: "not(and(parameters('b'), parameters('b')))", want: "!(b && b)"},
		{name: "not_of_not_needs_parentheses", body: "not(not(parameters('b')))", want: "!(!b)"},
		{name: "not_of_member", body: "not(parameters('o').a)", want: "!o.a"},
		{name: "not_of_negative_integer", body: "not(-1)", want: "!(-1)"},
		{name: "equals_of_not_needs_no_parentheses", body: "equals(not(parameters('b')), parameters('c'))", want: "!b == c"},
		{name: "equals_with_wrong_arity", body: "equals(1)", wantErr: errARMUnsupported},
		{name: "and", body: "and(parameters('b'), greater(parameters('n'), 1))", want: "b && n > 1"},
		{name: "and_variadic", body: "and(parameters('a'), parameters('b'), parameters('c'))", want: "a && b && c"},
		{name: "and_of_and_is_flat", body: "and(and(parameters('a'), parameters('b')), parameters('c'))", want: "a && b && c"},
		{name: "and_with_and_in_second_operand", body: "and(parameters('a'), and(parameters('b'), parameters('c')))", want: "a && (b && c)"},
		{name: "and_of_or", body: "and(or(parameters('b'), parameters('b')), parameters('b'))", want: "(b || b) && b"},
		{name: "or_variadic", body: "or(parameters('a'), parameters('b'), parameters('c'))", want: "a || b || c"},
		{name: "or_of_and_needs_no_parentheses", body: "or(parameters('b'), and(greater(parameters('n'), 1), parameters('b')))", want: "b || n > 1 && b"},
		{name: "or_with_equality", body: "or(equals(coalesce(parameters('nul'), 'x'), 'y'), parameters('b'))", want: "(nul ?? 'x') == 'y' || b"},
		{name: "and_with_one_operand", body: "and(parameters('a'))", wantErr: errARMUnsupported},
		{name: "or_without_operands", body: "or()", wantErr: errARMUnsupported},
		{name: "less", body: "less(parameters('n'), 1)", want: "n < 1"},
		{name: "less_or_equals", body: "lessOrEquals(parameters('n'), 1)", want: "n <= 1"},
		{name: "greater", body: "greater(parameters('n'), 1)", want: "n > 1"},
		{name: "greater_or_equals", body: "greaterOrEquals(parameters('n'), 1)", want: "n >= 1"},
		{name: "relational_inside_equality", body: "equals(less(parameters('n'), 1), parameters('b'))", want: "n < 1 == b"},
		{name: "equality_inside_equality", body: "equals(equals(parameters('n'), 1), parameters('b'))", want: "n == 1 == b"},
		{name: "equality_in_right_operand_of_equality", body: "equals(parameters('b'), equals(parameters('n'), 1))", want: "b == (n == 1)"},
		{name: "relational_of_arithmetic", body: "less(add(parameters('n'), 1), mul(2, 3))", want: "n + 1 < 2 * 3"},

		// Arithmetic and precedence.
		{name: "add", body: "add(parameters('n'), 1)", want: "n + 1"},
		{name: "sub", body: "sub(parameters('n'), 1)", want: "n - 1"},
		{name: "mul", body: "mul(parameters('n'), 2)", want: "n * 2"},
		{name: "div", body: "div(parameters('n'), 2)", want: "n / 2"},
		{name: "mod", body: "mod(parameters('n'), 2)", want: "n % 2"},
		{name: "mul_of_add", body: "mul(add(1, 2), 3)", want: "(1 + 2) * 3"},
		{name: "add_of_mul", body: "add(1, mul(2, 3))", want: "1 + 2 * 3"},
		{name: "add_of_mul_first", body: "add(mul(2, 3), 1)", want: "2 * 3 + 1"},
		{name: "sub_of_sub_in_second_operand", body: "sub(parameters('a'), sub(parameters('b'), parameters('c')))", want: "a - (b - c)"},
		{name: "sub_of_sub_in_first_operand", body: "sub(sub(parameters('a'), parameters('b')), 1)", want: "a - b - 1"},
		{name: "add_of_add_in_second_operand", body: "add(1, add(2, 3))", want: "1 + (2 + 3)"},
		{name: "div_of_mul_in_second_operand", body: "div(parameters('n'), mul(2, 3))", want: "n / (2 * 3)"},
		{name: "mul_of_mod", body: "mul(mod(parameters('n'), 2), 3)", want: "n % 2 * 3"},
		{name: "mul_of_sub", body: "mul(sub(1, 2), sub(3, 4))", want: "(1 - 2) * (3 - 4)"},
		{name: "negation_is_subtraction_from_zero", body: "add(sub(0, parameters('n')), 1)", want: "0 - n + 1"},
		{name: "negative_integer_as_second_operand", body: "sub(parameters('n'), -1)", want: "n - -1"},
		{name: "negative_integer_in_addition", body: "add(parameters('n'), -1)", want: "n + -1"},
		{name: "negative_integer_alone", body: "-1", want: "-1"},
		{name: "negative_zero_is_zero", body: "-0", want: "0"},
		{name: "big_integer", body: "5000000000", want: "5000000000"},
		{name: "negative_big_integer", body: "-5000000000", want: "-5000000000"},
		{name: "max_int64", body: strconv.FormatInt(math.MaxInt64, 10), want: "9223372036854775807"},
		{name: "arithmetic_with_wrong_arity", body: "add(1, 2, 3)", wantErr: errARMUnsupported},

		// Coalesce.
		{name: "coalesce", body: "coalesce(parameters('nul'), 'x')", want: "nul ?? 'x'"},
		{name: "coalesce_chain", body: "coalesce(coalesce(parameters('nul'), parameters('p')), 'x')", want: "nul ?? p ?? 'x'"},
		{name: "coalesce_variadic", body: "coalesce(parameters('a'), parameters('b'), 'x')", want: "a ?? b ?? 'x'"},
		{name: "coalesce_nested_in_second_operand", body: "coalesce(parameters('a'), coalesce(parameters('b'), 'x'))", want: "a ?? (b ?? 'x')"},
		{name: "coalesce_in_equality", body: "if(equals(coalesce(parameters('nul'), parameters('p')), 'x'), 'a', 'b')", want: "(nul ?? p) == 'x' ? 'a' : 'b'"},
		{name: "coalesce_of_or", body: "coalesce(or(parameters('b'), parameters('b')), true())", want: "b || b ?? true"},
		{name: "coalesce_with_one_operand", body: "coalesce(parameters('a'))", wantErr: errARMUnsupported},

		// Literals, arrays and objects.
		{name: "true_call", body: "true()", want: "true"},
		{name: "false_call", body: "false()", want: "false"},
		{name: "null_call", body: "null()", want: "null"},
		{name: "true_keyword", body: "true", want: "true"},
		{name: "null_keyword", body: "null", want: "null"},
		{name: "true_call_with_arguments", body: "true(1)", wantErr: errARMUnsupported},
		{name: "create_array", body: "createArray(parameters('p'), parameters('p'))", want: "[p, p]"},
		{name: "create_array_empty", body: "createArray()", want: "[]"},
		{name: "create_array_nested", body: "createArray(1, createArray(parameters('p')), createObject('k', parameters('p')))", want: "[1, [p], { k: p }]"},
		{name: "create_array_with_expressions", body: "createArray(if(parameters('b'), 1, 2), add(1, 2))", want: "[b ? 1 : 2, 1 + 2]"},
		{name: "create_object", body: "createObject('a', 1)", want: "{ a: 1 }"},
		{name: "create_object_empty", body: "createObject()", want: "{}"},
		{name: "create_object_quotes_keys", body: "createObject('a-b', 1, 'true', 2, 'null', 3, 'false', 4, 'ok_1', 5, '9a', 6)", want: "{ 'a-b': 1, 'true': 2, 'null': 3, 'false': 4, ok_1: 5, '9a': 6 }"},
		{name: "create_object_key_with_quote", body: "createObject('it''s', 1)", want: `{ 'it\'s': 1 }`},
		{name: "create_object_nested_expression", body: "createObject('a', createObject('b', add(parameters('n'), 1)))", want: "{ a: { b: n + 1 } }"},
		{name: "create_object_with_ternary_value", body: "createObject('a', if(parameters('b'), 1, 2), 'c', 3)", want: "{ a: b ? 1 : 2, c: 3 }"},
		{name: "create_object_odd_arguments", body: "createObject('a')", wantErr: errARMUnsupported},
		{name: "create_object_dynamic_key", body: "createObject(parameters('k'), 1)", wantErr: errARMUnsupported},
		{name: "create_object_value_error", body: "createObject('a', float(1))", wantErr: errARMUnsupported},
		{name: "spread_object", body: "shallowMerge(createArray(parameters('o'), createObject('a', 1)))", want: "shallowMerge([o, { a: 1 }])"},
		{name: "spread_array", body: "flatten(createArray(parameters('arr'), createArray(1)))", want: "flatten([arr, [1]])"},

		// References.
		{name: "parameter", body: "parameters('name')", want: "name"},
		{name: "variable", body: "variables('prefix')", want: "prefix"},
		{name: "parameter_with_non_identifier_name", body: "variables('$fxv#0')", wantErr: errARMUnsupported},
		{name: "parameter_with_dynamic_name", body: "parameters(variables('n'))", wantErr: errARMUnsupported},
		{name: "parameter_without_name", body: "parameters()", wantErr: errARMUnsupported},
		{name: "parameter_with_number", body: "parameters(1)", wantErr: errARMUnsupported},

		// Calls.
		{name: "call_resource_group_location", body: "resourceGroup().location", want: "resourceGroup().location"},
		{name: "call_deployment_name", body: "deployment().name", want: "deployment().name"},
		{name: "call_unique_string", body: "uniqueString(resourceGroup().id)", want: "uniqueString(resourceGroup().id)"},
		{name: "call_utc_now", body: "utcNow()", want: "utcNow()"},
		{name: "call_with_reference", body: "toLower(parameters('p'))", want: "toLower(p)"},
		{name: "call_string", body: "string(parameters('n'))", want: "string(n)"},
		{name: "call_int", body: "int('5')", want: "int('5')"},
		{name: "call_json", body: `json('{"a":1}')`, want: `json('{"a":1}')`},
		{name: "call_with_whitespace", body: " concat ( 'a' ,\n 'b' ) ", want: "concat('a', 'b')"},
		{name: "call_items", body: "items(createObject('a', 1))", want: "items({ a: 1 })"},
		{name: "namespaced_function", body: "__bicep.fn(1)", want: "fn(1)"},
		{name: "namespaced_function_nested", body: "concat(__bicep.pfx(parameters('n')), 'x')", want: "concat(pfx(n), 'x')"},
		{name: "namespaced_function_named_like_an_operator", body: "__bicep.add(1, 2)", want: "add(1, 2)"},
		{name: "namespaced_function_named_like_an_unsupported_function", body: "__bicep.float(1)", want: "float(1)"},
		{name: "float_has_no_bicep_equivalent", body: "float('1.5')", wantErr: errARMUnsupported},
		{name: "copy_index_has_no_bicep_equivalent", body: "copyIndex()", wantErr: errARMUnsupported},
		{name: "unsupported_function_nested", body: "string(float(1))", wantErr: errARMUnsupported},
		{name: "similar_function_names", body: "notify(parameters('a'))", want: "notify(a)"},

		// Strings.
		{name: "string", body: "'abc'", want: "'abc'"},
		{name: "string_with_quote", body: "'it''s'", want: `'it\'s'`},
		{name: "string_with_backslash", body: `'a\b'`, want: `'a\\b'`},
		{name: "string_with_line_breaks_and_tab", body: "'a\nb\rc\td'", want: `'a\nb\rc\td'`},
		{name: "string_with_interpolation_marker", body: "'${x}'", want: `'\${x}'`},
		{name: "string_with_dollar", body: "'$5'", want: "'$5'"},
		{name: "string_with_braces", body: "'{0}'", want: "'{0}'"},
		{name: "string_with_unicode", body: "'é 😀'", want: "'é 😀'"},
		{name: "string_with_denylisted_call_inside", body: "format('use if(x)')", want: "'use if(x)'"},

		// Format.
		{name: "format_one_placeholder", body: "format('{0}-x', parameters('p'))", want: "'${p}-x'"},
		{name: "format_placeholders_and_text", body: "format('a{0}b{1}c', parameters('p'), parameters('n'))", want: "'a${p}b${n}c'"},
		{name: "format_literal_arguments_out_of_order", body: "format('{1}-{0}', 'a', 'b')", want: "'b-a'"},
		{name: "format_out_of_order_placeholders", body: "format('{1}-{0}', parameters('a'), parameters('b'))", want: "'${b}-${a}'"},
		{name: "format_literal_arguments_join_the_text", body: "format('{0}{1}', '$', '{x}')", want: `'\${x}'`},
		{name: "format_literal_argument_with_quote", body: "format('{0}-{1}', 'it''s', parameters('p'))", want: `'it\'s-${p}'`},
		{name: "format_placeholder_used_twice", body: "format('{0}{0}', parameters('p'))", want: "'${p}${p}'"},
		{name: "format_escaped_braces", body: "format('{{{0}}}', parameters('p'))", want: "'{${p}}'"},
		{name: "format_double_escaped_braces", body: "format('{{{{{0}}}}}', parameters('p'))", want: "'{{${p}}}'"},
		{name: "format_escaped_braces_only", body: "format('{{x}}')", want: "'{x}'"},
		{name: "format_quote", body: "format('{0}it''s', parameters('p'))", want: `'${p}it\'s'`},
		{name: "format_backslash", body: `format('{0}a\b', parameters('p'))`, want: `'${p}a\\b'`},
		{name: "format_line_breaks", body: "format('{0}a\nb\tc\rd', parameters('p'))", want: `'${p}a\nb\tc\rd'`},
		{name: "format_literal_interpolation_marker", body: "format('{0}${{x}}', parameters('p'))", want: `'${p}\${x}'`},
		{name: "format_trailing_dollar", body: "format('{0}$', parameters('p'))", want: "'${p}$'"},
		{name: "format_leading_dollar", body: "format('${0}', parameters('p'))", want: "'$${p}'"},
		{name: "format_dollar_before_each_placeholder", body: "format('${0}${1}', parameters('p'), parameters('n'))", want: "'$${p}$${n}'"},
		{name: "format_call_escapes_marker_in_its_format_string", body: "format('${{', parameters('p'))", want: `format('\${{', p)`},
		{name: "format_expression_argument", body: "format('{0}x', add(parameters('n'), 1))", want: "'${n + 1}x'"},
		{name: "format_ternary_argument", body: "format('{0}x', if(parameters('b'), 'a', 'b'))", want: "'${b ? 'a' : 'b'}x'"},
		{name: "format_without_placeholders", body: "format('plain')", want: "'plain'"},
		{name: "format_without_arguments_is_a_call", body: "format()", want: "format()"},
		{name: "format_with_missing_argument_is_a_call", body: "format('{0}')", want: "format('{0}')"},
		{name: "format_with_out_of_range_placeholder_is_a_call", body: "format('{0}{2}', 'a', 'b')", want: "format('{0}{2}', 'a', 'b')"},
		{name: "format_with_unused_argument_is_a_call", body: "format('{0}', parameters('a'), parameters('b'))", want: "format('{0}', a, b)"},
		{name: "format_with_specifier_is_a_call", body: "format('{0:N2}', parameters('n'))", want: "format('{0:N2}', n)"},
		{name: "format_with_lone_open_brace_is_a_call", body: "format('a{b', parameters('p'))", want: "format('a{b', p)"},
		{name: "format_with_unclosed_placeholder_is_a_call", body: "format('a{0', parameters('p'))", want: "format('a{0', p)"},
		{name: "format_with_lone_close_brace_is_a_call", body: "format('a}b', parameters('p'))", want: "format('a}b', p)"},
		{name: "format_with_huge_placeholder_is_a_call", body: "format('{99999999999999999999}', parameters('p'))", want: "format('{99999999999999999999}', p)"},
		{name: "format_with_dynamic_format_is_a_call", body: "format(parameters('f'), parameters('p'))", want: "format(f, p)"},
		{name: "format_argument_error", body: "format('{0}', float(1))", wantErr: errARMUnsupported},

		// Property and index access.
		{name: "member", body: "resourceGroup().tags.name", want: "resourceGroup().tags.name"},
		{name: "member_of_parameter", body: "parameters('o').x", want: "o.x"},
		{name: "member_with_non_identifier_name", body: "parameters('o').0a", want: "o['0a']"},
		{name: "index", body: "parameters('arr')[0]", want: "arr[0]"},
		{name: "index_with_expression", body: "parameters('arr')[add(parameters('n'), 1)]", want: "arr[n + 1]"},
		{name: "index_with_string", body: "parameters('o')['a-b']", want: "o['a-b']"},
		{name: "index_with_identifier_string", body: "parameters('o')['x']", want: "o.x"},
		{name: "index_with_keyword_string", body: "parameters('o')['true']", want: "o['true']"},
		{name: "index_of_array_literal", body: "createArray(parameters('p'), parameters('p'))[0]", want: "[p, p][0]"},
		{name: "member_of_object_literal", body: "createObject('a', 1).a", want: "{ a: 1 }.a"},
		{name: "member_of_ternary_needs_parentheses", body: "if(parameters('b'), parameters('o'), parameters('o')).x", want: "(b ? o : o).x"},
		{name: "member_of_coalesce_needs_parentheses", body: "coalesce(parameters('a'), parameters('b')).x", want: "(a ?? b).x"},
		{name: "member_of_string_needs_parentheses", body: "'abc'.length", want: "('abc').length"},
		{name: "index_of_integer_needs_parentheses", body: "5[0]", want: "(5)[0]"},
		{name: "index_of_interpolation_needs_parentheses", body: "format('{0}x', parameters('p'))[0]", want: "('${p}x')[0]"},
		{name: "member_after_integer_is_a_syntax_error", body: "-1.a", wantErr: errARMSyntax},
		{name: "member_of_lambda_variable", body: "lambdaVariables('x').name", want: "x.name"},
		{name: "index_with_error", body: "parameters('arr')[float(1)]", wantErr: errARMUnsupported},
		{name: "member_target_error", body: "float(1).a", wantErr: errARMUnsupported},
		{name: "index_from_end", body: "indexFromEnd(parameters('xs'), 1)", want: "xs[^1]"},
		{name: "index_from_end_with_expression", body: "indexFromEnd(parameters('xs'), add(parameters('n'), 1))", want: "xs[^n + 1]"},
		{name: "try_index_from_end", body: "tryIndexFromEnd(parameters('xs'), 1)", want: "xs[?^1]"},
		{name: "index_from_end_of_ternary_needs_parentheses", body: "indexFromEnd(if(parameters('b'), parameters('x'), parameters('y')), 1)", want: "(b ? x : y)[^1]"},
		{name: "index_from_end_with_wrong_arity", body: "indexFromEnd(parameters('xs'))", wantErr: errARMUnsupported},
		{name: "index_from_end_of_safe_access_needs_parentheses", body: "indexFromEnd(tryGet(parameters('o'), 'a'), 1)", want: "(o.?a)[^1]"},
		{name: "try_index_from_end_of_safe_access", body: "tryIndexFromEnd(tryGet(parameters('o'), 'a'), 1)", want: "o.?a[?^1]"},
		{name: "index_from_end_index_error", body: "indexFromEnd(parameters('xs'), float(1))", wantErr: errARMUnsupported},
		{name: "index_from_end_target_error", body: "indexFromEnd(float(1), 1)", wantErr: errARMUnsupported},

		// tryGet.
		{name: "try_get", body: "tryGet(parameters('o'), 'a')", want: "o.?a"},
		{name: "try_get_with_default", body: "coalesce(tryGet(parameters('o'), 'a'), 'd')", want: "o.?a ?? 'd'"},
		{name: "try_get_with_non_identifier_key", body: "coalesce(tryGet(parameters('o'), 'a-b'), 'd')", want: "o[?'a-b'] ?? 'd'"},
		{name: "try_get_with_keyword_key", body: "tryGet(parameters('o'), 'true')", want: "o[?'true']"},
		{name: "try_get_with_index", body: "coalesce(tryGet(parameters('arr'), 0), 'x')", want: "arr[?0] ?? 'x'"},
		{name: "try_get_with_expression_key", body: "tryGet(parameters('o'), parameters('k'))", want: "o[?k]"},
		{name: "try_get_chain_of_keys", body: "tryGet(parameters('o'), 'a', 'b')", want: "o.?a.b"},
		{name: "try_get_chain_of_keys_with_index", body: "tryGet(parameters('o'), 'a', 0, 'b-c')", want: "o.?a[0]['b-c']"},
		{name: "try_get_of_try_get", body: "tryGet(tryGet(parameters('o'), 'a'), 'b')", want: "o.?a.?b"},
		{name: "try_get_of_try_get_with_index", body: "tryGet(tryGet(parameters('o'), 'a'), 0)", want: "o.?a[?0]"},
		{name: "member_of_try_get_needs_parentheses", body: "tryGet(parameters('o'), 'a').b", want: "(o.?a).b"},
		{name: "index_of_try_get_needs_parentheses", body: "tryGet(parameters('o'), 'a')[0]", want: "(o.?a)[0]"},
		{name: "member_of_try_get_chain_needs_parentheses", body: "tryGet(parameters('o'), 'a', 'b').c", want: "(o.?a.b).c"},
		{name: "try_get_of_ternary_needs_parentheses", body: "tryGet(if(parameters('b'), parameters('x'), parameters('y')), 'a')", want: "(b ? x : y).?a"},
		{name: "try_get_with_one_argument", body: "tryGet(parameters('o'))", wantErr: errARMUnsupported},
		{name: "try_get_target_error", body: "tryGet(float(1), 'a')", wantErr: errARMUnsupported},
		{name: "try_get_key_error", body: "tryGet(parameters('o'), 'a', float(1))", wantErr: errARMUnsupported},

		// Lambdas.
		{name: "lambda_one_parameter", body: "map(parameters('arr'), lambda('x', 'c'))", want: "map(arr, x => 'c')"},
		{name: "lambda_two_parameters", body: "map(parameters('arr'), lambda('x', 'i', parameters('p')))", want: "map(arr, (x, i) => p)"},
		{name: "lambda_with_variable", body: "map(parameters('arr'), lambda('x', format('{0}-z', lambdaVariables('x'))))", want: "map(arr, x => '${x}-z')"},
		{name: "lambda_with_ternary_body", body: "map(parameters('arr'), lambda('x', if(equals(lambdaVariables('x'), 'a'), 1, 2)))", want: "map(arr, x => x == 'a' ? 1 : 2)"},
		{name: "lambda_filter", body: "filter(parameters('arr'), lambda('x', not(equals(lambdaVariables('x'), 'a'))))", want: "filter(arr, x => x != 'a')"},
		{name: "lambda_reduce", body: "reduce(createArray(1, 2), 0, lambda('cur', 'next', add(lambdaVariables('cur'), lambdaVariables('next'))))", want: "reduce([1, 2], 0, (cur, next) => cur + next)"},
		{name: "lambda_sort", body: "sort(parameters('arr'), lambda('a', 'b', less(lambdaVariables('a'), lambdaVariables('b'))))", want: "sort(arr, (a, b) => a < b)"},
		{name: "lambda_nested", body: "map(parameters('arr'), lambda('x', map(parameters('arr'), lambda('y', lambdaVariables('x')))))", want: "map(arr, x => map(arr, y => x))"},
		{name: "lambda_to_object", body: "toObject(parameters('arr'), lambda('x', lambdaVariables('x').name), lambda('x', lambdaVariables('x').value))", want: "toObject(arr, x => x.name, x => x.value)"},
		{name: "lambda_as_operand_needs_parentheses", body: "add(lambda('x', 1), 2)", want: "(x => 1) + 2"},
		{name: "lambda_as_ternary_branch_needs_parentheses", body: "if(true(), lambda('x', 1), lambda('y', 2))", want: "true ? (x => 1) : (y => 2)"},
		{name: "lambda_without_body", body: "lambda('x')", wantErr: errARMUnsupported},
		{name: "lambda_with_non_literal_parameter", body: "lambda(parameters('x'), 1)", wantErr: errARMUnsupported},
		{name: "lambda_with_non_identifier_parameter", body: "lambda('x-y', 1)", wantErr: errARMUnsupported},
		{name: "lambda_body_error", body: "lambda('x', float(1))", wantErr: errARMUnsupported},
		{name: "lambda_variables_without_name", body: "lambdaVariables()", wantErr: errARMUnsupported},

		// Malformed expressions.
		{name: "empty_expression", body: "", wantErr: errARMSyntax},
		{name: "unterminated_string", body: "concat('a)", wantErr: errARMSyntax},
		{name: "missing_paren", body: "concat('a'", wantErr: errARMSyntax},
		{name: "bare_identifier", body: "foo", wantErr: errARMSyntax},
		{name: "decimal_number", body: "add(1, 1.5)", wantErr: errARMSyntax},
		{name: "integer_overflow", body: "add(1, 9223372036854775808)", wantErr: errARMSyntax},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertARMExpression(tt.body)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error: got %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
