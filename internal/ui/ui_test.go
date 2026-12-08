package ui

import (
	"fmt"
	"strings"
	"testing"

	"minicalc/internal/screen"
	"minicalc/internal/sheet"
	"minicalc/internal/term"
)

func press(u *UI, evs ...term.Event) (quit bool) {
	for _, ev := range evs {
		if u.Handle(ev) {
			return true
		}
	}
	return false
}

func typeText(u *UI, s string) {
	for _, r := range s {
		u.Handle(term.Event{Kind: term.KRune, Rune: r})
	}
}

func key(k term.Kind) term.Event { return term.Event{Kind: k} }
func ctrl(r rune) term.Event     { return term.Event{Kind: term.KCtrl, Rune: r} }
func runeKey(r rune) term.Event  { return term.Event{Kind: term.KRune, Rune: r} }

// lines renders the UI at w by h and returns what the terminal would show.
func lines(u *UI, w, h int) []string {
	c := screen.New(w, h)
	u.Draw(c)
	vt := screen.NewVT(w, h)
	vt.Feed(c.Frame())
	return strings.Split(strings.TrimSuffix(vt.Text(), "\n"), "\n")
}

// cellText returns the text inside a visible cell, by column and row on screen.
func cellText(ls []string, col, row int) string {
	x := gutterW + col*colStep
	y := 1 + row
	if y >= len(ls) {
		return ""
	}
	line := ls[y]
	if len(line) < x {
		return ""
	}
	if len(line) > x+cellW {
		line = line[:x+cellW]
	}
	return strings.TrimRight(line[x:], " ") + strings.Repeat(" ", max(0, x+cellW-len(line)))
}

func TestTypingAndCommit(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "hi")
	if u.Mode() != ModeEdit || u.EditText() != "hi" {
		t.Fatalf("after typing: mode %v text %q", u.Mode(), u.EditText())
	}
	press(u, key(term.KEnter))
	if u.Mode() != ModeNormal {
		t.Errorf("still editing after enter")
	}
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "hi" {
		t.Errorf("A1 = %q, want %q", got, "hi")
	}
	if u.Cursor() != (sheet.Ref{Col: 0, Row: 1}) {
		t.Errorf("cursor = %v, want A2", u.Cursor())
	}
}

func TestEnterEditsExistingCell(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "hello")
	press(u, key(term.KEnter))
	if u.EditText() != "hello" || u.Mode() != ModeEdit {
		t.Fatalf("enter did not open the cell: %q", u.EditText())
	}
	press(u, runeKey('!'), key(term.KEnter))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "hello!" {
		t.Errorf("A1 = %q, want %q", got, "hello!")
	}
}

func TestNumbersRightAlignedTextLeft(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "42")
	press(u, key(term.KEnter))
	typeText(u, "hi")
	press(u, key(term.KEnter))
	ls := lines(u, 80, 24)
	if got := cellText(ls, 0, 0); got != "        42" {
		t.Errorf("number cell = %q, want right-aligned", got)
	}
	if got := cellText(ls, 0, 1); got != "hi        " {
		t.Errorf("text cell = %q, want left-aligned", got)
	}
}

func TestCursorMovementAndClamping(t *testing.T) {
	u := New(sheet.New())
	press(u, key(term.KLeft), key(term.KUp))
	if u.Cursor() != (sheet.Ref{Col: 0, Row: 0}) {
		t.Fatalf("cursor left A1: %v", u.Cursor())
	}
	press(u, key(term.KRight), key(term.KRight), key(term.KDown))
	if u.Cursor() != (sheet.Ref{Col: 2, Row: 1}) {
		t.Errorf("cursor = %v, want C2", u.Cursor())
	}
}

func TestHomeAndEnd(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 4, Row: 0}, "x")
	press(u, key(term.KRight), key(term.KRight), key(term.KRight))
	press(u, key(term.KEnd))
	if u.Cursor().Col != 4 {
		t.Errorf("end: column %d, want 4", u.Cursor().Col)
	}
	press(u, key(term.KHome))
	if u.Cursor().Col != 0 {
		t.Errorf("home: column %d, want 0", u.Cursor().Col)
	}
}

func TestPageUpDown(t *testing.T) {
	u := New(sheet.New())
	lines(u, 80, 24) // lay out to learn the page size
	rows, _ := gridSize(80, 24)
	press(u, key(term.KPageDown))
	if got, want := u.Cursor().Row, rows-1; got != want {
		t.Errorf("page down: row %d, want %d", got, want)
	}
	press(u, key(term.KPageUp))
	if u.Cursor().Row != 0 {
		t.Errorf("page up: row %d, want 0", u.Cursor().Row)
	}
}

func TestScrollingKeepsCursorVisible(t *testing.T) {
	u := New(sheet.New())
	rows, _ := gridSize(80, 24)
	for i := 0; i < rows+4; i++ {
		press(u, key(term.KDown))
	}
	ls := lines(u, 80, 24) // lay out: scrolling happens as the screen is drawn
	top, _ := u.View()
	if want := u.Cursor().Row - rows + 1; top != want {
		t.Fatalf("top = %d, want %d", top, want)
	}
	if got, want := strings.TrimSpace(ls[1]), itoa(top+1); got != want {
		t.Errorf("first visible row label = %q, want %q", got, want)
	}
	if !strings.Contains(ls[0], sheet.ColName(0)) {
		t.Errorf("column header missing on the header line: %q", ls[0])
	}
}

func TestHorizontalScroll(t *testing.T) {
	u := New(sheet.New())
	_, cols := gridSize(80, 24)
	for i := 0; i < cols+3; i++ {
		press(u, key(term.KRight))
	}
	ls := lines(u, 80, 24) // lay out: scrolling happens as the screen is drawn
	_, left := u.View()
	if want := u.Cursor().Col - cols + 1; left != want {
		t.Fatalf("left = %d, want %d", left, want)
	}
	// The leftmost visible column is drawn in the header.
	if !strings.Contains(ls[0][:gutterW+colStep], sheet.ColName(left)) {
		t.Errorf("header %q does not start at %s", ls[0], sheet.ColName(left))
	}
}

func TestEscCancelsEdit(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "hello")
	press(u, key(term.KF2), runeKey('X'), key(term.KEsc))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "hello" {
		t.Errorf("A1 = %q, want the original", got)
	}
	if u.Mode() != ModeNormal {
		t.Errorf("still editing after esc")
	}
}

func TestBackspaceEditsAndDeleteClears(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "hello")
	press(u, key(term.KBackspace))
	if u.Mode() != ModeEdit || u.EditText() != "hell" {
		t.Fatalf("backspace: %q mode %v", u.EditText(), u.Mode())
	}
	press(u, key(term.KEnter))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "hell" {
		t.Errorf("A1 = %q, want %q", got, "hell")
	}
	press(u, key(term.KUp), key(term.KDelete))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "" {
		t.Errorf("delete left %q", got)
	}
}

func TestEditingCursorMovement(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "abc")
	press(u, key(term.KLeft), runeKey('X'))
	if u.EditText() != "abXc" {
		t.Errorf("edit = %q, want abXc", u.EditText())
	}
	press(u, key(term.KHome), runeKey('1'), key(term.KEnd), runeKey('2'))
	if u.EditText() != "1abXc2" {
		t.Errorf("edit = %q, want 1abXc2", u.EditText())
	}
	press(u, key(term.KDelete))
	if u.EditText() != "1abXc2" {
		t.Errorf("delete at end changed the text: %q", u.EditText())
	}
	press(u, key(term.KLeft), key(term.KDelete))
	if u.EditText() != "1abXc" {
		t.Errorf("delete before end = %q, want 1abXc", u.EditText())
	}
}

func TestLongTextSpillsAndEditWindow(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "abcdefghijklmnop")
	ls := lines(u, 80, 24)
	if got := ls[1][gutterW : gutterW+16]; got != "abcdefghijklmnop" {
		t.Errorf("spilled text = %q, want the whole value", got)
	}
	press(u, key(term.KF2), key(term.KEnd))
	ls = lines(u, 80, 24)
	if got := strings.TrimRight(cellText(ls, 0, 0), " "); got != "hijklmnop" {
		t.Errorf("edit window = %q, want the tail of the text", got)
	}
	if u.Mode() != ModeEdit {
		t.Fatalf("not editing")
	}
}

func TestStatusLine(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 2}, "=1+1")
	press(u, key(term.KRight), key(term.KDown), key(term.KDown))
	ls := lines(u, 80, 24)
	status := ls[22]
	if !strings.Contains(status, "B3") || !strings.Contains(status, "=1+1") {
		t.Errorf("status line = %q, want cell and contents", status)
	}
	if !strings.Contains(status, "READY") {
		t.Errorf("status line = %q, want the mode", status)
	}
	typeText(u, "abc")
	ls = lines(u, 80, 24)
	if !strings.Contains(ls[22], "B3 | abc") || !strings.Contains(ls[22], "EDIT") {
		t.Errorf("editing status line = %q", ls[22])
	}
}

func TestResize(t *testing.T) {
	u := New(sheet.New())
	for i := 0; i < 9; i++ {
		press(u, key(term.KDown))
	}
	press(u, key(term.KRight), key(term.KRight), key(term.KRight))
	lines(u, 80, 24)
	ls := lines(u, 30, 8)
	if len(ls) != 8 {
		t.Fatalf("got %d lines at height 8", len(ls))
	}
	if !strings.Contains(strings.Join(ls, "\n"), "D10") && !strings.Contains(strings.Join(ls, "\n"), " 10") {
		t.Errorf("resized screen lost the cursor row:\n%s", strings.Join(ls, "\n"))
	}
	// The cursor has to stay inside the screen after shrinking.
	c := screen.New(30, 8)
	u.Draw(c)
	vt := screen.NewVT(30, 8)
	vt.Feed(c.Frame())
	x, y, vis := vt.Cursor()
	if !vis || x < 0 || x >= 30 || y < 0 || y >= 8 {
		t.Errorf("cursor at (%d,%d) visible=%v outside 30x8", x, y, vis)
	}
}

func TestTinyTerminalDoesNotPanic(t *testing.T) {
	u := New(sheet.New())
	for _, size := range [][2]int{{1, 1}, {10, 2}, {12, 3}, {16, 4}, {20, 5}} {
		ls := lines(u, size[0], size[1])
		if len(ls) != size[1] {
			t.Errorf("size %v produced %d lines", size, len(ls))
		}
	}
	if !strings.Contains(strings.Join(lines(u, 30, 2), "\n"), "terminal too small") {
		t.Errorf("no warning on a tiny terminal")
	}
	if !strings.Contains(strings.Join(lines(u, 12, 2), "\n"), "too small") {
		t.Errorf("no short warning on a very narrow terminal")
	}
}

func TestNarrowScreenKeepsLayout(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, strings.Repeat("wide ", 20))
	for _, size := range [][2]int{{30, 8}, {22, 6}, {16, 5}, {14, 4}} {
		ls := lines(u, size[0], size[1])
		for _, line := range ls {
			if len([]rune(line)) > size[0] {
				t.Errorf("line wider than %d at %v: %q", size[0], size, line)
			}
		}
		if len(ls) != size[1] {
			t.Errorf("size %v produced %d lines", size, len(ls))
		}
		// The status line still names the cell, whatever the width.
		if !strings.Contains(strings.Join(ls, "\n"), "A1 |") {
			t.Errorf("status line lost the cell reference at %v:\n%s", size, strings.Join(ls, "\n"))
		}
	}
}

func TestCtrlQQuits(t *testing.T) {
	u := New(sheet.New())
	if !u.Handle(ctrl('q')) {
		t.Errorf("ctrl-q did not quit")
	}
	u = New(sheet.New())
	typeText(u, "x")
	if !u.Handle(ctrl('q')) {
		t.Errorf("ctrl-q did not quit while editing")
	}
}

func TestTabCommitsAndMovesRight(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "a")
	press(u, key(term.KTab))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "a" {
		t.Errorf("tab did not commit: %q", got)
	}
	if u.Cursor() != (sheet.Ref{Col: 1, Row: 0}) {
		t.Errorf("cursor = %v, want B1", u.Cursor())
	}
}

func TestGridGutterAndHeader(t *testing.T) {
	u := New(sheet.New())
	ls := lines(u, 80, 24)
	if got := ls[0][gutterW+1 : gutterW+2]; got != "A" {
		t.Errorf("header does not start with A: %q", ls[0])
	}
	if got := fmt.Sprintf("%4d", 1); !strings.HasPrefix(ls[1], got) {
		t.Errorf("row 1 label missing from %q", ls[1])
	}
	if got := strings.TrimSpace(ls[21]); got != "21" {
		t.Errorf("last grid row label = %q, want 21", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func TestTextSpillsIntoEmptyCells(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "Quarterly totals") // 16 cells wide
	ls := lines(u, 80, 24)
	want := "   1 " + "Quarterly totals"
	if got := strings.TrimRight(ls[1], " "); got != want {
		t.Errorf("row 1 = %q, want %q", got, want)
	}
}

func TestSpillStopsAtTheNextCell(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "Quarterly totals")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "x")
	ls := lines(u, 80, 24)
	// Ten characters of the heading, the gap, then the neighbour's x.
	want := "   1 " + "Quarterly " + " " + "x"
	if got := strings.TrimRight(ls[1], " "); got != want {
		t.Errorf("row 1 = %q, want %q", got, want)
	}
}

func TestSpillRunsToTheEdgeOfTheWindow(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, strings.Repeat("x", 60))
	ls := lines(u, 40, 10)
	_, cols := gridSize(40, 10)
	if want, got := gutterW+cols*colStep-gapW, len([]rune(ls[1])); got != want {
		t.Errorf("spill ends at column %d, want %d (the last visible column)", got, want)
	}
	if strings.Contains(ls[1], "#") {
		t.Errorf("a long text was turned into hashes: %q", ls[1])
	}
}

func TestNumberTooWideShowsHashes(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "123456789012345")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 1}, "123456789")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 2}, "1234567890")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "7") // a missing neighbour must not matter
	ls := lines(u, 80, 24)
	if got := cellText(ls, 0, 0); got != "##########" {
		t.Errorf("wide number = %q, want hashes", got)
	}
	if got := cellText(ls, 0, 1); got != " 123456789" {
		t.Errorf("nine-digit number = %q, want right-aligned", got)
	}
	if got := cellText(ls, 0, 2); got != "1234567890" {
		t.Errorf("ten-digit number = %q, want the full value", got)
	}
	if !strings.Contains(ls[22], "123456789012345") {
		t.Errorf("status line lost the wide number: %q", ls[22])
	}
}

func TestCtrlArrowsJumpToDataEdges(t *testing.T) {
	u := New(sheet.New())
	for _, ref := range []sheet.Ref{{Col: 0, Row: 0}, {Col: 1, Row: 0}, {Col: 0, Row: 2}, {Col: 1, Row: 2}} {
		u.Sheet().Set(ref, "x")
	}
	ctrlKey := func(k term.Kind) term.Event { return term.Event{Kind: k, Mod: term.ModCtrl} }
	press(u, ctrlKey(term.KRight))
	if u.Cursor() != (sheet.Ref{Col: 1, Row: 0}) {
		t.Fatalf("ctrl-right = %v, want B1", u.Cursor())
	}
	press(u, ctrlKey(term.KDown))
	if u.Cursor() != (sheet.Ref{Col: 1, Row: 2}) {
		t.Fatalf("ctrl-down = %v, want B3", u.Cursor())
	}
	press(u, ctrlKey(term.KLeft))
	if u.Cursor() != (sheet.Ref{Col: 0, Row: 2}) {
		t.Fatalf("ctrl-left = %v, want A3", u.Cursor())
	}
	press(u, ctrlKey(term.KUp))
	if u.Cursor() != (sheet.Ref{Col: 0, Row: 0}) {
		t.Fatalf("ctrl-up = %v, want A1", u.Cursor())
	}
	// Nothing further right: the cursor stays put.
	press(u, key(term.KRight), ctrlKey(term.KRight), ctrlKey(term.KRight))
	if u.Cursor() != (sheet.Ref{Col: 1, Row: 0}) {
		t.Errorf("ctrl-right past the data moved to %v, want to stay in B1", u.Cursor())
	}
}

func TestScrollsSidewaysToDoubleLetterColumns(t *testing.T) {
	u := New(sheet.New())
	for i := 0; i < 27; i++ { // A1 -> AB1
		press(u, key(term.KRight))
	}
	if got := u.Cursor().String(); got != "AB1" {
		t.Fatalf("cursor = %s, want AB1", got)
	}
	ls := lines(u, 80, 24)
	_, cols := gridSize(80, 24)
	_, left := u.View()
	if want := 27 - cols + 1; left != want {
		t.Errorf("left = %d, want %d", left, want)
	}
	header := ls[0]
	if !strings.Contains(header, "AA") || !strings.Contains(header, "AB") {
		t.Errorf("header %q does not reach AB", header)
	}
	if strings.Contains(header, " A ") || strings.HasPrefix(strings.TrimSpace(header), "A ") {
		t.Errorf("column A is still visible in %q", header)
	}
	// The row numbers are not part of the sideways scroll.
	for r := 0; r < 5; r++ {
		want := fmt.Sprintf("%4d", r+1)
		if got := ls[1+r][:gutterW-1]; got != want {
			t.Errorf("row %d label = %q, want %q", r+1, got, want)
		}
	}
	if !strings.HasPrefix(ls[1], "   1") {
		t.Errorf("row 1 starts with %q, want the row number", ls[1])
	}
	if !strings.HasPrefix(ls[0], strings.Repeat(" ", gutterW+1)+sheet.ColName(left)) {
		t.Errorf("header %q does not start with %s", ls[0], sheet.ColName(left))
	}
}

func TestSelectionCoversSpilledText(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "Quarterly totals")
	press(u, key(term.KRight)) // B1 is selected and empty
	c := screen.New(80, 24)
	u.Draw(c)
	x := gutterW + colStep // first cell of B1
	cell := c.CellAt(x, 1)
	if cell.A != screen.AttrReverse {
		t.Errorf("selected cell is not highlighted")
	}
	if cell.R == ' ' {
		t.Errorf("the highlight wiped out the text spilled into it")
	}
	// The highlight stops at the cell edge, so the rest of the spill stays plain.
	if got := c.CellAt(x+cellW, 1).A; got == screen.AttrReverse {
		t.Errorf("highlight runs past the cell edge")
	}
}

func TestEditingCellStopsASpill(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, strings.Repeat("x", 30))
	press(u, key(term.KRight), key(term.KF2)) // edit B1
	ls := lines(u, 80, 24)
	if got := cellText(ls, 0, 0); got != "xxxxxxxxxx" {
		t.Errorf("spill ran on while the next cell was being edited: %q", got)
	}
}

func canvasOf(u *UI, w, h int) *screen.Canvas {
	c := screen.New(w, h)
	u.Draw(c)
	return c
}

// cellTextAt reads a cell's text by columns, skipping the second half of wide
// runes, so wide characters line up with the grid.
func cellTextAt(c *screen.Canvas, col, row int) string {
	x := gutterW + col*colStep
	y := 1 + row
	var b strings.Builder
	for i := 0; i < cellW; i++ {
		cl := c.CellAt(x+i, y)
		if cl.Cont {
			continue
		}
		r := cl.R
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

// caret reports where the terminal cursor ends up after drawing.
func caret(t *testing.T, u *UI, w, h int) (x, y int, visible bool) {
	t.Helper()
	c := canvasOf(u, w, h)
	vt := screen.NewVT(w, h)
	vt.Feed(c.Frame())
	return vt.Cursor()
}

func TestCaretWalksInsideTheText(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "hello world") // caret at the end
	steps := []struct {
		ev   term.Event
		want string
	}{
		{key(term.KLeft), "hello world"},
		{key(term.KLeft), "hello world"},
		{key(term.KLeft), "hello world"},
		{key(term.KLeft), "hello world"},
		{key(term.KLeft), "hello world"},
		{runeKey('X'), "hello Xworld"}, // inserted before the w
		{key(term.KBackspace), "hello world"},
		{key(term.KDelete), "hello orld"}, // removes the w at the caret
		{key(term.KHome), "hello orld"},
		{runeKey('>'), ">hello orld"},
		{key(term.KEnd), ">hello orld"},
		{runeKey('<'), ">hello orld<"},
		{key(term.KLeft), ">hello orld<"},
		{key(term.KBackspace), ">hello orl<"}, // the d before the caret goes
	}
	for _, s := range steps {
		press(u, s.ev)
		if got := u.EditText(); got != s.want {
			t.Fatalf("after %v: edit = %q, want %q", s.ev, got, s.want)
		}
	}
}

func TestLongEntrySlidesUnderTheCaret(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "abcdefghijklmnop") // 16 runes in a 10-column cell
	ls := lines(u, 80, 24)
	if got := cellText(ls, 0, 0); got != "hijklmnop " {
		t.Errorf("while typing = %q, want the tail of the entry", got)
	}
	x, y, vis := caret(t, u, 80, 24)
	if !vis {
		t.Fatalf("caret hidden")
	}
	if want := gutterW + cellW - 1; x != want {
		t.Errorf("caret at column %d, want the last column of the cell (%d)", x, want)
	}
	if y != 1 {
		t.Errorf("caret on line %d, want 1", y)
	}

	// Walking left moves the caret inside the visible window; the window only
	// scrolls once the caret reaches its left edge.
	press(u, key(term.KLeft), key(term.KLeft), key(term.KLeft), key(term.KLeft))
	x, _, _ = caret(t, u, 80, 24)
	if want := gutterW + cellW - 5; x != want {
		t.Errorf("caret at column %d after walking left, want %d", x, want)
	}
	if got := cellText(lines(u, 80, 24), 0, 0); got != "hijklmnop " {
		t.Errorf("the window moved too early: %q", got)
	}
	for i := 0; i < 5; i++ { // past the left edge of the window
		press(u, key(term.KLeft))
	}
	x, _, _ = caret(t, u, 80, 24)
	if x != gutterW {
		t.Errorf("caret at column %d after walking to the window edge, want %d", x, gutterW)
	}
	press(u, key(term.KHome))
	x, _, _ = caret(t, u, 80, 24)
	if x != gutterW {
		t.Errorf("caret at column %d after home, want %d", x, gutterW)
	}
	if got := cellText(lines(u, 80, 24), 0, 0); got != "abcdefghij" {
		t.Errorf("at home the cell shows %q, want the head of the entry", got)
	}
}

func TestWideTextSlidesInsideTheCell(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "日本語日本語日本語") // 9 runes, 18 columns
	x, _, _ := caret(t, u, 80, 24)
	if x < gutterW || x >= gutterW+cellW {
		t.Errorf("caret at column %d, outside the cell %d..%d", x, gutterW, gutterW+cellW-1)
	}
	press(u, key(term.KHome))
	window := cellTextAt(canvasOf(u, 80, 24), 0, 0)
	if got, want := screen.StringWidth(window), cellW; got != want {
		t.Errorf("editing window is %d columns wide (%q), want %d", got, window, want)
	}
	if window != "日本語日本" {
		t.Errorf("editing window = %q, want the head of the entry", window)
	}
}

func TestEscPutsBackWhatWasThere(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "日本語 café 😀")
	before := strings.Join(lines(u, 80, 24), "\n")
	press(u, key(term.KF2), key(term.KEnd), key(term.KBackspace), key(term.KBackspace),
		runeKey('X'), key(term.KLeft), runeKey('Y'))
	if after := strings.Join(lines(u, 80, 24), "\n"); after == before {
		t.Fatalf("the edit did not change the screen")
	}
	press(u, key(term.KEsc))
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "日本語 café 😀" {
		t.Errorf("A1 = %q, want the original text", got)
	}
	if after := strings.Join(lines(u, 80, 24), "\n"); after != before {
		t.Errorf("screen after esc differs:\ngot:\n%s\nwant:\n%s", after, before)
	}
	if u.Mode() != ModeNormal || u.EditText() != "" {
		t.Errorf("still editing after esc")
	}

	// Escape in a cell that started empty leaves it empty.
	press(u, key(term.KRight))
	typeText(u, "scratch")
	press(u, key(term.KEsc))
	if got := u.Sheet().Get(sheet.Ref{Col: 1, Row: 0}); got != "" {
		t.Errorf("B1 = %q after cancelling an empty cell's edit", got)
	}
}

func TestWideCharactersKeepTheGridAligned(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "日本語")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "x")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 1}, "😀😀")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 1}, "y")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 2}, "café")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 2}, "z")
	c := canvasOf(u, 80, 24)

	if got := c.CellAt(5, 1); got.R != '日' || got.Cont {
		t.Errorf("A1 starts with %q", got.R)
	}
	if !c.CellAt(6, 1).Cont || c.CellAt(6, 1).R != 0 {
		t.Errorf("the second column of 日 is not marked as a continuation")
	}
	if c.CellAt(7, 1).R != '本' || c.CellAt(9, 1).R != '語' {
		t.Errorf("A1 is not laid out on two columns per rune")
	}
	if got := c.CellAt(16, 1).R; got != 'x' {
		t.Errorf("B1 starts at column 16 with %q, want x", got)
	}
	if c.CellAt(5, 2).R != '😀' || c.CellAt(8, 2).Cont != true {
		t.Errorf("emoji are not two columns wide")
	}
	if got := c.CellAt(7, 2).R; got != '😀' {
		t.Errorf("the second emoji is at column %q, want column 7", got)
	}
	if got := c.CellAt(16, 2).R; got != 'y' {
		t.Errorf("B2 starts at %q, want y", got)
	}
	if c.CellAt(5, 3).R != 'c' || c.CellAt(8, 3).R != 'é' || c.CellAt(16, 3).R != 'z' {
		t.Errorf("accented text is not one column per character")
	}

	// The same, as seen in the text dump: B's content still starts at column 16.
	for _, row := range []struct {
		line int
		col  string
	}{{1, "x"}, {2, "y"}, {3, "z"}} {
		ls := lines(u, 80, 24)
		line := ls[row.line]
		i := strings.Index(line, row.col)
		if i < 0 || screen.StringWidth(line[:i]) != 16 {
			t.Errorf("row %d: %q does not start at column 16 (line %q)", row.line, row.col, line)
		}
	}
}

func TestWideTextIsCutWithoutSplittingARune(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "aaaaaaaaa日") // 9 + 2 columns
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "x")
	ls := lines(u, 80, 24)
	line := ls[1]
	i := strings.Index(line, "x")
	if i < 0 || screen.StringWidth(line[:i]) != 16 {
		t.Fatalf("the neighbour moved: %q", line)
	}
	if strings.Contains(line, "日") {
		t.Errorf("a wide rune was split across the cell edge: %q", line)
	}
	if got, want := cellText(ls, 0, 0), "aaaaaaaaa"; got != want {
		t.Errorf("cell content = %q, want %q", got, want)
	}
}

func TestStatusLineWithWideCharacters(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "日本語のシート")
	ls := lines(u, 40, 10)
	status := ls[8]
	if !strings.HasPrefix(status, " A1 | 日本語のシート") {
		t.Errorf("status line = %q, want the cell and its text", status)
	}
	if !strings.HasSuffix(status, "READY") {
		t.Errorf("status line = %q, want the mode at the right edge", status)
	}
	if got := screen.StringWidth(status); got > 40 {
		t.Errorf("status line is %d columns wide, the screen is 40", got)
	}

	// Nothing wraps or overflows when the contents alone are wider than the row.
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, strings.Repeat("日", 30))
	ls = lines(u, 40, 10)
	status = ls[8]
	if got := screen.StringWidth(status); got > 40 {
		t.Errorf("truncated status line is %d columns wide", got)
	}
	if !strings.HasPrefix(status, " A1 | "+strings.Repeat("日", 13)) {
		t.Errorf("status line = %q, want 13 wide runes after the reference", status)
	}
	if !strings.HasSuffix(status, "READY") {
		t.Errorf("the mode fell off the status line: %q", status)
	}
	for y, line := range ls {
		if got := screen.StringWidth(line); got > 40 {
			t.Errorf("line %d is %d columns wide: %q", y, got, line)
		}
	}
}

func TestCaretStaysInsideForWideText(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "日本語😀café日本語😀")
	keys := []term.Event{
		key(term.KHome), key(term.KEnd), key(term.KLeft), key(term.KRight),
		runeKey('x'), key(term.KBackspace), key(term.KDelete),
	}
	for i := 0; i < 60; i++ {
		press(u, keys[i%len(keys)])
		x, y, vis := caret(t, u, 80, 24)
		if !vis || y != 1 || x < gutterW || x >= gutterW+cellW {
			t.Fatalf("step %d (%v): caret at (%d,%d) visible=%v", i, keys[i%len(keys)], x, y, vis)
		}
		last := canvasOf(u, 80, 24).CellAt(gutterW+cellW-1, 1)
		if screen.RuneWidth(last.R) == 2 && !last.Cont {
			t.Fatalf("step %d: a wide rune was split at the cell edge", i)
		}
	}
}

func TestCombiningMarksDoNotShiftColumns(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "e\u0301x") // e + combining acute, then x
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "y")
	ls := lines(u, 80, 24)
	i := strings.Index(ls[1], "y")
	if i < 0 || screen.StringWidth(ls[1][:i]) != 16 {
		t.Errorf("B1 moved because of a combining mark: %q", ls[1])
	}
	if got := screen.StringWidth(cellTextAt(canvasOf(u, 80, 24), 0, 0)); got > cellW {
		t.Errorf("the cell is %d columns wide", got)
	}
}

func TestNarrowScreenWithWideCharacters(t *testing.T) {
	u := New(sheet.New())
	for row := 0; row < 5; row++ {
		for col := 0; col < 4; col++ {
			u.Sheet().Set(sheet.Ref{Col: col, Row: row}, "日本語😀")
		}
	}
	for _, size := range [][2]int{{12, 6}, {16, 5}, {24, 8}, {34, 10}} {
		ls := lines(u, size[0], size[1])
		if len(ls) != size[1] {
			t.Errorf("size %v gave %d lines", size, len(ls))
		}
		for y, line := range ls {
			if got := screen.StringWidth(line); got > size[0] {
				t.Errorf("size %v line %d is %d columns wide: %q", size, y, got, line)
			}
		}
	}
}

func TestAccentCJKAndEmojiStayInTheirColumns(t *testing.T) {
	u := New(sheet.New())
	rows := []struct {
		a, b string
	}{
		{"é", "b1"},
		{"日本", "b2"},
		{"😀", "b3"},
		{"a😀b", "b4"},
		{"ｱｲｳ", "b5"}, // halfwidth katakana: one column each
	}
	for i, r := range rows {
		u.Sheet().Set(sheet.Ref{Col: 0, Row: i}, r.a)
		u.Sheet().Set(sheet.Ref{Col: 1, Row: i}, r.b)
	}
	c := canvasOf(u, 80, 24)
	for i, r := range rows {
		y := 1 + i
		if got := c.CellAt(16, y).R; got != rune(r.b[0]) {
			t.Errorf("row %d: B starts with %q, want %q", i+1, got, r.b)
		}
		// Every character of A sits in the columns its width says.
		col := 5
		for _, ch := range r.a {
			if got := c.CellAt(col, y); got.R != ch && !got.Cont {
				t.Errorf("row %d: column %d holds %q, want %q", i+1, col, got.R, ch)
			}
			col += screen.RuneWidth(ch)
		}
	}
	ls := lines(u, 80, 24)
	for i, r := range rows {
		line := ls[1+i]
		idx := strings.Index(line, r.b)
		if idx < 0 || screen.StringWidth(line[:idx]) != 16 {
			t.Errorf("row %d: %q does not start at column 16 (line %q)", i+1, r.b, line)
		}
	}
}

func TestEditingDoesNotLeaveTheStoredTextBehind(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "Total for Q4") // 12 columns, B1 empty
	press(u, key(term.KEnter), key(term.KEnd))
	c := canvasOf(u, 80, 24)
	for x := gutterW + cellW; x < gutterW+cellW+8; x++ {
		if cl := c.CellAt(x, 1); cl.R != ' ' {
			t.Errorf("column %d of row 1 holds %q, left over from the stored text", x, cl.R)
		}
	}
	if got := cellTextAt(c, 0, 0); got != "al for Q4" {
		t.Errorf("the editor shows %q, want the tail of the entry", got)
	}
	// Cancelling puts the cell back exactly as it was, spill and all.
	press(u, key(term.KEsc))
	c = canvasOf(u, 80, 24)
	var row strings.Builder
	for x := gutterW; x < gutterW+len("Total for Q4"); x++ {
		cl := c.CellAt(x, 1)
		if cl.Cont {
			continue
		}
		row.WriteRune(cl.R)
	}
	if got := row.String(); got != "Total for Q4" {
		t.Errorf("after esc the row holds %q, want the original text", got)
	}
}

func TestTypedFormulaShowsItsValue(t *testing.T) {
	u := New(sheet.New())
	typeText(u, "6")
	press(u, key(term.KEnter))
	typeText(u, "7")
	press(u, key(term.KEnter))
	typeText(u, "=A1*A2")
	press(u, key(term.KEnter))
	ls := lines(u, 80, 24)
	if got := cellText(ls, 0, 2); got != "        42" {
		t.Errorf("formula cell = %q, want the value, right aligned", got)
	}
	// The status line keeps the formula, so it can be edited again.
	press(u, key(term.KUp))
	ls = lines(u, 80, 24)
	if !strings.Contains(ls[22], "A3 | =A1*A2") {
		t.Errorf("status line = %q, want the formula", ls[22])
	}
}

func TestEditingAFormulaOpensItsText(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "=2+3")
	press(u, key(term.KEnter))
	if u.Mode() != ModeEdit || u.EditText() != "=2+3" {
		t.Fatalf("edit = %q, want the formula text", u.EditText())
	}
	ls := lines(u, 80, 24)
	if got := strings.TrimRight(cellText(ls, 0, 0), " "); got != "=2+3" {
		t.Errorf("editing cell = %q, want the formula being typed", got)
	}
	press(u, key(term.KEsc))
	ls = lines(u, 80, 24)
	if got := cellText(ls, 0, 0); got != "         5" {
		t.Errorf("after escape = %q, want the value back", got)
	}
}

func TestFormulaErrorsAndHashes(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "=1/0")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "=A1")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 1}, "=10^12")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 2}, "=A3")
	ls := lines(u, 80, 24)
	if got := strings.TrimRight(cellText(ls, 0, 0), " "); got != "#DIV/0!" {
		t.Errorf("error cell = %q", got)
	}
	if got := strings.TrimRight(cellText(ls, 1, 0), " "); got != "#DIV/0!" {
		t.Errorf("a reference to an error cell = %q", got)
	}
	if got := cellText(ls, 0, 1); got != "##########" {
		t.Errorf("a value too wide for the cell = %q, want hashes", got)
	}
	if got := strings.TrimRight(cellText(ls, 0, 2), " "); got != "#CIRC!" {
		t.Errorf("a self reference = %q", got)
	}
}

func TestTextResultSpillsButNumbersDoNot(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "=REPT(1,1)") // unknown: #NAME?
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 1}, `="long text result"`)
	ls := lines(u, 80, 24)
	if got := strings.TrimRight(cellText(ls, 0, 0), " "); got != "#NAME?" {
		t.Errorf("unknown function = %q", got)
	}
	if got := cellText(ls, 1, 0); got != "" {
		t.Errorf("the error spilled into B1: %q", got)
	}
	if got := ls[2][gutterW : gutterW+16]; got != "long text result" {
		t.Errorf("a text result did not spill: %q", got)
	}
}

func shift(k term.Kind) term.Event { return term.Event{Kind: k, Mod: term.ModShift} }

func TestShiftArrowsSelectARange(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "1")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "2")
	press(u, shift(term.KRight), shift(term.KDown))
	from, to, ok := u.Selection()
	if !ok || from != (sheet.Ref{Col: 0, Row: 0}) || to != (sheet.Ref{Col: 1, Row: 1}) {
		t.Fatalf("selection = %v..%v ok=%v, want A1..B2", from, to, ok)
	}
	ls := lines(u, 80, 24)
	if !strings.Contains(ls[22], "A1:B2 |") {
		t.Errorf("status line = %q, want the range", ls[22])
	}
	// The whole rectangle is highlighted, not just the cursor.
	c := canvasOf(u, 80, 24)
	for _, cell := range [][2]int{{0, 0}, {1, 0}, {1, 1}} {
		x := gutterW + cell[0]*colStep
		if got := c.CellAt(x, 1+cell[1]).A; got != screen.AttrReverse {
			t.Errorf("cell %v is not highlighted", cell)
		}
	}
	// A plain move drops it.
	press(u, term.Event{Kind: term.KLeft})
	if _, _, ok := u.Selection(); ok {
		t.Errorf("a plain move left the selection on")
	}
	if status := lines(u, 80, 24)[22]; strings.Contains(status, ":") {
		t.Errorf("status line still shows a range: %q", status)
	}
}

func TestCopyPasteMovesReferences(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "1")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 1}, "2")
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 2}, "3")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "=A1*10")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 1}, "=A2*10")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 2}, "=A3*10")
	// Select B1:B3 and copy it.
	press(u, key(term.KRight))
	press(u, shift(term.KDown), shift(term.KDown))
	press(u, ctrl('c'))
	if got := u.Note(); got != "COPIED B1:B3" {
		t.Errorf("note = %q", got)
	}
	// Paste at C1: the formulas move one column right.
	press(u, key(term.KHome), key(term.KUp), key(term.KUp), key(term.KRight), key(term.KRight))
	press(u, ctrl('v'))
	if got := u.Sheet().Get(sheet.Ref{Col: 2, Row: 0}); got != "=B1*10" {
		t.Errorf("C1 = %q, want =B1*10", got)
	}
	if got := u.Sheet().Get(sheet.Ref{Col: 2, Row: 2}); got != "=B3*10" {
		t.Errorf("C3 = %q, want =B3*10", got)
	}
	if got := u.Note(); !strings.HasPrefix(got, "PASTED C1:C3 AT C1") {
		t.Errorf("note = %q", got)
	}
	// The pasted block is selected.
	if _, to, ok := u.Selection(); !ok || to != (sheet.Ref{Col: 2, Row: 2}) {
		t.Errorf("pasted block is not selected")
	}
}

func TestPasteWithNothingCopied(t *testing.T) {
	u := New(sheet.New())
	press(u, ctrl('v'))
	if got := u.Note(); got != "NOTHING COPIED" {
		t.Errorf("note = %q, want NOTHING COPIED", got)
	}
	if !strings.Contains(lines(u, 80, 24)[23], "NOTHING COPIED") {
		t.Errorf("the note is not on the hint line")
	}
}

func TestFillDownFromTheSelection(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "Item")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "10")
	u.Sheet().Set(sheet.Ref{Col: 2, Row: 0}, "=B1*2")
	for r := 1; r < 3; r++ {
		u.Sheet().Set(sheet.Ref{Col: 0, Row: r}, "x")
		u.Sheet().Set(sheet.Ref{Col: 1, Row: r}, fmt.Sprint(10*(r+1)))
	}
	// C1:C3, filled down from the top row: column B is not in the selection,
	// so its numbers are left alone.
	press(u, key(term.KRight), key(term.KRight))
	press(u, shift(term.KDown), shift(term.KDown))
	press(u, ctrl('d'))
	if got := u.Sheet().Get(sheet.Ref{Col: 1, Row: 2}); got != "30" {
		t.Errorf("B3 = %q, the fill should not have touched it", got)
	}
	if got := u.Sheet().Get(sheet.Ref{Col: 2, Row: 1}); got != "=B2*2" {
		t.Errorf("C2 = %q, want =B2*2", got)
	}
	if got := u.Sheet().Get(sheet.Ref{Col: 2, Row: 2}); got != "=B3*2" {
		t.Errorf("C3 = %q, want =B3*2", got)
	}
	if got := u.Note(); got != "FILLED 2 CELLS DOWN" {
		t.Errorf("note = %q", got)
	}
	if got := strings.TrimSpace(shownCell(u, 2, 2)); got != "60" {
		t.Errorf("C3 shows %q, want 60", got)
	}
}

func TestFillDownFromASingleCellUsesTheRowAbove(t *testing.T) {
	u := New(sheet.New())
	u.Sheet().Set(sheet.Ref{Col: 0, Row: 0}, "5")
	u.Sheet().Set(sheet.Ref{Col: 1, Row: 0}, "=A1+1")
	press(u, key(term.KRight), key(term.KDown)) // B2, empty
	press(u, ctrl('d'))
	if got := u.Sheet().Get(sheet.Ref{Col: 1, Row: 1}); got != "=A2+1" {
		t.Errorf("B2 = %q, want =A2+1", got)
	}
	// Nothing above A1 to fill from.
	press(u, key(term.KHome), key(term.KUp), key(term.KUp))
	press(u, ctrl('d'))
	if got := u.Note(); got != "NOTHING ABOVE TO FILL FROM" {
		t.Errorf("note = %q", got)
	}
}

func TestEscAndTypingDropTheSelection(t *testing.T) {
	u := New(sheet.New())
	press(u, shift(term.KRight), shift(term.KDown))
	if _, _, ok := u.Selection(); !ok {
		t.Fatalf("no selection to start with")
	}
	press(u, key(term.KEsc))
	if _, _, ok := u.Selection(); ok {
		t.Errorf("escape did not drop the selection")
	}
	press(u, shift(term.KRight))
	typeText(u, "x")
	if _, _, ok := u.Selection(); ok {
		t.Errorf("typing did not drop the selection")
	}
}

func shownCell(u *UI, col, row int) string {
	ls := lines(u, 80, 24)
	return strings.TrimRight(cellText(ls, col, row), " ")
}
