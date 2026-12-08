package sheet

import "math"

// funcSpec describes one function: how many arguments it takes and what it
// does with them. Argument counts are checked before the call, so the function
// bodies can rely on them.
type funcSpec struct {
	minArgs, maxArgs int // maxArgs < 0 means no upper limit
	call             func(e *evaluator, args []node) Value
}

// function finds a function by name, which the parser has already upper-cased.
func function(name string) (funcSpec, bool) {
	switch name {
	case "SUM":
		return funcSpec{1, -1, fnSum}, true
	case "AVERAGE":
		return funcSpec{1, -1, fnAverage}, true
	case "MIN":
		return funcSpec{1, -1, fnMin}, true
	case "MAX":
		return funcSpec{1, -1, fnMax}, true
	case "COUNT":
		return funcSpec{1, -1, fnCount}, true
	case "IF":
		return funcSpec{2, 3, fnIf}, true
	case "ROUND":
		return funcSpec{2, 2, fnRound}, true
	case "ABS":
		return funcSpec{1, 1, fnAbs}, true
	case "AND":
		return funcSpec{1, -1, fnAnd}, true
	case "OR":
		return funcSpec{1, -1, fnOr}, true
	case "NOT":
		return funcSpec{1, 1, fnNot}, true
	}
	return funcSpec{}, false
}

func (e *evaluator) evalCall(n *callNode) Value {
	if n.bare {
		return errorValue(ErrName) // a name is not a value; =SUM means nothing
	}
	spec, ok := function(n.name)
	if !ok {
		return errorValue(ErrName)
	}
	if len(n.args) < spec.minArgs || spec.maxArgs >= 0 && len(n.args) > spec.maxArgs {
		return errorValue(ErrValue)
	}
	return spec.call(e, n.args)
}

// eachValue calls fn for every value in the arguments: a range contributes
// each of its cells, anything else is a single value. fn returns false to stop
// early. An error anywhere ends the walk and is returned.
func eachValue(e *evaluator, args []node, fn func(v Value) bool) Value {
	for _, a := range args {
		if r, ok := a.(*rangeNode); ok {
			if err := eachInRange(e, r, fn); err.Kind == ErrorKind {
				return err
			}
			continue
		}
		v := e.eval(a)
		if v.Kind == ErrorKind {
			return v
		}
		if !fn(v) {
			return Value{}
		}
	}
	return Value{}
}

// eachInRange walks the cells of a range in row order. Only filled cells are
// visited, which is what the aggregating functions need and keeps a wide range
// cheap; an error in two cells is always reported from the same one.
func eachInRange(e *evaluator, r *rangeNode, fn func(v Value) bool) Value {
	rng, ok := newRange(r.from.Ref, r.to.Ref)
	if !ok {
		return errorValue(ErrRef)
	}
	for _, ref := range e.refsInRect(rng) {
		v := e.get(ref)
		if v.Kind == ErrorKind {
			return v
		}
		if !fn(v) {
			return Value{}
		}
	}
	return Value{}
}

// eachNumber reads arguments the way SUM and its neighbours do: numbers count,
// a range contributes only its numbers, text is ignored, and TRUE/FALSE count
// as 1 and 0.
func eachNumber(e *evaluator, args []node, fn func(float64)) Value {
	return eachValue(e, args, func(v Value) bool {
		switch v.Kind {
		case Number:
			fn(v.Num)
		case Boolean:
			if v.Bool {
				fn(1)
			} else {
				fn(0)
			}
		}
		return true
	})
}

func fnSum(e *evaluator, args []node) Value {
	total := 0.0
	if err := eachNumber(e, args, func(f float64) { total += f }); err.Kind == ErrorKind {
		return err
	}
	return numberValue(total)
}

func fnAverage(e *evaluator, args []node) Value {
	total, count := 0.0, 0
	if err := eachNumber(e, args, func(f float64) { total += f; count++ }); err.Kind == ErrorKind {
		return err
	}
	if count == 0 {
		return errorValue(ErrDiv0)
	}
	return numberValue(total / float64(count))
}

func fnMin(e *evaluator, args []node) Value { return minMax(e, args, false) }
func fnMax(e *evaluator, args []node) Value { return minMax(e, args, true) }

func minMax(e *evaluator, args []node, wantMax bool) Value {
	seen, best := false, 0.0
	err := eachNumber(e, args, func(f float64) {
		if !seen || (wantMax && f > best) || (!wantMax && f < best) {
			best, seen = f, true
		}
	})
	if err.Kind == ErrorKind {
		return err
	}
	if !seen {
		return numberValue(0) // no numbers at all
	}
	return numberValue(best)
}

func fnCount(e *evaluator, args []node) Value {
	count := 0
	if err := eachNumber(e, args, func(float64) { count++ }); err.Kind == ErrorKind {
		return err
	}
	return numberValue(float64(count))
}

func fnIf(e *evaluator, args []node) Value {
	cond := e.eval(args[0])
	if cond.Kind == ErrorKind {
		return cond
	}
	ok, code := cond.truthy()
	if code != "" {
		return errorValue(code)
	}
	if ok {
		return e.eval(args[1])
	}
	if len(args) == 3 {
		return e.eval(args[2])
	}
	return boolValue(false) // IF with no else branch has nothing to show
}

func fnRound(e *evaluator, args []node) Value {
	f, errValue := numberArg(e, args[0])
	if errValue.Kind == ErrorKind {
		return errValue
	}
	digits, errValue := numberArg(e, args[1])
	if errValue.Kind == ErrorKind {
		return errValue
	}
	d := math.Trunc(digits)
	if d < -15 || d > 15 {
		return errorValue(ErrNum) // finer than a float can hold
	}
	out := roundHalfAway(f, int(d))
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return errorValue(ErrNum)
	}
	return numberValue(out)
}

// numberArg evaluates one argument and reads it as a number.
func numberArg(e *evaluator, n node) (float64, Value) {
	if _, ok := n.(*rangeNode); ok {
		return 0, errorValue(ErrValue)
	}
	v := e.eval(n)
	if v.Kind == ErrorKind {
		return 0, v
	}
	f, code := v.toNumber()
	if code != "" {
		return 0, errorValue(code)
	}
	return f, Value{}
}

func fnAbs(e *evaluator, args []node) Value {
	f, errValue := numberArg(e, args[0])
	if errValue.Kind == ErrorKind {
		return errValue
	}
	return numberValue(math.Abs(f))
}

// logical reads arguments as conditions, ranges included, the way AND and OR
// do. Text is skipped like it is in every other aggregating function, so
// AND(A1:A3) with a note in the middle still answers; empty cells are false.
// The walk stops as soon as the answer cannot change.
func logical(e *evaluator, args []node, all bool) Value {
	var answer Value
	settled, seen := false, false
	err := eachValue(e, args, func(v Value) bool {
		if v.Kind == Text {
			return true
		}
		ok, code := v.truthy()
		if code != "" {
			answer, settled = errorValue(code), true
			return false
		}
		seen = true
		if all && !ok {
			answer, settled = boolValue(false), true
			return false
		}
		if !all && ok {
			answer, settled = boolValue(true), true
			return false
		}
		return true
	})
	if err.Kind == ErrorKind {
		return err
	}
	if settled {
		return answer
	}
	if !seen {
		return errorValue(ErrValue) // nothing among the arguments is a condition
	}
	return boolValue(all)
}

func fnAnd(e *evaluator, args []node) Value { return logical(e, args, true) }
func fnOr(e *evaluator, args []node) Value  { return logical(e, args, false) }

func fnNot(e *evaluator, args []node) Value {
	if _, ok := args[0].(*rangeNode); ok {
		return errorValue(ErrValue)
	}
	v := e.eval(args[0])
	if v.Kind == ErrorKind {
		return v
	}
	ok, code := v.truthy()
	if code != "" {
		return errorValue(code)
	}
	return boolValue(!ok)
}

// roundHalfAway rounds halves away from zero, the way a spreadsheet does:
// ROUND(2.5,0) is 3 and ROUND(-2.5,0) is -3.
func roundHalfAway(f float64, digits int) float64 {
	pow := math.Pow(10, float64(digits))
	scaled := f * pow
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) {
		return f
	}
	r := math.Floor(math.Abs(scaled) + 0.5)
	if scaled < 0 {
		r = -r
	}
	return r / pow
}
