# Changelog

What changed in minicalc, most recent first. The project follows one
unreleased line for now; entries are grouped by the session that added them.

## Unreleased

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
