package sheet

import (
	"strconv"
	"strings"
)

// Translate moves a cell's contents into another cell, shift columns and rows
// away: relative references move with it, a $-pinned part stays where it is,
// and a reference that would leave the grid becomes #REF!. Anything that is
// not a formula is copied as it is.
//
// The formula is parsed and printed again rather than patched as text, so a
// reference-looking string, a function name with digits and the shape of the
// expression all survive: "A1" inside quotes never moves, and brackets are
// re-added only where printing would otherwise change what the formula means.
// The printed form is canonical (no spaces, names in capitals, numbers without
// trailing zeros), which is what a spreadsheet does to a copied formula too.
func Translate(text string, shiftCol, shiftRow int) string {
	if !isFormula(text) {
		return text
	}
	tree, err := parseFormula(text[1:])
	if err != nil {
		return text // a formula that cannot be read is copied unchanged
	}
	var b strings.Builder
	b.WriteByte('=')
	printNode(&b, tree, shiftCol, shiftRow)
	return b.String()
}

// Precedence levels for printing: atoms bind tightest, a sign next, then the
// operators in the parser's own order.
const (
	precUnary = 6
	precAtom  = 7
)

// printExpr prints a child, in brackets when it binds less tightly than the
// place it is going into. That keeps a copied formula readable without letting
// the brackets change what it means.
func printExpr(b *strings.Builder, n node, dCol, dRow, minPrec int) {
	if nodePrec(n) >= minPrec {
		printNode(b, n, dCol, dRow)
		return
	}
	b.WriteByte('(')
	printNode(b, n, dCol, dRow)
	b.WriteByte(')')
}

// nodePrec is how tightly a node binds.
func nodePrec(n node) int {
	switch n := n.(type) {
	case *binaryNode:
		return precedence[n.op]
	case *unaryNode:
		return precUnary
	}
	return precAtom
}

// printNode prints a formula tree, moving every reference by the shift.
// Brackets are only re-added where printing would otherwise change what the
// formula means, so an expression keeps the shape it was typed in as far as
// the tree remembers it.
func printNode(b *strings.Builder, n node, dCol, dRow int) {
	switch n := n.(type) {
	case *numNode:
		b.WriteString(strconv.FormatFloat(n.val, 'g', -1, 64))
	case *strNode:
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(n.val, `"`, `""`))
		b.WriteByte('"')
	case *boolNode:
		if n.val {
			b.WriteString("TRUE")
		} else {
			b.WriteString("FALSE")
		}
	case *errNode:
		b.WriteString(n.code)
	case *refNode:
		b.WriteString(moved(n.ref, dCol, dRow))
	case *rangeNode:
		from, okFrom := n.from.move(dCol, dRow)
		to, okTo := n.to.move(dCol, dRow)
		if !okFrom || !okTo {
			b.WriteString(ErrRef) // one corner off the grid takes the range
			return
		}
		b.WriteString(from.String())
		b.WriteByte(':')
		b.WriteString(to.String())
	case *unaryNode:
		b.WriteString(n.op)
		printExpr(b, n.x, dCol, dRow, precUnary)
	case *binaryNode:
		p := precedence[n.op]
		printExpr(b, n.l, dCol, dRow, p)
		b.WriteString(n.op)
		printExpr(b, n.r, dCol, dRow, p+1) // left to right: 2-(3-4) needs them

	case *callNode:
		b.WriteString(n.name)
		if n.bare {
			return
		}
		b.WriteByte('(')
		for i, a := range n.args {
			if i > 0 {
				b.WriteByte(',')
			}
			printExpr(b, a, dCol, dRow, 0)
		}
		b.WriteByte(')')
	}
}

// moved prints a reference moved by the shift, or #REF! when that would take
// it off the grid.
func moved(ref CellRef, dCol, dRow int) string {
	m, ok := ref.move(dCol, dRow)
	if !ok {
		return ErrRef
	}
	return m.String()
}

// Block is a rectangle of cell contents, the unit copy and paste work on.
// Origin is the cell it was copied from, which is what a formula's references
// are moved relative to.
type Block struct {
	Origin Ref
	W, H   int
	Cells  []string // row by row, W entries per row
}

// At returns the contents at column c and row r of the block.
func (b Block) At(c, r int) string {
	if c < 0 || r < 0 || c >= b.W || r >= b.H {
		return ""
	}
	return b.Cells[r*b.W+c]
}

// CopyBlock reads a rectangle of the sheet, in either corner order.
func (s *Sheet) CopyBlock(a, b Ref) Block {
	if a.Col > b.Col {
		a.Col, b.Col = b.Col, a.Col
	}
	if a.Row > b.Row {
		a.Row, b.Row = b.Row, a.Row
	}
	block := Block{Origin: a, W: b.Col - a.Col + 1, H: b.Row - a.Row + 1}
	block.Cells = make([]string, block.W*block.H)
	for r := 0; r < block.H; r++ {
		for c := 0; c < block.W; c++ {
			block.Cells[r*block.W+c] = s.cells[Ref{Col: a.Col + c, Row: a.Row + r}]
		}
	}
	return block
}

// PasteBlock writes a block with its top left corner at dst, moving each
// formula by the distance from the cell it was copied from. Cells that would
// fall past the right or bottom edge are dropped; a formula whose reference
// would fall off the top or left edge gets #REF! in its text, and so in the
// cell.
func (s *Sheet) PasteBlock(block Block, dst Ref) {
	dCol, dRow := dst.Col-block.Origin.Col, dst.Row-block.Origin.Row
	for r := 0; r < block.H; r++ {
		for c := 0; c < block.W; c++ {
			ref := Ref{Col: dst.Col + c, Row: dst.Row + r}
			if !ref.Valid() {
				continue
			}
			s.Set(ref, Translate(block.At(c, r), dCol, dRow))
		}
	}
}

// FillDown copies the top row of a selection down over the rows below it,
// moving references the way a copy from the top row into each row would, and
// returns how many cells it wrote.
func (s *Sheet) FillDown(top, bottom Ref) int {
	if top.Col > bottom.Col {
		top.Col, bottom.Col = bottom.Col, top.Col
	}
	if top.Row >= bottom.Row {
		return 0
	}
	written := 0
	for c := top.Col; c <= bottom.Col; c++ {
		src := s.cells[Ref{Col: c, Row: top.Row}]
		for row := top.Row + 1; row <= bottom.Row; row++ {
			ref := Ref{Col: c, Row: row}
			if !ref.Valid() {
				continue
			}
			s.Set(ref, Translate(src, 0, row-top.Row))
			written++
		}
	}
	return written
}
