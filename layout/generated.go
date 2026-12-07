package layout

import (
	"slices"

	"github.com/npillmayer/khipu/contracts"
)

// GeneratedPlacement is an immutable generated metric-box origin in big points.
// Line is local to the containing vlist, fragment or item. Identity is distinct
// from source-backed atomic interiors and remains paragraph-local.
type GeneratedPlacement struct {
	ID   contracts.GeneratedID
	Line int
	X, Y float64
}

// GeneratedPlacements returns detached metric-box origins in frozen traversal order.
func (v *VList) GeneratedPlacements() []GeneratedPlacement { return slices.Clone(v.generated) }

// GeneratedPlacements returns detached origins relative to this fragment.
func (f *Fragment) GeneratedPlacements() []GeneratedPlacement { return slices.Clone(f.generated) }

// GeneratedPlacements returns detached origins relative to this line item.
func (v VItem) GeneratedPlacements() []GeneratedPlacement { return slices.Clone(v.generated) }
