package render

import (
	"fmt"
	"math"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/typography/layout"
)

// retainedVisitor is private construction machinery shared by outline proofs
// and detached fragment results. No callback escapes into retained output.
type retainedVisitor struct {
	line   func(layout.Line)
	text   func(layout.Line, int, khipu.FrozenKnot, khipu.FrozenText, float64) error
	atomic func(layout.Line, int, contracts.AtomicID) error
}

// walkRetained keeps physical knot order and advances through all material,
// including glue, fill, silent replacements and signed atomic advances.
func walkRetained(frozen *khipu.FrozenKhipu, lines []layout.Line, visit retainedVisitor) error {
	for _, placement := range lines {
		visit.line(placement)
		h := placement.Horizontal
		x := placement.X + h.LeftSkip.Points()
		for k := h.FirstKnot; k < h.FirstKnot+h.KnotCount; k++ {
			knot, ok := frozen.Knot(k)
			if !ok || !finitePosition(x) {
				return invalidRender("line %d knot %d: invalid retained geometry", placement.Index, k)
			}
			if id, atomic := frozen.Atomic(k); atomic {
				if visit.atomic != nil {
					if err := visit.atomic(placement, k, id); err != nil {
						return err
					}
				}
			} else if snapshot, text := frozen.CopyText(k); text {
				if err := visit.text(placement, k, knot, snapshot, x); err != nil {
					return err
				}
			}
			x += knot.W.Points()
		}
		if !finitePosition(x) {
			return invalidRender("line %d: non-finite final pen", placement.Index)
		}
	}
	return nil
}

// walkGlyphs accumulates shaped advances within one text piece. The next knot
// starts at its frozen advance, not at this pen's endpoint. order is a validated
// permutation, or nil when glyphs already have physical order.
func walkGlyphs(glyphs []contracts.ShapedGlyph, order []int, scale, x, y float64, emit func(int, contracts.ShapedGlyph, float64, float64) error) error {
	for i := range glyphs {
		if order != nil {
			i = order[i]
		}
		g := glyphs[i]
		gx, gy := x+float64(g.XOffset)*scale, y-float64(g.YOffset)*scale
		if !finitePosition(gx) || !finitePosition(gy) {
			return invalidRender("non-finite glyph origin")
		}
		if err := emit(i, g, gx, gy); err != nil {
			return err
		}
		x += float64(g.XAdvance) * scale
		y -= float64(g.YAdvance) * scale
		if !finitePosition(x) || !finitePosition(y) {
			return invalidRender("non-finite glyph pen")
		}
	}
	return nil
}

// fragmentLines combines rebased fragment geometry with horizontal records from
// the original frozen lines. A suffix must not reuse the owner's vertical origin.
func fragmentLines(f *layout.Fragment) ([]layout.Line, error) {
	if f == nil || f.Frozen() == nil {
		return nil, invalidRender("missing retained fragment")
	}
	lines := f.Lines()
	placements := make([]layout.Line, len(lines))
	for i, line := range lines {
		horizontal, ok := f.Frozen().Line(line.OriginalIndex)
		if !ok {
			return nil, invalidRender("missing original line %d", line.OriginalIndex)
		}
		placements[i] = line.Line
		placements[i].Horizontal = horizontal
	}
	return placements, nil
}

func finitePosition(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func invalidRender(format string, args ...any) error {
	return fmt.Errorf("%w: %s", contracts.ErrIllegalArguments, fmt.Sprintf(format, args...))
}
