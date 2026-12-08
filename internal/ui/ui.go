// Package ui is the spreadsheet screen: the grid view, the cursor, the edit
// line in the selected cell, and the status lines. It takes key events and
// draws onto a screen.Canvas, so it can be driven by a real terminal or by a
// script without changing anything here.
package ui

import (
	"fmt"
	"strings"

	"minicalc/internal/screen"
	"minicalc/internal/sheet"
	"minicalc/internal/term"
)

// Grid geometry, in terminal cells.
const (
	gutterW = 5            // row numbers: 4 digits plus a space
	cellW   = 10           // each column's content width
	gapW    = 1            // blank column between cells
	colStep = cellW + gapW // horizontal distance between columns
	fixedH  = 3            // column header + status + hint lines
)

// Mode is whether the selected cell is being edited.
type Mode int

const (
	ModeNormal Mode = iota
	ModeEdit
)

// UI holds the view state: the sheet, the cursor, the scroll position and the
// current edit.
type UI struct {
	s    *sheet.Sheet
	cur  sheet.Ref
	top  int // first visible row, zero-based
	left int // first visible column, zero-based

	mode     Mode
	edit     []rune
	pos      int
	winStart int // first rune of the edit shown in the cell

	rows int // last laid-out data rows, used by page up/down
}

// New returns a view on s with the cursor in A1.
func New(s *sheet.Sheet) *UI {
	return &UI{s: s, rows: 20}
}

// Sheet returns the sheet being edited.
func (u *UI) Sheet() *sheet.Sheet { return u.s }

// Cursor returns the selected cell.
func (u *UI) Cursor() sheet.Ref { return u.cur }

// Mode returns whether the selected cell is being edited.
func (u *UI) Mode() Mode { return u.mode }

// EditText returns the text in the cell's editor.
func (u *UI) EditText() string { return string(u.edit) }

// View reports the first visible row and column.
func (u *UI) View() (row, col int) { return u.top, u.left }

// Handle applies one key event and reports whether the program should quit.
func (u *UI) Handle(ev term.Event) (quit bool) {
	if ev.Kind == term.KCtrl && (ev.Rune == 'q' || ev.Rune == 'c') {
		return true
	}
	if u.mode == ModeEdit {
		u.handleEdit(ev)
		return false
	}
	u.handleNormal(ev)
	return false
}

func (u *UI) handleNormal(ev term.Event) {
	switch ev.Kind {
	case term.KRune:
		if ev.Rune >= 0x20 {
			u.startEdit(string(ev.Rune))
		}
	case term.KEnter, term.KF2:
		u.startEdit(u.s.Get(u.cur))
	case term.KBackspace:
		cur := []rune(u.s.Get(u.cur))
		if len(cur) > 0 {
			cur = cur[:len(cur)-1]
		}
		u.startEdit(string(cur))
	case term.KDelete:
		u.s.Clear(u.cur)
	case term.KUp:
		u.step(0, -1, ev.Mod)
	case term.KDown:
		u.step(0, 1, ev.Mod)
	case term.KLeft:
		u.step(-1, 0, ev.Mod)
	case term.KRight:
		u.step(1, 0, ev.Mod)
	case term.KTab:
		u.move(u.cur.Col+1, u.cur.Row)
	case term.KHome:
		u.move(0, u.cur.Row)
	case term.KEnd:
		if col, ok := u.s.LastColInRow(u.cur.Row); ok {
			u.move(col, u.cur.Row)
		}
	case term.KPageUp:
		u.move(u.cur.Col, u.cur.Row-u.page())
	case term.KPageDown:
		u.move(u.cur.Col, u.cur.Row+u.page())
	}
}

// step moves one cell, or jumps to the edge of the data when Ctrl is held.
func (u *UI) step(dCol, dRow int, mod term.Mod) {
	if mod&term.ModCtrl != 0 {
		if ref, ok := u.s.Jump(u.cur, dCol, dRow); ok {
			u.move(ref.Col, ref.Row)
		}
		return
	}
	u.move(u.cur.Col+dCol, u.cur.Row+dRow)
}

func (u *UI) handleEdit(ev term.Event) {
	switch ev.Kind {
	case term.KRune:
		if ev.Rune >= 0x20 {
			u.edit = append(u.edit, 0)
			copy(u.edit[u.pos+1:], u.edit[u.pos:])
			u.edit[u.pos] = ev.Rune
			u.pos++
		}
	case term.KEnter, term.KTab:
		u.commit()
		if ev.Kind == term.KEnter {
			u.move(u.cur.Col, u.cur.Row+1)
		} else {
			u.move(u.cur.Col+1, u.cur.Row)
		}
	case term.KEsc:
		u.mode = ModeNormal
		u.edit = nil
		u.pos = 0
		u.winStart = 0
	case term.KBackspace:
		if u.pos > 0 {
			u.edit = append(u.edit[:u.pos-1], u.edit[u.pos:]...)
			u.pos--
		}
	case term.KDelete:
		if u.pos < len(u.edit) {
			u.edit = append(u.edit[:u.pos], u.edit[u.pos+1:]...)
		}
	case term.KLeft:
		if u.pos > 0 {
			u.pos--
		}
	case term.KRight:
		if u.pos < len(u.edit) {
			u.pos++
		}
	case term.KHome:
		u.pos = 0
	case term.KEnd:
		u.pos = len(u.edit)
	case term.KUp:
		u.commit()
		u.move(u.cur.Col, u.cur.Row-1)
	case term.KDown:
		u.commit()
		u.move(u.cur.Col, u.cur.Row+1)
	case term.KPageUp:
		u.commit()
		u.move(u.cur.Col, u.cur.Row-u.page())
	case term.KPageDown:
		u.commit()
		u.move(u.cur.Col, u.cur.Row+u.page())
	}
	u.ensureCaret()
}

// editWidth is the width of the runes edit[from:to] in columns.
func (u *UI) editWidth(from, to int) int {
	w := 0
	for i := from; i < to && i < len(u.edit); i++ {
		w += screen.RuneWidth(u.edit[i])
	}
	return w
}

// ensureCaret moves the start of the cell's window so the caret stays inside
// it: the text slides left as the caret reaches the right edge, and the window
// follows the caret when it walks back past the start.
func (u *UI) ensureCaret() {
	if u.mode != ModeEdit {
		return
	}
	if u.winStart > len(u.edit) {
		u.winStart = len(u.edit)
	}
	if u.winStart > u.pos {
		u.winStart = u.pos
	}
	for u.winStart < u.pos && u.editWidth(u.winStart, u.pos) > cellW-1 {
		u.winStart++
	}
}

// editView is the part of the edit text shown in the cell and the caret's
// column inside it.
func (u *UI) editView() (string, int) {
	start := u.winStart
	if start > len(u.edit) {
		start = len(u.edit)
	}
	caret := u.editWidth(start, u.pos)
	end, width := start, 0
	for end < len(u.edit) {
		w := screen.RuneWidth(u.edit[end])
		if width+w > cellW {
			break
		}
		width += w
		end++
	}
	return string(u.edit[start:end]), caret
}

func (u *UI) startEdit(text string) {
	u.mode = ModeEdit
	u.edit = []rune(text)
	u.pos = len(u.edit)
	u.winStart = 0
	u.ensureCaret()
}

func (u *UI) commit() {
	u.s.Set(u.cur, string(u.edit))
	u.mode = ModeNormal
	u.edit = nil
	u.pos = 0
	u.winStart = 0
}

func (u *UI) move(col, row int) {
	if col < 0 {
		col = 0
	}
	if col >= sheet.MaxCols {
		col = sheet.MaxCols - 1
	}
	if row < 0 {
		row = 0
	}
	if row >= sheet.MaxRows {
		row = sheet.MaxRows - 1
	}
	u.cur = sheet.Ref{Col: col, Row: row}
}

func (u *UI) page() int {
	if u.rows-1 > 1 {
		return u.rows - 1
	}
	return 1
}

// gridSize reports how many data rows and columns fit in a screen of w by h.
func gridSize(w, h int) (rows, cols int) {
	rows = h - fixedH
	if rows < 1 {
		rows = 1
	}
	cols = (w - gutterW) / colStep
	if cols < 1 {
		cols = 1
	}
	return rows, cols
}

func (u *UI) scrollInto(rows, cols int) {
	if u.cur.Row < u.top {
		u.top = u.cur.Row
	}
	if u.cur.Row >= u.top+rows {
		u.top = u.cur.Row - rows + 1
	}
	if u.cur.Col < u.left {
		u.left = u.cur.Col
	}
	if u.cur.Col >= u.left+cols {
		u.left = u.cur.Col - cols + 1
	}
	if maxTop := sheet.MaxRows - rows; u.top > maxTop {
		u.top = maxTop
	}
	if u.top < 0 {
		u.top = 0
	}
	if maxLeft := sheet.MaxCols - cols; u.left > maxLeft {
		u.left = maxLeft
	}
	if u.left < 0 {
		u.left = 0
	}
}

// Draw paints the whole screen at the canvas's size.
func (u *UI) Draw(c *screen.Canvas) {
	w, h := c.W, c.H
	if h < fixedH+1 || w <= gutterW+cellW/2 {
		msg := "minicalc: terminal too small"
		if screen.StringWidth(msg) > w {
			msg = "too small" // no room for the full sentence
		}
		c.Put(0, 0, msg, screen.AttrNone)
		return
	}
	rows, cols := gridSize(w, h)
	u.rows = rows
	u.scrollInto(rows, cols)

	// Column headers.
	c.Fill(0, 0, w, screen.AttrReverse)
	for i := 0; i < cols; i++ {
		name := sheet.ColName(u.left + i)
		c.Put(gutterW+i*colStep+1, 0, name, screen.AttrReverse)
	}

	// The grid: contents first, then the selection over the top, so long text
	// keeps spilling into the selected cell.
	for r := 0; r < rows; r++ {
		row := u.top + r
		y := 1 + r
		c.Put(0, y, fmt.Sprintf("%4d ", row+1), screen.AttrDim)
		for i := 0; i < cols; i++ {
			ref := sheet.Ref{Col: u.left + i, Row: row}
			if ref == u.cur && u.mode == ModeEdit {
				continue // the editor's own window replaces the cell below
			}
			text := u.s.Get(ref)
			if text == "" {
				continue
			}
			x := gutterW + i*colStep
			if sheet.IsNumber(text) {
				if screen.StringWidth(text) > cellW {
					c.Put(x, y, strings.Repeat("#", cellW), screen.AttrNone)
					continue
				}
				c.Put(x, y, clip(text, cellW, sheet.AlignRight), screen.AttrNone)
				continue
			}
			c.Put(x, y, clip(text, u.span(row, i, cols), sheet.AlignLeft), screen.AttrNone)
		}
	}

	selX, selY := cellX(u.cur.Col-u.left), rowY(u.cur.Row-u.top)
	if u.mode == ModeEdit {
		c.Fill(selX, selY, cellW, screen.AttrReverse)
		vis, _ := u.editView()
		c.Put(selX, selY, vis, screen.AttrReverse)
	} else {
		c.SetAttr(selX, selY, cellW, screen.AttrReverse)
	}

	u.drawStatus(c, w, h)
	u.placeCursor(c, rowY(u.cur.Row-u.top), cellX(u.cur.Col-u.left))
}

func rowY(offset int) int  { return 1 + offset }
func cellX(offset int) int { return gutterW + offset*colStep }

// clip returns text cut to width columns, placed for its alignment. Wide runes
// count two columns, and one that would only half fit is dropped.
func clip(text string, width int, align sheet.Align) string {
	text = screen.Truncate(text, width)
	if align == sheet.AlignRight {
		if pad := width - screen.StringWidth(text); pad > 0 {
			return strings.Repeat(" ", pad) + text
		}
	}
	return text
}

// span is how wide a text in column col of row may be drawn: it spills into
// the empty cells to its right and stops one gap before the next cell that
// holds something, or at the edge of the window.
func (u *UI) span(row, col, cols int) int {
	for j := col + 1; j < cols; j++ {
		ref := sheet.Ref{Col: u.left + j, Row: row}
		if ref == u.cur && u.mode == ModeEdit {
			return (j-col)*colStep - gapW
		}
		if u.s.Get(ref) != "" {
			return (j-col)*colStep - gapW
		}
	}
	return (cols-col)*colStep - gapW
}

func (u *UI) placeCursor(c *screen.Canvas, y, x int) {
	if u.mode == ModeEdit {
		_, off := u.editView()
		c.SetCursor(x+off, y)
		return
	}
	c.SetCursor(x, y)
}

func (u *UI) drawStatus(c *screen.Canvas, w, h int) {
	ys, yh := h-2, h-1
	label := "READY"
	if u.mode == ModeEdit {
		label = "EDIT"
	}
	text := u.s.Get(u.cur)
	if u.mode == ModeEdit {
		text = string(u.edit)
	}
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
	left := " " + u.cur.String() + " | " + text

	c.Fill(0, ys, w, screen.AttrNone)
	mx := w - screen.StringWidth(label) - 1
	if mx < 0 {
		mx = 0
	}
	avail := mx - 1
	if avail < 0 {
		avail = 0
	}
	c.Put(0, ys, clip(left, avail, sheet.AlignLeft), screen.AttrBold)
	c.Put(mx, ys, label, screen.AttrBold)

	hint := "arrows move  enter edit  type to type  del clear  ctrl-q quit"
	if u.mode == ModeEdit {
		hint = "enter commit  esc cancel  left/right move  ctrl-q quit"
	}
	c.Fill(0, yh, w, screen.AttrDim)
	c.Put(1, yh, clip(hint, w-1, sheet.AlignLeft), screen.AttrDim)
}
