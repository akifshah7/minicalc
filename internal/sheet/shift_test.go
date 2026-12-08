package sheet

import "testing"

func TestTranslateRefs(t *testing.T) {
	cases := []struct {
		text       string
		dCol, dRow int
		want       string
	}{
		// A plain reference moves with the cell it is copied to.
		{"=A1", 0, 1, "=A2"},
		{"=B2*C2", 1, 0, "=C2*D2"},
		{"=B2*C2", 0, 3, "=B5*C5"},
		{"=B2*C2", -1, -1, "=A1*B1"},
		// $ pins a part of a reference so it stays where it is.
		{"=$A$1", 5, 7, "=$A$1"},
		{"=$A1", 0, 2, "=$A3"},
		{"=$A1", 3, 0, "=$A1"},
		{"=A$1", 3, 0, "=D$1"},
		{"=A$1", 0, 4, "=A$1"},
		{"=$B$2+$B2+B$2", 1, 1, "=$B$2+$B3+C$2"},
		// Ranges move end to end, pinned ends included.
		{"=SUM(A1:A3)", 0, 2, "=SUM(A3:A5)"},
		{"=SUM($A$1:$B$2)", 3, 3, "=SUM($A$1:$B$2)"},
		{"=SUM($A1:B$2)", 1, 1, "=SUM($A2:C$2)"},
		{"=SUM(A1:A3)", 0, -1, "=SUM(#REF!)"}, // one end off the top
		// Brackets, operators, numbers and spacing are left alone.
		{"=(A1+A2)*3", 0, 1, "=(A2+A3)*3"},
		{"=1+2", 4, 4, "=1+2"},
		{"=A1/(B2-1)", 5, 0, "=F1/(G2-1)"},
		// Text and names are not references.
		{`=A1&"B2"`, 1, 0, `=B1&"B2"`},
		{`="A1"`, 2, 2, `="A1"`},
		{"=SUM(LOG10(A1),1)", 1, 0, "=SUM(LOG10(B1),1)"},
		{"=SUM(A1,B2)", 0, 1, "=SUM(A2,B3)"},
		// A reference pushed off any edge is #REF!, and says so in the text.
		{"=A1", -1, 0, "=#REF!"},
		{"=A1", 0, -1, "=#REF!"},
		{"=A1", MaxCols, 0, "=#REF!"},
		{"=A9999", 0, 1, "=#REF!"},
		{"=A1+1", 0, -1, "=#REF!+1"},
		{"=$A$1", -5, -5, "=$A$1"}, // pinned, so it cannot fall off
		// Nothing but a formula is translated.
		{"42", 5, 5, "42"},
		{"hello", 5, 5, "hello"},
		{"", 5, 5, ""},
	}
	for _, c := range cases {
		if got := Translate(c.text, c.dCol, c.dRow); got != c.want {
			t.Errorf("Translate(%q, %d, %d) = %q, want %q", c.text, c.dCol, c.dRow, got, c.want)
		}
	}
}

func TestTranslateKeepsTheValue(t *testing.T) {
	// Moving a formula and asking the moved copy for its value gives what the
	// original gives from its own row: that is what copying down means.
	s := New()
	put(t, s, map[string]string{
		"A1": "1", "A2": "2", "A3": "3",
		"B1": "10", "B2": "20", "B3": "30",
	})
	s.Set(refFor(t, "C1"), "=A1+B1")
	for row := 1; row < 3; row++ {
		s.Set(Ref{Col: 2, Row: row}, Translate(s.Get(Ref{Col: 2, Row: 0}), 0, row))
	}
	for _, c := range []struct{ name, want string }{
		{"C1", "11"}, {"C2", "22"}, {"C3", "33"},
	} {
		if got := shown(t, s, c.name); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
	if got := s.Get(refFor(t, "C3")); got != "=A3+B3" {
		t.Errorf("C3 holds %q, want =A3+B3", got)
	}
}

func TestCopyPasteBlock(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "1", "B1": "2",
		"A2": "3", "B2": "=A2*10",
	})
	block := s.CopyBlock(refFor(t, "A1"), refFor(t, "B2"))
	if block.W != 2 || block.H != 2 {
		t.Fatalf("block is %dx%d, want 2x2", block.W, block.H)
	}
	s.PasteBlock(block, refFor(t, "D5"))
	for _, c := range []struct{ name, want string }{
		{"D5", "1"}, {"E5", "2"}, {"D6", "3"}, {"E6", "=D6*10"},
	} {
		if got := s.Get(refFor(t, c.name)); got != c.want {
			t.Errorf("%s holds %q, want %q", c.name, got, c.want)
		}
	}
	if got := shown(t, s, "E6"); got != "30" {
		t.Errorf("the pasted formula works out to %q, want 30", got)
	}
	// The source is untouched.
	if got := s.Get(refFor(t, "B2")); got != "=A2*10" {
		t.Errorf("the source moved: B2 = %q", got)
	}
}

func TestPasteKeepsAbsolutesAndBreaksEdges(t *testing.T) {
	s := New()
	put(t, s, map[string]string{"B2": "7"})
	s.Set(refFor(t, "A1"), "=$B$2+B2")
	s.PasteBlock(s.CopyBlock(refFor(t, "A1"), refFor(t, "A1")), refFor(t, "A4"))
	if got := s.Get(refFor(t, "A4")); got != "=$B$2+B5" {
		t.Errorf("A4 holds %q, want =$B$2+B5", got)
	}
	if got := shown(t, s, "A4"); got != "7" {
		t.Fatalf("A4 = %q, want 7 (B5 is empty)", got)
	}
	// Copied from B2 and pasted one column left and one row up: the relative
	// reference falls off the sheet, and the $ one does not.
	put(t, s, map[string]string{"B2": "=$C$1+A2"})
	s.PasteBlock(s.CopyBlock(refFor(t, "B2"), refFor(t, "B2")), refFor(t, "A1"))
	if got := s.Get(refFor(t, "A1")); got != "=$C$1+#REF!" {
		t.Errorf("A1 holds %q, want =$C$1+#REF!", got)
	}
	if got := shown(t, s, "A1"); got != "#REF!" {
		t.Errorf("A1 = %q, want #REF!", got)
	}
}

func TestPastePastTheEdgeDropsCells(t *testing.T) {
	s := New()
	put(t, s, map[string]string{"A1": "1", "A2": "2", "B1": "x", "B2": "y"})
	block := s.CopyBlock(refFor(t, "A1"), refFor(t, "B2"))
	last := Ref{Col: MaxCols - 1, Row: MaxRows - 1}
	s.PasteBlock(block, last)
	if got := s.Get(last); got != "1" {
		t.Errorf("bottom right = %q, want 1", got)
	}
	if got := s.Len(); got != 5 {
		t.Errorf("sheet holds %d cells, want 5 (the rest of the block falls off)", got)
	}
}

func TestFillDown(t *testing.T) {
	s := New()
	put(t, s, map[string]string{
		"A1": "Item", "B1": "Price", "C1": "Cost",
		"A2": "a", "B2": "2", "C2": "=B2*2",
	})
	// Select C2:D3 and fill: each column carries its own top formula down.
	s.Set(refFor(t, "C3"), "")
	s.Set(refFor(t, "D2"), "=B2+1")
	filled := s.FillDown(refFor(t, "C2"), refFor(t, "D3"))
	if filled != 2 {
		t.Errorf("filled %d cells, want 2", filled)
	}
	if got := s.Get(refFor(t, "C3")); got != "=B3*2" {
		t.Errorf("C3 holds %q, want =B3*2", got)
	}
	if got := s.Get(refFor(t, "D3")); got != "=B3+1" {
		t.Errorf("D3 holds %q, want =B3+1", got)
	}
	// Filling a single row fills nothing below it.
	if got := s.FillDown(refFor(t, "C2"), refFor(t, "D2")); got != 0 {
		t.Errorf("single row filled %d cells, want 0", got)
	}
	// Text and numbers are copied as they are.
	s.FillDown(refFor(t, "A1"), refFor(t, "A3"))
	if got := s.Get(refFor(t, "A2")); got != "Item" {
		t.Errorf("A2 holds %q, want the text copied", got)
	}
}

func TestFormulaShapeSurvivesACopy(t *testing.T) {
	// The spacing and brackets a person typed are not remembered, but the
	// meaning is: brackets are re-added only where they are needed, and a
	// function name that ends in digits is not read as a cell.
	cases := []struct{ text, want string }{
		{"=A1*B1", "=A2*B2"},
		{"=(A1+B1)*2", "=(A2+B2)*2"},
		{"=A1+B1*2", "=A2+B2*2"},
		{"=A1/(B1-1)", "=A2/(B2-1)"},
		{"=  A1  +  2 ", "=A2+2"},
		{"=SUM( A1 , B1 )", "=SUM(A2,B2)"},
		{"=A1-(-B1)", "=A2--B2"}, // reads back the same way round
		{"=2^3^2", "=2^3^2"},
		{"=A1<>B1", "=A2<>B2"},
	}
	for _, c := range cases {
		if got := Translate(c.text, 0, 1); got != c.want {
			t.Errorf("Translate(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	// A name ending in digits stays a name.
	s := New()
	s.Set(refFor(t, "C1"), "=SUM(LOG10(A1),1)")
	if got := Translate(s.Get(refFor(t, "C1")), 1, 0); got != "=SUM(LOG10(B1),1)" {
		t.Errorf("LOG10 was rewritten as %q", got)
	}
}
