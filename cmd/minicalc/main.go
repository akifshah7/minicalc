// Command minicalc is a spreadsheet that runs full-screen in the terminal.
//
// Running it with no arguments opens the grid on the current terminal. The
// -script flag replays keystrokes without a keyboard and prints the screen as
// text, which is how the screen can be checked on a machine with nobody at the
// keys:
//
//	minicalc -script demo.txt
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"minicalc/internal/app"
	"minicalc/internal/drive"
	"minicalc/internal/sheet"
	"minicalc/internal/term"
	"minicalc/internal/ui"
)

func main() {
	script := flag.String("script", "", "replay a script of keys and print the screen (use - for stdin)")
	size := flag.String("size", "80x24", "screen size for -script, e.g. 100x30")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: minicalc [-script file [-size WxH]]\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "minicalc: unexpected argument %q\n", flag.Arg(0))
		os.Exit(2)
	}
	var err error
	if *script != "" {
		err = runScript(*script, *size)
	} else {
		err = runInteractive()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "minicalc:", err)
		os.Exit(1)
	}
}

func runScript(path, size string) error {
	w, h := drive.DefaultW, drive.DefaultH
	var err error
	if size != "" {
		if w, h, err = drive.ParseSize(size); err != nil {
			return fmt.Errorf("-size: %w", err)
		}
	}
	var data []byte
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	text, err := drive.Run(string(data), w, h)
	if text != "" {
		fmt.Print(text)
	}
	return err
}

func runInteractive() error {
	tty, err := term.Open(os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("%w (use -script to drive it without a keyboard)", err)
	}
	if err := tty.Enter(); err != nil {
		return err
	}
	defer tty.Restore()

	events := make(chan term.Event)
	errs := make(chan error, 1)
	dec := term.NewDecoder(os.Stdin)
	go func() {
		for {
			ev, err := dec.Next()
			if err != nil {
				errs <- err
				return
			}
			events <- ev
		}
	}()

	// A terminal resize only needs to wake the loop: it re-reads the size
	// before every frame.
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)
	resized := make(chan struct{}, 1)
	go func() {
		for range winch {
			select {
			case resized <- struct{}{}:
			default:
			}
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(stop)
	go func() {
		if sig := <-stop; sig != nil {
			errs <- fmt.Errorf("terminated by %v", sig)
		}
	}()

	return app.Loop(ui.New(sheet.New()), tty, events, resized, errs)
}
