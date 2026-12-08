# Design

minicalc is a spreadsheet that fills the terminal. It is written by hand with
the Go standard library only; there is no curses and no UI package, so the
screen is a grid of runes the program paints with escape sequences itself.

## Layout

| Path                | What lives there                                                |
|---------------------|-----------------------------------------------------------------|
| `cmd/minicalc`      | `main`: flags, choosing the interactive or scripted driver       |
| `internal/sheet`    | the model: cell refs (`A1`), sparse cells, number-vs-text, formulas |
| `internal/screen`   | drawing: `Canvas` (off-screen grid) and `VT` (reads it back)     |
| `internal/term`     | terminal side: raw mode, window size, key decoding               |
| `internal/ui`       | the view: cursor, scroll position, editing, grid and status lines |
| `internal/app`      | the event loop: draw, wait for a key or resize, draw again       |
| `internal/drive`    | scripted sessions: keystrokes in, screen dumps out               |
| `scripts/`          | example scripts for `-script`                                    |

The dependencies point one way: `cmd` → `app` → `ui` → `sheet`, with `ui` and
`app` also using `screen` and `term`. `sheet` knows nothing about the screen,
which is what lets formulas, files and tests reuse it.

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

## Formulas

A cell whose text starts with `=` is a formula. `sheet.Sheet` keeps the text
as it was typed and works out a `Value` for it; `Get` returns the text and
`Display` returns what the grid shows (plus an alignment), so the status line
can show the formula while the cell shows the result. The pieces, all in
`internal/sheet`:

- `value.go` – `Value` (number, text, boolean, error, empty), the error codes,
  number formatting and the conversions arithmetic, comparing and joining use.
- `parser.go` – a hand-written recursive-descent parser over a rune slice. It
  climbs precedence rather than having a function per level, and it keeps the
  absolute `$` flags on each reference (`CellRef`), which is what lets a copied
  formula move only the parts that are not pinned.
  `^` binds tighter than unary minus (`-2^2` is 4) and is left to right
  (`2^3^2` is 64), which is how a spreadsheet reads it.
- `ast.go` – the tree, the `Range` rectangle and `collectDeps`, which walks a
  formula once to record what it reads.
- `eval.go`, `functions.go` – evaluation and the function set
  (`SUM AVERAGE MIN MAX COUNT IF ROUND ABS AND OR NOT`).
- `calc.go` – the recalculation bookkeeping described below.
- `shift.go` – `Translate`, which moves a formula's references, and the block
  copy, paste and fill built on it.

A formula that reads a cell takes that cell's `Value`, not its text, so a
result feeds the next formula without a round trip through the display text:
`=1/3` is the double, while the cell shows `0.333333333333333`.

Errors are values, not panics or hidden strings: `#DIV/0!`, `#REF!` (a
reference off the grid), `#VALUE!` (the wrong kind of value or argument count),
`#NAME?` (a function the program does not have), `#NUM!` (a result that is not
a finite number), `#ERROR!` (a formula that cannot be parsed) and `#CIRC!` (a
formula that depends on itself). Anything that reads a cell holding one of
these gets the same error, which is how a mistake travels instead of being
masked by a zero.

Recalculation is pull-based and selective. `Set` and `Clear` drop the cached
value of the cell and, following a reverse index, of everything that reads it —
directly, or through a range, in a transitive walk. Nothing else loses its
value, and nothing is recalculated until something asks for it, so a screen of
untouched formulas costs nothing and a dump costs only what is in the window.
Ranges are recorded as rectangles rather than expanded cell by cell, so
`SUM(A1:C9)` is one entry, and a range is only walked over the cells that hold
something (which is all the aggregating functions care about).

Evaluation pulls its dependencies: the value of a formula is worked out on
first use after a change, by walking what it reads first. The walk keeps an
explicit stack rather than calling itself, because a running total filled down
a column is a chain as long as the sheet, and a recursive walk would put that
whole chain on the Go stack: 2,000,000 links overflowed the goroutine stack
and killed the program, and the old 1000-link cap turned a tall, perfectly
valid column into `#CIRC!`. `evaluate` therefore:

1. pushes the cell and asks what it reads (`depsOf`: its references plus the
   filled cells of each range it uses),
2. pushes anything not already settled, and records the cells of any cycle it
   meets on the way (a dependent met again while it is still open),
3. appends a cell to the order only once everything it reads has been
   appended — the post-order is a topological order,
4. then evaluates the formulas in that order against values that are already
   in the cache.

So the order is still never sorted, only discovered, but the depth lives on the
heap. Each formula is worked out once (the plan holds each cell once and the
cache makes the second read free), and after everything it reads, because the
plan cannot list it before them:

    A1 feeds B1 and C1, both feed D1. Set(A1) invalidates A1, B1, C1 and D1
    (the walk follows the reverse index), and nothing more happens. Asking
    for D1 then evaluates it, which reads B1 (computed, cached), then C1
    (computed, cached), then adds them and caches D1. Each formula is worked
    out exactly once, and only after what it reads is fresh, because the
    plan cannot reach D1 before its inputs and the cache makes the second
    read free. TestDiamondIsWorkedOutOnce records the order (B1, C1, D1) and
    the one-evaluation-each through the onEval hook; TestDeepChainsAndNesting
    fills a chain 20,000 cells deep and checks the bottom value before and
    after a change at the top.

A cell met again while it is still open is a loop, so `A1=B1, B1=A1` reports
`#CIRC!` in both cells without any separate cycle search; the cells above the
loop in the plan report it too, since their reads get the error by the usual
rule. Reading a formula from inside `evalProgram` should always be a cache
hit; if dependency collection ever misses one, `valueOf` works that cell out
on demand rather than reading it stale.

Formulas are cached, so the pull only goes as deep as the change did, and the
plan costs its cells rather than the depth of the chain. Only formula
*nesting* inside one cell is still capped (`maxDepth`, the parser's own
recursion over a few hundred brackets).

## Copying, filling and the `$` in a reference

A selection is the rectangle between `anchor` and the cursor, turned on by the
first Shift+arrow and dropped by any plain move, Escape or an edit. The cursor
stays the cell that editing acts on, so a selection changes what the status
line labels (`A1:C3`) and what copy and fill read, and nothing else. Drawing
highlights every cell of the rectangle with the same `SetAttr` pass the cursor
uses, so spilled text underneath stays readable.

`sheet.Translate` is the whole of the reference arithmetic. It parses the
formula and prints it again, moving each `CellRef` by the shift: a part written
with `$` does not move, a part without it does, and a reference whose moved
position is off the grid prints as `#REF!` — which the parser reads back as an
error value, so the cell shows `#REF!` and every formula that reads it gets it
too. Printing is precedence-aware: brackets are re-added only where dropping
them would change the result (`(A1+B1)*2` keeps them, `A1+B1*2` does not), and
the operator rules match the parser, so `2^3^2` and `2-(3-4)` read back the
same way round. The printed text is canonical — no spaces, names in capitals,
numbers without trailing zeros — which is what a spreadsheet does to a copied
formula as well.

`Sheet.CopyBlock` reads a rectangle of raw text, `PasteBlock` writes it with
each formula shifted by the distance from the block's origin, and `FillDown`
copies the top row of a selection into the rows below it, one column at a time,
so each column carries its own formula. The clipboard is just that block held
in the `UI`: a terminal has no system clipboard to hand, so nothing survives a
quit and nothing can be pasted into another program. Cells of a block that
would land past the right or bottom edge are dropped, which is a different
thing from a *reference* landing off the sheet; that one is `#REF!`.

Because the text is re-printed rather than patched, a reference-looking string
never moves (`=A1&"B2"`), a function name that ends in digits stays a name
(`LOG10` is not column LOG row 10), and a formula that cannot be parsed is
copied unchanged rather than mangled.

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
- One sheet and no files yet: those are the next layers (see `FEATURES.md`).
  The `sheet` API is the place they attach to.
- A range used outside a function (`=A1:A3`) has no single value and reports
  `#VALUE!`; there are no array results.
- The aggregating functions read only the filled cells of a range, which is
  what they need: text in a range is ignored by `SUM`, `AVERAGE`, `MIN`, `MAX`
  and `COUNT`, and booleans count as 1 and 0. `AND`/`OR` skip text the same
  way.
- A copied or filled formula is printed from its tree, so it comes out
  canonical: no spaces, names in capitals, `1.50` as `1.5`.
- The clipboard is the copied block held in the view: a terminal gives no
  system clipboard to talk to, so nothing is pasted elsewhere and nothing
  survives a quit.
- Formulas recalculate one value at a time on the way to the screen: there is
  no background pass and no progress display, which is fine at the sizes the
  grid holds today.
- Finding what a change reaches scans the recorded ranges. That is free for a
  screenful of formulas and a linear pass over them at a few thousand (around
  a tenth of a second for 10,000 range formulas), which is why the ranges are
  not indexed by row yet.
