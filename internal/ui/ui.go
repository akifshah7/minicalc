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

	// A selection is the rectangle between anchor and the cursor; it is only
	// shown and used while sel is set, which extending it with shift-arrows
	// turns on.
	anchor sheet.Ref
	sel    bool

	clip sheet.Block // the last block copied, kept for pasting

	// note is a short message about what the last key did, shown on the hint
	// line until the next key. It is state, not decoration: the scripted
	// driver dumps it, so the transcript says what happened.
	note string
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

// Selection reports the selected rectangle when one is active, in either
// corner order.
func (u *UI) Selection() (from, to sheet.Ref, ok bool) {
	if !u.sel {
		return u.cur, u.cur, false
	}
	from, to = u.anchor, u.cur
	if from.Col > to.Col {
		from.Col, to.Col = to.Col, from.Col
	}
	if from.Row > to.Row {
		from.Row, to.Row = to.Row, from.Row
	}
	return from, to, true
}

// Note returns the message the last key left for the hint line.
func (u *UI) Note() string { return u.note }

// View reports the first visible row and column.
func (u *UI) View() (row, col int) { return u.top, u.left }

// Handle applies one key event and reports whether the program should quit.
// Ctrl-Q quits; Ctrl-C is copy, the way a spreadsheet uses it.
func (u *UI) Handle(ev term.Event) (quit bool) {
	if ev.Kind == term.KCtrl && ev.Rune == 'q' {
		return true
	}
	u.note = ""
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
		u.sel = false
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
		u.goTo(0, u.cur.Row, ev.Mod)
	case term.KEnd:
		if col, ok := u.s.LastColInRow(u.cur.Row); ok {
			u.goTo(col, u.cur.Row, ev.Mod)
		}
	case term.KPageUp:
		u.goTo(u.cur.Col, u.cur.Row-u.page(), ev.Mod)
	case term.KPageDown:
		u.goTo(u.cur.Col, u.cur.Row+u.page(), ev.Mod)
	case term.KCtrl:
		switch ev.Rune {
		case 'c':
			u.copySelection()
		case 'v':
			u.paste()
		case 'd':
			u.fillDown()
		}
	case term.KEsc:
		u.sel = false
	}
}

// goTo moves, extending the selection when shift is held.
func (u *UI) goTo(col, row int, mod term.Mod) {
	if mod&term.ModShift != 0 {
		u.extendTo(col, row)
		return
	}
	u.move(col, row)
}

// copySelection takes the selection (or just the cursor cell) into the
// clipboard. The clipboard lives in this process: there is no system clipboard
// in a terminal without asking the terminal for one.
func (u *UI) copySelection() {
	from, to, _ := u.Selection()
	u.clip = u.s.CopyBlock(from, to)
	u.note = fmt.Sprintf("COPIED %s", blockName(from, to))
}

// paste writes the clipboard at the cursor, moving references the way a copy
// does, and leaves the pasted block selected.
func (u *UI) paste() {
	if u.clip.W == 0 || u.clip.H == 0 {
		u.note = "NOTHING COPIED"
		return
	}
	u.s.PasteBlock(u.clip, u.cur)
	u.anchor = u.cur
	u.sel = true
	to := sheet.Ref{Col: u.cur.Col + u.clip.W - 1, Row: u.cur.Row + u.clip.H - 1}
	if to.Col >= sheet.MaxCols {
		to.Col = sheet.MaxCols - 1
	}
	if to.Row >= sheet.MaxRows {
		to.Row = sheet.MaxRows - 1
	}
	u.cur = to
	u.note = fmt.Sprintf("PASTED %s AT %s", blockName(u.anchor, to), u.anchor)
}

// fillDown copies the top row of the selection (or the cell above, when only
// one row is selected) into the rows below it.
func (u *UI) fillDown() {
	from, to, ok := u.Selection()
	if !ok {
		// A single cell: fill from the cell above it, as a spreadsheet does.
		if u.cur.Row == 0 {
			u.note = "NOTHING ABOVE TO FILL FROM"
			return
		}
		from = sheet.Ref{Col: u.cur.Col, Row: u.cur.Row - 1}
		to = u.cur
	}
	n := u.s.FillDown(from, to)
	u.sel = false
	if n == 0 {
		u.note = "NEED A ROW BELOW TO FILL"
		return
	}
	u.note = fmt.Sprintf("FILLED %d CELLS DOWN", n)
}

// blockName names a rectangle the way a person writes it: A1, or A1:C3.
func blockName(from, to sheet.Ref) string {
	if from == to {
		return from.String()
	}
	return from.String() + ":" + to.String()
}

// step moves one cell, or jumps to the edge of the data when Ctrl is held.
// Shift keeps the anchor and extends the selection.
func (u *UI) step(dCol, dRow int, mod term.Mod) {
	if mod&term.ModCtrl != 0 {
		if ref, ok := u.s.Jump(u.cur, dCol, dRow); ok {
			u.move(ref.Col, ref.Row)
		}
		return
	}
	if mod&term.ModShift != 0 {
		u.extendTo(u.cur.Col+dCol, u.cur.Row+dRow)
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
	u.sel = false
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

// move puts the cursor on a cell and drops any selection.
func (u *UI) move(col, row int) {
	u.sel = false
	u.moveTo(col, row)
}

// extendTo moves the cursor and keeps the selection growing from its anchor.
func (u *UI) extendTo(col, row int) {
	if !u.sel {
		u.anchor = u.cur
		u.sel = true
	}
	u.moveTo(col, row)
}

// moveTo puts the cursor on a cell, clamped to the grid.
func (u *UI) moveTo(col, row int) {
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
			// A formula shows what it worked out to; the status line keeps
			// the formula itself.
			text, align := u.s.Display(ref)
			if text == "" {
				continue
			}
			x := gutterW + i*colStep
			if align == sheet.AlignRight {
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
		// The whole selection is highlighted, the cursor's cell with it; the
		// highlight recolours what is already drawn, so spilled text stays
		// readable underneath.
		from, to, ok := u.Selection()
		if ok {
			for row := from.Row; row <= to.Row; row++ {
				y := rowY(row - u.top)
				if y < 1 || y > rows {
					continue
				}
				for col := from.Col; col <= to.Col; col++ {
					x := cellX(col - u.left)
					if x+cellW <= 0 || x >= w {
						continue
					}
					c.SetAttr(x, y, cellW, screen.AttrReverse)
				}
			}
		} else {
			c.SetAttr(selX, selY, cellW, screen.AttrReverse)
		}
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
	name := u.cur.String()
	if from, to, ok := u.Selection(); ok {
		name = blockName(from, to)
	}
	text := u.s.Get(u.cur)
	if u.mode == ModeEdit {
		name = u.cur.String()
		text = string(u.edit)
	}
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
	left := " " + name + " | " + text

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

	hint := "arrows move  shift-arrows select  ctrl-c/v copy-paste  ctrl-d fill  ctrl-q quit"
	if u.mode == ModeEdit {
		hint = "enter commit  esc cancel  left/right move  ctrl-q quit"
	}
	if u.note != "" {
		hint = u.note
	}
	c.Fill(0, yh, w, screen.AttrDim)
	c.Put(1, yh, clip(hint, w-1, sheet.AlignLeft), screen.AttrDim)
}
