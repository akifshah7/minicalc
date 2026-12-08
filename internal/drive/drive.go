// Package drive runs minicalc without a keyboard: it replays a small script of
// keystrokes and screen resizes against the real UI and prints the screen as
// plain text. It is both the demo driver and the way the screen is checked in
// tests.
//
// Keys are named the way they are shown: enter, tab, esc, up, down, left,
// right, home, end, pgup, pgdn, delete, backspace, f2, a single character, or
// any of those with a modifier prefix (ctrl-q, ctrl-right, shift-down).
package drive

import (
	"fmt"
	"strconv"
	"strings"

	"minicalc/internal/screen"
	"minicalc/internal/sheet"
	"minicalc/internal/term"
	"minicalc/internal/ui"
)

// Screen sizes used when a script starts without saying otherwise.
const (
	DefaultW = 80
	DefaultH = 24
)

// Run replays script against a fresh sheet at w by h cells and returns the
// transcript of every dump, in order.
func Run(script string, w, h int) (string, error) {
	if w <= 0 {
		w = DefaultW
	}
	if h <= 0 {
		h = DefaultH
	}
	u := ui.New(sheet.New())
	vt := screen.NewVT(w, h)
	var out strings.Builder

	lines := strings.Split(script, "\n")
	for n, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cmd, rest := splitCommand(trimmed)
		switch cmd {
		case "type":
			for _, r := range rest {
				u.Handle(term.Event{Kind: term.KRune, Rune: r})
			}
		case "key":
			for _, name := range strings.Fields(rest) {
				ev, ok := lookupKey(name)
				if !ok {
					return out.String(), fmt.Errorf("line %d: unknown key %q", n+1, name)
				}
				if u.Handle(ev) {
					return out.String(), nil
				}
			}
		case "resize":
			nw, nh, err := parseSize(rest)
			if err != nil {
				return out.String(), fmt.Errorf("line %d: %w", n+1, err)
			}
			w, h = nw, nh
			vt.Resize(w, h) // the terminal keeps what still fits
		case "dump":
			label := strings.TrimSpace(rest)
			out.WriteString(snapshot(u, vt, w, h, label))
		case "quit":
			return out.String(), nil
		default:
			return out.String(), fmt.Errorf("line %d: unknown command %q", n+1, cmd)
		}
	}
	return out.String(), nil
}

// splitCommand cuts a script line into its command word and the rest, dropping
// one separating space so "type  x" types " x".
func splitCommand(line string) (cmd, rest string) {
	i := strings.IndexAny(line, " \t")
	if i < 0 {
		return line, ""
	}
	cmd = line[:i]
	rest = strings.TrimPrefix(line[i:], " ")
	rest = strings.TrimPrefix(rest, "\t")
	return cmd, rest
}

// ParseSize parses a screen size such as "80x24".
func ParseSize(s string) (int, int, error) {
	return parseSize(s)
}

func parseSize(s string) (int, int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	parts := strings.Split(s, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("expected a size like 80x24, got %q", s)
	}
	w, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("expected a size like 80x24, got %q", s)
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, fmt.Errorf("expected a size like 80x24, got %q", s)
	}
	if w < 2 || h < 2 {
		return 0, 0, fmt.Errorf("size %q is too small", s)
	}
	return w, h, nil
}

func lookupKey(name string) (term.Event, bool) {
	name = strings.ToLower(name)
	for _, mod := range []struct {
		prefix string
		bit    term.Mod
	}{
		{"ctrl-", term.ModCtrl},
		{"shift-", term.ModShift},
		{"alt-", term.ModAlt},
	} {
		rest, ok := strings.CutPrefix(name, mod.prefix)
		if !ok {
			continue
		}
		if mod.bit == term.ModCtrl && len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z' {
			return term.Event{Kind: term.KCtrl, Rune: rune(rest[0])}, true
		}
		ev, ok := lookupKey(rest)
		if !ok || ev.Kind == term.KCtrl || ev.Kind == term.KRune {
			return term.Event{}, false
		}
		ev.Mod |= mod.bit
		return ev, true
	}
	named := map[string]term.Kind{
		"enter": term.KEnter, "tab": term.KTab, "backspace": term.KBackspace,
		"delete": term.KDelete, "del": term.KDelete, "esc": term.KEsc,
		"up": term.KUp, "down": term.KDown, "left": term.KLeft, "right": term.KRight,
		"home": term.KHome, "end": term.KEnd, "pgup": term.KPageUp,
		"pgdn": term.KPageDown, "f2": term.KF2,
	}
	if k, ok := named[name]; ok {
		return term.Event{Kind: k}, true
	}
	if len([]rune(name)) == 1 {
		r := []rune(name)[0]
		return term.Event{Kind: term.KRune, Rune: r}, true
	}
	return term.Event{}, false
}

// snapshot renders the UI at w by h, feeds the escape sequences through the
// session's virtual terminal and returns the text it would show. The terminal
// carries over from the previous frame, so a dump is what the screen really
// holds at that moment, leftovers included.
func snapshot(u *ui.UI, vt *screen.VT, w, h int, label string) string {
	c := screen.New(w, h)
	u.Draw(c)
	vt.Feed(c.Frame())
	mode := "ready"
	caret := ""
	if u.Mode() == ui.ModeEdit {
		mode = "editing"
		if x, _, visible := vt.Cursor(); visible {
			caret = fmt.Sprintf("  caret col %d", x+1)
		}
	}
	head := fmt.Sprintf("--- [%s] %dx%d  cursor %s  %s%s", label, w, h, u.Cursor(), mode, caret)
	if label == "" {
		head = fmt.Sprintf("--- %dx%d  cursor %s  %s%s", w, h, u.Cursor(), mode, caret)
	}
	return head + " ---\n" + vt.Text() + "\n"
}
