package opentype

import (
	"slices"
	"testing"

	"github.com/npillmayer/khipu/contracts"
	"golang.org/x/text/unicode/bidi"
)

func TestPermutationNeedsNoFontOrOutline(t *testing.T) {
	s := New()
	g := []contracts.ShapedGlyph{{GlyphID: 9, Cluster: 0}, {GlyphID: 9, Cluster: 0, YOffset: 7}, {GlyphID: 9, Cluster: 1, XAdvance: 100}}
	original := slices.Clone(g)
	for _, d := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
		p, err := s.VisualPermutation(g, d)
		want := []int{0, 1, 2}
		if d == bidi.RightToLeft {
			want = []int{2, 1, 0}
		}
		if err != nil || !slices.Equal(p, want) || !slices.Equal(g, original) {
			t.Fatal(p, err)
		}
	}
	if len(s.fonts) != 0 || len(s.identities) != 0 {
		t.Fatal("ordering parsed fonts")
	}
	if _, err := s.VisualPermutation(g, bidi.Mixed); err == nil {
		t.Fatal("accepted mixed directional piece")
	}
}
