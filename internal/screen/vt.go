package screen

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// VT rebuilds a text grid from the escape sequences a terminal would receive.
// It understands the subset this program (and ordinary terminals) use:
// cursor movement, erase, SGR, cursor visibility, alternate screen, and UTF-8.
type VT struct {
	W, H       int
	cells      []Cell
	x, y       int
	curVisible bool

	state  int
	params []byte
	buf    []byte // bytes not consumed yet (a partial escape or UTF-8 rune)
}

const (
	stGround = iota
	stEsc
	stCSI
	stOSC
	stSkipOne
)

// NewVT returns a virtual terminal of w by h cells.
func NewVT(w, h int) *VT {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	v := &VT{W: w, H: h, cells: make([]Cell, w*h)}
	v.clearAll()
	return v
}

func (v *VT) clearAll() {
	for i := range v.cells {
		v.cells[i] = Cell{R: ' '}
	}
}

// Resize changes the size of the virtual screen, keeping the cells that still
// fit, the way a terminal keeps what it can when its window shrinks.
func (v *VT) Resize(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w == v.W && h == v.H {
		return
	}
	cells := make([]Cell, w*h)
	for i := range cells {
		cells[i] = Cell{R: ' '}
	}
	for y := 0; y < h && y < v.H; y++ {
		for x := 0; x < w && x < v.W; x++ {
			cells[y*w+x] = v.cells[y*v.W+x]
		}
	}
	v.W, v.H, v.cells = w, h, cells
	if v.x >= w {
		v.x = w - 1
	}
	if v.y >= h {
		v.y = h - 1
	}
}

// Feed consumes output as a terminal would.
func (v *VT) Feed(p []byte) {
	v.buf = append(v.buf, p...)
	v.process()
}

func (v *VT) process() {
	i := 0
	for i < len(v.buf) {
		p := v.buf[i:]
		switch v.state {
		case stGround:
			b := p[0]
			switch {
			case b == 0x1b:
				v.state = stEsc
				i++
			case b < 0x20 || b == 0x7f:
				v.control(b)
				i++
			default:
				r, size := utf8.DecodeRune(p)
				if r == utf8.RuneError && size <= 1 {
					if !utf8.FullRune(p) {
						v.keep(i)
						return // wait for the rest of the rune
					}
					i++ // invalid byte: drop it
					continue
				}
				v.put(r)
				i += size
			}
		case stEsc:
			b := p[0]
			i++
			switch b {
			case '[':
				v.params = v.params[:0]
				v.state = stCSI
			case ']':
				v.state = stOSC
			case '(', ')', '#', '*':
				v.state = stSkipOne
			default:
				v.state = stGround
			}
		case stSkipOne:
			i++
			v.state = stGround
		case stCSI:
			b := p[0]
			i++
			if b >= 0x40 && b <= 0x7e {
				v.csi(b)
				v.state = stGround
			} else {
				v.params = append(v.params, b)
				if len(v.params) > 64 {
					v.params = v.params[:0]
					v.state = stGround
				}
			}
		case stOSC:
			for i < len(v.buf) {
				if v.buf[i] == 0x07 {
					i++
					v.state = stGround
					break
				}
				if v.buf[i] == 0x1b && i+1 < len(v.buf) && v.buf[i+1] == '\\' {
					i += 2
					v.state = stGround
					break
				}
				i++
			}
		}
	}
	v.keep(i)
}

// keep drops the bytes already handled and remembers the rest.
func (v *VT) keep(i int) {
	if i == 0 {
		return
	}
	copy(v.buf, v.buf[i:])
	v.buf = v.buf[:len(v.buf)-i]
}

func (v *VT) control(b byte) {
	switch b {
	case '\r':
		v.x = 0
	case '\n':
		v.y++
		if v.y >= v.H {
			v.y = v.H - 1
		}
	case '\b':
		if v.x > 0 {
			v.x--
		}
	case '\t':
		v.x = (v.x/8 + 1) * 8
		if v.x >= v.W {
			v.x = v.W - 1
		}
	}
}

// put writes one rune. The cursor stops at the last column (a pending wrap)
// until the next rune arrives, which is how real terminals behave; a CR+LF
// then moves to the start of the next line exactly once.
func (v *VT) put(r rune) {
	if r < 0x20 || r == 0x7f {
		r = ' '
	}
	if v.x >= v.W {
		v.x = 0
		v.y++
		if v.y >= v.H {
			v.y = v.H - 1
		}
	}
	w := RuneWidth(r)
	if w == 0 {
		return
	}
	if v.x+w > v.W { // a wide rune does not fit: wrap it to the next line
		v.x = 0
		v.y++
		if v.y >= v.H {
			v.y = v.H - 1
		}
	}
	if v.y >= 0 && v.y < v.H && v.x >= 0 && v.x < v.W {
		v.cells[v.y*v.W+v.x] = Cell{R: r}
		if w == 2 && v.x+1 < v.W {
			v.cells[v.y*v.W+v.x+1] = Cell{R: 0, Cont: true}
		}
	}
	v.x += w
}

// intParam returns parameter n of the last CSI sequence, or def when it is
// missing (the default differs per command: 1 for movement, 0 for erase).
func (v *VT) intParam(n, def int) int {
	s := string(v.params)
	if len(s) == 0 || s[0] == '?' || s[0] == '>' {
		return def
	}
	parts := strings.Split(s, ";")
	if n >= len(parts) || parts[n] == "" {
		return def
	}
	x, err := strconv.Atoi(parts[n])
	if err != nil {
		return def
	}
	return x
}

func (v *VT) csi(final byte) {
	p := string(v.params)
	switch final {
	case 'H', 'f':
		v.y = clamp(v.intParam(0, 1)-1, 0, v.H-1)
		v.x = clamp(v.intParam(1, 1)-1, 0, v.W-1)
	case 'A':
		v.y = clamp(v.y-v.intParam(0, 1), 0, v.H-1)
	case 'B':
		v.y = clamp(v.y+v.intParam(0, 1), 0, v.H-1)
	case 'C':
		v.x = clamp(v.x+v.intParam(0, 1), 0, v.W-1)
	case 'D':
		v.x = clamp(v.x-v.intParam(0, 1), 0, v.W-1)
	case 'G':
		v.x = clamp(v.intParam(0, 1)-1, 0, v.W-1)
	case 'd':
		v.y = clamp(v.intParam(0, 1)-1, 0, v.H-1)
	case 'J':
		switch v.intParam(0, 0) {
		case 1: // cursor to start
			for y := 0; y <= v.y && y < v.H; y++ {
				for x := 0; x < v.W; x++ {
					if y < v.y || x <= v.x {
						v.cells[y*v.W+x] = Cell{R: ' '}
					}
				}
			}
		case 2, 3: // whole screen
			v.clearAll()
			v.x, v.y = 0, 0
		default: // cursor to end
			for x := v.x; x < v.W; x++ {
				v.cells[v.y*v.W+x] = Cell{R: ' '}
			}
			for y := v.y + 1; y < v.H; y++ {
				for x := 0; x < v.W; x++ {
					v.cells[y*v.W+x] = Cell{R: ' '}
				}
			}
		}
	case 'K':
		switch v.intParam(0, 0) {
		case 1:
			for x := 0; x <= v.x && x < v.W; x++ {
				v.cells[v.y*v.W+x] = Cell{R: ' '}
			}
		case 2:
			for x := 0; x < v.W; x++ {
				v.cells[v.y*v.W+x] = Cell{R: ' '}
			}
		default:
			for x := v.x; x < v.W; x++ {
				v.cells[v.y*v.W+x] = Cell{R: ' '}
			}
		}
	case 'h', 'l':
		on := final == 'h'
		for _, part := range strings.Split(strings.TrimPrefix(p, "?"), ";") {
			switch part {
			case "25":
				v.curVisible = on
			case "1049":
				if on {
					v.clearAll()
					v.x, v.y = 0, 0
				}
			}
		}
	}
}

// Cursor reports the virtual cursor and whether it is visible.
func (v *VT) Cursor() (x, y int, visible bool) {
	return v.x, v.y, v.curVisible
}

// Line returns one screen row as text, without trailing blanks.
func (v *VT) Line(y int) string {
	if y < 0 || y >= v.H {
		return ""
	}
	var b strings.Builder
	for x := 0; x < v.W; x++ {
		cl := v.cells[y*v.W+x]
		if cl.Cont {
			continue // the wide rune to the left already covers this column
		}
		r := cl.R
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

// Text returns the whole screen as text.
func (v *VT) Text() string {
	lines := make([]string, v.H)
	for y := 0; y < v.H; y++ {
		lines[y] = v.Line(y)
	}
	return strings.Join(lines, "\n") + "\n"
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
