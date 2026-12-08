package sheet

import "testing"

func TestColName(t *testing.T) {
	cases := []struct {
		col  int
		want string
	}{
		{0, "A"}, {1, "B"}, {25, "Z"}, {26, "AA"}, {27, "AB"},
		{51, "AZ"}, {52, "BA"}, {701, "ZZ"},
	}
	for _, c := range cases {
		if got := ColName(c.col); got != c.want {
			t.Errorf("ColName(%d) = %q, want %q", c.col, got, c.want)
		}
	}
}

func TestColNameParseRoundTrip(t *testing.T) {
	for col := 0; col < MaxCols; col++ {
		got, err := ParseCol(ColName(col))
		if err != nil {
			t.Fatalf("ParseCol(%q): %v", ColName(col), err)
		}
		if got != col {
			t.Fatalf("round trip of column %d gave %d", col, got)
		}
	}
}

func TestParseRef(t *testing.T) {
	good := map[string]Ref{
		"A1":   {0, 0},
		"B3":   {1, 2},
		"Z100": {25, 99},
		"AA10": {26, 9},
		"zz1":  {701, 0},
		" a1 ": {0, 0},
	}
	for in, want := range good {
		got, err := ParseRef(in)
		if err != nil {
			t.Fatalf("ParseRef(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseRef(%q) = %v, want %v", in, got, want)
		}
	}
	bad := []string{"", "A", "1", "A0", "0A", "A-1", "A1B", "A+1", "AAA1", "A10000", "ZZ1x", "!"}
	for _, in := range bad {
		if got, err := ParseRef(in); err == nil {
			t.Errorf("ParseRef(%q) = %v, want an error", in, got)
		}
	}
}

func TestRefString(t *testing.T) {
	cases := map[Ref]string{{0, 0}: "A1", {1, 2}: "B3", {26, 9}: "AA10", {701, 9998}: "ZZ9999"}
	for ref, want := range cases {
		if got := ref.String(); got != want {
			t.Errorf("%v.String() = %q, want %q", ref, got, want)
		}
		if back, err := ParseRef(want); err != nil || back != ref {
			t.Errorf("ParseRef(%q) = %v, %v; want %v", want, back, err, ref)
		}
	}
}

func TestSheetSetGetClear(t *testing.T) {
	s := New()
	if got := s.Get(Ref{0, 0}); got != "" {
		t.Fatalf("empty sheet returned %q", got)
	}
	s.Set(Ref{0, 0}, "hello")
	s.Set(Ref{1, 2}, "42")
	if s.Get(Ref{0, 0}) != "hello" || s.Get(Ref{1, 2}) != "42" {
		t.Fatalf("values not stored: %q %q", s.Get(Ref{0, 0}), s.Get(Ref{1, 2}))
	}
	if s.Len() != 2 {
		t.Errorf("Len() = %d, want 2", s.Len())
	}
	s.Set(Ref{0, 0}, "")
	if s.Get(Ref{0, 0}) != "" || s.Len() != 1 {
		t.Errorf("setting empty text did not clear the cell")
	}
	s.Clear(Ref{1, 2})
	if s.Len() != 0 {
		t.Errorf("Clear left %d cells", s.Len())
	}
}

func TestLastColInRow(t *testing.T) {
	s := New()
	if _, ok := s.LastColInRow(0); ok {
		t.Errorf("empty row reported a last column")
	}
	s.Set(Ref{0, 0}, "a")
	s.Set(Ref{5, 0}, "b")
	s.Set(Ref{9, 1}, "c")
	if col, ok := s.LastColInRow(0); !ok || col != 5 {
		t.Errorf("LastColInRow(0) = %d, %v; want 5, true", col, ok)
	}
	if col, ok := s.LastColInRow(1); !ok || col != 9 {
		t.Errorf("LastColInRow(1) = %d, %v; want 9, true", col, ok)
	}
}

func TestIsNumber(t *testing.T) {
	numbers := []string{"0", "42", "-7", "3.5", ".5", "1e3", "-2.5E-4", "0012"}
	texts := []string{"", " ", " 42", "42 ", "abc", "12a", "NaN", "Inf", "1,000", "=1+1"}
	for _, s := range numbers {
		if !IsNumber(s) {
			t.Errorf("IsNumber(%q) = false, want true", s)
		}
	}
	for _, s := range texts {
		if IsNumber(s) {
			t.Errorf("IsNumber(%q) = true, want false", s)
		}
	}
}

func TestAlignFor(t *testing.T) {
	if got := AlignFor("12.5"); got != AlignRight {
		t.Errorf("AlignFor(number) = %v, want right", got)
	}
	if got := AlignFor("hello"); got != AlignLeft {
		t.Errorf("AlignFor(text) = %v, want left", got)
	}
	if got := AlignFor(""); got != AlignLeft {
		t.Errorf("AlignFor(empty) = %v, want left", got)
	}
}

func TestJumpAcrossBlocks(t *testing.T) {
	s := New()
	for _, ref := range []string{"A1", "B1", "A3", "B3", "D5"} {
		r, err := ParseRef(ref)
		if err != nil {
			t.Fatal(err)
		}
		s.Set(r, "x")
	}
	at := func(name string) Ref {
		r, err := ParseRef(name)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	cases := []struct {
		from       string
		dCol, dRow int
		want       string
		ok         bool
	}{
		{"A1", 1, 0, "B1", true},   // end of the run to the right
		{"B1", 1, 0, "B1", false},  // nothing further right
		{"B1", -1, 0, "A1", true},  // back over the run
		{"A1", 0, 1, "A3", true},   // past the gap in the column
		{"A3", 0, 1, "A3", false},  // nothing below
		{"A1", -1, 0, "A1", false}, // nothing to the left
		{"D5", -1, 0, "D5", false}, // an isolated cell stays put
		{"A1", 0, 0, "A1", false},  // no direction at all
		{"A1", 1, 1, "A1", false},  // two directions at once
	}
	for _, c := range cases {
		got, ok := s.Jump(at(c.from), c.dCol, c.dRow)
		if got.String() != c.want || ok != c.ok {
			t.Errorf("Jump(%s, %d, %d) = %s, %v; want %s, %v",
				c.from, c.dCol, c.dRow, got, ok, c.want, c.ok)
		}
	}
}
