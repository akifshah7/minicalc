package sheet

import (
	"math"
	"sort"
	"strings"
	"testing"
)

// put stores a group of cells named the way a person types them.
func put(t *testing.T, s *Sheet, cells map[string]string) {
	t.Helper()
	for name, text := range cells {
		ref, err := ParseRef(name)
		if err != nil {
			t.Fatalf("ParseRef(%q): %v", name, err)
		}
		s.Set(ref, text)
	}
}

// shown is what a cell puts on the screen.
func shown(t *testing.T, s *Sheet, name string) string {
	t.Helper()
	ref, err := ParseRef(name)
	if err != nil {
		t.Fatalf("ParseRef(%q): %v", name, err)
	}
	text, _ := s.Display(ref)
	return text
}

func TestFormulaArithmetic(t *testing.T) {
	cases := []struct{ formula, want string }{
		{"=1+2", "3"},
		{"=2*3+4", "10"},
		{"=2+3*4", "14"},
		{"=(2+3)*4", "20"},
		{"=10/4", "2.5"},
		{"=2^10", "1024"},
		{"=2^3^2", "64"}, // ^ is left to right, like a spreadsheet
		{"=-2^2", "4"},   // unary minus binds tighter than ^
		{"=-3+1", "-2"},
		{"=5-(-2)", "7"},
		{"=+5", "5"},
		{"=7-1-2", "4"},
		{"=8/2/2", "2"},
		{"=(1+2)*(3+4)/7", "3"},
		{"=0.1+0.2", "0.3"},
		{"=1/3", "0.333333333333333"},
		{"=3.0*2", "6"},
		{"=1e3", "1000"},
		{"=0.5*8", "4"},
		{"=1<2", "TRUE"},
		{"=2<>2", "FALSE"},
		{"=3>=3", "TRUE"},
		{`="a"&"b"`, "ab"},
		{`=1&2`, "12"},
		{`=(1+1)&"x"`, "2x"},
	}
	for _, c := range cases {
		s := New()
		s.Set(Ref{0, 0}, c.formula)
		if got := shown(t, s, "A1"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestFormulaRefsAndAbsolutes(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "10", "B1": "5", "C1": "hi",
		"A2": "1", "B2": "2",
	})
	cases := []struct{ formula, want string }{
		{"=A1+B1", "15"},
		{"=A1*$B$1", "50"},
		{"=$A$1-$B$1", "5"},
		{"=b2+a2", "3"},         // lower case refs work
		{"=D1+1", "1"},          // an empty cell counts as zero
		{`=C1&"-"&A1`, "hi-10"}, // text results join up
	}
	for _, c := range cases {
		s.Set(Ref{0, 4}, c.formula) // A5, so each case overwrites the last
		if got := shown(t, s, "A5"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
	if got := shown(t, s, "B2"); got != "2" {
		t.Errorf("the case formula leaked into B2: %q", got)
	}
}

func TestFormulaRanges(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "1", "A2": "2", "A3": "3",
		"B1": "4", "B2": "note", "B3": "6",
	})
	cases := []struct{ formula, want string }{
		{"=SUM(A1:A3)", "6"},
		{"=SUM(A1:B3)", "16"},
		{"=SUM(A3:A1)", "6"},  // a range the other way round
		{"=SUM(B1:B3)", "10"}, // the text is ignored
		{"=AVERAGE(A1:A3)", "2"},
		{"=AVERAGE(B1:B3)", "5"},
		{"=MIN(A1:B3)", "1"},
		{"=MAX(A1:B3)", "6"},
		{"=COUNT(A1:B3)", "5"},
		{"=COUNT(B1:B3)", "2"},
		{"=SUM(A1:A2, 10)", "13"},
		{"=COUNT(A1:C5)", "5"}, // the empty column does not count
	}
	for _, c := range cases {
		s.Set(Ref{0, 5}, c.formula)
		if got := shown(t, s, "A6"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestFormulaFunctions(t *testing.T) {
	s := New()
	put(t, s, map[string]string{"A1": "4", "A2": "9", "A3": "x"})
	cases := []struct{ formula, want string }{
		{"=SUM(1,2,3)", "6"},
		{"=AVERAGE(1,2)", "1.5"},
		{"=AVERAGE(A1:A3)", "6.5"},
		{"=MIN(3,1,2)", "1"},
		{"=MAX(3,1,2)", "3"},
		{"=MIN(A1:A3)", "4"},
		{"=MAX(A1:A3)", "9"},
		{`=COUNT(1,"x",2)`, "2"},
		{`=IF(1=1,"yes","no")`, "yes"},
		{`=IF(A1>5,"big","small")`, "small"},
		{`=IF(A2>5,"big","small")`, "big"},
		{`=IF(1=2,"x")`, "FALSE"}, // no else branch
		{`=IF(1,2,3)`, "2"},
		{"=ROUND(2.5,0)", "3"},
		{"=ROUND(-2.5,0)", "-3"},
		{"=ROUND(3.14159,2)", "3.14"},
		{"=ROUND(1234,-2)", "1200"},
		{"=ROUND(1250,-2)", "1300"},
		{"=ABS(-7)", "7"},
		{"=ABS(A1)", "4"},
		{"=AND(TRUE,1)", "TRUE"},
		{"=AND(TRUE,0)", "FALSE"},
		{"=AND(A1:A2)", "TRUE"},
		{"=OR(FALSE,0)", "FALSE"},
		{"=OR(FALSE,1)", "TRUE"},
		{"=NOT(0)", "TRUE"},
		{"=NOT(2)", "FALSE"},
		{"=sum(A1,A2)", "13"}, // names are not case sensitive
		{"=SUM(MAX(1,2),ROUND(2.6,0))", "5"},
		{"=IF(AND(A1>2,A2>2),SUM(A1:A2),0)", "13"},
	}
	for _, c := range cases {
		s.Set(Ref{0, 4}, c.formula)
		if got := shown(t, s, "A5"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestFormulaErrors(t *testing.T) {
	cases := []struct{ formula, want string }{
		{"=1/0", "#DIV/0!"},
		{"=0/0", "#DIV/0!"},
		{"=1/(2-2)", "#DIV/0!"},
		{`=1+"x"`, "#VALUE!"},
		{"=A0", "#REF!"},
		{"=A99999", "#REF!"},
		{"=ZZZ1", "#REF!"},
		{"=SUM(A1:ZZ99999)", "#REF!"},
		{"=NOSUCH(1)", "#NAME?"},
		{"=SUMM(1,2)", "#NAME?"},
		{"=SUM", "#NAME?"},
		{"=1+", "#ERROR!"},
		{"=)", "#ERROR!"},
		{"=", "#ERROR!"},
		{"=(1+2", "#ERROR!"},
		{"=1 2", "#ERROR!"},
		{`="unterminated`, "#ERROR!"},
		{"=10^400", "#NUM!"},
		{"=IF()", "#VALUE!"},
		{"=ROUND(1)", "#VALUE!"},
		{"=ABS(1,2)", "#VALUE!"},
		{"=NOT(1,2)", "#VALUE!"},
		{"=AND()", "#VALUE!"},
		{`=AND("x")`, "#VALUE!"}, // nothing among the arguments is a condition
		{"=AND(B1)", "FALSE"},    // an empty cell, though, is one: false
		{"=MIN()", "#VALUE!"},
	}
	for _, c := range cases {
		s := New()
		s.Set(Ref{0, 0}, c.formula)
		if got := shown(t, s, "A1"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
	// IF with two arguments is not an arity error after all.
	s := New()
	s.Set(Ref{0, 0}, "=IF(1,2)")
	if got := shown(t, s, "A1"); got != "2" {
		t.Errorf("=IF(1,2) = %q, want 2", got)
	}
}

func TestBareRange(t *testing.T) {
	s := New()
	// A range on its own has no single value.
	s.Set(refFor(t, "C1"), "=A1:A3")
	if got := shown(t, s, "C1"); got != "#VALUE!" {
		t.Errorf("=A1:A3 = %q, want #VALUE!", got)
	}
	// Put it inside its own range and the reference itself is the problem:
	// references are collected from the formula, not from what it happens to
	// read on the way (a spreadsheet calls that a circular reference too).
	s.Set(refFor(t, "A2"), "=A1:A3")
	if got := shown(t, s, "A2"); got != "#CIRC!" {
		t.Errorf("=A1:A3 in A2 = %q, want #CIRC!", got)
	}
}

func TestFormulaErrorPropagation(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "=1/0",
		"B1": "=A1+1",
		"C1": "=SUM(A1:A1)",
		"D1": "=IF(1,A1,0)",
		"E1": `=A1&"x"`,
		"F1": "=ABS(A1)",
		"G1": "=A1",
		"H1": "=NOT(A1)",
		"I1": "=ROUND(A1,2)",
	})
	for _, name := range []string{"B1", "C1", "D1", "E1", "F1", "G1", "H1", "I1"} {
		if got := shown(t, s, name); got != "#DIV/0!" {
			t.Errorf("%s = %q, want the original error passed on", name, got)
		}
	}
	// An error inside a range reaches the function too.
	s.Set(Ref{1, 2}, "=SUM(A1:A2)")
	if got := shown(t, s, "B3"); got != "#DIV/0!" {
		t.Errorf("SUM over an error cell = %q", got)
	}
}

func TestCircularReferences(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "=A1",
		"B1": "=B2",
		"B2": "=B1",
		"C1": "=B1+1",
		"D1": "=SUM(D2:D3)",
		"D2": "=D1",
		"D3": "7",
	})
	for _, name := range []string{"A1", "B1", "B2", "C1", "D1", "D2"} {
		if got := shown(t, s, name); got != "#CIRC!" {
			t.Errorf("%s = %q, want #CIRC!", name, got)
		}
	}
	if got := shown(t, s, "D3"); got != "7" {
		t.Errorf("D3 = %q, should be unaffected", got)
	}

	// Breaking the loop lets everything settle again.
	s.Set(refFor(t, "B2"), "5")
	if got := shown(t, s, "B1"); got != "5" {
		t.Errorf("after breaking the loop B1 = %q, want 5", got)
	}
	if got := shown(t, s, "C1"); got != "6" {
		t.Errorf("C1 = %q, want 6", got)
	}
	if got := shown(t, s, "A1"); got != "#CIRC!" {
		t.Errorf("A1 should still be its own cycle: %q", got)
	}
}

func refFor(t *testing.T, name string) Ref {
	t.Helper()
	ref, err := ParseRef(name)
	if err != nil {
		t.Fatalf("ParseRef(%q): %v", name, err)
	}
	return ref
}

// evalLog records which formula cells were evaluated.
type evalLog map[string]int

func (l evalLog) list() []string {
	names := make([]string, 0, len(l))
	for n := range l {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func countingSheet(t *testing.T) (*Sheet, evalLog) {
	t.Helper()
	log := evalLog{}
	s := New()
	s.onEval = func(ref Ref) { log[ref.String()]++ }
	return s, log
}

func TestRecalcOnlyTouchesDependents(t *testing.T) {
	s, log := countingSheet(t)
	put(t, s, map[string]string{
		"A1": "1",
		"B1": "=A1+1",
		"C1": "=B1*2",
		"D1": "=100",
		"E1": "=SUM(A1:C1)",
		"F1": "=D1+1",
		"G1": "=42",
	})
	for _, name := range []string{"A1", "B1", "C1", "D1", "E1", "F1", "G1"} {
		shown(t, s, name)
	}
	if got := shown(t, s, "E1"); got != "7" {
		t.Fatalf("E1 = %q, want 7", got)
	}

	// Changing A1 must recalculate B1, C1 and E1, and nothing else.
	for k := range log {
		delete(log, k)
	}
	s.Set(refFor(t, "A1"), "2")
	for _, name := range []string{"B1", "C1", "E1", "D1", "F1", "G1"} {
		shown(t, s, name)
	}
	if got, want := strings.Join(log.list(), ","), "B1,C1,E1"; got != want {
		t.Errorf("recalculated %q, want %q", got, want)
	}
	if got := shown(t, s, "E1"); got != "11" { // 2 + 3 + 6
		t.Errorf("E1 = %q, want 11", got)
	}

	// A change with no dependents recalculates just that cell.
	for k := range log {
		delete(log, k)
	}
	s.Set(refFor(t, "G1"), "=43")
	shown(t, s, "G1")
	shown(t, s, "E1")
	if got, want := strings.Join(log.list(), ","), "G1"; got != want {
		t.Errorf("recalculated %q, want %q", got, want)
	}

	// A change inside a range reaches the formulas that use the range.
	for k := range log {
		delete(log, k)
	}
	s.Set(refFor(t, "A2"), "99") // inside the empty part? no: E1 sums A1:C1
	s.Set(refFor(t, "C2"), "99")
	shown(t, s, "E1")
	if got := strings.Join(log.list(), ","); got != "" {
		t.Errorf("a change outside E1's range recalculated %q", got)
	}
}

func TestFormulaTextIsKeptBesideItsValue(t *testing.T) {
	s := New()
	s.Set(Ref{0, 0}, "=1+2")
	if got := s.Get(Ref{0, 0}); got != "=1+2" {
		t.Errorf("raw text = %q, want the formula itself", got)
	}
	if got := shown(t, s, "A1"); got != "3" {
		t.Errorf("displayed = %q, want 3", got)
	}
	// Typing over a formula with a number takes its dependents along.
	s.Set(Ref{1, 0}, "=A1*10")
	if got := shown(t, s, "B1"); got != "30" {
		t.Fatalf("B1 = %q, want 30", got)
	}
	s.Set(Ref{0, 0}, "7")
	if got := shown(t, s, "B1"); got != "70" {
		t.Errorf("after replacing the formula B1 = %q, want 70", got)
	}
	s.Clear(Ref{0, 0})
	if got := shown(t, s, "B1"); got != "0" {
		t.Errorf("after clearing A1, B1 = %q, want 0", got)
	}
}

func TestOnlyLeadingEqualsMakesAFormula(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "1+2",
		"A2": " =1+2",
		"A3": "text = 1+2",
	})
	for _, c := range []struct{ name, want string }{{"A1", "1+2"}, {"A2", " =1+2"}, {"A3", "text = 1+2"}} {
		if got := shown(t, s, c.name); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDisplayAlignment(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "=1+2",
		"A2": `="text"`,
		"A3": "=1/0",
		"A4": "plain",
		"A5": "=1=1",
	})
	for _, c := range []struct {
		name string
		want Align
	}{
		{"A1", AlignRight}, {"A2", AlignLeft}, {"A3", AlignLeft},
		{"A4", AlignLeft}, {"A5", AlignLeft}, {"A6", AlignLeft},
	} {
		if _, got := s.Display(refFor(t, c.name)); got != c.want {
			t.Errorf("%s align = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNumberFormatting(t *testing.T) {
	cases := []struct {
		formula string
		want    string
	}{
		{"=1+1", "2"},
		{"=2/2", "1"},
		{"=-0", "0"},
		{"=0*-1", "0"},
		{"=1/8", "0.125"},
		{"=1000000", "1000000"},
		{"=1e21", "1e+21"},
		{"=123456789012345678", "123456789012345680"},
		{"=2/3", "0.666666666666667"},
	}
	for _, c := range cases {
		s := New()
		s.Set(Ref{0, 0}, c.formula)
		if got := shown(t, s, "A1"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestDeepChainsAndNesting(t *testing.T) {
	// A long chain of formulas recalculates without running out of stack: the
	// dependency walk keeps its own stack, so depth is the sheet's business.
	s := New()
	s.Set(Ref{0, 0}, "1")
	for row := 1; row < 400; row++ {
		s.Set(Ref{0, row}, "=A"+itoa(row)+"+1")
	}
	if got := shown(t, s, "A400"); got != "400" {
		t.Errorf("end of the chain = %q, want 400", got)
	}
	// Changing the head ripples all the way down.
	s.Set(Ref{0, 0}, "100")
	if got := shown(t, s, "A400"); got != "499" {
		t.Errorf("after the change the chain ends at %q, want 499", got)
	}

	// A running total filled down a column much deeper than the old recursion
	// limit still comes out right, first look and after a change. A column
	// holds 9999 rows, so the chain snakes across columns to get to 20,000.
	tall := New()
	at := func(i int) Ref { return Ref{Col: i % MaxCols, Row: i / MaxCols} }
	tall.Set(at(0), "1")
	for i := 1; i < 20000; i++ {
		tall.Set(at(i), "="+at(i-1).String()+"+1")
	}
	last := at(19999)
	if text, _ := tall.Display(last); text != "20000" {
		t.Errorf("20,000 cells deep = %q, want 20000", text)
	}
	tall.Set(at(0), "2")
	if text, _ := tall.Display(last); text != "20001" {
		t.Errorf("after a change, 20,000 cells deep = %q, want 20001", text)
	}

	// Nesting past the parser's limit is an error in the cell, not a panic.
	nested := "=" + strings.Repeat("(", 300) + "1" + strings.Repeat(")", 300)
	n2 := New()
	n2.Set(Ref{0, 0}, nested)
	if got := shown(t, n2, "A1"); got != "#ERROR!" {
		t.Errorf("deep nesting = %q, want #ERROR!", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestAbsoluteRefsParse(t *testing.T) {
	for _, f := range []string{"=$A$1", "=$A1", "=A$1", "=SUM($A$1:$B$2)", "=SUM($A$1:B2)"} {
		s := New()
		put(t, s, map[string]string{"A1": "2", "B2": "3"})
		s.Set(Ref{2, 0}, f)
		if got := shown(t, s, "C1"); strings.HasPrefix(got, "#") {
			t.Errorf("%s = %q, want a value", f, got)
		}
	}
	s := New()
	put(t, s, map[string]string{"A1": "2", "B2": "3"})
	s.Set(Ref{2, 0}, "=SUM($A$1:$B$2)")
	if got := shown(t, s, "C1"); got != "5" {
		t.Errorf("absolute range sum = %q, want 5", got)
	}
}

func TestFormulaNumberValues(t *testing.T) {
	// Value is what other formulas see, not the formatted text.
	s := New()
	put(t, s, map[string]string{"A1": "=1/3"})
	v := s.Value(refFor(t, "A1"))
	if v.Kind != Number || math.Abs(v.Num-1.0/3) > 1e-12 {
		t.Errorf("A1 value = %+v", v)
	}
	if got := shown(t, s, "A1"); got != "0.333333333333333" {
		t.Errorf("A1 shown = %q", got)
	}
	// A number typed into a cell is a number, not text.
	if v := s.Value(refFor(t, "A2")); v.Kind != Empty {
		t.Errorf("empty cell value = %+v", v)
	}
	s.Set(Ref{0, 1}, "12.5")
	if v := s.Value(refFor(t, "A2")); v.Kind != Number || v.Num != 12.5 {
		t.Errorf("typed number = %+v", v)
	}
	s.Set(Ref{0, 2}, "hello")
	if v := s.Value(refFor(t, "A3")); v.Kind != Text || v.Text != "hello" {
		t.Errorf("typed text = %+v", v)
	}
}

func TestRangeDependentsFollowFilledCells(t *testing.T) {
	s := New()
	s.Set(refFor(t, "A1"), "=SUM(B1:B5)")
	if got := shown(t, s, "A1"); got != "0" {
		t.Fatalf("empty range = %q, want 0", got)
	}
	// A cell that appears inside the range later must reach the formula.
	s.Set(refFor(t, "B4"), "7")
	if got := shown(t, s, "A1"); got != "7" {
		t.Errorf("after filling B4, A1 = %q, want 7", got)
	}
	s.Set(refFor(t, "B2"), "3")
	if got := shown(t, s, "A1"); got != "10" {
		t.Errorf("after filling B2, A1 = %q, want 10", got)
	}
	s.Clear(refFor(t, "B2"))
	if got := shown(t, s, "A1"); got != "7" {
		t.Errorf("after clearing B2, A1 = %q, want 7", got)
	}
}

func TestFormulaInsideItsOwnRange(t *testing.T) {
	s := New()
	s.Set(refFor(t, "A2"), "=SUM(A1:A3)")
	if got := shown(t, s, "A2"); got != "#CIRC!" {
		t.Errorf("A2 = %q, want #CIRC!", got)
	}
	s.Set(refFor(t, "B1"), "=SUM(A1:A2)")
	if got := shown(t, s, "B1"); got != "#CIRC!" {
		t.Errorf("a formula reading a looping cell = %q, want #CIRC!", got)
	}
	if got := shown(t, s, "A1"); got != "" {
		t.Errorf("A1 = %q, want it untouched", got)
	}
}

func TestTypedErrorLiterals(t *testing.T) {
	s := New()
	put(t, s, map[string]string{"A1": "0"})
	cases := []struct{ formula, want string }{
		{"=#DIV/0!", "#DIV/0!"},
		{"=#REF!", "#REF!"},
		{"=IF(A1=0,#N/A,1)", "#ERROR!"}, // #N/A is not one of ours
		{"=IF(A1=0,#DIV/0!,1/A1)", "#DIV/0!"},
	}
	for _, c := range cases {
		s.Set(refFor(t, "C1"), c.formula)
		if got := shown(t, s, "C1"); got != c.want {
			t.Errorf("%s = %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestSetTwiceDoesNotLeakDependencies(t *testing.T) {
	s := New()
	put(t, s, map[string]string{"A1": "1", "B1": "2"})
	s.Set(refFor(t, "C1"), "=A1*10")
	if got := shown(t, s, "C1"); got != "10" {
		t.Fatalf("C1 = %q", got)
	}
	s.Set(refFor(t, "C1"), "=B1*10") // no longer reads A1
	if got := shown(t, s, "C1"); got != "20" {
		t.Fatalf("C1 = %q, want 20", got)
	}
	if got := s.dependents[refFor(t, "A1")]; len(got) != 0 {
		t.Errorf("C1 is still listed as reading A1: %v", got)
	}
	// Changing A1 now leaves C1 alone; it still shows B1*10.
	s.Set(refFor(t, "A1"), "99")
	if got := shown(t, s, "C1"); got != "20" {
		t.Errorf("C1 = %q after changing a cell it no longer reads", got)
	}
}

func TestDiamondIsWorkedOutOnce(t *testing.T) {
	// A1 feeds B1 and C1, and both of them feed D1:
	//
	//	A1 -> B1 -\
	//	   -> C1 --> D1
	//
	// The order below is the order the engine works the formulas out in, which
	// the test hook records as each one finishes.
	var order []string
	s := New()
	s.onEval = func(ref Ref) { order = append(order, ref.String()) }
	put(t, s, map[string]string{
		"A1": "1",
		"B1": "=A1+1",
		"C1": "=A1*2",
		"D1": "=B1+C1",
	})
	if got := shown(t, s, "D1"); got != "4" {
		t.Fatalf("D1 = %q, want 4", got)
	}
	order = nil

	// One change at the top of the diamond.
	s.Set(refFor(t, "A1"), "2")
	if got := shown(t, s, "D1"); got != "7" { // (2+1) + (2*2)
		t.Fatalf("D1 = %q, want 7: it used a stale B1 or C1", got)
	}
	if got, want := strings.Join(order, " "), "B1 C1 D1"; got != want {
		t.Errorf("worked out in the order %q, want %q", got, want)
	}
	for _, name := range order {
		if n := strings.Count(strings.Join(order, " "), name); n != 1 {
			t.Errorf("%s was worked out %d times, want once", name, n)
		}
	}

	// Reading settled cells again is a cache hit, not another pass.
	order = nil
	shown(t, s, "D1")
	shown(t, s, "B1")
	shown(t, s, "C1")
	if len(order) != 0 {
		t.Errorf("reading settled cells worked out %q again", order)
	}

	// Asking for D1 before anything else pulls the same way round.
	order = nil
	fresh := New()
	fresh.onEval = func(ref Ref) { order = append(order, ref.String()) }
	put(t, fresh, map[string]string{
		"A1": "1",
		"B1": "=A1+1",
		"C1": "=A1*2",
		"D1": "=B1+C1",
	})
	if got := shown(t, fresh, "D1"); got != "4" {
		t.Fatalf("fresh D1 = %q", got)
	}
	if got, want := strings.Join(order, " "), "B1 C1 D1"; got != want {
		t.Errorf("first look worked out %q, want %q", got, want)
	}
}

// A running total filled down the whole column: the shape that used to hit the
// chain limit. It is kept as a test as well as a benchmark so it cannot break
// quietly.
func TestRunningTotalDownTheColumn(t *testing.T) {
	s := New()
	s.Set(Ref{Col: 0, Row: 0}, "1")
	for row := 1; row < MaxRows; row++ {
		s.Set(Ref{Col: 0, Row: row}, "=A"+itoa(row)+"+1")
	}
	bottom := Ref{Col: 0, Row: MaxRows - 1}
	if text, _ := s.Display(bottom); text != itoa(MaxRows) {
		t.Fatalf("bottom of the column = %q, want %d", text, MaxRows)
	}
	s.Set(Ref{Col: 0, Row: 0}, "2")
	if text, _ := s.Display(bottom); text != itoa(MaxRows+1) {
		t.Errorf("after a change at the top the bottom = %q, want %d", text, MaxRows+1)
	}
	// Only the rows above the change and the cells it feeds are affected: the
	// cells above the cursor that are asked for are already settled.
	if len(s.cache) == 0 {
		t.Errorf("nothing was cached")
	}
}

func BenchmarkRunningTotalColumn(b *testing.B) {
	for i := 0; i < b.N; i++ {
		s := New()
		s.Set(Ref{Col: 0, Row: 0}, "1")
		for row := 1; row < MaxRows; row++ {
			s.Set(Ref{Col: 0, Row: row}, "=A"+itoa(row)+"+1")
		}
		s.Display(Ref{Col: 0, Row: MaxRows - 1})
	}
}

func BenchmarkRunningTotalChain(b *testing.B) {
	for i := 0; i < b.N; i++ {
		s := New()
		at := func(i int) Ref { return Ref{Col: i % MaxCols, Row: i / MaxCols} }
		s.Set(at(0), "1")
		for n := 1; n < 100000; n++ {
			s.Set(at(n), "="+at(n-1).String()+"+1")
		}
		s.Display(at(99999))
	}
}
