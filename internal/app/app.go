// Package app is the event loop: draw the screen, take one key or resize, draw
// again, until the user quits. It only needs a Display, so the loop can be
// driven by a script or a fake screen in tests.
package app

import (
	"minicalc/internal/screen"
	"minicalc/internal/term"
	"minicalc/internal/ui"
)

// Display is the terminal the loop draws on.
type Display interface {
	Size() (w, h int, err error)
	Write(p []byte) (int, error)
}

// Loop draws the view and handles keys until the user asks to quit, the event
// channel closes, or an error arrives. It returns nil for a normal quit.
func Loop(u *ui.UI, d Display, events <-chan term.Event, resized <-chan struct{}, errs <-chan error) error {
	for {
		if err := Draw(u, d); err != nil {
			return err
		}
		select {
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			if u.Handle(ev) {
				return nil
			}
		case <-resized:
			// Loop round and draw at the new size.
		case err := <-errs:
			return err
		}
	}
}

// Draw paints the current view at the display's size and writes one frame.
func Draw(u *ui.UI, d Display) error {
	w, h, err := d.Size()
	if err != nil {
		return err
	}
	c := screen.New(w, h)
	u.Draw(c)
	_, err = d.Write(c.Frame())
	return err
}
