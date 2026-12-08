package drive

import (
	"os"
	"strings"
	"testing"
)

func TestScriptTypesAndDumps(t *testing.T) {
	script := `
# Type a heading and a number, then look at the screen.
type Budget
key enter
type 42
key enter
dump typed
`
	out, err := Run(script, 40, 10)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "[typed] 40x10") {
		t.Errorf("dump header missing from:\n%s", out)
	}
	if !strings.Contains(out, "Budget") || !strings.Contains(out, "42") {
		t.Errorf("typed text not on screen:\n%s", out)
	}
	if !strings.Contains(out, "cursor A3") {
		t.Errorf("cursor did not move down after enter:\n%s", out)
	}
	if strings.Count(out, "\n") < 10 {
		t.Errorf("dump is too short:\n%s", out)
	}
}

func TestScriptResize(t *testing.T) {
	out, err := Run("dump big\nresize 30x8\ndump small\n", 0, 0)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "80x24") || !strings.Contains(out, "30x8") {
		t.Errorf("sizes missing from transcript:\n%s", out)
	}
	small := out[strings.Index(out, "[small]"):]
	lines := strings.Split(strings.TrimRight(small, "\n"), "\n")
	if len(lines) != 9 { // header line plus 8 rows
		t.Errorf("resized dump has %d lines:\n%s", len(lines), small)
	}
}

func TestScriptEditingIsVisible(t *testing.T) {
	out, err := Run("type hello\ndump editing\nkey esc\ndump cancelled\n", 0, 0)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "editing") || !strings.Contains(out, "hello") {
		t.Errorf("edit not shown:\n%s", out)
	}
	if strings.Contains(out[strings.Index(out, "[cancelled]"):], "hello") {
		t.Errorf("escape did not cancel the edit:\n%s", out)
	}
}

func TestScriptQuitStops(t *testing.T) {
	for _, script := range []string{
		"dump one\nquit\ndump two\n",
		"dump one\nkey ctrl-q\ndump two\n",
	} {
		out, err := Run(script, 40, 8)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if !strings.Contains(out, "[one]") {
			t.Errorf("first dump missing:\n%s", out)
		}
		if strings.Contains(out, "[two]") {
			t.Errorf("script kept going after quit:\n%s", out)
		}
	}
}

func TestScriptErrors(t *testing.T) {
	if _, err := Run("frobnicate\n", 0, 0); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("unknown command error = %v", err)
	}
	if _, err := Run("key wobble\n", 0, 0); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Errorf("unknown key error = %v", err)
	}
	if _, err := Run("resize 80\n", 0, 0); err == nil || !strings.Contains(err.Error(), "size") {
		t.Errorf("bad size error = %v", err)
	}
	if _, err := Run("resize 1x1\n", 0, 0); err == nil || !strings.Contains(err.Error(), "too small") {
		t.Errorf("tiny size error = %v", err)
	}
}

// TestDemoScript keeps the checked-in example working: it runs at the
// documented size and on a small screen.
func TestDemoScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/demo.txt")
	if err != nil {
		t.Fatalf("reading the demo script: %v", err)
	}
	for _, size := range [][2]int{{80, 24}, {40, 12}} {
		out, err := Run(string(data), size[0], size[1])
		if err != nil {
			t.Fatalf("demo at %v: %v", size, err)
		}
		for _, want := range []string{"Item", "Apples", "Coffee", "Total", "1.25"} {
			if !strings.Contains(out, want) {
				t.Errorf("demo at %v does not show %q:\n%s", size, want, out)
			}
		}
		if !strings.Contains(out, "[resized]") {
			t.Errorf("demo at %v did not reach the last dump", size)
		}
	}
}

// TestLayoutScript keeps the second example script working and checks the
// features it demonstrates.
func TestLayoutScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/layout.txt")
	if err != nil {
		t.Fatalf("reading the layout script: %v", err)
	}
	out, err := Run(string(data), 80, 24)
	if err != nil {
		t.Fatalf("layout script: %v", err)
	}
	for _, want := range []string{
		"Quarterly totals",   // spilled across into column B
		"Region bre Value",   // cut off by the neighbour
		"##########",         // number too wide for the column
		"cursor C8",          // ctrl+right stopped at the end of the row
		"cursor C11",         // ctrl+down skipped to the block below
		"cursor AB11",        // scrolled out to a two-letter column
		"Far right",          // typed and shown out there
		"      W          X", // the window now starts at W
	} {
		if !strings.Contains(out, want) {
			t.Errorf("layout script output is missing %q:\n%s", want, out)
		}
	}
}

// TestEditingScript keeps the third example script working and checks what it
// demonstrates: a caret inside a long entry and wide characters in place.
func TestEditingScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/editing.txt")
	if err != nil {
		t.Fatalf("reading the editing script: %v", err)
	}
	out, err := Run(string(data), 80, 24)
	if err != nil {
		t.Fatalf("editing script: %v", err)
	}
	for _, want := range []string{
		"editing  caret col 15", // caret at the right edge of the cell
		"editing  caret col 11", // caret moved inside the entry
		"The ick brown fox",     // backspace and delete mid-word
		"日本語のシ x",               // wide text cut at the cell edge, x in its own column
		"café crème y",
		"😀 ok      z",
		"東京ツアー 2024",      // a wide value that spills
		"A6 | 東京ツアー 2024", // the status line keeps the whole value
	} {
		if !strings.Contains(out, want) {
			t.Errorf("editing script output is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "after-esc") && !strings.Contains(out[strings.Index(out, "[after-esc]"):], "A1 |") {
		t.Errorf("the cell did not come back after esc")
	}
}

func TestParseSize(t *testing.T) {
	if w, h, err := ParseSize("100x30"); err != nil || w != 100 || h != 30 {
		t.Errorf("ParseSize(100x30) = %d, %d, %v", w, h, err)
	}
	if w, h, err := ParseSize(" 60X12 "); err != nil || w != 60 || h != 12 {
		t.Errorf("ParseSize(60X12) = %d, %d, %v", w, h, err)
	}
	for _, bad := range []string{"", "80", "80x", "axb", "80x24x1", "1x1", "0x0"} {
		if _, _, err := ParseSize(bad); err == nil {
			t.Errorf("ParseSize(%q) accepted a bad size", bad)
		}
	}
}

func TestSplitCommandKeepsExtraSpaces(t *testing.T) {
	cases := map[string][2]string{
		"type hello": {"type", "hello"},
		"type  hi":   {"type", " hi"},
		"type":       {"type", ""},
		"key\tdown":  {"key", "down"},
	}
	for in, want := range cases {
		cmd, rest := splitCommand(in)
		if cmd != want[0] || rest != want[1] {
			t.Errorf("splitCommand(%q) = %q, %q; want %q, %q", in, cmd, rest, want[0], want[1])
		}
	}
}

func TestCtrlArrowsAndHashes(t *testing.T) {
	script := `
type North
key tab
type 12
key tab
type 30
key enter
key home
key down
type South
key tab
type 8
key tab
type 123456789012345
key home
key up
key ctrl-right
dump jumped
`
	out, err := Run(script, 80, 24)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "cursor C2") {
		t.Errorf("ctrl-right did not jump to the end of the row:\n%s", out)
	}
	if !strings.Contains(out, "##########") {
		t.Errorf("wide number not shown as hashes:\n%s", out)
	}
}

func TestResizeLeavesNothingBehind(t *testing.T) {
	script := `
type ABCDEFGHIJKLMNOPQRSTUVWXYZ
key enter
key home
key up
key right right right right right
type FAR
key enter
key home
key up
dump big
resize 20x5
dump small
resize 80x24
dump again
`
	out, err := Run(script, 80, 24)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	section := func(name string) string {
		i := strings.Index(out, "["+name+"]")
		if i < 0 {
			t.Fatalf("dump %q missing:\n%s", name, out)
		}
		rest := out[i:]
		if j := strings.Index(rest, "\n\n---"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	big, small, again := section("big"), section("small"), section("again")
	if !strings.Contains(big, "FAR") || !strings.Contains(big, "ABCDEFGHIJ") {
		t.Errorf("the big dump is missing content:\n%s", big)
	}
	if strings.Contains(small, "FAR") || strings.Contains(small, "KLMNOP") {
		t.Errorf("the shrunken dump still shows the old frame:\n%s", small)
	}
	if got := len(strings.Split(strings.TrimRight(small, "\n"), "\n")); got != 6 {
		t.Errorf("the 20x5 dump has %d lines", got)
	}
	if !strings.Contains(again, "FAR") {
		t.Errorf("growing back lost real content:\n%s", again)
	}
}

// TestResizeScript keeps the fourth example script honest: an open edit and a
// scrolled-out column both survive shrinking to 20x5 and coming back.
func TestResizeScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/resize.txt")
	if err != nil {
		t.Fatalf("reading the resize script: %v", err)
	}
	out, err := Run(string(data), 80, 24)
	if err != nil {
		t.Fatalf("resize script: %v", err)
	}
	if got := strings.Count(out, "editing  caret col 12"); got != 4 {
		t.Errorf("the caret was not kept through every resize (%d of 4 dumps)", got)
	}
	for _, want := range []string{
		"[80x24-mid-edit] 80x24",
		"[40x10-mid-edit] 40x10",
		"[20x5-mid-edit] 20x5",
		"[12x3-too-small] 12x3",
		"A1 | A long entry wider than the cell",
		"A1 | A long e EDIT",
		"too small", // the short message that fits 12 columns
		"AB2 | Far corner",
		"80x24-at-AB-again",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("resize script output is missing %q", want)
		}
	}
	// At 20x5 exactly one column fits, so nothing from the wider frame may be
	// left behind and no line may be wider than the window.
	small := out[strings.Index(out, "[20x5-mid-edit]"):]
	small = small[:strings.Index(small, "\n\n---")]
	rows := strings.Split(small, "\n")
	if got, want := strings.TrimSpace(rows[1]), "A"; got != want {
		t.Errorf("the 20x5 header shows %q, want just the single column A", got)
	}
	// The grid area only (header plus the two data rows); the status and hint
	// lines carry their own words.
	for i, line := range rows[1:4] {
		for _, stale := range []string{" B", " C", " D", " E", " F"} {
			if strings.Contains(line, stale) {
				t.Errorf("grid row %d of the 20x5 dump still shows %q: %q", i, stale, line)
			}
		}
	}
	for i, line := range strings.Split(small, "\n") {
		if i == 0 {
			continue // the dump header, not a screen row
		}
		if got := len([]rune(line)); got > 20 {
			t.Errorf("line wider than 20 columns in the 20x5 dump: %q", line)
		}
	}
}

// TestFormulaScript keeps the fourth example working and checks what it shows:
// the formula language, the values it works out, the errors, and the screen
// after one input changes.
func TestFormulaScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/formulas.txt")
	if err != nil {
		t.Fatalf("reading the formula script: %v", err)
	}
	out, err := Run(string(data), 80, 24)
	if err != nil {
		t.Fatalf("formula script: %v", err)
	}
	filled := out[strings.Index(out, "[filled]"):strings.Index(out, "[recalculated]")]
	audit := out[strings.Index(out, "[B2 6 typed"):]
	recalc := out[strings.Index(out, "[recalculated]"):strings.Index(out, "[B2 6 typed")]
	for _, want := range []string{
		"SUM                20", // a range summed
		"AVERAGE             5", // and averaged
		"MIN                 3", // MIN over the same range
		"MAX                 8", // MAX
		"COUNT               4", // COUNT counts numbers only
		"ROUND            6.67", // digits argument
		"ABS                20", // ABS
		"IF         over",       // a comparison and text branches
		"AND        FALSE",      // AND of two comparisons
		"NOT        FALSE",      // NOT
		"BRACKETS           12", // brackets before ^
		"ABS REF             4", // $C$2*$B$2
		"CONCAT     Apples x 2", // text joined with &
		"Division   #DIV/0!",    // the error values, each in its cell
		"Bad ref    #REF!",
		"Unknown    #NAME?",
		"Syntax     #ERROR!",
		"Loop       #CIRC!",
		"Passed on  #DIV/0!", // and passed on to a cell that reads one
	} {
		if !strings.Contains(filled, want) {
			t.Errorf("the filled screen is missing %q:\n%s", want, filled)
		}
	}
	for _, want := range []string{
		"Apples              6          2         12", // the row total followed B2
		"SUM                28",                       // and so did every formula that reads it
		"AVERAGE             7",
		"MAX                12",
		"ROUND            9.33",
		"ABS                28",
		"OR         TRUE", // OR now sees B2 above five
		"BRACKETS           28",
		"ABS REF            12",
		"CONCAT     Apples x 6",
		"D2 | =B2*C2", // the status line keeps the formula, the cell its value
	} {
		if !strings.Contains(recalc, want) {
			t.Errorf("the recalculated screen is missing %q:\n%s", want, recalc)
		}
	}
	// The rest of the script selects every formula in turn, so each dump pairs
	// the text that was typed (in the header and the status line) with what the
	// cell worked out to.
	stops := []struct{ name, header, status, value string }{
		{"B2", "6 typed, not a formula", "6", "   2 Apples              6          2         12"},
		{"D2", "=B2*C2", "=B2*C2", ""},
		{"B7", "=SUM(D2:D5)", "=SUM(D2:D5)", "   7 SUM                28"},
		{"D7", "=AVERAGE(D2:D5)", "=AVERAGE(D2:D5)", "AVERAGE             7"},
		{"B8", "=MIN(D2:D5)", "=MIN(D2:D5)", "   8 MIN                 3"},
		{"D8", "=MAX(D2:D5)", "=MAX(D2:D5)", "MAX                12"},
		{"B9", "=COUNT(D2:D5)", "=COUNT(D2:D5)", "COUNT               4"},
		{"D9", "=ROUND(B7/3,2)", "=ROUND(B7/3,2)", "ROUND            9.33"},
		{"B10", "=ABS(0-B7)", "=ABS(0-B7)", "  10 ABS                28"},
		{"D10", `=IF(B7>15,"over","under")`, `=IF(B7>15,"over","under")`, "IF         over"},
		{"B11", "=AND(B2>1,B3>1)", "=AND(B2>1,B3>1)", "AND        FALSE"},
		{"D11", "=OR(B2>5,B3>5)", "=OR(B2>5,B3>5)", "OR         TRUE"},
		{"B12", "=NOT(B2>1)", "=NOT(B2>1)", "NOT        FALSE"},
		{"D12", "=(B2+B3)*2^2", "=(B2+B3)*2^2", "BRACKETS           28"},
		{"B13", "=$C$2*$B$2", "=$C$2*$B$2", "ABS REF            12"},
		{"D13", `=A2&" x "&B2`, `=A2&" x "&B2`, "CONCAT     Apples x 6"},
		{"B15", "=1/0", "=1/0", "Division   #DIV/0!"},
		{"B16", "=A0", "=A0", "Bad ref    #REF!"},
		{"B17", "=SUMX(1,2)", "=SUMX(1,2)", "Unknown    #NAME?"},
		{"B18", "=1+", "=1+", "Syntax     #ERROR!"},
		{"B19", "=B19", "=B19", "Loop       #CIRC!"},
		{"B20", "=B15+1", "=B15+1", "  20 Passed on  #DIV/0!"},
	}
	for _, stop := range stops {
		want := "[" + stop.name + " " + stop.header + "] 80x6  cursor " + stop.name + "  ready"
		if !strings.Contains(audit, want) {
			t.Errorf("the audit never stops at %q:\n%s", want, audit)
		}
		if want := stop.name + " | " + stop.status + " "; !strings.Contains(audit, want) {
			t.Errorf("the status line does not show %q:\n%s", want, audit)
		}
		if stop.value != "" && !strings.Contains(audit, stop.value) {
			t.Errorf("the cell next to %s does not show %q:\n%s", stop.name, stop.value, audit)
		}
	}
	// Every formula cell of the sheet is audited exactly once.
	if got, want := strings.Count(audit, "] 80x6  cursor "), len(stops); got != want {
		t.Errorf("the audit has %d stops, want %d (one per formula cell)", got, want)
	}
}

// TestCopyScript keeps the fifth example working: copying, pasting and filling
// move relative references, leave $ parts alone, and turn a reference pushed
// off the sheet into #REF!.
func TestCopyScript(t *testing.T) {
	data, err := os.ReadFile("../../scripts/copy.txt")
	if err != nil {
		t.Fatalf("reading the copy script: %v", err)
	}
	out, err := Run(string(data), 80, 24)
	if err != nil {
		t.Fatalf("copy script: %v", err)
	}
	filled := out[strings.Index(out, "[filled down]"):]
	for _, want := range []string{
		// The fill wrote each row's own Qty and Price, and kept the $ rate.
		"D7 | =B7*C7*(1+$B$2)",
		"D9:D11 | =B11*C11*(1+$B$2)",
		"PASTED D9:D11 AT D9",
		// One column right: both relative refs moved, the pinned one did not.
		"E5 | =C5*D5*(1+$B$2)",
		// The audit pairs each formula with its value in the grid above it.
		"D6 | =B6*C6*(1+$B$2)",
		"   6 Pears               1          8        9.6",
		"D10 | =B10*C10*(1+$B$2)",
		"E7 | =A6&\" @ \"&$B$2",
		"Pears @ 0.2",
		// Off the top: the relative reference is #REF!, the $ one is not.
		"E1 | =#REF!&\" @ \"&$B$2",
		"#REF!&\" @ \"&$B$2",
		// Off the left: same story, and the cell shows the error.
		"A6 | =#REF!&\" @ \"&$B$2",
		"   6 #REF!               1          8        9.6",
	} {
		if !strings.Contains(filled, want) {
			t.Errorf("the copy script output is missing %q:\n%s", want, filled)
		}
	}
	if strings.Contains(filled, "=#REF!&\" @ \"&$#REF!") {
		t.Errorf("the $ reference was moved too:\n%s", filled)
	}
}
