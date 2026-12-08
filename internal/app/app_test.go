package app

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"minicalc/internal/screen"
	"minicalc/internal/sheet"
	"minicalc/internal/term"
	"minicalc/internal/ui"
)

// fakeDisplay records the frames written to it and reports a size we choose.
// Each frame signals on writes so a test can wait for a redraw.
type fakeDisplay struct {
	mu     sync.Mutex
	w, h   int
	frames [][]byte
	writes chan struct{}
}

func newFakeDisplay(w, h int) *fakeDisplay {
	return &fakeDisplay{w: w, h: h, writes: make(chan struct{}, 8)}
}

func (f *fakeDisplay) Size() (int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h, nil
}

func (f *fakeDisplay) setSize(w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.w, f.h = w, h
}

func (f *fakeDisplay) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.frames = append(f.frames, append([]byte(nil), p...))
	f.mu.Unlock()
	select {
	case f.writes <- struct{}{}:
	default:
	}
	return len(p), nil
}

// screenText renders the last frame as a terminal would show it.
func (f *fakeDisplay) screenText(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.frames) == 0 {
		t.Fatal("nothing was drawn")
	}
	vt := screen.NewVT(f.w, f.h)
	vt.Feed(f.frames[len(f.frames)-1])
	return vt.Text()
}

type brokenSize struct{}

func (brokenSize) Size() (int, int, error)     { return 0, 0, errors.New("no size") }
func (brokenSize) Write(p []byte) (int, error) { return len(p), nil }

func TestLoopDrawsKeysAndQuits(t *testing.T) {
	u := ui.New(sheet.New())
	d := newFakeDisplay(40, 10)
	events := make(chan term.Event, 4)
	events <- term.Event{Kind: term.KRune, Rune: 'h'}
	events <- term.Event{Kind: term.KRune, Rune: 'i'}
	events <- term.Event{Kind: term.KEnter}
	events <- term.Event{Kind: term.KCtrl, Rune: 'q'}
	if err := Loop(u, d, events, nil, nil); err != nil {
		t.Fatalf("Loop: %v", err)
	}
	if got := u.Sheet().Get(sheet.Ref{Col: 0, Row: 0}); got != "hi" {
		t.Errorf("A1 = %q, want %q", got, "hi")
	}
	text := d.screenText(t)
	if !strings.Contains(text, "hi") {
		t.Errorf("last frame does not show the text:\n%s", text)
	}
	rows := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(rows) != 10 {
		t.Errorf("frame has %d rows at height 10", len(rows))
	}
	if u.Mode() != ui.ModeNormal {
		t.Errorf("still editing after quit")
	}
}

func TestLoopRedrawsOnResize(t *testing.T) {
	u := ui.New(sheet.New())
	d := newFakeDisplay(80, 24)
	events := make(chan term.Event, 1)
	resized := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() { done <- Loop(u, d, events, resized, nil) }()

	<-d.writes // the first frame
	d.setSize(60, 12)
	resized <- struct{}{}
	<-d.writes // the frame after the resize
	text := d.screenText(t)
	if got := len(strings.Split(strings.TrimRight(text, "\n"), "\n")); got != 12 {
		t.Errorf("frame after resize has %d rows, want 12:\n%s", got, text)
	}
	if !strings.Contains(text, "E") {
		t.Errorf("narrower frame lost the columns:\n%s", text)
	}
	events <- term.Event{Kind: term.KCtrl, Rune: 'q'}
	if err := <-done; err != nil {
		t.Fatalf("Loop: %v", err)
	}
}

func TestLoopReturnsDisplayErrors(t *testing.T) {
	if err := Loop(ui.New(sheet.New()), brokenSize{}, nil, nil, nil); err == nil {
		t.Errorf("Loop hid the display error")
	}
	errs := make(chan error, 1)
	errs <- io.EOF
	if err := Loop(ui.New(sheet.New()), newFakeDisplay(20, 5), nil, nil, errs); err != io.EOF {
		t.Errorf("Loop returned %v, want io.EOF", err)
	}
}
