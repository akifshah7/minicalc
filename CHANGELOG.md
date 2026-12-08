# Changelog

What changed in minicalc, most recent first. The project follows one
unreleased line for now; entries are grouped by the session that added them.

## Unreleased

### Formulas, copy/paste and deep chains (2026-12-08)

The model learned to work out values, the grid shows them, and copying or
filling a formula moves the references inside it.

**Formulas.**

- A cell whose text starts with `=` is a formula. The text stays as typed
  (`Get`), the worked-out value is what the grid draws (`Display`), so the
  status line keeps the formula and Enter edits it rather than the result.
- Expression parser (`internal/sheet`: `parser.go`, `ast.go`, `eval.go`,
  `functions.go`, `value.go`, `calc.go`): numbers, text in double quotes,
  cell refs and ranges with optional `$`, brackets, the operators
  `+ - * / ^`, comparisons `= <> < <= > >=` and text joining with `&`.
  Precedence follows a spreadsheet, including `-2^2` = 4 and `2^3^2` = 64.
- Functions: `SUM AVERAGE MIN MAX COUNT IF ROUND ABS AND OR NOT`. Names are
  not case sensitive; a wrong number of arguments is `#VALUE!`, a name that
  does not exist is `#NAME?`. `ROUND` rounds halves away from zero.
  `SUM`/`AVERAGE`/`MIN`/`MAX`/`COUNT` read only the numbers of a range (text
  is ignored, TRUE/FALSE count as 1 and 0) and `AND`/`OR` skip text the same
  way, so a note in a range never breaks an aggregate.
- Ranges are rectangles, not lists of cells: `SUM(A1:C9)` records one range,
  and only the cells that hold something are read, so a wide range is cheap.
- Recalculation only follows the change: `Set` and `Clear` drop the cached
  value of the cell and of everything that reads it, directly or through a
  range, and leave the rest of the sheet alone. Values are then worked out on
  the way to the screen; a test counts evaluations to keep it that way.
- Recalculation order falls out of the pull: a diamond (`A1` feeding `B1` and
  `C1`, both feeding `D1`) works out `B1`, `C1`, then `D1`, each once, and
  only after what it reads. The new `TestDiamondIsWorkedOutOnce` records the
  order and the counts, both after a change and on a first look.
- Circular references are caught while walking the dependencies (a cell met
  again while it is still open) and show `#CIRC!` in every cell of the loop,
  and in the cells that read one. Breaking the loop recovers on the next
  look.
- Errors are values that live in the cell and travel to whatever reads it:
  `#DIV/0!`, `#REF!`, `#VALUE!`, `#NAME?`, `#NUM!`, `#ERROR!` for a formula
  that cannot be read, `#CIRC!` for a loop. A number too wide for its column
  is still shown as hashes; errors and text spill like other text.
- New `scripts/formulas.txt`: types a budget sheet with every function, a
  range, absolute references, brackets and each error value, then changes one
  quantity so the screen shows the dependents following it. It ends with a
  per-cell audit: one small dump per formula, so the status line shows what
  was typed next to the cell showing what it worked out to. A driver test
  checks every part of the transcript.
- Tests: 30-odd cases for arithmetic and formatting, refs and ranges, every
  function, every error and its propagation, loops and recovery, ranges
  growing and shrinking, dependency bookkeeping, long chains and deep nesting,
  plus grid tests for a typed formula, editing one, and errors in cells.
- Docs: a Formulas section in `DESIGN.md`, the checklist in `FEATURES.md`
  ticked where it is delivered (and split where it is only half done), the
  formula language described in `README.md`, and the remaining edges recorded
  as known limits instead of left implicit.

**Copy, paste and fill: $ earns its keep.**

- A selection: Shift+arrows (and Shift+Home/End/Page Up/Page Down) grow the
  rectangle from the cell the cursor was on; a plain move, Escape or an edit
  drops it. It is drawn with the same reverse-video pass as the cursor, so
  text spilled across it stays readable, and the status line names the range
  (`A1:C3 | contents`) instead of the single cell.
- Ctrl-C copies the selection (or the cursor cell), Ctrl-V pastes it at the
  cursor and leaves the pasted block selected, Ctrl-D fills the selection down
  from its top row (a single cell fills from the row above). The hint line
  reports what happened, one key press at a time: `COPIED A1:C3`,
  `PASTED A1:C3 AT D9`, `FILLED 3 CELLS DOWN`.
- Ctrl-C is now copy, so quitting is Ctrl-Q alone. `README.md`, the hint line
  and `FEATURES.md` say so.
- `sheet.Translate` parses a formula and prints it again with each reference
  moved: relative parts move with the cell, `$` parts stay, and a reference
  pushed off any edge becomes `#REF!` in the text and so in the cell. Printing
  is precedence-aware, so brackets and the left-to-right meaning survive
  (`2^3^2`, `2-(3-4)`, `(A1+B1)*2`), and strings, `TRUE`, error literals and
  function names are untouched. `Sheet.CopyBlock`/`PasteBlock`/`FillDown` sit
  on top; cells that would land past the right or bottom edge are dropped.
- The parser now records the `$` flags on a `CellRef`, which is what makes the
  pinned parts stay put; until now they were parsed and ignored.
- Fixed while testing this: a function name that ends in digits was read as a
  reference and a call (`LOG10(A1)` became `LOG(A1)`, and `=SUM(...)` was read
  as column SUM), so formulas using such a name were silently changed shape.
- New `scripts/copy.txt`: a tax rate pinned with `$` and a table of totals,
  filled down, copied four rows down and one column right, then copied off the
  top and off the left for the two `#REF!` cases, with a status line for every
  filled and pasted cell. A driver test checks the transcript.
- Tests: translation tables (relative, `$`, ranges, strings, names, every
  edge), value preservation, block copy/paste, dropping at the edge, fill down
  per column, selection drawing and the status line, copy/paste/fill through
  the keys, and the empty clipboard.

**Deep chains: the walk keeps its own stack.**

Found while answering "does a running total filled down 100k rows hold up?":
it did not.

- The old pull was depth-first through the Go call stack, so every link of a
  chain was a live frame. Measured: a chain of 5,000 cells reported `#CIRC!`
  because of the 1,000-link `maxChain` cap, and with the cap lifted a chain of
  2,000,000 cells overflowed the goroutine stack and killed the process
  (`fatal error: stack overflow`). A fill-down column is exactly that shape, so
  the cap was wrong as well as the mechanism.
- `evaluate` now walks the dependencies with an explicit stack: it collects a
  post-order (a cell only after everything it reads), notices cycles by a
  dependent met while it is still open, and then evaluates in that order
  against cached values. Depth lives on the heap, not the Go stack, and
  `maxChain` is gone.
- Measured after the change: the full column (9,999 links) shows its bottom
  value in ~21 ms and re-solves after a change at the top in ~25 ms; chains of
  100,000, 1,000,000 and 2,000,000 cells finish in 171 ms, 2.4 s and 5.2 s.
  Ordinary sheets are unchanged (200 range formulas: ~2 ms for a change plus a
  full redraw; 10,000: ~150 ms).
- `TestDeepChainsAndNesting` now fills a 20,000-cell chain (snaking across
  columns, since a column holds 9,999) and checks the value at the far end
  before and after a change at the top. `TestDiamondIsWorkedOutOnce` still
  pins the order (B1, C1, D1, each once).
- `DESIGN.md` describes the plan-then-evaluate walk; the known limits in
  `FEATURES.md` lose the "chain deeper than 1000 reports #CIRC!" entry and gain
  the cost of a first look at the bottom of a long chain.

**Wrapping up the round.**

- Full suite run at the end: `go vet ./...`, `go test ./...` (uncached) and
  `go test -race ./...` pass, `gofmt -l` is clean, and every script in
  `scripts/` replays through the built binary.
- `FEATURES.md` ticked what this round delivered and recorded what it left
  open: the in-program clipboard (no system clipboard, nothing survives a
  quit), blocks dropped past the right or bottom edge, copied formulas coming
  out canonical, `AND`/`OR` skipping text, `$` still unexercised by anything
  but copy/fill, and the cost of a first look at the bottom of a long chain.
- `scripts/copy.txt` labels its dumps by the cell the cursor is on, so a
  transcript can be read without guessing (`E1 pasted off the top`, not `F1`).

### Wrapped up the grid round (2026-12-08)

Documentation and verification, no behaviour changes except where noted.

- Full suite run: `go vet ./...`, `go test ./...` and `go test -race ./...` all
  pass (six packages with tests, four example scripts replaying as tests).
- `FEATURES.md`: ticked everything the grid round delivered and added a
  "Known limits and rough edges" section. Two items found on the way are
  recorded there rather than hidden: combining marks are measured as zero
  width but not drawn on their base character, and the too-small note has no
  layout of its own (it now shortens to `too small` at 12 columns instead of
  showing a chopped `minicalc: te`).
- Added this changelog.

### Editing and character widths (2026-12-08)

- Editing a cell now keeps its own window: `winStart` and `ensureCaret` slide
  the text under a caret that stays inside the cell, and the window follows
  the caret back when it walks past the start.
- Left/Right/Home/End move the caret inside the entry; Backspace and Delete
  work anywhere in the text, mid-word included; typing inserts at the caret.
- Escape cancels the edit and puts back exactly what the cell held before,
  including a value that was spilling into its neighbours.
- Fixed: a cell being edited still drew its stored text under and beside the
  editor, leaving fragments such as `al for Q4 Q4` on screen. The grid pass now
  skips the cell being edited.
- Characters are measured in terminal columns, not runes
  (`screen.RuneWidth`, `StringWidth`, `Truncate`): combining marks count zero,
  CJK/fullwidth/emoji count two, ambiguous widths count one. A wide rune lives
  in its canvas cell and marks the cell to its right as a continuation, so rows
  stay exactly as wide as the window; drawing over half a rune clears the other
  half, and the virtual terminal rebuilds the same shape when reading frames.
- Width-aware everywhere: cell text, truncation, right-aligned numbers, spill
  length, the selection highlight and the status line, so `é`, `日本` and `😀`
  keep the columns, row numbers and status line in place.
- The scripted driver's dumps report the caret's screen column while editing.

### Resizing (2026-12-08)

- Resizing is safe mid-edit and while scrolled out at AB down to 20x5 and a
  too-small 12x3, and back up: the cursor is scrolled back on screen, an open
  edit keeps its text and caret, and the full repaint leaves nothing of the old
  frame behind.
- Scripted sessions now keep one virtual terminal across `resize` lines (new
  `screen.VT.Resize`, which keeps the cells that still fit and clamps the
  cursor), so a dump shows the screen as it really stands and leftovers would
  be visible.
- The too-small frame shortens its message to `too small` when the full
  sentence does not fit, and dumps no longer claim a caret column when the
  cursor is hidden.
- New `scripts/resize.txt`; tests cover resize leftovers, the caret surviving
  every size, and the single-column case at 20x5.

### Spilling text, hashes and jumps (2026-12-08)

- Text longer than its column spills into the empty cells to its right and
  stops one gap before the next cell holding something, or at the window edge.
- A number too wide for its column is drawn as `##########` across the cell;
  the status line still shows the real value. Numbers never spill.
- Moving right past the window scrolls the columns sideways out to two-letter
  names (AA, AB, ...) while the row numbers stay in their gutter.
- Ctrl+arrows jump to the edge of the data (`Sheet.Jump`): skip the empty
  cells, then run to the end of the next filled block; stay put when there is
  no data that way. The key decoder now reads xterm's modifier parameter
  (`CSI 1;5C` is Ctrl+Right), and scripts can say `key ctrl-right`.
- The selected cell is highlighted by recolouring the cells already drawn, so
  text spilled across it stays readable and the highlight stops at the cell
  edge.
- New `scripts/layout.txt`; tests cover spill and its cut-off, hashes at 10 and
  9 digits, ctrl jumps in four directions, and the scroll out to AB.

### The grid (2026-12-08)

- First real screen: column letters (A..ZZ), row numbers in a fixed gutter,
  a cursor moved with arrows/Home/End/Page Up/Page Down, and scrolling in both
  directions.
- Typing in a cell, editing it, Enter/Tab to commit, Delete to clear, numbers
  right-aligned and text left-aligned.
- Status line with the cell reference, its raw contents and READY/EDIT, plus a
  hint line with the keys for the current mode.
- Terminal handling by hand: raw mode via termios ioctl, alternate screen,
  full-frame repaint, SIGWINCH redraws, clean quit restoring the terminal.
- Key decoding for arrows, Home/End, Page Up/Down, F2, Backspace/Delete,
  Escape (told apart from sequences by a short wait) and Ctrl+letter, skipping
  sequences the program does not use.
- Layout: `cmd/minicalc`, `internal/sheet` (model), `internal/screen` (canvas
  and virtual terminal), `internal/term`, `internal/ui` (view), `internal/app`
  (event loop), `internal/drive` (scripted sessions).
- `-script` driver: replays `type`, `key`, `resize`, `dump`, `quit` and prints
  each dump as plain text; `scripts/demo.txt` is the example.
- Tests for refs and ref parsing, number detection, alignment, key decoding,
  the canvas/virtual-terminal round trip, drawing, scrolling, editing,
  resizing and the event loop; `DESIGN.md`, `FEATURES.md` and the README keys
  table written.
