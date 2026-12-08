//go:build !linux

package term

import (
	"errors"
	"os"
)

var errUnsupported = errors.New("terminal control is only implemented for linux")

// TTY is a stub on platforms without termios handling.
type TTY struct{}

// IsTerminal always reports false here.
func IsTerminal(fd uintptr) bool { return false }

// Open always fails here.
func Open(in, out *os.File) (*TTY, error) { return nil, errUnsupported }

// Size is not available here.
func Size(fd uintptr) (int, int, error) { return 0, 0, errUnsupported }

func (t *TTY) Size() (int, int, error)     { return 0, 0, errUnsupported }
func (t *TTY) Enter() error                { return errUnsupported }
func (t *TTY) Restore() error              { return nil }
func (t *TTY) Write(p []byte) (int, error) { return len(p), nil }
