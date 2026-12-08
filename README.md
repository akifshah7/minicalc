# minicalc

A spreadsheet for the terminal: a grid you move around in, cells you type
into, and — as the work goes on — formulas, files, several sheets and charts.
Written by hand in Go with the standard library only.

    go build -o bin/minicalc ./cmd/minicalc
    ./bin/minicalc

## Keys

| Key | What it does |
| --- | --- |
| arrows | move the cursor |
| Home / End | first column of the row / last used column of the row |
| Page Up / Page Down | move one screenful |
| Ctrl + arrows | jump to the edge of the data: the end of the block, or the next filled cell |
| letters, numbers, symbols | start typing in the cell |
| Enter | when typing: commit and move down; when not: edit this cell |
| Tab | commit and move right |
| F2 | edit the cell's contents |
| Backspace | edit the cell, dropping the last character |
| Delete | clear the cell |
| Esc | cancel the edit |
| Ctrl-Q or Ctrl-C | quit, leaving the terminal as it was |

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
characters, and `scripts/resize.txt` shrinks the window mid-edit and while
scrolled out at AB, down to 20x5 and a too-small 12x3, and back up.

## Working on it

    go test ./...          # all packages
    go test -race ./...
    go vet ./...

`DESIGN.md` explains how the pieces fit together, `FEATURES.md` is the plan
(including a list of known limits), `CHANGELOG.md` records what each round
added, and `LIBRARIES.md` lists what the machine has (nothing beyond the
standard library).
