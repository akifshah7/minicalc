//go:build linux

package term

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// TTY is the program's terminal in raw mode, using the alternate screen.
type TTY struct {
	in      *os.File
	out     *os.File
	saved   *syscall.Termios
	entered bool
}

type winsize struct {
	rows, cols, xpixel, ypixel uint16
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// IsTerminal reports whether fd is a terminal.
func IsTerminal(fd uintptr) bool {
	var t syscall.Termios
	return ioctl(fd, syscall.TCGETS, unsafe.Pointer(&t)) == nil
}

// Open prepares the terminal on the given files. The caller must call Restore.
func Open(in, out *os.File) (*TTY, error) {
	if !IsTerminal(in.Fd()) {
		return nil, fmt.Errorf("stdin is not a terminal")
	}
	return &TTY{in: in, out: out}, nil
}

// Size reports the terminal's size in cells.
func Size(fd uintptr) (w, h int, err error) {
	var ws winsize
	if err := ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	w, h = int(ws.cols), int(ws.rows)
	if w <= 0 || h <= 0 {
		// A few pseudo-terminals (and some CI runners) never report a size.
		// Fall back to a usable 80x24 instead of failing to start.
		return 80, 24, nil
	}
	return w, h, nil
}

// Size reports the current window size.
func (t *TTY) Size() (int, int, error) {
	return Size(t.out.Fd())
}

// Enter puts the terminal in raw mode and switches to the alternate screen.
func (t *TTY) Enter() error {
	var old syscall.Termios
	if err := ioctl(t.in.Fd(), syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		return fmt.Errorf("reading terminal mode: %w", err)
	}
	t.saved = &old
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := ioctl(t.in.Fd(), syscall.TCSETS, unsafe.Pointer(&raw)); err != nil {
		return fmt.Errorf("setting raw mode: %w", err)
	}
	t.entered = true
	if _, err := t.out.WriteString("\x1b[?1049h\x1b[2J\x1b[H\x1b[?25l"); err != nil {
		return err
	}
	return nil
}

// Restore leaves the alternate screen and puts the terminal back as it was.
// It is safe to call more than once.
func (t *TTY) Restore() error {
	var firstErr error
	if t.entered {
		if _, err := t.out.WriteString("\x1b[?25h\x1b[?1049l"); err != nil {
			firstErr = err
		}
		t.entered = false
	}
	if t.saved != nil {
		if err := ioctl(t.in.Fd(), syscall.TCSETS, unsafe.Pointer(t.saved)); err != nil && firstErr == nil {
			firstErr = err
		}
		t.saved = nil
	}
	return firstErr
}

// Write sends output to the terminal.
func (t *TTY) Write(p []byte) (int, error) {
	return t.out.Write(p)
}
