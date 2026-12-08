# What is on this machine

Nothing can be downloaded, so this is the full list. These are options, not decisions.

- Go 1.27 with its standard library, and nothing else: no third-party modules, and `go get` cannot reach the network
- The `testing` package and `go test` (benchmarks and the race detector included), `go vet`, `gofmt`
- gcc 13 and Make, if cgo or a Makefile is wanted
- A plain terminal (xterm-256color). No curses library, no terminal UI module: the screen is drawn by hand with escape codes
- No LibreOffice, Excel, sc or other spreadsheet to compare against

The spreadsheet itself (the grid, the formula language, the file formats, the screen) is written by hand.
