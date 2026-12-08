# Design

minicalc is a spreadsheet that fills the terminal. It is written by hand with
the Go standard library only; there is no curses and no UI package, so the
screen is a grid of runes the program paints with escape sequences itself.

## Layout

| Path                | What lives there                                                |
|---------------------|-----------------------------------------------------------------|
| `cmd/minicalc`      | `main`: flags, choosing the interactive or scripted driver       |
| `internal/sheet`    | the model: cell refs (`A1`), sparse cells, number-vs-text        |
| `internal/screen`   | drawing: `Canvas` (off-screen grid) and `VT` (reads it back)     |
| `internal/term`     | terminal side: raw mode, window size, key decoding               |
| `internal/ui`       | the view: cursor, scroll position, editing, grid and status lines |
| `internal/app`      | the event loop: draw, wait for a key or resize, draw again       |
| `internal/drive`    | scripted sessions: keystrokes in, screen dumps out               |
| `scripts/`          | example scripts for `-script`                                    |

The dependencies point one way: `cmd` → `app` → `ui` → `sheet`, with `ui` and
`app` also using `screen` and `term`. `sheet` knows nothing about the screen,
which is what will let formulas, files and tests reuse it.

## Screen model

`screen.Canvas` is a `W*H` slice of `Cell{rune, Attr}` plus a cursor position.
`Canvas.Frame()` renders the whole canvas as one frame: home, each row with an
SGR code only where the attribute changes, erase-to-end-of-line, then the
cursor. A full repaint per key press is cheap at terminal sizes and avoids
diffing bugs; flicker is avoided by drawing on the alternate screen.

Because every frame repaints all of its rows and columns (each row ends with
erase-to-end-of-line), a resize cannot leave anything of the old frame behind:
the new frame covers exactly the new size. The loop re-reads the terminal size
before every frame, so a `SIGWINCH` only has to wake it, and the viewport is
recomputed from that size while drawing, which also keeps the cursor on screen
after shrinking. An open edit lives in the model, not in the drawing, so it
keeps its text and caret across a resize.

`screen.VT` is the opposite: a small terminal emulator (cursor movement, erase,
SGR, UTF-8, alternate screen) that rebuilds a text grid from those bytes. The
tests and the scripted driver both render through `Canvas` → `Frame` → `VT`, so
they check the real escape sequences rather than a parallel "test renderer".

## Input

`term.Decoder` turns raw bytes into `term.Event`s: printable runes, Enter, Tab,
Backspace/Delete, Escape, arrows, Home/End, PageUp/PageDown, F2 and Ctrl+letter.
The xterm modifier parameter is decoded too, so Ctrl+arrows arrive as an arrow
with `ModCtrl` (Ctrl+Right is `CSI 1;5C`). A lone ESC is told apart from a
sequence by waiting briefly for more bytes. Unknown sequences (mouse reports,
window titles, function keys) are skipped.

Raw mode is entered with termios through `SYS_IOCTL`, so `ISIG` is off: Ctrl-C
arrives as a key, and the program restores the old termios and leaves the
alternate screen on every exit path.

## View

The grid is a fixed `cellW` = 10 characters per column, a blank column between
cells, and a 5-character gutter of row numbers. The column header is the top
line; the bottom two lines are the status line (cell reference and its raw
contents, plus `READY`/`EDIT`) and a hint line.

`ui.UI` holds the cursor (`sheet.Ref`), the first visible row and column, and
the edit buffer with a caret. Scrolling is computed while drawing: the viewport
is moved just enough to keep the cursor inside, which keeps the keys themselves
free of geometry. Page up/down uses the number of rows the last draw fitted on
screen, so it follows resizes.

Editing follows spreadsheet habit: typing starts an edit with that character,
Enter/F2/Backspace open the selected cell for editing, Enter or Tab commits
(moving down or right), Escape cancels. Numbers are stored as text but aligned
right when they look like numbers; everything else is left aligned.

Screen columns and characters are not the same thing, so `screen.RuneWidth`
gives the column width of a rune (0 for combining marks, 2 for the wide East
Asian and emoji ranges, 1 otherwise) and `screen.StringWidth`/`Truncate` work
in columns. A wide rune is stored in the `Canvas` cell where it starts; the
cell to its right is marked `Cont` and holds nothing of its own. Frames skip
those continuation cells and the terminal paints the rune across both, so a
row stays exactly `W` columns wide. Drawing over half of a wide rune clears the
other half. `VT` rebuilds the same two-cell representation when it reads a
frame back, which is why the text dumps line up.

The cell editor keeps its own window: `winStart` is the first rune shown in the
cell, the caret's column is measured from there, and `ensureCaret` slides the
window only when the caret would leave the cell. So typing a long entry scrolls
the text left under a caret pinned at the edge, while walking back moves the
caret inside the window and only scrolls once it reaches the window's left
edge. Escape drops the edit buffer, so the cell shows what it held before.

Each row is drawn in two passes. First every cell writes its contents: a text
that is wider than its column spills into the empty cells to its right and
stops one gap before the next cell that holds something (or the edge of the
window); a number that does not fit is drawn as hashes across the whole cell.
Then the cursor's cell is highlighted with `Canvas.SetAttr`, which changes the
attribute of the cells that are already there — so a spill crossing the
selection stays readable, the way a spreadsheet shows text under a selection.

Ctrl+arrow asks the model: `Sheet.Jump` skips over empty cells and then runs to
the end of the next block of filled cells, staying put when there is no data
that way. Plain arrows are plain moves.

## Driving it without a keyboard

`-script FILE` replays a script of `type`, `key`, `resize`, `dump` and `quit`
lines against the same `ui.UI` and prints each `dump` as plain text, with the
cursor position and mode in its header (`scripts/demo.txt` is an example). One
virtual terminal is kept for the whole session and resized with the script, so
a dump is the screen as it really stands, old frames included — which is how
leftovers would show up if drawing ever stopped covering the full screen. The
tests use the same path plus a fake display for the event loop, so the whole
program runs headless.

## Limits and next steps

- Combining marks (a letter followed by an accent, emoji joined with U+200D)
  are measured as zero width but not yet drawn attached to their base rune;
  precomposed characters such as `é` are fine.
- Widened or ambiguous-width characters (some Greek, box drawing) are treated
  as one column, which suits a normal UTF-8 terminal.
- Spilled text is cut, not marked with an ellipsis; spilled text can be
  highlighted but not clicked.
- Columns are all one width; no column resizing yet.
- One sheet, no files, no formulas: those are the next layers
  (see `FEATURES.md`). The `sheet` API is the place they attach to.
