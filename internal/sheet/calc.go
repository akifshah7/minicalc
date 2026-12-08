package sheet

import (
	"sort"
)

// smallRect is the size up to which a range is walked cell by cell instead of
// being collected from the filled cells of the sheet.
const smallRect = 1024

// program is a parsed formula and the cells it reads.
type program struct {
	ast  node
	code string // the error to show when the formula could not be parsed
	refs []Ref  // single references, for the reverse index
	rngs []Range
}

// rangeDep records that a formula cell reads a range, which the reverse index
// cannot list cell by cell without paying for the whole area.
type rangeDep struct {
	r    Range
	cell Ref
}

// formula state on a Sheet:
//
//	prog       parsed formulas, one entry per cell whose text starts with =
//	cache      the value each formula had when it was last worked out
//	visiting   the formulas on the stack right now, which is how a loop is seen
//	dependents which formula cells read a given cell
//	rangeDeps  the same for ranges
//
// Set and Clear drop the cache of a cell and of everything that reads it,
// following dependents, and nothing else: the rest of the sheet keeps its
// values. Values are then worked out again on the way to the screen.

// isFormula reports whether raw text is a formula.
func isFormula(text string) bool {
	return len(text) > 0 && text[0] == '='
}

// compile parses the cell's current text (or forgets it) and puts the cell in
// the reverse index where its dependencies belong.
func (s *Sheet) compile(ref Ref) {
	s.forget(ref)
	text := s.cells[ref]
	if !isFormula(text) {
		return
	}
	p := &program{}
	if ast, err := parseFormula(text[1:]); err != nil {
		p.code = ErrParse
	} else {
		p.ast = ast
		collectDeps(ast, &p.refs, &p.rngs)
	}
	s.prog[ref] = p
	for _, dep := range p.refs {
		s.addDependent(dep, ref)
	}
	for _, r := range p.rngs {
		s.rangeDeps = append(s.rangeDeps, rangeDep{r: r, cell: ref})
	}
}

// forget removes a cell's program and its entries in the reverse index.
func (s *Sheet) forget(ref Ref) {
	old, ok := s.prog[ref]
	if !ok {
		return
	}
	for _, dep := range old.refs {
		if set := s.dependents[dep]; set != nil {
			delete(set, ref)
			if len(set) == 0 {
				delete(s.dependents, dep)
			}
		}
	}
	if len(old.rngs) > 0 {
		kept := s.rangeDeps[:0]
		for _, rd := range s.rangeDeps {
			if rd.cell != ref {
				kept = append(kept, rd)
			}
		}
		s.rangeDeps = kept
	}
	delete(s.prog, ref)
}

func (s *Sheet) addDependent(dep, cell Ref) {
	set := s.dependents[dep]
	if set == nil {
		set = make(map[Ref]struct{})
		s.dependents[dep] = set
	}
	set[cell] = struct{}{}
}

// invalidate drops the computed values of ref and of everything that reads it,
// directly or through a range, and of everything that reads those in turn.
func (s *Sheet) invalidate(ref Ref) {
	seen := map[Ref]struct{}{ref: {}}
	queue := []Ref{ref}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		delete(s.cache, cur)
		for d := range s.dependents[cur] {
			if _, ok := seen[d]; !ok {
				seen[d] = struct{}{}
				queue = append(queue, d)
			}
		}
		for _, rd := range s.rangeDeps {
			if !rd.r.Contains(cur) {
				continue
			}
			if _, ok := seen[rd.cell]; !ok {
				seen[rd.cell] = struct{}{}
				queue = append(queue, rd.cell)
			}
		}
	}
}

// Value is what a cell holds: a formula is worked out (and cached) the first
// time it is asked for after a change.
func (s *Sheet) Value(ref Ref) Value {
	if !ref.Valid() {
		return errorValue(ErrRef)
	}
	if v, ok := s.cache[ref]; ok {
		return v
	}
	raw := s.cells[ref]
	if raw == "" {
		return Value{Kind: Empty}
	}
	if !isFormula(raw) {
		return literalValue(raw)
	}
	s.evaluate(ref)
	if v, ok := s.cache[ref]; ok {
		return v
	}
	return errorValue(ErrParse)
}

// graphFrame is one formula held open while its dependencies are worked out:
// the cells it reads, and how many of them have been dealt with.
type graphFrame struct {
	ref  Ref
	deps []Ref
	next int
}

// evaluate works out ref, and everything ref reads, once each. It walks the
// dependencies with a stack of its own rather than by calling itself, so a
// running total filled down a column is as deep as the sheet, not as deep as
// the Go stack: the order comes out of the walk (a cell is appended after all
// the cells it reads have been), and the formulas are then evaluated in that
// order against values that are already there.
//
// A reference back to a formula that is still open is a loop; that formula and
// everything above it on the stack report #CIRC!, and theirs reads get it by
// the ordinary rule that an error travels.
func (s *Sheet) evaluate(start Ref) {
	state := map[Ref]int{} // 0 unseen, 1 open, 2 worked out
	open := map[Ref]int{}  // ref -> its place in the stack
	cyclic := map[Ref]bool{}
	order := make([]Ref, 0, 16)
	stack := make([]graphFrame, 0, 16)

	push := func(ref Ref) {
		p := s.prog[ref]
		if p == nil { // a formula that Set has not seen yet
			s.compile(ref)
			p = s.prog[ref]
		}
		var deps []Ref
		if p != nil {
			deps = s.depsOf(p)
		}
		state[ref] = 1
		open[ref] = len(stack)
		stack = append(stack, graphFrame{ref: ref, deps: deps})
	}
	push(start)

	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.next < len(f.deps) {
			dep := f.deps[f.next]
			f.next++
			switch {
			case state[dep] == 1: // still open: a loop through dep
				for i := open[dep]; i < len(stack); i++ {
					cyclic[stack[i].ref] = true
				}
			case state[dep] == 2, !isFormula(s.cells[dep]):
				// already worked out, or not a formula to pull
			default:
				if _, cached := s.cache[dep]; cached {
					continue // already fresh
				}
				push(dep)
			}
			continue
		}
		// Everything it reads has been dealt with.
		ref := f.ref
		stack = stack[:len(stack)-1]
		delete(open, ref)
		state[ref] = 2
		order = append(order, ref)
	}

	for _, ref := range order {
		if _, cached := s.cache[ref]; cached {
			continue
		}
		var v Value
		if cyclic[ref] {
			v = errorValue(ErrCirc)
		} else {
			v = s.evalProgram(ref)
		}
		s.cache[ref] = v
		if s.onEval != nil {
			s.onEval(ref)
		}
	}
}

// depsOf lists the cells a formula reads: its references, and the filled cells
// of each range it uses. The slice is fresh, so callers may keep it.
func (s *Sheet) depsOf(p *program) []Ref {
	if len(p.rngs) == 0 {
		return p.refs
	}
	deps := make([]Ref, 0, len(p.refs)+8)
	deps = append(deps, p.refs...)
	for _, r := range p.rngs {
		deps = append(deps, s.refsInRect(r)...)
	}
	return deps
}

// evalProgram works out one formula against values that are already settled:
// every cell it reads is either in the cache or not a formula, so this never
// walks a dependency itself.
func (s *Sheet) evalProgram(ref Ref) Value {
	p, ok := s.prog[ref]
	if !ok || p == nil {
		return errorValue(ErrParse)
	}
	if p.ast == nil {
		return errorValue(p.code)
	}
	e := &evaluator{get: s.valueOf, refsInRect: s.refsInRect}
	v := e.eval(p.ast)
	if v.Kind == Empty {
		return numberValue(0) // a formula with nothing to show is a zero
	}
	return v
}

// valueOf reads a cell during evaluation: from the cache when it is a formula
// that has just been worked out, straight from the sheet otherwise. A formula
// outside the plan can only come from a bug in dependency collection; it is
// worked out on its own rather than read as stale.
func (s *Sheet) valueOf(ref Ref) Value {
	if !ref.Valid() {
		return errorValue(ErrRef)
	}
	if v, ok := s.cache[ref]; ok {
		return v
	}
	raw := s.cells[ref]
	if raw == "" {
		return Value{Kind: Empty}
	}
	if !isFormula(raw) {
		return literalValue(raw)
	}
	s.evaluate(ref)
	if v, ok := s.cache[ref]; ok {
		return v
	}
	return errorValue(ErrCirc)
}

// refsInRect lists the filled cells of a rectangle in row order, so errors are
// reported in the same order every time. A small rectangle is walked cell by
// cell, which is cheaper than looking at the whole sheet; a big one is
// collected from the cells that exist, so a wide range does not cost its area.
func (s *Sheet) refsInRect(r Range) []Ref {
	if int64(r.To.Col-r.From.Col+1)*int64(r.To.Row-r.From.Row+1) <= smallRect {
		refs := make([]Ref, 0, 8)
		for row := r.From.Row; row <= r.To.Row; row++ {
			for col := r.From.Col; col <= r.To.Col; col++ {
				ref := Ref{Col: col, Row: row}
				if s.cells[ref] != "" {
					refs = append(refs, ref)
				}
			}
		}
		return refs
	}
	refs := make([]Ref, 0, len(s.cells))
	for ref := range s.cells {
		if r.Contains(ref) {
			refs = append(refs, ref)
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Row != refs[j].Row {
			return refs[i].Row < refs[j].Row
		}
		return refs[i].Col < refs[j].Col
	})
	return refs
}

// literalValue reads a cell that is not a formula.
func literalValue(raw string) Value {
	if IsNumber(raw) {
		if f, ok := parseNumber(raw); ok {
			return numberValue(f)
		}
	}
	return textValue(raw)
}

// Display is what the grid shows for a cell, and how it is aligned: numbers to
// the right, everything else to the left.
func (s *Sheet) Display(ref Ref) (string, Align) {
	v := s.Value(ref)
	switch v.Kind {
	case Empty:
		return "", AlignLeft
	case Number:
		return formatNumber(v.Num), AlignRight
	}
	return v.String(), AlignLeft
}
