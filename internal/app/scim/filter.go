package scim

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// FilterOp represents a SCIM filter operator.
type FilterOp int

const (
	FilterAnd FilterOp = iota
	FilterOr
	FilterNot
	FilterEq // eq
	FilterNe // ne
	FilterSw // sw (startsWith)
	FilterEw // ew (endsWith)
	FilterCo // co (contains)
	FilterPr // pr (present)
	FilterGt // gt
	FilterLt // lt
	FilterGe // ge
	FilterLe // le
)

// FilterNode represents a node in a SCIM filter AST.
type FilterNode struct {
	Op       FilterOp
	Left     *FilterNode // for And, Or, Not, comparison operators
	Right    *FilterNode // for And, Or
	AttrPath string      // e.g., "userName", "emails.value", "name.familyName"
	Value    string      // comparison value
}

// String returns a human-readable representation of the filter node.
func (n *FilterNode) String() string {
	if n == nil {
		return ""
	}
	switch n.Op {
	case FilterAnd:
		return fmt.Sprintf("(%s AND %s)", n.Left.String(), n.Right.String())
	case FilterOr:
		return fmt.Sprintf("(%s OR %s)", n.Left.String(), n.Right.String())
	case FilterNot:
		return fmt.Sprintf("NOT(%s)", n.Left.String())
	case FilterPr:
		return fmt.Sprintf("%s pr", n.AttrPath)
	case FilterEq, FilterNe, FilterSw, FilterEw, FilterCo, FilterGt, FilterLt, FilterGe, FilterLe:
		return fmt.Sprintf("%s %s %q", n.AttrPath, opToString(n.Op), n.Value)
	default:
		return fmt.Sprintf("%s %s %q", n.AttrPath, opToString(n.Op), n.Value)
	}
}

func opToString(op FilterOp) string {
	switch op {
	case FilterEq:
		return "eq"
	case FilterNe:
		return "ne"
	case FilterSw:
		return "sw"
	case FilterEw:
		return "ew"
	case FilterCo:
		return "co"
	case FilterGt:
		return "gt"
	case FilterLt:
		return "lt"
	case FilterGe:
		return "ge"
	case FilterLe:
		return "le"
	case FilterAnd, FilterOr, FilterNot, FilterPr:
		return "unknown"
	default:
		return "unknown"
	}
}

type listFilterKind string

const (
	filterString    listFilterKind = "string"
	filterBoolean   listFilterKind = "boolean"
	filterTimestamp listFilterKind = "timestamp"
	filterUUID      listFilterKind = "uuid"
)

var userFilterAttributes = map[string]listFilterKind{
	"id":                 filterUUID,
	"username":           filterString,
	"externalid":         filterString,
	"displayname":        filterString,
	"name.givenname":     filterString,
	"name.familyname":    filterString,
	"emails.value":       filterString,
	"phonenumbers.value": filterString,
	"active":             filterBoolean,
	"meta.created":       filterTimestamp,
	"meta.lastmodified":  filterTimestamp,
}

var groupFilterAttributes = map[string]listFilterKind{
	"displayname":   filterString,
	"members.value": filterString,
}

const (
	maxFilterInputBytes = 8192
	maxFilterNesting    = 32
)

func invalidFilterError(err error) error {
	return apperrors.NewWithMeta(apperrors.CodeInvalidArgument, "invalid filter: "+err.Error(), map[string]any{
		"scimType": "invalidFilter",
	})
}

// parseListFilter validates the resource attribute whitelist before any
// repository access and preserves every branch of the SCIM AST.
func parseListFilter(input string, attributes map[string]listFilterKind) (*domainquery.Expression, error) {
	node, err := ParseFilter(input)
	if err != nil {
		return nil, invalidFilterError(err)
	}
	expression, err := translateListFilter(node, attributes)
	if err != nil {
		return nil, invalidFilterError(err)
	}
	return expression, nil
}

func translateListFilter(node *FilterNode, attributes map[string]listFilterKind) (*domainquery.Expression, error) {
	if node == nil {
		return nil, nil
	}
	if node.Op == FilterAnd || node.Op == FilterOr || node.Op == FilterNot {
		operator := domainquery.And
		if node.Op == FilterOr {
			operator = domainquery.Or
		} else if node.Op == FilterNot {
			operator = domainquery.Not
		}
		left, err := translateListFilter(node.Left, attributes)
		if err != nil {
			return nil, err
		}
		if node.Op == FilterNot {
			return &domainquery.Expression{Operator: operator, Left: left}, nil
		}
		right, err := translateListFilter(node.Right, attributes)
		if err != nil {
			return nil, err
		}
		return &domainquery.Expression{Operator: operator, Left: left, Right: right}, nil
	}

	attribute := strings.ToLower(node.AttrPath)
	kind, ok := attributes[attribute]
	if !ok {
		return nil, apperrors.NewInvalidArgumentf("unsupported filter attribute: %s", node.AttrPath)
	}
	operator, ok := listFilterOperator(node.Op)
	if !ok {
		return nil, apperrors.NewInvalidArgument("unsupported filter operator")
	}
	if kind == filterBoolean && operator != domainquery.Eq && operator != domainquery.Ne && operator != domainquery.Pr {
		return nil, apperrors.NewInvalidArgumentf("operator %s is not valid for boolean attribute %s", operator, node.AttrPath)
	}
	if kind == filterTimestamp && operator != domainquery.Pr {
		if _, err := time.Parse(time.RFC3339Nano, node.Value); err != nil {
			return nil, apperrors.NewInvalidArgumentf("attribute %s requires an RFC3339 timestamp", node.AttrPath)
		}
		if operator == domainquery.Sw || operator == domainquery.Ew || operator == domainquery.Co {
			return nil, apperrors.NewInvalidArgumentf("operator %s is not valid for timestamp attribute %s", operator, node.AttrPath)
		}
	}
	if kind == filterBoolean && operator != domainquery.Pr && !strings.EqualFold(node.Value, "true") && !strings.EqualFold(node.Value, "false") {
		return nil, apperrors.NewInvalidArgumentf("attribute %s requires true or false", node.AttrPath)
	}
	if kind == filterUUID && operator != domainquery.Pr {
		if _, err := uuid.Parse(node.Value); err != nil {
			return nil, apperrors.NewInvalidArgumentf("attribute %s requires a UUID", node.AttrPath)
		}
	}
	return &domainquery.Expression{Operator: operator, Attribute: attribute, Value: node.Value}, nil
}

func listFilterOperator(op FilterOp) (domainquery.Operator, bool) {
	switch op {
	case FilterAnd:
		return domainquery.And, true
	case FilterOr:
		return domainquery.Or, true
	case FilterNot:
		return domainquery.Not, true
	case FilterEq:
		return domainquery.Eq, true
	case FilterNe:
		return domainquery.Ne, true
	case FilterSw:
		return domainquery.Sw, true
	case FilterEw:
		return domainquery.Ew, true
	case FilterCo:
		return domainquery.Co, true
	case FilterPr:
		return domainquery.Pr, true
	case FilterGt:
		return domainquery.Gt, true
	case FilterLt:
		return domainquery.Lt, true
	case FilterGe:
		return domainquery.Ge, true
	case FilterLe:
		return domainquery.Le, true
	default:
		return "", false
	}
}

// ParseFilter parses a SCIM filter string into an AST.
// Supported operators: and, or, not, eq, ne, sw, ew, co, pr, gt, lt, ge, le
// Parentheses are supported for grouping.
func ParseFilter(input string) (*FilterNode, error) {
	if len(input) > maxFilterInputBytes {
		return nil, apperrors.NewInvalidArgumentf("filter exceeds maximum length of %d bytes", maxFilterInputBytes)
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, nil
	}

	parser := &filterParser{
		tokens: tokenize(input),
		pos:    0,
	}
	node, err := parser.parseOr()
	if err != nil {
		return nil, err
	}
	if parser.peek().kind != tokenEOF {
		return nil, apperrors.NewInvalidArgumentf("unexpected trailing token: %q", parser.peek().value)
	}
	return node, nil
}

// ─────────────────────────────────────────────
// Tokenizer
// ─────────────────────────────────────────────

type tokenKind int

const (
	tokenLParen tokenKind = iota
	tokenRParen
	tokenString // quoted string
	tokenWord   // unquoted word (attribute name or operator)
	tokenInvalid
	tokenEOF
)

type token struct {
	kind  tokenKind
	value string
}

func tokenize(input string) []token {
	var tokens []token
	i := 0
	for i < len(input) {
		ch := input[i]

		// Skip whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			i++
			continue
		}

		// Parentheses
		if ch == '(' {
			tokens = append(tokens, token{kind: tokenLParen, value: "("})
			i++
			continue
		}
		if ch == ')' {
			tokens = append(tokens, token{kind: tokenRParen, value: ")"})
			i++
			continue
		}

		// Quoted JSON string. Escaped quotes do not terminate the value.
		if ch == '"' {
			j := i + 1
			for j < len(input) {
				if input[j] == '\\' {
					j += 2
					continue
				}
				if input[j] == '"' {
					break
				}
				j++
			}
			if j >= len(input) {
				tokens = append(tokens, token{kind: tokenInvalid, value: "unterminated string"})
				i = len(input)
				continue
			}
			var value string
			if err := json.Unmarshal([]byte(input[i:j+1]), &value); err != nil {
				tokens = append(tokens, token{kind: tokenInvalid, value: "invalid string escape"})
			} else {
				tokens = append(tokens, token{kind: tokenString, value: value})
			}
			i = j + 1
			continue
		}

		// Attribute paths are kept in one token; the parser validates each segment.
		if isWordChar(ch) || ch == '.' {
			j := i + 1
			for j < len(input) && (isWordChar(input[j]) || input[j] == '.') {
				j++
			}
			tokens = append(tokens, token{kind: tokenWord, value: input[i:j]})
			i = j
			continue
		}

		// Never discard malformed input: doing so changes the filter's meaning.
		tokens = append(tokens, token{kind: tokenInvalid, value: string(ch)})
		i++
	}

	tokens = append(tokens, token{kind: tokenEOF})
	return tokens
}

func isWordChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
		(ch >= '0' && ch <= '9') || ch == '_' || ch == '-'
}

// ─────────────────────────────────────────────
// Recursive Descent Parser
// ─────────────────────────────────────────────

type filterParser struct {
	tokens []token
	pos    int
	depth  int
}

func (p *filterParser) enter() error {
	if p.depth >= maxFilterNesting {
		return apperrors.NewInvalidArgumentf("filter exceeds maximum nesting depth of %d", maxFilterNesting)
	}
	p.depth++
	return nil
}

func (p *filterParser) leave() { p.depth-- }

func (p *filterParser) peek() token {
	if p.pos >= len(p.tokens) {
		return token{kind: tokenEOF}
	}
	return p.tokens[p.pos]
}

func (p *filterParser) next() token {
	t := p.peek()
	p.pos++
	return t
}

// parseOr: or_expr = and_expr ("or" and_expr)*
func (p *filterParser) parseOr() (*FilterNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}

	for {
		t := p.peek()
		if t.kind == tokenWord && strings.EqualFold(t.value, "or") {
			p.next()
			right, err := p.parseAnd()
			if err != nil {
				return nil, err
			}
			left = &FilterNode{Op: FilterOr, Left: left, Right: right}
		} else {
			break
		}
	}

	return left, nil
}

// parseAnd: and_expr = not_expr ("and" not_expr)*
func (p *filterParser) parseAnd() (*FilterNode, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}

	for {
		t := p.peek()
		if t.kind == tokenWord && strings.EqualFold(t.value, "and") {
			p.next()
			right, err := p.parseNot()
			if err != nil {
				return nil, err
			}
			left = &FilterNode{Op: FilterAnd, Left: left, Right: right}
		} else {
			break
		}
	}

	return left, nil
}

// parseNot: not_expr = "not" not_expr | primary
func (p *filterParser) parseNot() (*FilterNode, error) {
	t := p.peek()
	if t.kind == tokenWord && strings.EqualFold(t.value, "not") {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		p.next()
		child, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &FilterNode{Op: FilterNot, Left: child}, nil
	}
	return p.parsePrimary()
}

// parsePrimary: primary = "(" or_expr ")" | comparison
func (p *filterParser) parsePrimary() (*FilterNode, error) {
	t := p.peek()

	if t.kind == tokenLParen {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		p.next()
		node, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		// Expect closing paren
		if p.peek().kind == tokenRParen {
			p.next()
		} else {
			return nil, apperrors.NewInvalidArgument("expected closing parenthesis")
		}
		return node, nil
	}

	return p.parseComparison()
}

// parseComparison: attr_path op value | attr_path "pr"
func (p *filterParser) parseComparison() (*FilterNode, error) {
	// Read attribute path
	attrToken := p.next()
	if attrToken.kind != tokenWord {
		return nil, apperrors.NewInvalidArgumentf("expected attribute name, got %q", attrToken.value)
	}
	attrPath := attrToken.value
	if !validAttributePath(attrPath) {
		return nil, apperrors.NewInvalidArgumentf("invalid attribute path: %q", attrPath)
	}

	// Read operator
	opToken := p.next()
	if opToken.kind != tokenWord {
		return nil, apperrors.NewInvalidArgumentf("expected operator, got %q", opToken.value)
	}

	opLower := strings.ToLower(opToken.value)

	// Handle "pr" (present) - no value needed
	if opLower == "pr" {
		return &FilterNode{Op: FilterPr, AttrPath: attrPath}, nil
	}

	// Map operator string to FilterOp
	op, ok := stringToFilterOp(opLower)
	if !ok {
		return nil, apperrors.NewInvalidArgumentf("unsupported filter operator: %s", opToken.value)
	}

	// Read value
	valToken := p.next()
	if valToken.kind == tokenString {
		return &FilterNode{Op: op, AttrPath: attrPath, Value: valToken.value}, nil
	}
	if valToken.kind == tokenWord {
		return &FilterNode{Op: op, AttrPath: attrPath, Value: valToken.value}, nil
	}

	return nil, apperrors.NewInvalidArgumentf("expected value after operator %s, got %q", opToken.value, valToken.value)
}

func validAttributePath(path string) bool {
	for _, segment := range strings.Split(path, ".") {
		if segment == "" || !isPathStart(segment[0]) {
			return false
		}
		for i := 1; i < len(segment); i++ {
			if !isWordChar(segment[i]) {
				return false
			}
		}
	}
	return true
}

func isPathStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isOperatorKeyword(s string) bool {
	switch s {
	case "eq", "ne", "sw", "ew", "co", "pr", "gt", "lt", "ge", "le",
		"and", "or", "not":
		return true
	}
	return false
}

func stringToFilterOp(s string) (FilterOp, bool) {
	switch s {
	case "eq":
		return FilterEq, true
	case "ne":
		return FilterNe, true
	case "sw":
		return FilterSw, true
	case "ew":
		return FilterEw, true
	case "co":
		return FilterCo, true
	case "gt":
		return FilterGt, true
	case "lt":
		return FilterLt, true
	case "ge":
		return FilterGe, true
	case "le":
		return FilterLe, true
	default:
		return 0, false
	}
}
