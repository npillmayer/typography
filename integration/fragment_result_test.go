package integration_test

import (
	"errors"
	"image/color"
	"math"
	"runtime"
	"strings"
	"sync"
	"testing"
	"weak"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/layout"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/uax/bidi"
	"golang.org/x/text/language"
	xbidi "golang.org/x/text/unicode/bidi"
)

// A deliberately ordering-only service: rendering cannot ask it for outlines,
// font identities, shaping or metrics. Scratch remains caller-owned.
type onlyOrder struct {
	calls   int
	fail    error
	scratch []int
}

func (o *onlyOrder) VisualPermutation(g []contracts.ShapedGlyph, d xbidi.Direction) ([]int, error) {
	o.calls++
	if o.calls == 2 && o.fail != nil {
		return nil, o.fail
	}
	o.scratch = make([]int, len(g))
	for i := range o.scratch {
		o.scratch[i] = i
		if d == xbidi.RightToLeft {
			o.scratch[i] = len(g) - 1 - i
		}
	}
	return o.scratch, nil
}

func resultFragment(t *testing.T) (*layout.Fragment, *guardedFace) {
	t.Helper()
	in, face := proofInput(t)
	f, err := paragraph.Fragment(in.VList)
	if err != nil {
		t.Fatal(err)
	}
	face.deny = true
	return f, face
}

func TestFragmentResultRTLAndValueOwnership(t *testing.T) {
	f, _ := resultFragment(t)
	red, navy := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 128, A: 255}
	paint := render.TextPaint{Spans: []render.SolidPaintSpan{{Start: 0, End: 1, Color: red}, {Start: 1, End: 5, Color: navy}}}
	order := &onlyOrder{}
	r, err := render.BuildFragmentResult(f, paint, order)
	if err != nil {
		t.Fatal(err)
	}
	if r.Box() != f.Box() || r.LineCount() != 1 || r.GlyphCount() != 3 || order.calls != 2 {
		t.Fatal("selected geometry", r, order.calls)
	}
	for i, gid := range []uint32{'a' + 1, 'ב' + 1, 'א' + 1} {
		g, ok := r.Glyph(i)
		c := navy
		if i == 0 {
			c = red
		}
		if !ok || g.GlyphID != gid || g.X != float64(i)*5 || g.Y != 8 || g.Color != c {
			t.Fatal(i, g)
		}
		font, ok := r.Font(g.Font)
		if !ok || !font.Instance.Valid() || font.Instance.EmSize() != 10*dimen.BP {
			t.Fatal(font)
		}
	}
	paint.Spans[0].Color = navy
	order.scratch[0] = 999
	g, _ := r.Glyph(0)
	g.X = 999
	l, _ := r.Line(0)
	l.Glyphs.End = 999
	font, _ := r.Font(0)
	font.UnitsToBP = 999
	again, _ := r.Glyph(0)
	line, _ := r.Line(0)
	binding, _ := r.Font(0)
	if again.X != 0 || again.Color != red || line.Glyphs != (render.IndexRange{Start: 0, End: 3}) || binding.UnitsToBP == 999 {
		t.Fatal("mutable result")
	}
	for _, i := range []int{-1, 999} {
		if _, ok := r.Glyph(i); ok {
			t.Fatal("glyph bounds")
		}
		if _, ok := r.Font(i); ok {
			t.Fatal("font bounds")
		}
		if _, ok := r.Line(i); ok {
			t.Fatal("line bounds")
		}
		if _, ok := r.Atomic(i); ok {
			t.Fatal("atomic bounds")
		}
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				if g, _ := r.Glyph(0); g != again {
					t.Error("unstable inspection")
				}
			}
		})
	}
	wg.Wait()
}

func TestFragmentResultFailureIsAtomicAndRetryable(t *testing.T) {
	f, _ := resultFragment(t)
	cause := errors.New("ordering failed")
	order := &onlyOrder{fail: cause}
	r, err := render.BuildFragmentResult(f, render.TextPaint{}, order)
	if r != nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), "line 0 (original 0) knot") {
		t.Fatal(r, err)
	}
	if r, err = render.BuildFragmentResult(f, render.TextPaint{}, &onlyOrder{}); err != nil || r.GlyphCount() != 3 {
		t.Fatal(r, err)
	}
	for _, spans := range [][]render.SolidPaintSpan{
		{{Start: 2, End: 3}}, // Inside the first Hebrew scalar.
		{{Start: 0, End: 6}}, {{Start: 1, End: 1}},
		{{Start: 1, End: 5}, {Start: 0, End: 1}}, {{Start: 0, End: 3}, {Start: 1, End: 5}},
	} {
		if r, err := render.BuildFragmentResult(f, render.TextPaint{Spans: spans}, &onlyOrder{}); r != nil || !errors.Is(err, contracts.ErrIllegalArguments) {
			t.Fatal("accepted span", spans, err)
		}
	}
	for _, order := range []render.GlyphOrderer{nil, (*onlyOrder)(nil)} {
		if r, err := render.BuildFragmentResult(f, render.TextPaint{}, order); r != nil || !errors.Is(err, contracts.ErrIllegalArguments) {
			t.Fatal(r, err)
		}
	}
	if r, err := render.BuildFragmentResult(nil, render.TextPaint{}, &onlyOrder{}); r != nil || !errors.Is(err, contracts.ErrIllegalArguments) {
		t.Fatal(r, err)
	}
	// Uncovered source uses the supplied default, including transparent zero.
	r, err = render.BuildFragmentResult(f, render.TextPaint{Spans: []render.SolidPaintSpan{{Start: 0, End: 1, Color: color.NRGBA{A: 255}}}}, &onlyOrder{})
	if err != nil {
		t.Fatal(err)
	}
	if g, _ := r.Glyph(1); g.Color != (color.NRGBA{}) {
		t.Fatal("implicit default paint", g)
	}
}

func TestFragmentResultSuffixSelectionAndEmpty(t *testing.T) {
	for _, width := range []dimen.DU{40, 30} {
		input, fragments, _ := fragmentRenderFixture(t, width)
		for _, f := range fragments {
			r, err := render.BuildFragmentResult(f, render.TextPaint{}, &onlyOrder{})
			if err != nil {
				t.Fatal(err)
			}
			b := &backend{}
			proof, err := render.BuildFragmentProof(render.FragmentInput{Fragment: f, Text: input.Text}, render.Services{Backend: b, Identity: b})
			if err != nil {
				t.Fatal(err)
			}
			if r.GlyphCount() != len(proof.Glyphs) || r.LineCount() != len(f.Lines()) || r.Box() != f.Box() {
				t.Fatal("rendered owner instead of selection")
			}
			end := 0
			for i := range r.LineCount() {
				l, _ := r.Line(i)
				if l.Glyphs.Start != end || l.Baseline != f.Lines()[i].Baseline {
					t.Fatal(l)
				}
				end = l.Glyphs.End
			}
			if end != r.GlyphCount() {
				t.Fatal("line ranges do not partition glyphs")
			}
			for i, want := range proof.Glyphs {
				g, _ := r.Glyph(i)
				if g.GlyphID != want.GlyphID || g.X != want.X || g.Y != want.Y {
					t.Fatal(i, g, want)
				}
			}
			empty, err := layout.NewFragment(f.Frozen(), layout.LineRange{Start: f.Range().Start, End: f.Range().Start}, layout.Box{}, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			o := &onlyOrder{}
			r, err = render.BuildFragmentResult(empty, render.TextPaint{}, o)
			if err != nil || r.Box().HasBaseline || r.LineCount()+r.GlyphCount()+r.FontCount()+r.AtomicCount()+o.calls != 0 {
				t.Fatal("empty selection", r, err)
			}
		}
	}
}

func TestFragmentResultSoftHyphenPaint(t *testing.T) {
	fragments, _ := manualProofFragments(t)
	red, black := color.NRGBA{R: 255, A: 255}, color.NRGBA{A: 255}
	paint := render.TextPaint{Default: black, Spans: []render.SolidPaintSpan{{Start: 2, End: 4, Color: red}}}
	colored := 0
	for _, f := range fragments {
		s := renderot.New()
		proof, err := render.BuildFragmentProof(render.FragmentInput{Fragment: f, Text: manualProofText}, render.Services{Backend: s, Identity: s})
		if err != nil {
			t.Fatal(err)
		}
		r, err := render.BuildFragmentResult(f, paint, s)
		if err != nil || r.GlyphCount() != len(proof.Glyphs) {
			t.Fatal(err)
		}
		for i, want := range proof.Glyphs {
			g, _ := r.Glyph(i)
			if g.GlyphID != want.GlyphID || g.X != want.X || g.Y != want.Y {
				t.Fatal(g, want)
			}
			if g.Color == red {
				colored++
				if want.SourceByte != 2 {
					t.Fatal("paint left SHY anchor", want)
				}
			} else if g.Color != black {
				t.Fatal(g)
			}
		}
	}
	if colored != 1 {
		t.Fatal("hyphen paint count", colored)
	}
}

func resultParams() paragraph.Params {
	return paragraph.Params{Constraints: paragraph.Constraints{Width: 100 * dimen.BP}, Breaker: paragraph.FirstFit, Assembly: paragraph.Options{Policy: paragraph.CSSLineHeight}, LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}}}
}

func TestFragmentResultLigatureAndRTLMarks(t *testing.T) {
	for _, tc := range []struct {
		name, path, text string
		direction        bidi.Direction
		features         []contracts.ShapeFeature
	}{
		{"ligature", "ShaperTestProgress.ttf", "fi", bidi.LeftToRight, []contracts.ShapeFeature{{Tag: [4]byte{'t', 'e', 's', 't'}, Enabled: true}}},
		{"marks", "NotoSansHebrew-Regular.ttf", "אְב", bidi.RightToLeft, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			face, err := glyphot.LoadFile("../../opentype/testdata/fonts/" + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			cfg := khipu.Config{Streaming: &khipu.StreamingConfig{Resolver: helpers.DefaultStyleResolver{}, Defaults: contracts.ResolvedRunStyle{Font: face, EmSize: 10 * dimen.BP, Features: tc.features}, NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(8) }}}
			if tc.direction == bidi.RightToLeft {
				cfg.Streaming.Defaults.Script = language.MustParseScript("Hebr")
				cfg.Streaming.Defaults.Language = language.Hebrew
			}
			out, err := layoutText(paragraph.Input{Text: styled.TextFromString(tc.text), Direction: tc.direction}, resultParams(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			f, err := paragraph.Fragment(out.VList)
			if err != nil {
				t.Fatal(err)
			}
			s := renderot.New()
			red := color.NRGBA{R: 255, A: 255}
			end := uint64(1)
			if tc.name == "marks" {
				end = 2
			}
			r, err := render.BuildFragmentResult(f, render.TextPaint{Spans: []render.SolidPaintSpan{{Start: 0, End: end, Color: red}}}, s)
			if err != nil {
				t.Fatal(err)
			}
			proof, err := render.BuildFragmentProof(render.FragmentInput{Fragment: f, Text: tc.text}, render.Services{Backend: s, Identity: s})
			if err != nil {
				t.Fatal(err)
			}
			if r.GlyphCount() != len(proof.Glyphs) {
				t.Fatal("glyph count")
			}
			for i, want := range proof.Glyphs {
				g, _ := r.Glyph(i)
				if g.GlyphID != want.GlyphID || math.Abs(g.X-want.X) > 1e-9 || math.Abs(g.Y-want.Y) > 1e-9 {
					t.Fatal(g, want)
				}
			}
			if tc.name == "ligature" {
				g, _ := r.Glyph(0)
				if r.GlyphCount() != 1 || g.GlyphID != 6 || g.Color != red {
					t.Fatal("ligature split or recolored", g, r.GlyphCount())
				}
			}
		})
	}
}

func TestFragmentResultAtomicAnchors(t *testing.T) {
	for _, direction := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
		cfg := khipu.Config{Streaming: &khipu.StreamingConfig{Resolver: helpers.DefaultStyleResolver{}, Defaults: contracts.ResolvedRunStyle{Font: helpers.NewSyntheticFont(), EmSize: 10 * dimen.BP}, NewShaper: func() (contracts.StreamingShaper, error) { return helpers.NewSyntheticStreamingShaper(8) }}}
		p, err := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("a\uFFFC\uFFFCb\n\uFFFC"), Direction: direction, Atomics: []contracts.AtomicAnchor{{ID: 7, ByteOffset: 1}, {ID: 2, ByteOffset: 4}, {ID: 9, ByteOffset: 9}}}, khipu.PrepareOptions{}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		out, err := p.Layout(paragraph.LayoutRequest{Params: resultParams(), Horizontal: &paragraph.HorizontalLayout{}, Atomics: []paragraph.AtomicBox{
			{ID: 7, BorderWidth: 2 * dimen.BP, BorderHeight: 4 * dimen.BP, Margin: paragraph.AtomicMargins{Left: -3 * dimen.BP, Right: -5 * dimen.BP, Bottom: 2 * dimen.BP}, Alignment: paragraph.AlignBottomMarginEdge},
			{ID: 2, Alignment: paragraph.AlignBottomMarginEdge},
			{ID: 9, Alignment: paragraph.AlignBottomMarginEdge},
		}})
		if err != nil {
			t.Fatal(err)
		}
		f, err := paragraph.Fragment(out.VList)
		if err != nil {
			t.Fatal(err)
		}
		r, err := render.BuildFragmentResult(f, render.TextPaint{}, &onlyOrder{})
		if err != nil {
			t.Fatal(err)
		}
		if r.AtomicCount() != 3 {
			t.Fatal(r.AtomicCount())
		}
		for i, want := range f.AtomicPlacements() {
			a, _ := r.Atomic(i)
			l, _ := r.Line(a.Line)
			if a.ID != want.ID || a.Line != want.Line || a.X != want.X || a.Y != want.Y || a.BeforeGlyph < l.Glyphs.Start || a.BeforeGlyph > l.Glyphs.End {
				t.Fatal(a, want)
			}
			if i < 2 && a.BeforeGlyph != 1 {
				t.Fatal("adjacent anchors lost their boundary", a)
			}
			if i == 2 && (a.BeforeGlyph != 2 || l.Glyphs.Start != l.Glyphs.End) {
				t.Fatal("glyphless line", a, l)
			}
		}
		a, _ := r.Atomic(0)
		a.X = 999
		again, _ := r.Atomic(0)
		if again.X == 999 {
			t.Fatal("mutable atomic")
		}
		if direction == bidi.LeftToRight {
			a, _ := r.Atomic(0)
			b, _ := r.Atomic(1)
			if b.X >= a.X {
				t.Fatal("fixture lost decreasing anchors", a, b)
			}
		}
	}
}

// Keep inputs in a separate stack frame so GC assertions measure actual result
// ownership rather than compiler liveness of test temporaries.
func detachedResult(t *testing.T) (*render.FragmentResult, weak.Pointer[layout.Fragment], weak.Pointer[khipu.FrozenKhipu], weak.Pointer[onlyOrder]) {
	f, _ := resultFragment(t)
	o := &onlyOrder{}
	r, err := render.BuildFragmentResult(f, render.TextPaint{Spans: []render.SolidPaintSpan{{Start: 0, End: 1, Color: color.NRGBA{A: 255}}}}, o)
	if err != nil {
		t.Fatal(err)
	}
	return r, weak.Make(f), weak.Make(f.Frozen()), weak.Make(o)
}

func TestFragmentResultReleasesConstructionInputs(t *testing.T) {
	r, fragment, frozen, order := detachedResult(t)
	for range 5 {
		runtime.GC()
	}
	if fragment.Value() != nil || frozen.Value() != nil || order.Value() != nil {
		t.Fatal("retained construction inputs")
	}
	g, _ := r.Glyph(2)
	font, _ := r.Font(g.Font)
	if g.GlyphID != 'א'+1 || !font.Instance.Valid() || font.Instance.Scale().ToDU(1) <= 0 {
		t.Fatal("lost retained font", g)
	}
	runtime.KeepAlive(r)
}
