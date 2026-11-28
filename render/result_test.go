package render

import (
	"errors"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"golang.org/x/text/unicode/bidi"
)

type permutationFunc func([]contracts.ShapedGlyph, bidi.Direction) ([]int, error)

func (f permutationFunc) VisualPermutation(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
	return f(g, d)
}

func reverseOrder(g []contracts.ShapedGlyph, _ bidi.Direction) ([]int, error) {
	p := make([]int, len(g))
	for i := range p {
		p[i] = len(p) - 1 - i
	}
	return p, nil
}

type capturedScale struct{ unit float64 }

func (s *capturedScale) ToDU(n int32) float64 { return float64(n) * s.unit }

// This value face is deliberately not comparable, has no font bytes or outline
// capabilities, and rejects any attempt to bind it again during rendering.
type placementFace struct {
	data  []byte
	scale *capturedScale
	bound *bool
}

func (placementFace) Metrics() (contracts.FontMetrics, error) { panic("metrics during placement") }
func (f placementFace) Scale(dimen.DU) (contracts.FontScale, error) {
	if *f.bound {
		panic("rebound retained font")
	}
	*f.bound = true
	return f.scale, nil
}

func placementText(t *testing.T) (khipu.FrozenText, *capturedScale) {
	t.Helper()
	s := &capturedScale{.01 * float64(dimen.BP)}
	font, err := contracts.NewFontInstance(placementFace{[]byte{1}, s, new(bool)}, 10*dimen.BP)
	if err != nil {
		t.Fatal(err)
	}
	return khipu.FrozenText{Context: khipu.FrozenTextContext{Params: contracts.ShapeParams{Font: font, Direction: bidi.RightToLeft}}, Glyphs: []contracts.ShapedGlyph{
		{GlyphID: 9, Cluster: 0, XAdvance: 300, XOffset: 50, YOffset: 100, YAdvance: 20},
		{GlyphID: 9, Cluster: 1, XOffset: -25, YOffset: 200},
		{GlyphID: 9, Cluster: 1, XAdvance: 500},
		{GlyphID: 9, Cluster: 2, XAdvance: -100, XOffset: 10, YAdvance: -30},
	}}, s
}

func TestResultPositionsAndPaintSurvivePermutation(t *testing.T) {
	snapshot, _ := placementText(t)
	red, green, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	paint := TextPaint{Spans: []SolidPaintSpan{{0, 2, red}, {2, 4, green}, {4, 6, blue}}}
	r := &FragmentResult{}
	b := resultBuilder{result: r, source: "éאב", paint: paint, orderer: permutationFunc(reverseOrder)}
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 20, 40); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		x, y float64
		c    color.NRGBA
	}{{20.1, 40, blue}, {19, 40.3, green}, {23.75, 38.3, green}, {24.5, 39.3, red}} {
		g, _ := r.Glyph(i)
		if g.GlyphID != 9 || g.Font != 0 || math.Abs(g.X-want.x) > 1e-9 || math.Abs(g.Y-want.y) > 1e-9 || g.Color != want.c {
			t.Fatalf("glyph %d: %+v, want %+v", i, g, want)
		}
	}
	f, _ := r.Font(0)
	if f.UnitsToBP != .01 || f.Instance.EmSize() != 10*dimen.BP {
		t.Fatal(f)
	}
	// No font deduplication may compare the non-comparable face above.
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); err != nil || r.FontCount() != 2 {
		t.Fatal(err, r.FontCount())
	}
	snapshot.Glyphs[0].GlyphID = 100
	paint.Spans[0].Color = blue
	g, _ := r.Glyph(3)
	if g.GlyphID != 9 || g.Color != red {
		t.Fatal("retained input storage")
	}
}

func TestResultRejectsBadOrderingAndGeometry(t *testing.T) {
	for name, order := range map[string][]int{"short": {0}, "long": {0, 1, 2, 3, 4}, "duplicate": {0, 1, 1, 3}, "negative": {-1, 1, 2, 3}, "outside": {0, 1, 2, 4}} {
		t.Run(name, func(t *testing.T) {
			snapshot, _ := placementText(t)
			b := resultBuilder{result: &FragmentResult{}, orderer: permutationFunc(func([]contracts.ShapedGlyph, bidi.Direction) ([]int, error) { return order, nil })}
			if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); !errors.Is(err, contracts.ErrIllegalArguments) {
				t.Fatal(err)
			}
		})
	}
	snapshot, scale := placementText(t)
	original := slices.Clone(snapshot.Glyphs)
	b := resultBuilder{result: &FragmentResult{}, orderer: permutationFunc(func(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
		g[0].XAdvance++
		return reverseOrder(g, d)
	})}
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); !errors.Is(err, contracts.ErrIllegalArguments) || !slices.Equal(snapshot.Glyphs, original) {
		t.Fatal("accepted mutation", err)
	}
	b.orderer = permutationFunc(reverseOrder)
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		scale.unit = v
		if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); !errors.Is(err, contracts.ErrIllegalArguments) {
			t.Fatal("accepted scale", v, err)
		}
	}
	scale.unit = .01 * float64(dimen.BP)
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, math.Inf(1), 0); !errors.Is(err, contracts.ErrIllegalArguments) {
		t.Fatal(err)
	}
}

func TestResultOnlyMapsPaintWhenNeeded(t *testing.T) {
	snapshot, _ := placementText(t)
	snapshot.IsReplacement = true
	snapshot.ReplacementText = "unknown transform"
	b := resultBuilder{result: &FragmentResult{}, source: "éאב", orderer: permutationFunc(reverseOrder)}
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); err != nil {
		t.Fatal("uniform paint required semantic reconstruction", err)
	}
	b.paint.Spans = []SolidPaintSpan{{0, 2, color.NRGBA{A: 255}}}
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); !errors.Is(err, contracts.ErrIllegalArguments) {
		t.Fatal("invented mapping", err)
	}
	snapshot.Glyphs = nil
	b.orderer = permutationFunc(func([]contracts.ShapedGlyph, bidi.Direction) ([]int, error) { panic("ordered silent material") })
	if err := b.appendText(snapshot, khipu.FrozenKnot{}, 0, 0); err != nil {
		t.Fatal("mapped silent material", err)
	}
}
