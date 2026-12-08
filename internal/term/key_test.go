package term

import (
	"bytes"
	"io"
	"testing"
)

func decodeAll(t *testing.T, input string) []Event {
	t.Helper()
	d := NewDecoder(bytes.NewBufferString(input))
	var evs []Event
	for {
		ev, err := d.Next()
		if err == io.EOF {
			return evs
		}
		if err != nil {
			t.Fatalf("decoding %q: %v", input, err)
		}
		evs = append(evs, ev)
	}
}

func TestDecodeSingleEvents(t *testing.T) {
	cases := []struct {
		in   string
		want Event
	}{
		{"a", Event{Kind: KRune, Rune: 'a'}},
		{" ", Event{Kind: KRune, Rune: ' '}},
		{"\r", Event{Kind: KEnter}},
		{"\n", Event{Kind: KEnter}},
		{"\t", Event{Kind: KTab}},
		{"\x7f", Event{Kind: KBackspace}},
		{"\x08", Event{Kind: KBackspace}},
		{"\x11", Event{Kind: KCtrl, Rune: 'q'}},
		{"\x1b", Event{Kind: KEsc}},
		{"\x1b[A", Event{Kind: KUp}},
		{"\x1b[B", Event{Kind: KDown}},
		{"\x1b[C", Event{Kind: KRight}},
		{"\x1b[D", Event{Kind: KLeft}},
		{"\x1bOA", Event{Kind: KUp}},
		{"\x1bOD", Event{Kind: KLeft}},
		{"\x1b[1;5C", Event{Kind: KRight, Mod: ModCtrl}},
		{"\x1b[H", Event{Kind: KHome}},
		{"\x1b[F", Event{Kind: KEnd}},
		{"\x1b[1~", Event{Kind: KHome}},
		{"\x1b[4~", Event{Kind: KEnd}},
		{"\x1b[5~", Event{Kind: KPageUp}},
		{"\x1b[6~", Event{Kind: KPageDown}},
		{"\x1b[3~", Event{Kind: KDelete}},
		{"\x1b[12~", Event{Kind: KF2}},
		{"\x1bOQ", Event{Kind: KF2}},
		{"é", Event{Kind: KRune, Rune: 'é'}},
		{"€", Event{Kind: KRune, Rune: '€'}},
	}
	for _, c := range cases {
		got := decodeAll(t, c.in)
		if len(got) != 1 {
			t.Errorf("decode %q: got %d events %v, want 1", c.in, len(got), got)
			continue
		}
		if got[0] != c.want {
			t.Errorf("decode %q = %v (%v), want %v (%v)", c.in, got[0], got[0].String(), c.want, c.want.String())
		}
	}
}

func TestDecodeSequence(t *testing.T) {
	got := decodeAll(t, "a\x1b[Bb\x11")
	want := []Event{{Kind: KRune, Rune: 'a'}, {Kind: KDown}, {Kind: KRune, Rune: 'b'}, {Kind: KCtrl, Rune: 'q'}}
	if len(got) != len(want) {
		t.Fatalf("got %d events %v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestDecodeSkipsUnusedSequences(t *testing.T) {
	// A mouse report and a window title change are skipped, the "x" is kept.
	got := decodeAll(t, "\x1b[<0;10;5M\x1b]0;title\x07x")
	if len(got) != 1 || got[0] != (Event{Kind: KRune, Rune: 'x'}) {
		t.Fatalf("got %v, want just the rune x", got)
	}
}

func TestDecodeAltKeyIsEscape(t *testing.T) {
	got := decodeAll(t, "\x1bx")
	if len(got) != 2 || got[0].Kind != KEsc || got[1].Rune != 'x' {
		t.Fatalf("got %v, want esc then x", got)
	}
}

func TestEventString(t *testing.T) {
	cases := map[Event]string{
		{Kind: KRune, Rune: 'a'}: `rune "a"`,
		{Kind: KCtrl, Rune: 'q'}: "ctrl-q",
		{Kind: KPageDown}:        "pgdn",
		{Kind: KNone}:            "none",
	}
	for ev, want := range cases {
		if got := ev.String(); got != want {
			t.Errorf("%v.String() = %q, want %q", ev, got, want)
		}
	}
}

func TestDecodeArrowModifiers(t *testing.T) {
	cases := []struct {
		in   string
		want Event
	}{
		{"\x1b[1;5C", Event{Kind: KRight, Mod: ModCtrl}},
		{"\x1b[1;5D", Event{Kind: KLeft, Mod: ModCtrl}},
		{"\x1b[1;5A", Event{Kind: KUp, Mod: ModCtrl}},
		{"\x1b[1;5B", Event{Kind: KDown, Mod: ModCtrl}},
		{"\x1b[1;3C", Event{Kind: KRight, Mod: ModAlt}},
		{"\x1b[1;2C", Event{Kind: KRight, Mod: ModShift}},
		{"\x1b[1;2H", Event{Kind: KHome, Mod: ModShift}},
		{"\x1b[6;5~", Event{Kind: KPageDown, Mod: ModCtrl}},
		{"\x1b[?25h", Event{Kind: KNone}},
	}
	for _, c := range cases {
		got := decodeAll(t, c.in)
		if c.want.Kind == KNone {
			if len(got) != 0 {
				t.Errorf("decode %q = %v, want nothing", c.in, got)
			}
			continue
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("decode %q = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestModifiedEventString(t *testing.T) {
	cases := map[Event]string{
		{Kind: KRight, Mod: ModCtrl}:           "ctrl-right",
		{Kind: KPageDown, Mod: ModCtrl}:        "ctrl-pgdn",
		{Kind: KLeft, Mod: ModCtrl | ModShift}: "ctrl-shift-left",
		{Kind: KUp, Mod: ModAlt}:               "alt-up",
		{Kind: KRight}:                         "right",
	}
	for ev, want := range cases {
		if got := ev.String(); got != want {
			t.Errorf("%v.String() = %q, want %q", ev, got, want)
		}
	}
}
