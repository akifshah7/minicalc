# Feature checklist

Everything the finished spreadsheet should do. `[x]` is working today,
`[ ]` is still to come. Tests for the working parts are next to the code.

## Grid and screen

- [x] Column letters (A..ZZ) and row numbers (1..9999) in the header/gutter
- [x] Cursor moved with arrows, Home/End, Page Up/Page Down
- [x] Selected cell shown in reverse video, terminal cursor on the cell
- [x] Scrolling when the cursor leaves the window, horizontally and vertically
- [x] Sideways scrolling out to two-letter columns (AA, AB, ...) with the row
      numbers staying in their gutter
- [x] Text longer than its column spills into empty cells and is cut off at the
      next filled cell
- [x] A number too wide for its column shown as hashes instead of being chopped
- [x] Ctrl+arrows jump to the edge of the data
- [x] Fixed 10-column cells with a blank gap between columns
- [x] Status line with the cell reference, its contents and READY/EDIT
- [x] Hint line with the keys that make sense in the current mode
- [x] Terminal resize redrawn from the signal, no lost state: the cursor is
      scrolled back on screen, an open edit keeps its text and caret, and no
      cell of the old frame is left behind
- [x] A window too small to draw the grid says so and recovers when it grows
- [x] Clean quit (Ctrl-Q) restoring the terminal
- [ ] Column width adjustment and a resize command
- [ ] Grid lines / alternate row shading as a display option
- [ ] Ellipsis or a marker on text that is cut off at the edge of its spill
- [x] Wide (CJK, emoji) characters laid out by display width, two columns each
- [ ] Combining marks drawn attached to their base rune
- [ ] Ambiguous-width characters as a display option

## Entering and editing cells

- [x] Type to start an edit, Enter/Tab to commit and move on
- [x] Enter/F2/Backspace to edit an existing cell; Escape cancels and puts
      back exactly what the cell held, spill included
- [x] Left/right and Home/End move the caret inside the text; Backspace and
      Delete work anywhere in the entry, mid-word included
- [x] Edit text scrolls inside its cell when it is longer than the column, with
      the caret kept inside the cell and the window only moving when it must
- [x] Numbers right-aligned, text left-aligned
- [x] The cell being edited shows only the editor's window: the stored text
      cannot show through or spill out beside it
- [x] Delete clears a cell; an empty entry clears it too
- [ ] Undo and redo (Ctrl-Z / Ctrl-Y) for edits, clears and pastes
- [x] Selection with Shift+arrows, drawn with the same highlight as the cursor
- [x] Copy and paste a cell or a range (Ctrl-C / Ctrl-V), with the references
      in the pasted formulas moved to match
- [ ] Cut (Ctrl-X), and a clipboard that survives the program
- [x] Fill down (Ctrl-D) from the top row of the selection
- [ ] Fill right, drag-copy of a cell
- [ ] Text and number formatting (decimals, thousands, percent, dates)
- [ ] Bold/italic and per-cell alignment overrides

## Formulas

- [x] Formula entry (`=...`) stored separately from its displayed value
- [x] Expression parser: numbers, strings, cell refs, ranges, operators, parens
- [x] Cell refs and ranges (`A1`, `$A$1`, `A1:B9`); `$` is read and kept for
      fill and copy to use
- [ ] Sheet-qualified refs (`Sheet2!A1`)
- [x] Arithmetic (`+ - * / ^`) and comparison (`= <> < <= > >=`) operators,
      text concatenation (`&`)
- [x] Functions: SUM, AVERAGE, MIN, MAX, COUNT, IF, AND, OR, NOT, ROUND, ABS
- [ ] Text functions: LEN, LEFT, RIGHT, MID, UPPER, LOWER, TRIM, CONCAT
- [x] Dependency tracking and recalculation order: a change recalculates the
      cells that read it, directly or through a range, and nothing else
- [x] Circular reference detection with an error in the cell
- [x] Error values (#DIV/0!, #REF!, #VALUE!, #NAME?) shown, not hidden, and
      passed on to the cells that read them
- [x] Fill and copy adjusting relative references, `$` parts staying put and a
      reference pushed off the sheet becoming `#REF!`

## Sheets

- [ ] Several sheets per file, added, renamed, deleted, reordered
- [ ] A sheet tab bar and switching keys (Ctrl-PgUp/Ctrl-PgDn)
- [ ] References across sheets (`Sheet2!A1`) in formulas
- [ ] Named ranges

## Files

- [ ] Save and load a document (own text format, versioned header)
- [ ] Save As / Open with a file prompt inside the program
- [ ] New / close, "unsaved changes" warning before quitting
- [ ] Import and export CSV/TSV
- [ ] Round-trip cell formatting in the file format

## Charts and reporting

- [ ] Chart of a selected range: line, bar and pie
- [ ] Charts drawn in the terminal, sized and placed like cells
- [ ] Recalculate and redraw a chart when its data changes

## Everyday usability

- [ ] Find and replace within a sheet
- [ ] Sort and filter a range
- [ ] Status-line aggregates for a selection (sum, count, average)
- [ ] Command prompt for actions that have no key (`:w`, `:q`, `:goto A1`)
- [ ] Named markers / jump to a cell
- [ ] A help screen listing the keys
- [ ] Colour themes and a monochrome mode for plain terminals
- [ ] Mouse click to move the cursor and to select
- [ ] Remember cursor position and window per file

## Engineering

- [x] Standard library only, no third-party modules
- [x] Package layout that keeps the model free of the screen
- [x] Scripted driver that prints the screen as text (`-script`)
- [x] Tests for refs, jumps, alignment, key decoding (with modifiers), drawing,
      display widths, spill and hashes, editing and caret movement, resizing,
      the event loop and the example scripts, including race-detector runs
- [x] Scripted driver keeps one virtual terminal across a session, so dumps
      would show anything a resize left behind
- [x] `scripts/formulas.txt` replays every function and error value,
      the recalculation after a change and a status line per formula
- [x] `scripts/copy.txt` replays a fill, two pastes and the two `#REF!`
      edges, with a status line per pasted cell
- [x] Benchmarks for the deep-chain shapes that turned up
      (`BenchmarkRunningTotalColumn`, `BenchmarkRunningTotalChain`)
- [ ] Benchmarks for wide sheets and for a screen full of formulas
- [ ] Fuzz tests for the formula parser and the file reader
- [ ] Man page / built-in documentation for the file format

## Known limits and rough edges

Found while building the grid; none of them block daily use, but they are
recorded here so they get picked up with the layer they belong to.

- Combining marks are measured as zero width and stored, but not drawn on top
  of their base character yet: `e` + U+0301 shows as `e` with the accent
  dropped, not as `é`. Precomposed characters (`é`, U+00E9) are fine.
- A wide rune that is cut off by its column is dropped whole, so a cell can
  show fewer characters than the sheet holds — the status line always has the
  full value.
- Text cut off at the edge of a spill (or in the status line) is merely
  truncated: no ellipsis or other marker says "there is more".
- The too-small note is a single line and can itself be clipped on very narrow
  windows; below 12 columns it now shortens to "too small" rather than showing
  a chopped "minicalc: te", but there is no dedicated layout for tiny sizes.
- Columns are one fixed width (10) and cannot be widened or narrowed yet, so a
  column of long text relies on the spill into empty neighbours.
- There is no undo: Esc cancels an edit before it is committed, but once a
  cell, a paste or a fill has landed it can only be retyped.
- Ambiguous-width characters (some Greek, box drawing, arrows) are treated as
  one column, which suits a normal UTF-8 terminal but is not configurable.
- Emoji sequences joined with U+200D (families, professions) are counted by
  their parts, so their display width can differ from what the terminal uses.

Found while building the formula language, copy/paste and the deep-chain fix:

- The clipboard lives in the program: there is no system clipboard, so a copy
  cannot be pasted into another window and nothing survives a quit.
- Pasting a block where it would run past the right or bottom edge drops the
  cells that fall off; a formula whose *reference* falls off any edge gets
  `#REF!` instead.
- A pasted formula is printed from its tree, so it comes out canonical: no
  spaces, names in capitals, `1.50` written `1.5`. Brackets are re-added only
  where removing them would change the result.
- A range on its own (`=A1:A3`) has no single value and shows `#VALUE!`; there
  are no array results.
- The aggregating functions ignore text in a range and count TRUE/FALSE as 1
  and 0, which is what a spreadsheet does for ranges but is a little loose for
  direct arguments such as `SUM(TRUE,1)`. `AND`/`OR` skip text anywhere rather
  than reporting `#VALUE!` the way a spreadsheet does, so a note inside a range
  never breaks them.
- A formula nested deeper than 100 brackets reports `#ERROR!`; that is the
  parser's own recursion. Reference chains have no limit: the dependency walk
  keeps its own stack, so a running total filled down a column (or a chain
  snaking across the sheet, 2,000,000 cells deep) is worked out in full.
- The dependency walk collects what a formula reads first and then evaluates
  in that order, so a first look at the bottom of a long chain costs time and
  memory for the whole chain (a full column of 9,999 running totals is about
  20 ms); after that every cell in it is cached.
- A formula that works out to nothing (`=A1` with A1 empty) shows 0, as a
  spreadsheet does, so an empty cell and a zero look the same in the grid; the
  status line still shows the formula.
- Comparison ranks numbers before text before booleans, and an empty cell
  compares as 0, "" or FALSE depending on what it meets; there are no dates
  yet, so nothing depends on a date's place in that order.

Found and fixed during this round, kept here because each one was a real
mistake and a test now holds it shut:

- A running total filled down a column reported `#CIRC!` past 1,000 links: the
  recursion cap was doing the damage, and lifting it only moved the failure to
  a stack overflow. The dependency walk now keeps its own stack; there is no
  chain limit and a full 9,999-row column is worked out in about 20 ms.
- `LOG10(A1)` was read as column LOG, row 10, applied to `A1` — a function
  name that ends in digits lost its digits, and a copied formula silently
  changed shape. `SUM(` had the mirror problem: the parser read `SUM` as a
  cell reference. Both are names now, and neither is rewritten.
- `$` was parsed and then ignored, so copying a formula shifted pinned
  references until this round.
- Quitting used to be Ctrl-Q or Ctrl-C; Ctrl-C is copy now, and Ctrl-Q alone
  quits. The hint line has always said `ctrl-q quit`.
