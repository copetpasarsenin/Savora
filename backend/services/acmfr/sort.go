package acmfr

import (
	"math"
	"slices"
	"strings"
)

// SortWithTieTolerance = sort_with_tie_tolerance: sort by S_final desc (full key),
// then walk anchor-based clusters (|anchor - S_final| <= tieTol, anchor = first item of
// the cluster, not the previous item) and re-sort each cluster by
// (S_urg desc, S_rep desc, d_us asc, product_id asc as string).
func SortWithTieTolerance(items []RankedItem, tieTol float64) []RankedItem {
	if len(items) <= 1 {
		return items
	}
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b RankedItem) int {
		if c := desc(a.SFinal, b.SFinal); c != 0 {
			return c
		}
		return cmpTie(a, b)
	})
	start, anchor := 0, out[0].SFinal
	for i := 1; i < len(out); i++ {
		if math.Abs(anchor-out[i].SFinal) <= tieTol {
			continue
		}
		slices.SortStableFunc(out[start:i], cmpTie)
		start, anchor = i, out[i].SFinal
	}
	slices.SortStableFunc(out[start:], cmpTie)
	return out
}

func cmpTie(a, b RankedItem) int {
	if c := desc(a.SUrg, b.SUrg); c != 0 {
		return c
	}
	if c := desc(a.SRep, b.SRep); c != 0 {
		return c
	}
	if c := desc(b.DUs, a.DUs); c != 0 { // ascending
		return c
	}
	return strings.Compare(a.ProductID, b.ProductID)
}

func desc(a, b float64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}
