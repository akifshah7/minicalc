// Package term talks to the terminal: it decodes keys from escape sequences
// and puts the file descriptor into raw mode with a known window size.
package term

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// Kind is what a key press means to the editor.
type Kind int

const (
	KNone Kind = iota
	KRune
	KEnter
	KTab
	KBackspace
	KDelete
	KEsc
	KUp
	KDown
	KLeft
	KRight
	KHome
	KEnd
	KPageUp
	KPageDown
	KF2
	KCtrl // Ctrl+letter; Rune holds the lowercase letter
)

// Mod is a modifier held with a key.
type Mod uint8

const (
	ModNone  Mod = 0
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

// Event is one decoded key press.
type Event struct {
	Kind Kind
	Rune rune
	Mod  Mod
}

// String renders an event for logs, scripts and test failures.
func (e Event) String() string {
	if e.Kind == KNone {
		return "none"
	}
	prefix := ""
	if e.Mod&ModCtrl != 0 {
		prefix += "ctrl-"
	}
	if e.Mod&ModAlt != 0 {
		prefix += "alt-"
	}
	if e.Mod&ModShift != 0 {
		prefix += "shift-"
	}
	if e.Kind == KCtrl {
		return "ctrl-" + string(e.Rune)
	}
	if e.Kind == KRune {
		return prefix + "rune " + strconv.Quote(string(e.Rune))
	}
	names := map[Kind]string{
		KEnter: "enter", KTab: "tab", KBackspace: "backspace", KDelete: "delete",
		KEsc: "esc", KUp: "up", KDown: "down", KLeft: "left", KRight: "right",
		KHome: "home", KEnd: "end", KPageUp: "pgup", KPageDown: "pgdn", KF2: "f2",
	}
	if n, ok := names[e.Kind]; ok {
		return prefix + n
	}
	return prefix + "unknown"
}

// escTimeout is how long an ESC byte waits for the rest of a sequence before
// it counts as the Escape key on its own.
const escTimeout = 40 * time.Millisecond

// Decoder turns terminal input bytes into Events.
type Decoder struct {
	r        *bufio.Reader
	deadline interface{ SetReadDeadline(time.Time) error }
}

// NewDecoder reads key events from r. If r can time out (a terminal or a
// pipe), a lone Escape key is recognised after a short wait.
func NewDecoder(r io.Reader) *Decoder {
	d := &Decoder{r: bufio.NewReader(r)}
	if dl, ok := r.(interface{ SetReadDeadline(time.Time) error }); ok {
		d.deadline = dl
	}
	return d
}

// Next returns the next key event, skipping sequences it does not use.
func (d *Decoder) Next() (Event, error) {
	for {
		ev, err := d.next()
		if err != nil {
			return Event{}, err
		}
		if ev.Kind != KNone {
			return ev, nil
		}
	}
}

func (d *Decoder) next() (Event, error) {
	b, err := d.r.ReadByte()
	if err != nil {
		return Event{}, err
	}
	switch {
	case b == 0x1b:
		return d.escape()
	case b == '\r' || b == '\n':
		return Event{Kind: KEnter}, nil
	case b == '\t':
		return Event{Kind: KTab}, nil
	case b == 0x7f || b == 0x08:
		return Event{Kind: KBackspace}, nil
	case b < 0x20:
		return Event{Kind: KCtrl, Rune: rune('a' + b - 1)}, nil
	case b < 0x80:
		return Event{Kind: KRune, Rune: rune(b)}, nil
	}
	// Multibyte UTF-8: put the first byte back and let bufio finish the rune.
	if err := d.r.UnreadByte(); err != nil {
		return Event{}, err
	}
	r, _, err := d.r.ReadRune()
	if err != nil {
		return Event{}, err
	}
	return Event{Kind: KRune, Rune: r}, nil
}

// more reports whether another byte is already (or soon) available, so that a
// single ESC is not mistaken for the start of a sequence.
func (d *Decoder) more() bool {
	if d.r.Buffered() > 0 {
		return true
	}
	if d.deadline == nil {
		return false
	}
	if err := d.deadline.SetReadDeadline(time.Now().Add(escTimeout)); err != nil {
		return false
	}
	_, err := d.r.Peek(1)
	d.deadline.SetReadDeadline(time.Time{})
	return err == nil
}

func (d *Decoder) escape() (Event, error) {
	if !d.more() {
		return Event{Kind: KEsc}, nil
	}
	b, err := d.r.ReadByte()
	if err != nil {
		return Event{Kind: KEsc}, nil
	}
	switch b {
	case '[':
		return d.csi()
	case 'O':
		return d.ss3()
	case ']':
		d.skipOSC()
		return Event{Kind: KNone}, nil
	}
	// ESC followed by something else (Alt+key): report Escape, leave the byte.
	_ = d.r.UnreadByte()
	return Event{Kind: KEsc}, nil
}

func (d *Decoder) skipOSC() {
	for {
		b, err := d.r.ReadByte()
		if err != nil {
			return
		}
		if b == 0x07 {
			return
		}
		if b == 0x1b {
			if n, err := d.r.ReadByte(); err == nil && (n == '\\' || n == 0x07) {
				return
			}
		}
	}
}

func (d *Decoder) csi() (Event, error) {
	var params []byte
	for {
		b, err := d.r.ReadByte()
		if err != nil {
			return Event{Kind: KEsc}, nil
		}
		if b >= 0x40 && b <= 0x7e {
			return csiEvent(string(params), b), nil
		}
		params = append(params, b)
		if len(params) > 32 {
			return Event{Kind: KNone}, nil
		}
	}
}

func csiEvent(params string, final byte) Event {
	ev := Event{Mod: csiModifier(params)}
	switch final {
	case 'A':
		ev.Kind = KUp
	case 'B':
		ev.Kind = KDown
	case 'C':
		ev.Kind = KRight
	case 'D':
		ev.Kind = KLeft
	case 'H':
		ev.Kind = KHome
	case 'F':
		ev.Kind = KEnd
	case '~':
		switch firstNumber(params) {
		case 1, 7:
			ev.Kind = KHome
		case 4, 8:
			ev.Kind = KEnd
		case 5:
			ev.Kind = KPageUp
		case 6:
			ev.Kind = KPageDown
		case 3:
			ev.Kind = KDelete
		case 12:
			ev.Kind = KF2
		}
	}
	if ev.Kind == KNone {
		return Event{Kind: KNone}
	}
	return ev
}

// csiModifier reads the xterm modifier parameter ("1;5C" is Ctrl+Right).
func csiModifier(params string) Mod {
	parts := strings.Split(params, ";")
	if len(parts) < 2 {
		return ModNone
	}
	n, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil || n <= 1 {
		return ModNone
	}
	m := ModNone
	if (n-1)&1 != 0 {
		m |= ModShift
	}
	if (n-1)&2 != 0 {
		m |= ModAlt
	}
	if (n-1)&4 != 0 {
		m |= ModCtrl
	}
	return m
}

func (d *Decoder) ss3() (Event, error) {
	b, err := d.r.ReadByte()
	if err != nil {
		return Event{Kind: KEsc}, nil
	}
	switch b {
	case 'A':
		return Event{Kind: KUp}, nil
	case 'B':
		return Event{Kind: KDown}, nil
	case 'C':
		return Event{Kind: KRight}, nil
	case 'D':
		return Event{Kind: KLeft}, nil
	case 'H':
		return Event{Kind: KHome}, nil
	case 'F':
		return Event{Kind: KEnd}, nil
	case 'Q':
		return Event{Kind: KF2}, nil
	}
	return Event{Kind: KNone}, nil
}

func firstNumber(params string) int {
	digits := make([]rune, 0, 4)
	for _, r := range params {
		if r >= '0' && r <= '9' {
			digits = append(digits, r)
			continue
		}
		break
	}
	if len(digits) == 0 {
		return -1
	}
	n, err := strconv.Atoi(string(digits))
	if err != nil {
		return -1
	}
	return n
}
