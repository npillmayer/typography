// Package render captures immutable positioned-glyph fragment results and builds
// outline proofs from retained content and placements. Both paths share physical
// traversal and pen accumulation. Glyph-only construction needs no outline or
// identity service. Source text is temporary paint-mapping input, not retained
// semantic output. CSS paint traversal and atomic composition remain external.
package render

import (
	"github.com/npillmayer/khipu/contracts"
	"golang.org/x/text/unicode/bidi"
)

// Point is an outline control point in font units with downward-positive Y.
type Point struct{ X, Y float64 }

// Outline is an SVG path in font units with downward Y, plus its control points
// for conservative proof bounds. It contains no backend parser types.
type Outline struct {
	Path   string
	Points []Point
}

// Backend supplies retained outlines and directional glyph ordering without
// loading fonts or measuring lines. Keep face/scale services stable for the proof
// lifetime; implementations must honor the caller-owned slice contract below.
type Backend interface {
	Outline(contracts.FontFace, uint32) (Outline, error)
	// VisualOrder receives one complete directional fragment in logical order.
	// The caller owns the slice; implementations may reorder it in place.
	VisualOrder([]contracts.ShapedGlyph, bidi.Direction) ([]contracts.ShapedGlyph, error)
}
