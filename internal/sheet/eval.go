package sheet

import (
	"math"
)

// evaluator works out one formula. Values are read through get, which is the
// sheet's already-recalculated value for a cell, so evaluation itself never
// reaches back into the recalculation: the order comes from the dependency
// walk, not from nested evaluation.
type evaluator struct {
	get        func(Ref) Value
	refsInRect func(Range) []Ref // the filled cells of a range, in row order
}

func (e *evaluator) eval(n node) Value {
	switch n := n.(type) {
	case *numNode:
		return numberValue(n.val)
	case *strNode:
		return textValue(n.val)
	case *boolNode:
		return boolValue(n.val)
	case *errNode:
		return errorValue(n.code)
	case *refNode:
		if !n.ref.Ref.Valid() {
			return errorValue(ErrRef)
		}
		return e.get(n.ref.Ref)
	case *rangeNode:
		// Only a function that aggregates can look inside a range.
		return errorValue(ErrValue)
	case *unaryNode:
		return e.evalUnary(n)
	case *binaryNode:
		return e.evalBinary(n)
	case *callNode:
		return e.evalCall(n)
	}
	return errorValue(ErrParse)
}

func (e *evaluator) evalUnary(n *unaryNode) Value {
	v := e.eval(n.x)
	if v.Kind == ErrorKind {
		return v
	}
	f, code := v.toNumber()
	if code != "" {
		return errorValue(code)
	}
	if n.op == "-" {
		f = -f
	}
	return numberValue(f)
}

func (e *evaluator) evalBinary(n *binaryNode) Value {
	l, r := e.eval(n.l), e.eval(n.r)
	if l.Kind == ErrorKind {
		return l
	}
	if r.Kind == ErrorKind {
		return r
	}
	switch n.op {
	case "&":
		ls, lc := l.toText()
		rs, rc := r.toText()
		if lc != "" {
			return errorValue(lc)
		}
		if rc != "" {
			return errorValue(rc)
		}
		return textValue(ls + rs)
	case "=", "<>", "<", "<=", ">", ">=":
		c := compareValues(l, r)
		switch n.op {
		case "=":
			return boolValue(c == 0)
		case "<>":
			return boolValue(c != 0)
		case "<":
			return boolValue(c < 0)
		case "<=":
			return boolValue(c <= 0)
		case ">":
			return boolValue(c > 0)
		default:
			return boolValue(c >= 0)
		}
	}
	lf, lc := l.toNumber()
	if lc != "" {
		return errorValue(lc)
	}
	rf, rc := r.toNumber()
	if rc != "" {
		return errorValue(rc)
	}
	return arithmetic(n.op, lf, rf)
}

// arithmetic applies an operator to two numbers and reports what a spreadsheet
// reports when the result makes no sense.
func arithmetic(op string, l, r float64) Value {
	var f float64
	switch op {
	case "+":
		f = l + r
	case "-":
		f = l - r
	case "*":
		f = l * r
	case "/":
		if r == 0 {
			return errorValue(ErrDiv0)
		}
		f = l / r
	case "^":
		f = math.Pow(l, r)
	default:
		return errorValue(ErrParse)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return errorValue(ErrNum) // 0^0 is 1, but a negative base's fraction is NaN
	}
	return numberValue(f)
}
