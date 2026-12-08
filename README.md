# minicalc

A spreadsheet for the terminal: a grid you move around in, cells you type
into, formulas that work out their own values, and — as the work goes on —
files, several sheets and charts. Written by hand in Go with the standard
library only.

    go build -o bin/minicalc ./cmd/minicalc
    ./bin/minicalc

## Keys

| Key | What it does |
| --- | --- |
| arrows | move the cursor |
| Home / End | first column of the row / last used column of the row |
| Page Up / Page Down | move one screenful |
| Ctrl + arrows | jump to the edge of the data: the end of the block, or the next filled cell |
| Shift + arrows (also Home/End/Page Up/Page Down) | extend the selection |
| Ctrl-C | copy the selection (or the cursor cell) |
| Ctrl-V | paste it at the cursor, moving the references |
| Ctrl-D | fill the selection down from its top row |
| letters, numbers, symbols | start typing in the cell |
| Enter | when typing: commit and move down; when not: edit this cell |
| Tab | commit and move right |
| F2 | edit the cell's contents |
| Backspace | edit the cell, dropping the last character |
| Delete | clear the cell |
| Esc | cancel the edit |
| Ctrl-Q | quit, leaving the terminal as it was |

Resizing the terminal is safe at any point: the frame is repainted at the new
size, the cursor is scrolled back into view, and an open edit keeps its text
and its caret.

Editing happens inside the cell: the caret moves with Left/Right/Home/End,
Backspace and Delete work anywhere in the text, and an entry longer than the
column slides under the caret so the caret is always visible. Esc puts back
exactly what was in the cell.

Characters are laid out by their display width, so accented letters (`é`),
CJK text (`日本語`) and emoji (`😀`) keep every column, the row numbers and the
status line in place. Wide characters take two columns; text and numbers are
cut at a cell edge rather than split in half.

A cell that starts with `=` is a formula: it shows the value it works out and
keeps the formula itself in the status line, so Enter edits the formula rather
than the result. Copying, pasting and filling move the references: `B2` in a
formula copied one row down becomes `B3`, `$B$2` stays where it is, and a
reference pushed off the top or left edge becomes `#REF!`, which the cell then
shows. Formulas do numbers with `+ - * / ^` and brackets, read other
cells (`B2`, `$B$2`, `A1:C9`), and use `SUM AVERAGE MIN MAX COUNT IF ROUND ABS
AND OR NOT`; `=` `<>` `<` `<=` `>` `>=` compare and `&` joins text. Values that
make no sense are shown in the cell rather than hidden: `#DIV/0!`, `#REF!`,
`#VALUE!`, `#NAME?`, `#NUM!`, `#ERROR!` for a formula that cannot be read, and
`#CIRC!` for one that depends on itself. Those errors travel: a cell that reads
one shows the same error. Changing a cell recalculates that cell's dependents
and nothing else.

Numbers are right-aligned, text is left-aligned. Text longer than its column
spills into the empty cells to its right and is cut off where the next cell
holds something; a number too wide for its column is shown as hashes (`###`)
instead of being chopped. Moving past the right edge scrolls the columns
sideways (out to AA, AB, ...) while the row numbers stay in their gutter. The
line above the bottom shows the cell and its contents; the bottom line lists
the keys.

## Without a keyboard

`-script` replays keystrokes and prints the screen as plain text, which is how
the screen can be checked on a machine with nobody at the keys:

    ./bin/minicalc -script scripts/demo.txt -size 80x24

Script lines are `type TEXT`, `key NAME`, `resize WxH`, `dump NAME` and `quit`
(`#` starts a comment). Keys are named as above, and `ctrl-` works in front of
them (`ctrl-right`, `ctrl-q`). `scripts/demo.txt` is a typing session,
`scripts/layout.txt` shows spilling text, hashes, ctrl+arrow jumps and a
sideways scroll out to column AB, `scripts/editing.txt` shows the caret inside
a long entry, cancelling an edit of an existing cell, and a sheet of wide
characters, `scripts/formulas.txt` types a small budget sheet, shows every
function and error value, changes one quantity so its dependents follow, and
then selects each formula in turn so its status line sits next to its value;
`scripts/copy.txt` copies, pastes and fills a total down a table, and shows the
references moving, `$` staying put and `#REF!` appearing at the edges,
and `scripts/resize.txt` shrinks the window mid-edit and while scrolled out at
AB, down to 20x5 and a too-small 12x3, and back up.

## Working on it

    go test ./...          # all packages
    go test -race ./...
    go vet ./...

`DESIGN.md` explains how the pieces fit together, `FEATURES.md` is the plan
(including a list of known limits), `CHANGELOG.md` records what each round
added, and `LIBRARIES.md` lists what the machine has (nothing beyond the
standard library).
