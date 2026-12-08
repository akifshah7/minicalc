package screen

import (
	"strings"
	"testing"
)

func TestCanvasPutAndClip(t *testing.T) {
	c := New(5, 2)
	c.Put(0, 0, "hello world", AttrNone)
	if got := c.Line(0); got != "hello" {
		t.Errorf("Line(0) = %q, want %q", got, "hello")
	}
	c.Put(-2, 1, "abc", AttrNone)
	if got := c.Line(1); got != "c" {
		t.Errorf("clipped put = %q, want %q", got, "c")
	}
	c.Put(0, 5, "off screen", AttrNone) // must not panic
	if c.CellAt(99, 99).R != ' ' {
		t.Errorf("out of range cell is not blank")
	}
}

func TestCanvasFill(t *testing.T) {
	c := New(6, 1)
	c.Put(0, 0, "abc", AttrNone)
	c.Fill(1, 0, 2, AttrReverse)
	if got := c.Line(0); got != "a" {
		t.Errorf("Line(0) = %q, want %q", got, "a")
	}
	if c.CellAt(1, 0).A != AttrReverse || c.CellAt(2, 0).A != AttrReverse {
		t.Errorf("Fill did not set the attribute")
	}
}

func TestFrameRoundTrip(t *testing.T) {
	c := New(12, 3)
	c.Put(0, 0, "hello", AttrReverse)
	c.Put(3, 1, "42", AttrBold)
	c.Put(11, 2, "x", AttrNone)
	vt := NewVT(12, 3)
	vt.Feed(c.Frame())
	if got, want := vt.Text(), c.Text(); got != want {
		t.Errorf("round trip mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestFrameCursor(t *testing.T) {
	c := New(10, 4)
	c.SetCursor(2, 1)
	vt := NewVT(10, 4)
	vt.Feed(c.Frame())
	x, y, vis := vt.Cursor()
	if !vis || x != 2 || y != 1 {
		t.Errorf("cursor = (%d,%d,%v), want (2,1,true)", x, y, vis)
	}
	c.HideCursor()
	vt = NewVT(10, 4)
	vt.Feed(c.Frame())
	if _, _, vis := vt.Cursor(); vis {
		t.Errorf("cursor still visible after HideCursor")
	}
}

func TestVTControls(t *testing.T) {
	vt := NewVT(10, 3)
	vt.Feed([]byte("hello\r\nworld"))
	if got := vt.Line(0); got != "hello" {
		t.Errorf("line 0 = %q", got)
	}
	if got := vt.Line(1); got != "world" {
		t.Errorf("line 1 = %q", got)
	}
	vt.Feed([]byte("\x1b[2J\x1b[H"))
	if got := vt.Text(); got != "\n\n\n" {
		t.Errorf("erase did not clear: %q", got)
	}
	vt.Feed([]byte("\x1b[1;1Habc\x1b[Kdef\x1b[0m"))
	if got := vt.Line(0); got != "abcdef" {
		t.Errorf("erase-to-end removed too much: %q", got)
	}
	vt.Feed([]byte("\x1b[1;1Habc\x1b[1K"))
	if got := vt.Line(0); got != "    ef" {
		t.Errorf("erase-to-start = %q, want %q", got, "    ef")
	}
}

func TestVTUTF8(t *testing.T) {
	vt := NewVT(5, 1)
	frame := []byte("héllo")
	for _, b := range frame { // one byte at a time, as a slow terminal would
		vt.Feed([]byte{b})
	}
	if got := vt.Line(0); got != "héllo" {
		t.Errorf("UTF-8 line = %q", got)
	}
}

func TestFrameHasAlternateScreenAndClear(t *testing.T) {
	c := New(4, 2)
	frame := string(c.Frame())
	if !strings.HasPrefix(frame, "\x1b[H") {
		t.Errorf("frame does not start at home: %q", frame[:min(8, len(frame))])
	}
	if !strings.Contains(frame, "\x1b[K") {
		t.Errorf("frame does not clear the rest of each line")
	}
	if !strings.Contains(AltScreenOn, "\x1b[?1049h") {
		t.Errorf("alternate screen sequence changed")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestCanvasWideRunes(t *testing.T) {
	c := New(8, 1)
	c.Put(0, 0, "日本", AttrNone)
	if got := c.CellAt(0, 0); got.R != '日' || got.Cont {
		t.Errorf("cell 0 = %+v, want the first wide rune", got)
	}
	if !c.CellAt(1, 0).Cont {
		t.Errorf("cell 1 is not marked as the second half of 日")
	}
	if got := c.CellAt(2, 0); got.R != '本' || got.Cont {
		t.Errorf("cell 2 = %+v, want 本", got)
	}
	if got := c.Line(0); got != "日本" {
		t.Errorf("Line(0) = %q, want the two runes", got)
	}
	if got := StringWidth(c.Line(0)); got != 4 {
		t.Errorf("Line(0) is %d columns, want 4", got)
	}
}

func TestCanvasWideRuneAtTheEdge(t *testing.T) {
	c := New(3, 1)
	c.Put(2, 0, "日", AttrNone) // only one column left
	if got := c.Line(0); got != "" {
		t.Errorf("a wide rune was split at the edge: %q", got)
	}
	c = New(3, 1)
	c.Put(1, 0, "日", AttrNone)
	if got, want := c.Line(0), " 日"; got != want {
		t.Errorf("Line(0) = %q, want %q", got, want)
	}
}

func TestCanvasOverwritingHalfAWideRune(t *testing.T) {
	c := New(6, 1)
	c.Put(0, 0, "日本", AttrNone)
	c.Fill(1, 0, 1, AttrNone) // paint over the second half of 日
	if got, want := c.Line(0), "  本"; got != want {
		t.Errorf("after filling over half a rune: %q, want %q", got, want)
	}
	c.Put(0, 0, "a", AttrNone)
	if got, want := c.Line(0), "a 本"; got != want {
		t.Errorf("after overwriting the first rune: %q, want %q", got, want)
	}
}

func TestFrameRoundTripWithWideRunes(t *testing.T) {
	c := New(20, 3)
	c.Put(0, 0, "日本語 café", AttrNone)
	c.Put(1, 1, "😀 ok", AttrReverse)
	c.Put(10, 2, "ab日", AttrNone)
	vt := NewVT(20, 3)
	vt.Feed(c.Frame())
	if got, want := vt.Text(), c.Text(); got != want {
		t.Errorf("round trip mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
	if got, want := StringWidth(vt.Line(0)), StringWidth("日本語 café"); got != want {
		t.Errorf("line 0 is %d columns, want %d", got, want)
	}
	for y := 0; y < 3; y++ {
		if got, want := StringWidth(vt.Line(y)), StringWidth(c.Line(y)); got != want {
			t.Errorf("line %d is %d columns, canvas has %d", y, got, want)
		}
	}
}

func TestVTCursorAfterWideRune(t *testing.T) {
	vt := NewVT(10, 1)
	vt.Feed([]byte("日"))
	if x, _, _ := vt.Cursor(); x != 2 {
		t.Errorf("cursor after a wide rune is at %d, want 2", x)
	}
}

func TestVTResize(t *testing.T) {
	vt := NewVT(10, 3)
	vt.Feed([]byte("\x1b[Habcdefghij\r\nklmno\x1b[5;5H"))
	vt.Resize(5, 2)
	if got, want := vt.Line(0), "abcde"; got != want {
		t.Errorf("after shrinking, line 0 = %q, want %q", got, want)
	}
	if got, want := vt.Line(1), "klmno"; got != want {
		t.Errorf("after shrinking, line 1 = %q, want %q", got, want)
	}
	if x, y, _ := vt.Cursor(); x != 4 || y != 1 {
		t.Errorf("cursor at (%d,%d) after shrinking, want (4,1)", x, y)
	}
	vt.Resize(8, 3)
	if got := vt.Line(2); got != "" {
		t.Errorf("the new row is not blank: %q", got)
	}
	if got, want := vt.Line(0), "abcde"; got != want {
		t.Errorf("resizing lost the kept cells: %q", got)
	}
}
