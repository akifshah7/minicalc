// Package sheet holds the grid model: sparse cells addressed by column/row
// references, and the classification of a cell's text (number vs text).
//
// The model knows nothing about the screen or the keyboard; anything that
// wants to display or edit it works through Refs.
package sheet

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Bounds of the grid. Cells are stored sparsely, so the limits only keep
// references (and the scrolling column names) sane.
const (
	MaxCols = 702  // A..ZZ
	MaxRows = 9999 // 1..9999
)

// Ref is a cell address, zero-based: A1 is {0, 0}.
type Ref struct {
	Col int
	Row int
}

// String renders the reference the way a spreadsheet does: A1, B3, AA10.
func (r Ref) String() string {
	return ColName(r.Col) + strconv.Itoa(r.Row+1)
}

// ColName converts a zero-based column index to its letters: 0 -> "A",
// 25 -> "Z", 26 -> "AA", 701 -> "ZZ".
func ColName(col int) string {
	if col < 0 {
		return ""
	}
	name := ""
	for n := col; ; n = n/26 - 1 {
		name = string(rune('A'+n%26)) + name
		if n < 26 {
			return name
		}
	}
}

// ParseCol converts column letters to a zero-based index.
func ParseCol(s string) (int, error) {
	if s == "" {
		return 0, errors.New("empty column")
	}
	col := 0
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			return 0, fmt.Errorf("invalid column %q", s)
		}
		col = col*26 + int(c-'A'+1)
	}
	col--
	if col >= MaxCols {
		return 0, fmt.Errorf("column %q is past the last column %s", s, ColName(MaxCols-1))
	}
	return col, nil
}

// ParseRef parses a user-facing reference such as "B3" or "aa10" into a Ref.
func ParseRef(s string) (Ref, error) {
	orig := s
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return Ref{}, errors.New("empty cell reference")
	}
	i := 0
	for i < len(s) && s[i] >= 'A' && s[i] <= 'Z' {
		i++
	}
	if i == 0 || i == len(s) {
		return Ref{}, fmt.Errorf("invalid cell reference %q", orig)
	}
	col, err := ParseCol(s[:i])
	if err != nil {
		return Ref{}, err
	}
	digits := s[i:]
	for _, c := range digits {
		if c < '0' || c > '9' {
			return Ref{}, fmt.Errorf("invalid cell reference %q", orig)
		}
	}
	row, err := strconv.Atoi(digits)
	if err != nil {
		return Ref{}, fmt.Errorf("invalid cell reference %q", orig)
	}
	if row < 1 || row > MaxRows {
		return Ref{}, fmt.Errorf("row %d is outside 1..%d", row, MaxRows)
	}
	return Ref{Col: col, Row: row - 1}, nil
}

// Valid reports whether a reference is inside the grid.
func (r Ref) Valid() bool {
	return r.Col >= 0 && r.Col < MaxCols && r.Row >= 0 && r.Row < MaxRows
}

// Align is how a cell's text is placed in its column.
type Align int

const (
	AlignLeft Align = iota
	AlignRight
)

// IsNumber reports whether text should be treated as a number. The test is
// deliberately strict: no surrounding spaces, no trailing junk. A formula does
// not go through it: its value decides what it looks like.
func IsNumber(text string) bool {
	if text == "" {
		return false
	}
	switch text {
	case "NaN", "Inf", "+Inf", "-Inf", "inf", "nan":
		return false
	}
	_, err := strconv.ParseFloat(text, 64)
	return err == nil
}

// AlignFor returns the alignment a cell's raw text asks for: numbers to the
// right, everything else (including empty cells) to the left.
func AlignFor(text string) Align {
	if IsNumber(text) {
		return AlignRight
	}
	return AlignLeft
}

// Sheet is a sparse grid of raw cell text, plus the values of the cells that
// hold formulas and the bookkeeping that keeps those values current.
type Sheet struct {
	cells map[Ref]string

	prog       map[Ref]*program
	cache      map[Ref]Value
	dependents map[Ref]map[Ref]struct{}
	rangeDeps  []rangeDep
	onEval     func(Ref) // test hook, called after a formula is worked out
}

// New returns an empty sheet.
func New() *Sheet {
	return &Sheet{
		cells:      make(map[Ref]string),
		prog:       make(map[Ref]*program),
		cache:      make(map[Ref]Value),
		dependents: make(map[Ref]map[Ref]struct{}),
	}
}

// Get returns the raw text of a cell, or "" when it is empty.
func (s *Sheet) Get(ref Ref) string {
	return s.cells[ref]
}

// Set stores raw text in a cell; empty text clears it. A text that starts with
// = is a formula: it is parsed, remembered, and the cells that read this one
// (directly or through a range) are marked for recalculation.
func (s *Sheet) Set(ref Ref, text string) {
	if !ref.Valid() {
		return
	}
	if text == "" {
		s.Clear(ref)
		return
	}
	s.cells[ref] = text
	s.compile(ref)
	s.invalidate(ref)
}

// Clear empties a cell, taking its dependents out of date with it.
func (s *Sheet) Clear(ref Ref) {
	if _, ok := s.cells[ref]; !ok {
		return
	}
	delete(s.cells, ref)
	s.compile(ref)
	s.invalidate(ref)
}

// Len is the number of non-empty cells.
func (s *Sheet) Len() int {
	return len(s.cells)
}

// LastColInRow returns the highest column holding text in a row.
func (s *Sheet) LastColInRow(row int) (int, bool) {
	last, ok := -1, false
	for ref := range s.cells {
		if ref.Row == row && ref.Col > last {
			last, ok = ref.Col, true
		}
	}
	return last, ok
}

// Cells calls fn for every non-empty cell (order is not defined).
func (s *Sheet) Cells(fn func(ref Ref, text string)) {
	for ref, text := range s.cells {
		fn(ref, text)
	}
}

// Jump returns the cell that Ctrl+arrow lands on when leaving from, walking in
// the direction (dCol, dRow). It skips over empty cells and then runs to the
// end of the next block of non-empty cells, the way a spreadsheet does. When
// there is no data that way the cursor stays where it is and ok is false.
func (s *Sheet) Jump(from Ref, dCol, dRow int) (Ref, bool) {
	if (dCol == 0) == (dRow == 0) {
		return from, false
	}
	step := func(r Ref) Ref { return Ref{Col: r.Col + dCol, Row: r.Row + dRow} }

	pos := from
	// Skip the empty cells, stopping on the first one holding something.
	for {
		next := step(pos)
		if !next.Valid() {
			return from, false
		}
		pos = next
		if s.Get(pos) != "" {
			break
		}
	}
	// Then the end of the block that cell belongs to.
	for {
		next := step(pos)
		if !next.Valid() || s.Get(next) == "" {
			return pos, true
		}
		pos = next
	}
}
