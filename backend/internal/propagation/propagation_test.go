package propagation

import (
	"errors"
	"slices"
	"testing"
)

func v(n int) *int { return &n }

const (
	normal   = 2
	hoch     = 3
	sehrHoch = 4
)

func val(r Result) int {
	if r.Value == nil {
		return -1
	}
	return *r.Value
}

// RECPLAST-like example: two processes → applications → cluster → network/room.
func TestMaximumPrinciple(t *testing.T) {
	nodes := []Node{
		{ID: "GP1", Method: Manual, Manual: v(hoch)},
		{ID: "GP2", Method: Manual, Manual: v(normal)},
		{ID: "A1", Method: Inherit},
		{ID: "A2", Method: Inherit},
		{ID: "S1", Method: Inherit},
		{ID: "N1", Method: Inherit},
		{ID: "R1", Method: Inherit},
	}
	edges := []Edge{
		{"GP1", "A1"}, {"GP2", "A2"}, {"GP2", "A1"},
		{"A1", "S1"}, {"A2", "S1"},
		{"S1", "N1"}, {"S1", "R1"},
	}
	res, err := Propagate(nodes, edges, Max)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"GP1": hoch, "GP2": normal, "A1": hoch, "A2": normal, "S1": hoch, "N1": hoch, "R1": hoch}
	for id, w := range want {
		if got := val(res[id]); got != w {
			t.Errorf("%s = %d, want %d", id, got, w)
		}
	}
	if s := res["A1"].Sources; !slices.Equal(s, []string{"GP1"}) {
		t.Errorf("A1 sources = %v, want [GP1]", s)
	}
	if s := res["S1"].Sources; !slices.Equal(s, []string{"A1"}) {
		t.Errorf("S1 sources = %v", s)
	}
	if res["S1"].Dependents != 2 {
		t.Errorf("S1 dependents = %d", res["S1"].Dependents)
	}
}

func TestTiesListAllSources(t *testing.T) {
	res, _ := Propagate([]Node{
		{ID: "P1", Method: Manual, Manual: v(hoch)},
		{ID: "P2", Method: Manual, Manual: v(hoch)},
		{ID: "A", Method: Inherit},
	}, []Edge{{"P2", "A"}, {"P1", "A"}}, Max)
	if s := res["A"].Sources; !slices.Equal(s, []string{"P1", "P2"}) {
		t.Errorf("sources = %v", s)
	}
}

func TestAccumulationAndDistribution(t *testing.T) {
	nodes := []Node{
		{ID: "P", Method: Manual, Manual: v(normal)},
		{ID: "Q", Method: Manual, Manual: v(sehrHoch)},
		{ID: "Cum", Method: Accumulation, Manual: v(hoch)},      // normal → hoch: ok
		{ID: "CumBad", Method: Accumulation, Manual: v(normal)}, // not higher: hint
		{ID: "Dist", Method: Distribution, Manual: v(hoch)},     // sehr hoch → hoch: ok
		{ID: "DistBad", Method: Distribution, Manual: v(sehrHoch)},
		{ID: "Below", Method: Manual, Manual: v(normal)}, // manual below inherited sehr hoch
		{ID: "Down", Method: Inherit},
	}
	edges := []Edge{
		{"P", "Cum"}, {"P", "CumBad"}, {"Q", "Dist"}, {"Q", "DistBad"}, {"Q", "Below"},
		{"Cum", "Down"}, // downstream uses the accumulated value
	}
	res, err := Propagate(nodes, edges, Max)
	if err != nil {
		t.Fatal(err)
	}
	if val(res["Cum"]) != hoch || len(res["Cum"].Hints) != 0 {
		t.Errorf("Cum: %d %v", val(res["Cum"]), res["Cum"].Hints)
	}
	if !slices.Contains(res["CumBad"].Hints, HintAccumulationLow) {
		t.Errorf("CumBad hints: %v", res["CumBad"].Hints)
	}
	if val(res["Dist"]) != hoch || len(res["Dist"].Hints) != 0 {
		t.Errorf("Dist: %d %v", val(res["Dist"]), res["Dist"].Hints)
	}
	if !slices.Contains(res["DistBad"].Hints, HintDistributionHigh) {
		t.Errorf("DistBad hints: %v", res["DistBad"].Hints)
	}
	if !slices.Contains(res["Below"].Hints, HintManualBelow) {
		t.Errorf("Below hints: %v", res["Below"].Hints)
	}
	if val(res["Down"]) != hoch {
		t.Errorf("Down should inherit the accumulated value, got %d", val(res["Down"]))
	}
}

func TestNotAssessedAndNoDependents(t *testing.T) {
	res, _ := Propagate([]Node{
		{ID: "P", Method: Manual},  // not yet assessed
		{ID: "A", Method: Inherit}, // depends only on unassessed P
		{ID: "Orphan", Method: Inherit},
	}, []Edge{{"P", "A"}}, Max)
	if res["P"].Value != nil || !slices.Contains(res["P"].Hints, HintNotAssessed) {
		t.Errorf("P: %+v", res["P"])
	}
	if res["A"].Value != nil || slices.Contains(res["A"].Hints, HintNoDependents) {
		t.Errorf("A: %+v", res["A"])
	}
	if h := res["Orphan"].Hints; !slices.Contains(h, HintNoDependents) || !slices.Contains(h, HintNotAssessed) {
		t.Errorf("Orphan hints: %v", h)
	}
}

func TestMinimumPrincipleForRecoveryTimes(t *testing.T) {
	// BCM: a resource must recover as fast as its most critical process (hours).
	res, _ := Propagate([]Node{
		{ID: "P1", Method: Manual, Manual: v(24)},
		{ID: "P2", Method: Manual, Manual: v(72)},
		{ID: "Srv", Method: Inherit},
	}, []Edge{{"P1", "Srv"}, {"P2", "Srv"}}, Min)
	if val(res["Srv"]) != 24 {
		t.Errorf("RTO = %d, want 24", val(res["Srv"]))
	}
}

func TestCycleAndRobustness(t *testing.T) {
	_, err := Propagate([]Node{{ID: "A", Method: Inherit}, {ID: "B", Method: Inherit}},
		[]Edge{{"A", "B"}, {"B", "A"}}, Max)
	if !errors.Is(err, ErrCycle) {
		t.Errorf("cycle: %v", err)
	}
	// Unknown nodes and duplicate edges are ignored.
	res, err := Propagate([]Node{{ID: "P", Method: Manual, Manual: v(hoch)}, {ID: "A", Method: Inherit}},
		[]Edge{{"P", "A"}, {"P", "A"}, {"X", "A"}, {"A", "Y"}}, Max)
	if err != nil || res["A"].Dependents != 1 || val(res["A"]) != hoch {
		t.Errorf("robustness: %v %+v", err, res["A"])
	}
}

func BenchmarkPropagate10k(b *testing.B) {
	// 10,000 objects in layers (Plan M8 target: < 1 s).
	var nodes []Node
	var edges []Edge
	id := func(l, i int) string { return string(rune('a'+l)) + itoa(i) }
	for l := 0; l < 4; l++ {
		for i := 0; i < 2500; i++ {
			n := Node{ID: id(l, i), Method: Inherit}
			if l == 0 {
				n.Method, n.Manual = Manual, v(2+i%3)
			} else {
				edges = append(edges, Edge{id(l-1, i), id(l, i)}, Edge{id(l-1, (i*7)%2500), id(l, i)})
			}
			nodes = append(nodes, n)
		}
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Propagate(nodes, edges, Max); err != nil {
			b.Fatal(err)
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var s []byte
	for ; i > 0; i /= 10 {
		s = append([]byte{byte('0' + i%10)}, s...)
	}
	return string(s)
}
