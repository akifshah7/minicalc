package sheet

import (
	"math"
	"strconv"
	"strings"
)

// Kind is what a cell evaluates to.
type Kind int

const (
	Empty Kind = iota
	Number
	Text
	Boolean
	ErrorKind
)

// The error values a cell can show. They are displayed by the grid and pass
// through any formula that uses the cell, the way a spreadsheet does.
const (
	ErrDiv0  = "#DIV/0!" // a division by zero, or an average with nothing in it
	ErrRef   = "#REF!"   // a reference outside the grid
	ErrValue = "#VALUE!" // a value of the wrong kind, or a wrong number of arguments
	ErrName  = "#NAME?"  // a function or name the program does not know
	ErrNum   = "#NUM!"   // a result that is not a finite number
	ErrParse = "#ERROR!" // the formula could not be read at all
	ErrCirc  = "#CIRC!"  // a formula that depends on itself
)

// Value is what a cell holds once formulas are worked out: a number, text, a
// boolean, an error, or nothing at all.
type Value struct {
	Kind Kind
	Num  float64
	Text string // the text, or the error code when Kind is ErrorKind
	Bool bool
}

func numberValue(f float64) Value { return Value{Kind: Number, Num: f} }
func textValue(s string) Value    { return Value{Kind: Text, Text: s} }
func boolValue(b bool) Value      { return Value{Kind: Boolean, Bool: b} }

// parseNumber reads text as a number, reporting whether it is one.
func parseNumber(text string) (float64, bool) {
	f, err := strconv.ParseFloat(text, 64)
	return f, err == nil
}

func errorValue(code string) Value {
	return Value{Kind: ErrorKind, Text: code}
}

// String renders the value the way a cell shows it.
func (v Value) String() string {
	switch v.Kind {
	case Number:
		return formatNumber(v.Num)
	case Text, ErrorKind:
		return v.Text
	case Boolean:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	}
	return ""
}

// formatNumber prints a result the way a spreadsheet shows it: no trailing
// zeros, no exponent for the sizes a cell can hold anyway, at most fifteen
// significant digits so that 0.1+0.2 shows as 0.3.
func formatNumber(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return ErrNum
	}
	if f == 0 {
		f = 0 // drop the sign of a negative zero
	}
	s := strconv.FormatFloat(f, 'g', 15, 64)
	if strings.ContainsAny(s, "eE") {
		if plain := strconv.FormatFloat(f, 'f', -1, 64); len(plain) <= 20 {
			return plain
		}
	}
	return s
}

// toNumber reads a value for arithmetic: empty counts as zero, TRUE as 1, and
// text that looks like a number as that number. The returned code is the error
// to show instead, or "" when the value converted.
func (v Value) toNumber() (float64, string) {
	switch v.Kind {
	case Empty:
		return 0, ""
	case Number:
		return v.Num, ""
	case Boolean:
		if v.Bool {
			return 1, ""
		}
		return 0, ""
	case ErrorKind:
		return 0, v.Text
	case Text:
		if IsNumber(v.Text) {
			f, err := strconv.ParseFloat(v.Text, 64)
			if err == nil {
				return f, ""
			}
		}
	}
	return 0, ErrValue
}

// toText reads a value for joining: numbers are printed the way a cell shows
// them, a boolean as TRUE/FALSE and an empty cell as nothing.
func (v Value) toText() (string, string) {
	switch v.Kind {
	case Empty:
		return "", ""
	case Text:
		return v.Text, ""
	case ErrorKind:
		return "", v.Text
	}
	return v.String(), ""
}

// truthy reads a value as a condition. Text cannot be one, which is what
// IF("x",...) reports.
func (v Value) truthy() (bool, string) {
	switch v.Kind {
	case Empty:
		return false, ""
	case Boolean:
		return v.Bool, ""
	case Number:
		return v.Num != 0, ""
	case ErrorKind:
		return false, v.Text
	}
	return false, ErrValue
}

// compareValues orders two values for the comparison operators. Numbers sort
// before text and text before booleans, the way a spreadsheet ranks them; an
// empty cell compares as 0, "" or FALSE depending on what it is compared with.
func compareValues(a, b Value) int {
	ra, rb := valueRank(a), valueRank(b)
	if ra != rb {
		return sign(ra - rb)
	}
	switch ra {
	case 0:
		return cmpFloat(numberOf(a), numberOf(b))
	case 1:
		return strings.Compare(a.Text, b.Text)
	case 2:
		if a.Bool == b.Bool {
			return 0
		}
		if !a.Bool {
			return -1
		}
		return 1
	}
	return 0
}

// valueRank puts values in the order comparisons use: numbers (and empty
// cells) first, then text, then booleans.
func valueRank(v Value) int {
	switch v.Kind {
	case Number, Empty:
		return 0
	case Text:
		return 1
	case Boolean:
		return 2
	}
	return 3
}

func numberOf(v Value) float64 {
	if v.Kind == Number {
		return v.Num
	}
	return 0
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
