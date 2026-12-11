// Package propagation computes inherited values along a dependency graph.
//
// It is the generic engine behind the Schutzbedarfsvererbung (BSI 200-2:
// maximum principle with Kumulations- and Verteilungseffekt) and, later, the
// BCM inheritance of recovery times (minimum principle). It is a pure
// function of nodes, edges and an ordering, so it is easy to test and reuse.
package propagation

import (
	"errors"
	"slices"
)

// Method decides how a node obtains its value.
type Method string

const (
	// Inherit takes the strictest value of all nodes that depend on this one
	// (maximum principle for Schutzbedarf).
	Inherit Method = "maximum"
	// Manual uses the entered value; typical for business processes and information.
	Manual Method = "manuell"
	// Accumulation (Kumulationseffekt): manual value expected to be stricter
	// than the inherited one, e.g. many "normal" applications on one server.
	Accumulation Method = "kumulation"
	// Distribution (Verteilungseffekt): manual value expected to be less strict
	// than the inherited one, e.g. redundant systems for availability.
	Distribution Method = "verteilung"
)

func (m Method) Valid() bool {
	return m == Inherit || m == Manual || m == Accumulation || m == Distribution
}

// Node is one object of the graph for one dimension (e.g. confidentiality).
type Node struct {
	ID     string
	Method Method
	Manual *int // entered value for Manual/Accumulation/Distribution; nil = not yet assessed
}

// Edge means: the value of From flows into To ("From depends on To",
// e.g. process → application, application → server).
type Edge struct{ From, To string }

// Stricter reports whether a is stricter than b (max: a > b; min: a < b).
type Stricter func(a, b int) bool

func Max(a, b int) bool { return a > b }
func Min(a, b int) bool { return a < b }

// Hint codes; the UI turns them into explanations.
const (
	HintNotAssessed      = "nicht_bewertet"          // no value at all
	HintNoDependents     = "keine_abhaengigkeiten"   // inherits, but nothing depends on it
	HintAccumulationLow  = "kumulation_nicht_hoeher" // accumulation value not stricter than inherited
	HintDistributionHigh = "verteilung_nicht_niedriger"
	HintManualBelow      = "manuell_unter_vererbt" // manual value below what dependents require
)

type Result struct {
	// Value is the effective value (nil = not assessed).
	Value *int
	// Inherited is the strictest value of all dependents (nil = none assessed).
	Inherited *int
	// Sources are the dependents that determine Inherited (for "why is this high?").
	Sources []string
	// Dependents counts nodes that directly depend on this one.
	Dependents int
	Hints      []string
}

var ErrCycle = errors.New("propagation: dependency cycle")

// Propagate computes effective values for all nodes. Edges referring to
// unknown nodes are ignored. A cycle makes the result undefined and returns ErrCycle.
func Propagate(nodes []Node, edges []Edge, stricter Stricter) (map[string]Result, error) {
	byID := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	incoming := map[string][]string{} // To ← From
	outgoing := map[string][]string{}
	indeg := make(map[string]int, len(nodes))
	for _, n := range nodes {
		indeg[n.ID] = 0
	}
	for _, e := range edges {
		if _, ok := byID[e.From]; !ok {
			continue
		}
		if _, ok := byID[e.To]; !ok {
			continue
		}
		if slices.Contains(incoming[e.To], e.From) {
			continue // parallel edges of different types count once
		}
		incoming[e.To] = append(incoming[e.To], e.From)
		outgoing[e.From] = append(outgoing[e.From], e.To)
		indeg[e.To]++
	}

	// Kahn's algorithm; deterministic order for stable results.
	var queue []string
	for _, n := range nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	res := make(map[string]Result, len(nodes))
	done := 0
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		done++
		res[id] = evaluate(byID[id], incoming[id], res, stricter)
		for _, to := range outgoing[id] {
			indeg[to]--
			if indeg[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
	if done != len(nodes) {
		return nil, ErrCycle
	}
	return res, nil
}

func evaluate(n Node, deps []string, res map[string]Result, stricter Stricter) Result {
	r := Result{Dependents: len(deps)}
	for _, d := range deps {
		v := res[d].Value
		if v == nil {
			continue
		}
		switch {
		case r.Inherited == nil || stricter(*v, *r.Inherited):
			val := *v
			r.Inherited = &val
			r.Sources = []string{d}
		case *v == *r.Inherited:
			r.Sources = append(r.Sources, d)
		}
	}
	slices.Sort(r.Sources)

	switch n.Method {
	case Inherit:
		r.Value = r.Inherited
		if len(deps) == 0 {
			r.Hints = append(r.Hints, HintNoDependents)
		}
	default:
		r.Value = n.Manual
		if n.Manual != nil && r.Inherited != nil {
			m, inh := *n.Manual, *r.Inherited
			switch n.Method {
			case Accumulation:
				if !stricter(m, inh) {
					r.Hints = append(r.Hints, HintAccumulationLow)
				}
			case Distribution:
				if !stricter(inh, m) {
					r.Hints = append(r.Hints, HintDistributionHigh)
				}
			case Manual:
				if stricter(inh, m) {
					r.Hints = append(r.Hints, HintManualBelow)
				}
			}
		}
	}
	if r.Value == nil {
		r.Hints = append(r.Hints, HintNotAssessed)
	}
	return r
}
