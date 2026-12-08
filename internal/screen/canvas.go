// Package screen draws the program's output and reads it back.
//
// A Canvas is an off-screen grid of runes plus attributes. Frame turns it into
// the escape sequences a full-screen terminal program writes; VT goes the
// other way, rebuilding a text grid from those sequences. That round trip is
// how the tests and the scripted driver see the screen without a person at
// the keyboard.
package screen

import (
	"fmt"
	"strings"
)

// Attr is a display attribute for a canvas cell.
type Attr uint8

const (
	AttrNone    Attr = 0
	AttrReverse Attr = 1 << iota
	AttrBold
	AttrDim
)

// Cell is one character cell of the screen. A wide rune (two columns) lives in
// the cell where it starts; the cell to its right has Cont set and no rune of
// its own.
type Cell struct {
	R    rune
	A    Attr
	Cont bool
}

// Canvas is a fixed-size grid of cells with a hardware cursor position.
type Canvas struct {
	W, H    int
	cells   []Cell
	curX    int
	curY    int
	showCur bool
}

// New returns a blank canvas, at least one cell wide and high.
func New(w, h int) *Canvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	c := &Canvas{W: w, H: h, cells: make([]Cell, w*h)}
	for i := range c.cells {
		c.cells[i] = Cell{R: ' '}
	}
	return c
}

// Fill paints a horizontal run of blank cells with an attribute.
func (c *Canvas) Fill(x, y, w int, a Attr) {
	if y < 0 || y >= c.H {
		return
	}
	for xx := x; xx < x+w; xx++ {
		if xx < 0 || xx >= c.W {
			continue
		}
		c.clearWideAt(xx, y)
		c.cells[y*c.W+xx] = Cell{R: ' ', A: a}
	}
}

// Put writes a string at x,y with an attribute, clipping at the right edge.
// Control characters are shown as spaces and wide runes take two columns. A
// wide rune that would be split by the edge is left out.
func (c *Canvas) Put(x, y int, s string, a Attr) {
	if y < 0 || y >= c.H {
		return
	}
	for _, r := range s {
		w := RuneWidth(r)
		if w == 0 {
			continue // combining marks are not laid out yet
		}
		if x+w > c.W {
			return
		}
		if x < 0 {
			x += w
			continue
		}
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		c.setCell(x, y, Cell{R: r, A: a})
		if w == 2 {
			c.setCell(x+1, y, Cell{R: 0, A: a, Cont: true})
		}
		x += w
	}
}

// setCell stores one cell, clearing any wide rune it would leave half covered.
func (c *Canvas) setCell(x, y int, cl Cell) {
	c.clearWideAt(x, y)
	c.cells[y*c.W+x] = cl
}

// clearWideAt blanks the other half of a wide rune that covers x,y, so no
// half-drawn rune is left behind.
func (c *Canvas) clearWideAt(x, y int) {
	cl := c.cells[y*c.W+x]
	if cl.Cont && x > 0 {
		c.cells[y*c.W+x-1] = Cell{R: ' ', A: c.cells[y*c.W+x-1].A}
	}
	if RuneWidth(cl.R) == 2 && x+1 < c.W {
		c.cells[y*c.W+x+1] = Cell{R: ' ', A: c.cells[y*c.W+x+1].A}
	}
}

// CellAt returns the cell at x,y (blank when out of range).
func (c *Canvas) CellAt(x, y int) Cell {
	if x < 0 || x >= c.W || y < 0 || y >= c.H {
		return Cell{R: ' '}
	}
	return c.cells[y*c.W+x]
}

// Line returns one row as text, with trailing blanks removed.
func (c *Canvas) Line(y int) string {
	if y < 0 || y >= c.H {
		return ""
	}
	var b strings.Builder
	for x := 0; x < c.W; x++ {
		cl := c.cells[y*c.W+x]
		if cl.Cont {
			continue // the rune to the left already fills this column
		}
		r := cl.R
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

// Text returns the whole canvas as text, one line per row, trailing blanks
// removed.
func (c *Canvas) Text() string {
	lines := make([]string, c.H)
	for y := 0; y < c.H; y++ {
		lines[y] = c.Line(y)
	}
	return strings.Join(lines, "\n") + "\n"
}

// SetCursor places the hardware cursor.
func (c *Canvas) SetCursor(x, y int) {
	c.curX, c.curY, c.showCur = x, y, true
}

// Cursor reports where the hardware cursor is, and whether it is shown.
func (c *Canvas) Cursor() (x, y int, visible bool) {
	return c.curX, c.curY, c.showCur
}

// HideCursor leaves the hardware cursor off.
func (c *Canvas) HideCursor() {
	c.showCur = false
}

func sgr(a Attr) string {
	if a == AttrNone {
		return "\x1b[0m"
	}
	var b strings.Builder
	b.WriteString("\x1b[0")
	if a&AttrReverse != 0 {
		b.WriteString(";7")
	}
	if a&AttrBold != 0 {
		b.WriteString(";1")
	}
	if a&AttrDim != 0 {
		b.WriteString(";2")
	}
	b.WriteString("m")
	return b.String()
}

// Frame renders the whole canvas as escape sequences: home, every row with the
// attributes it needs, then the cursor. It is a full repaint, which is cheap
// at terminal sizes and needs no diffing.
func (c *Canvas) Frame() []byte {
	var b strings.Builder
	b.WriteString("\x1b[H")
	for y := 0; y < c.H; y++ {
		b.WriteString("\x1b[0m")
		cur := AttrNone
		for x := 0; x < c.W; x++ {
			cl := c.cells[y*c.W+x]
			if cl.Cont {
				continue // written as the second column of the rune before it
			}
			if cl.R == 0 {
				cl.R = ' '
			}
			if cl.A != cur {
				b.WriteString(sgr(cl.A))
				cur = cl.A
			}
			b.WriteRune(cl.R)
		}
		b.WriteString("\x1b[0m\x1b[K")
		if y != c.H-1 {
			b.WriteString("\r\n")
		}
	}
	if c.showCur {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[?25h", c.curY+1, c.curX+1)
	} else {
		b.WriteString("\x1b[?25l")
	}
	return []byte(b.String())
}

// AltScreenOn switches to the alternate screen and clears it.
const AltScreenOn = "\x1b[?1049h\x1b[2J\x1b[H"

// AltScreenOff switches back to the normal screen and shows the cursor.
const AltScreenOff = "\x1b[?25h\x1b[?1049l"

// SetAttr changes the attribute of cells without touching their characters, so
// a selection can highlight text that a neighbouring cell spilled across it.
func (c *Canvas) SetAttr(x, y, w int, a Attr) {
	if y < 0 || y >= c.H {
		return
	}
	for xx := x; xx < x+w; xx++ {
		if xx < 0 || xx >= c.W {
			continue
		}
		c.cells[y*c.W+xx].A = a
	}
}
