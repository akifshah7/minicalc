package sheet

import (
	"fmt"
	"strconv"
	"strings"
)

// Limits on the input. Both are hit only by formulas nobody types; going past
// them reports an error in the cell rather than growing the stack.
const (
	maxFormula = 4096 // characters in one formula
	maxDepth   = 100  // nested operators and brackets
)

// precedence, smallest first. ^ sits above unary minus, so -2^2 is 4, the way
// spreadsheet formulas read it.
var precedence = map[string]int{
	"=": 1, "<>": 1, "<": 1, "<=": 1, ">": 1, ">=": 1,
	"&": 2,
	"+": 3, "-": 3,
	"*": 4, "/": 4,
	"^": 5,
}

// operators lists the tokens the expression parser looks for, longest first so
// that "<>" is not read as "<" followed by ">".
var operators = []string{"<>", "<=", ">=", "=", "<", ">", "&", "+", "-", "*", "/", "^"}

// errorLiterals are the error values a formula may mention on purpose, as in
// =IF(A1=0,#N/A,...) style formulas; only the ones the program shows exist.
var errorLiterals = []string{ErrDiv0, ErrRef, ErrValue, ErrName, ErrNum, ErrParse, ErrCirc}

// parseFormula turns the text after the = into a tree.
func parseFormula(text string) (node, error) {
	if len(text) > maxFormula {
		return nil, fmt.Errorf("formula longer than %d characters", maxFormula)
	}
	p := &parser{src: []rune(text)}
	tree, err := p.expr(0)
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.pos < len(p.src) {
		return nil, p.errf("unexpected %q", string(p.src[p.pos]))
	}
	return tree, nil
}

// parser turns a formula into a tree by precedence climbing: each level of
// recursion handles one precedence, which keeps the code small and the stack
// bounded by maxDepth.
type parser struct {
	src   []rune
	pos   int
	depth int
}

func (p *parser) errf(format string, args ...any) error {
	return fmt.Errorf("at character %d: %s", p.pos+1, fmt.Sprintf(format, args...))
}

func (p *parser) peek() rune {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *parser) skipSpace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

// hasPrefix reports whether s stands at the parser's position, after spaces.
func (p *parser) hasPrefix(s string) bool {
	p.skipSpace()
	rs := []rune(s)
	if p.pos+len(rs) > len(p.src) {
		return false
	}
	for i, r := range rs {
		if p.src[p.pos+i] != r {
			return false
		}
	}
	return true
}

// accept consumes s when it stands at the parser's position.
func (p *parser) accept(s string) bool {
	if !p.hasPrefix(s) {
		return false
	}
	p.pos += len([]rune(s))
	return true
}

func (p *parser) enter() error {
	p.depth++
	if p.depth > maxDepth {
		p.depth--
		return fmt.Errorf("formula nests too deeply")
	}
	return nil
}

func (p *parser) leave() { p.depth-- }

// expr parses operators at or above minPrec, left to right: 2^3^2 is 64.
func (p *parser) expr(minPrec int) (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		op, prec, ok := p.operator()
		if !ok || prec < minPrec {
			return left, nil
		}
		p.pos += len([]rune(op))
		right, err := p.expr(prec + 1)
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op, l: left, r: right}
	}
}

// operator reads the operator at the parser's position without consuming it.
func (p *parser) operator() (op string, prec int, ok bool) {
	for _, op := range operators {
		if p.hasPrefix(op) {
			return op, precedence[op], true
		}
	}
	return "", 0, false
}

func (p *parser) unary() (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	if p.accept("-") {
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &unaryNode{op: "-", x: x}, nil
	}
	if p.accept("+") {
		return p.unary()
	}
	return p.primary()
}

func (p *parser) primary() (node, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return nil, p.errf("the formula ends too early")
	}
	r := p.src[p.pos]
	switch {
	case r == '(':
		p.pos++
		x, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		if !p.accept(")") {
			return nil, p.errf("a closing bracket is missing")
		}
		return x, nil
	case r == '"':
		return p.stringLit()
	case r == '#':
		return p.errorLit()
	case r >= '0' && r <= '9' || r == '.':
		return p.numberLit()
	case r == '$' || isLetter(r):
		return p.name()
	}
	return nil, p.errf("unexpected %q", string(r))
}

func (p *parser) stringLit() (node, error) {
	p.pos++ // opening quote
	var b strings.Builder
	for {
		if p.pos >= len(p.src) {
			return nil, p.errf("a closing quote is missing")
		}
		r := p.src[p.pos]
		p.pos++
		if r == '"' {
			if p.peek() == '"' { // "" stands for one quote inside a string
				b.WriteRune('"')
				p.pos++
				continue
			}
			return &strNode{val: b.String()}, nil
		}
		b.WriteRune(r)
	}
}

func (p *parser) errorLit() (node, error) {
	rest := strings.ToUpper(string(p.src[p.pos:]))
	for _, code := range errorLiterals {
		if strings.HasPrefix(rest, code) {
			p.pos += len(code)
			return &errNode{code: code}, nil
		}
	}
	return nil, p.errf("unknown error value")
}

func (p *parser) numberLit() (node, error) {
	start := p.pos
	for p.pos < len(p.src) && isDigitOrPoint(p.src[p.pos]) {
		p.pos++
	}
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		save := p.pos
		p.pos++
		if p.peek() == '+' || p.peek() == '-' {
			p.pos++
		}
		if p.peek() >= '0' && p.peek() <= '9' {
			for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
				p.pos++
			}
		} else {
			p.pos = save // "1e" is the number 1 followed by a name
		}
	}
	text := string(p.src[start:p.pos])
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, p.errf("%q is not a number", text)
	}
	return &numNode{val: f}, nil
}

// name reads what starts with a colon-less word: a cell reference (with an
// optional range after it), TRUE/FALSE, or a function name.
func (p *parser) name() (node, error) {
	colAbs := p.accept("$")
	if colAbs && !isLetter(p.peek()) {
		return nil, p.errf("a name is missing after $")
	}
	// A call whose name ends in digits is a name, not a reference: LOG10(x)
	// must not be read as column LOG, row 10, applied to x.
	if !colAbs {
		if end, ok := p.digitsThenCall(); ok {
			word := string(p.src[p.pos:end])
			p.pos = end
			return p.named(word)
		}
	}
	word := p.letters()
	if word == "" {
		return nil, p.errf("a name is missing after $")
	}
	if ref, ok := p.refFrom(word, colAbs); ok {
		return p.afterRef(ref)
	}
	return p.named(word)
}

// letters consumes a run of letters and returns it.
func (p *parser) letters() string {
	start := p.pos
	for p.pos < len(p.src) && isLetter(p.src[p.pos]) {
		p.pos++
	}
	return string(p.src[start:p.pos])
}

// refFrom completes a cell reference whose letters (and an optional leading $)
// have already been read. Anything followed directly by a name character, or
// by an opening bracket, is not a reference: A1B stays a name and reports
// #NAME?, and SUM( is a call, not the row below SUM.
func (p *parser) refFrom(letters string, colAbs bool) (CellRef, bool) {
	rowAbs := false
	if p.peek() == '$' {
		rowAbs = true
		p.pos++
	}
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	if start == p.pos || (p.pos < len(p.src) && (isNameRune(p.src[p.pos]) || p.src[p.pos] == '(')) {
		return CellRef{}, false
	}
	digits := string(p.src[start:p.pos])
	ref, err := ParseRef(letters + digits)
	if err != nil {
		// Past the last column or row: valid syntax, nothing to point at, so
		// using it reports #REF!. But a word that merely ends in digits, as
		// LOG10 does in LOG10(x), is a call: the row under the column LOG is
		// not what was meant, and the caller reads it as a name instead.
		if p.callAhead(start) {
			return CellRef{}, false
		}
		ref = Ref{Col: -1, Row: -1}
	}
	return CellRef{Ref: ref, ColAbsolute: colAbs, RowAbsolute: rowAbs}, true
}

// callAhead reports whether the digits starting at from are followed by an
// opening bracket, which makes the whole word a call rather than a reference.
func (p *parser) callAhead(from int) bool {
	i := from
	for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
		i++
	}
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	return i < len(p.src) && p.src[i] == '('
}

// digitsThenCall reports whether a name of letters followed by digits stands at
// the parser's position and opens a call, returning where the name ends.
func (p *parser) digitsThenCall() (int, bool) {
	i := p.pos
	for i < len(p.src) && isLetter(p.src[i]) {
		i++
	}
	if i == p.pos {
		return 0, false
	}
	digits := i
	for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
		i++
	}
	if i == digits || !p.callAt(i) {
		return 0, false
	}
	return i, true
}

// callAt reports whether an opening bracket stands at i, spaces aside.
func (p *parser) callAt(i int) bool {
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	return i < len(p.src) && p.src[i] == '('
}

// afterRef reads an optional range after a cell reference.
func (p *parser) afterRef(from CellRef) (node, error) {
	if !p.accept(":") {
		return &refNode{ref: from}, nil
	}
	p.skipSpace()
	colAbs := p.accept("$")
	word := p.letters()
	if word == "" {
		return nil, p.errf("a range needs a cell on both sides of the colon")
	}
	to, ok := p.refFrom(word, colAbs)
	if !ok {
		return nil, p.errf("a range needs a cell on both sides of the colon")
	}
	return &rangeNode{from: from, to: to}, nil
}

// named reads a function call, TRUE/FALSE or a bare name.
func (p *parser) named(word string) (node, error) {
	upper := strings.ToUpper(word)
	if p.accept("(") {
		args, err := p.args()
		if err != nil {
			return nil, err
		}
		return &callNode{name: upper, args: args}, nil
	}
	switch upper {
	case "TRUE":
		return &boolNode{val: true}, nil
	case "FALSE":
		return &boolNode{val: false}, nil
	}
	return &callNode{name: upper, bare: true}, nil // #NAME? when evaluated
}

// args reads a function's arguments up to the closing bracket.
func (p *parser) args() ([]node, error) {
	var args []node
	if p.accept(")") {
		return args, nil
	}
	for {
		a, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		if p.accept(")") {
			return args, nil
		}
		if !p.accept(",") {
			return nil, p.errf("expected , or ) in the argument list")
		}
		if len(args) >= 200 {
			return nil, p.errf("too many arguments")
		}
	}
}

func isLetter(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
}

func isDigitOrPoint(r rune) bool {
	return r >= '0' && r <= '9' || r == '.'
}

// isNameRune reports whether r can continue a name.
func isNameRune(r rune) bool {
	return isLetter(r) || r >= '0' && r <= '9' || r == '_' || r == '$' || r == '.'
}
