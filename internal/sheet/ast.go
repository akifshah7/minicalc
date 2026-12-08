package sheet

import (
	"strconv"
)

// A formula is parsed into a small tree. Ranges are kept as operands: only the
// functions that aggregate look inside them, so a range used anywhere else has
// no single value and reports #VALUE!.
type node interface{ astNode() }

type (
	// numNode is a literal number.
	numNode struct{ val float64 }
	// strNode is a literal string in double quotes.
	strNode struct{ val string }
	// boolNode is TRUE or FALSE.
	boolNode struct{ val bool }
	// errNode is a literal error such as #DIV/0!, typed on purpose.
	errNode struct{ code string }
	// refNode is a cell reference, with the $ flags it was typed with.
	refNode struct{ ref CellRef }
	// rangeNode is A1:C9; the corners are in either order and keep their own
	// $ flags.
	rangeNode struct{ from, to CellRef }
	// unaryNode is a sign or NOT.
	unaryNode struct {
		op string // "-", "+", "not"
		x  node
	}
	// binaryNode is an operator with two operands; refs are the references on
	// each side, used for dependency tracking.
	binaryNode struct {
		op   string // "+", "-", "*", "/", "^", "&", "=", "<>", "<", "<=", ">", ">="
		l, r node
	}
	// callNode is a function call; a function without parentheses (TRUE,
	// #DIV/0!) simply has no arguments.
	callNode struct {
		name string
		args []node
		bare bool // a name without brackets, as in =SUM
	}
)

func (*numNode) astNode()    {}
func (*strNode) astNode()    {}
func (*boolNode) astNode()   {}
func (*errNode) astNode()    {}
func (*refNode) astNode()    {}
func (*rangeNode) astNode()  {}
func (*unaryNode) astNode()  {}
func (*binaryNode) astNode() {}
func (*callNode) astNode()   {}

// CellRef is a reference as it was written: where it points, and which of the
// two parts were pinned with $. Translation looks at both: a pinned part stays
// put when the formula moves.
type CellRef struct {
	Ref         Ref
	ColAbsolute bool
	RowAbsolute bool
}

// String renders the reference the way it was written: $B$2, $B2, B$2 or B2.
func (c CellRef) String() string {
	if !c.Ref.Valid() {
		return ErrRef
	}
	s := ColName(c.Ref.Col)
	if c.ColAbsolute {
		s = "$" + s
	}
	if c.RowAbsolute {
		s += "$"
	}
	return s + strconv.Itoa(c.Ref.Row+1)
}

// move returns the reference shift columns and rows along, keeping the pinned
// parts where they are and reporting whether it is still on the grid.
func (c CellRef) move(dCol, dRow int) (CellRef, bool) {
	if !c.ColAbsolute {
		c.Ref.Col += dCol
	}
	if !c.RowAbsolute {
		c.Ref.Row += dRow
	}
	return c, c.Ref.Valid()
}

// Range is a rectangle of cells, A1:C9. The corners are normalised, so a range
// written the other way round holds the same cells.
type Range struct {
	From, To Ref
}

// newRange normalises a pair of corners and reports whether both are on the
// grid.
func newRange(a, b Ref) (Range, bool) {
	if !a.Valid() || !b.Valid() {
		return Range{}, false
	}
	if a.Col > b.Col {
		a.Col, b.Col = b.Col, a.Col
	}
	if a.Row > b.Row {
		a.Row, b.Row = b.Row, a.Row
	}
	return Range{From: a, To: b}, true
}

// Contains reports whether ref is inside the range.
func (r Range) Contains(ref Ref) bool {
	return ref.Col >= r.From.Col && ref.Col <= r.To.Col &&
		ref.Row >= r.From.Row && ref.Row <= r.To.Row
}

// collectDeps gathers what a formula reads: single references, and ranges kept
// whole so that a big range costs one entry rather than its area.
func collectDeps(n node, refs *[]Ref, rngs *[]Range) {
	switch n := n.(type) {
	case *refNode:
		if n.ref.Ref.Valid() {
			*refs = append(*refs, n.ref.Ref)
		}
	case *rangeNode:
		if r, ok := newRange(n.from.Ref, n.to.Ref); ok {
			*rngs = append(*rngs, r)
		}
	case *unaryNode:
		collectDeps(n.x, refs, rngs)
	case *binaryNode:
		collectDeps(n.l, refs, rngs)
		collectDeps(n.r, refs, rngs)
	case *callNode:
		for _, a := range n.args {
			collectDeps(a, refs, rngs)
		}
	}
}
