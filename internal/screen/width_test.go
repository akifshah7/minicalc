package screen

import "testing"

func TestRuneWidth(t *testing.T) {
	cases := map[rune]int{
		'a':      1,
		'\t':     0,
		'é':      1, // U+00E9, precomposed: one column
		'ß':      1,
		'─':      1, // box drawing is narrow
		'ｱ':      1, // halfwidth katakana
		'日':      2,
		'本':      2,
		'語':      2,
		'あ':      2,
		'한':      2,
		'，':      2, // fullwidth comma
		'　':      2, // ideographic space
		'😀':      2, // U+1F600
		'✅':      2, // U+2705
		'\u0301': 0, // combining acute accent
		'\u200d': 0, // zero width joiner
		'\ufe0f': 0, // variation selector
	}
	for r, want := range cases {
		if got := RuneWidth(r); got != want {
			t.Errorf("RuneWidth(%q U+%04X) = %d, want %d", r, r, got, want)
		}
	}
}

func TestStringWidth(t *testing.T) {
	cases := map[string]int{
		"":          0,
		"abc":       3,
		"café":      4,
		"日本語":       6,
		"a日b":       4,
		"😀😀":        4,
		"e\u0301":   1, // e + combining accent
		"日本語 and é": 12,
	}
	for s, want := range cases {
		if got := StringWidth(s); got != want {
			t.Errorf("StringWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		s     string
		width int
		want  string
	}{
		{"abcdef", 4, "abcd"},
		{"abc", 10, "abc"},
		{"日本語", 6, "日本語"},
		{"日本語", 5, "日本"}, // the third rune would only half fit
		{"a日本", 3, "a日"}, // exactly three columns
		{"a日本", 2, "a"},  // no half rune
		{"abc", 0, ""},
		{"café", 3, "caf"},
		{"", 5, ""},
	}
	for _, c := range cases {
		if got := Truncate(c.s, c.width); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.s, c.width, got, c.want)
		}
		if w := StringWidth(Truncate(c.s, c.width)); w > c.width {
			t.Errorf("Truncate(%q, %d) is %d columns wide", c.s, c.width, w)
		}
	}
}
