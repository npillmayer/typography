// Package render consumes retained typography layout to produce positioned glyphs
// or outline proofs, without shaping, choosing line breaks or changing placement.
//
// [BuildFragmentResult] captures an immutable drawing result using only a
// [GlyphOrderer]. It retains glyph IDs, positions, resolved colors and borrowed
// sized fonts, without extracting outlines or retaining semantic text. Accessors
// return values; font services must remain stable while the result is in use.
//
// [BuildParagraphProof] and [BuildFragmentProof] use explicit [Services] to produce
// detached outline paths and diagnostic source anchors, suitable for SVG proofs.
// Proof slices belong to the caller. No backend is installed implicitly.
//
// Both paths execute synchronously and publish no partial output on failure.
// Positions use fractional big points (1/72 inch), with Y increasing downward;
// outline paths use font units. Frozen knot order and existing paragraph painting
// rules are preserved. Page transforms, box paint traversal, atomic interiors and
// serialization belong to consumers, such as pagelayout's typography paint bridge.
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

// Backend supplies outlines from retained font resources and directional glyph
// ordering, without discovering fonts or measuring lines. Keep it and its borrowed
// faces stable during proof construction. Glyph-only consumers need [GlyphOrderer]
// instead. Implementations must honor the slice contract below.
type Backend interface {
	// Outline returns a path and control points for this face's glyph ID. It may
	// parse retained bytes, but must not reopen source files or rebind the face.
	Outline(contracts.FontFace, uint32) (Outline, error)
	// VisualOrder receives one complete directional fragment in logical order.
	// The caller owns the slice; implementations may reorder it in place. Return
	// each record once, preserving its glyph ID, cluster, advances and offsets.
	// Direction is the retained shaping direction, not a request to resolve bidi.
	VisualOrder([]contracts.ShapedGlyph, bidi.Direction) ([]contracts.ShapedGlyph, error)
}
