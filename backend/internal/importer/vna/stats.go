package vna

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
)

// Stats summarizes an archive without exposing content values.
type Stats struct {
	SchemaVersion string
	Objects       int
	MaxDepth      int
	Attachments   int
	ByType        map[string]int
	Hierarchy     map[[2]string]int // parent type, child type
	LinkTypes     map[[3]string]int // dependant type, relation id, dependency type
	DanglingLinks int               // links pointing to ext ids not in the archive
	DuplicateIDs  int
}

func (a *Archive) Stats() Stats {
	s := Stats{
		SchemaVersion: a.SchemaVersion,
		Attachments:   len(a.Files),
		ByType:        map[string]int{},
		Hierarchy:     map[[2]string]int{},
		LinkTypes:     map[[3]string]int{},
	}
	typeOf := map[string]string{}
	a.Walk(func(o, parent *Object, depth int) bool {
		s.Objects++
		s.MaxDepth = max(s.MaxDepth, depth)
		s.ByType[o.Type]++
		if _, dup := typeOf[o.ExtID]; dup {
			s.DuplicateIDs++
		}
		typeOf[o.ExtID] = o.Type
		if parent != nil {
			s.Hierarchy[[2]string{parent.Type, o.Type}]++
		}
		return true
	})
	for _, l := range a.Links {
		from, ok1 := typeOf[l.Dependant]
		to, ok2 := typeOf[l.Dependency]
		if !ok1 || !ok2 {
			s.DanglingLinks++
			continue
		}
		s.LinkTypes[[3]string{from, l.RelationID, to}]++
	}
	return s
}

// Print writes a human-readable report.
func (s Stats) Print(w io.Writer) {
	fmt.Fprintf(w, "VNA schema:    %s\n", s.SchemaVersion)
	fmt.Fprintf(w, "Objects:       %d (max depth %d)\n", s.Objects, s.MaxDepth)
	fmt.Fprintf(w, "Attachments:   %d\n", s.Attachments)
	fmt.Fprintf(w, "Duplicate IDs: %d\n", s.DuplicateIDs)
	fmt.Fprintf(w, "Dangling links:%d\n", s.DanglingLinks)

	fmt.Fprintln(w, "\nObject types:")
	for _, k := range sortedByCount(s.ByType) {
		fmt.Fprintf(w, "  %6d  %s\n", s.ByType[k], k)
	}
	fmt.Fprintln(w, "\nHierarchy (parent → child):")
	for _, k := range sortedByCount(s.Hierarchy) {
		fmt.Fprintf(w, "  %6d  %s → %s\n", s.Hierarchy[k], k[0], k[1])
	}
	fmt.Fprintln(w, "\nLinks (dependant -[relation]→ dependency):")
	for _, k := range sortedByCount(s.LinkTypes) {
		fmt.Fprintf(w, "  %6d  %s -[%s]→ %s\n", s.LinkTypes[k], k[0], k[1], k[2])
	}
}

func sortedByCount[K comparable](m map[K]int) []K {
	keys := slices.Collect(maps.Keys(m))
	slices.SortFunc(keys, func(a, b K) int {
		if c := cmp.Compare(m[b], m[a]); c != 0 {
			return c
		}
		return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b))
	})
	return keys
}
