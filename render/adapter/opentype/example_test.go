package opentype_test

import (
	"fmt"
	"slices"

	"github.com/npillmayer/khipu/contracts"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"golang.org/x/text/unicode/bidi"
)

// Ordering alone needs no font resource; these illustrative records include
// repeated glyph IDs and anchors to show that the permutation addresses indexes.
func ExampleServices_VisualPermutation() {
	drawing := renderot.New()
	logical := []contracts.ShapedGlyph{
		{GlyphID: 9, Cluster: 0},
		{GlyphID: 9, Cluster: 0, YOffset: 7},
		{GlyphID: 12, Cluster: 1},
	}
	order, err := drawing.VisualPermutation(logical, bidi.RightToLeft)
	if err != nil {
		panic(err)
	}
	fmt.Println("physical indexes:", order)
	fmt.Println("logical first glyph:", logical[0].GlyphID)
	// Output:
	// physical indexes: [2 1 0]
	// logical first glyph: 9
}

// Outline proof construction uses VisualOrder on detached records. Direct callers
// copy any shared input before invoking this in-place operation.
func ExampleServices_VisualOrder() {
	drawing := renderot.New()
	logical := []contracts.ShapedGlyph{{GlyphID: 3}, {GlyphID: 7}, {GlyphID: 11}}
	visual, err := drawing.VisualOrder(slices.Clone(logical), bidi.RightToLeft)
	if err != nil {
		panic(err)
	}
	for _, glyph := range visual {
		fmt.Println(glyph.GlyphID)
	}
	fmt.Println("logical first glyph:", logical[0].GlyphID)
	// Output:
	// 11
	// 7
	// 3
	// logical first glyph: 3
}
