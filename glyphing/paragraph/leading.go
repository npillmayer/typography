package paragraph

import (
	"math"

	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/layout"
	"github.com/npillmayer/uax/bidi"
)

// LeadingBox is fixed, baseline-aligned generated material before source text.
// Width/Height describe its metric box, Baseline is measured from its top, and
// Gap follows it in inline direction. NoWrapAfter suppresses the generated gap
// break without affecting source hard breaks. Geometry is copied at Prepare; no source,
// style, font or paint is invented. Zero ID denotes absence only internally.
type LeadingBox struct {
	ID                           contracts.GeneratedID
	Width, Height, Baseline, Gap dimen.DU
	NoWrapAfter                  bool
}

func (b LeadingBox) valid() bool {
	return b.ID != 0 && b.Width >= 0 && b.Height >= 0 && b.Baseline >= 0 && b.Baseline <= b.Height && b.Gap >= 0 && b.Height < dimen.Fil && int64(b.Width)+int64(b.Gap) < int64(dimen.Fil)
}
func placeLeading(v *assembly, b LeadingBox, dir bidi.Direction) error {
	for _, l := range v.lines {
		pen := int64(l.Horizontal.LeftSkip)
		for i := l.Horizontal.FirstKnot; i < l.Horizontal.FirstKnot+l.Horizontal.KnotCount; i++ {
			k, _ := v.frozen.Knot(i)
			if id, ok := v.frozen.Generated(i); ok {
				if id != b.ID {
					return invalidInput("missing leading box geometry")
				}
				x := l.X + float64(pen)/float64(dimen.BP)
				if dir == bidi.RightToLeft {
					x += b.Gap.Points()
				}
				y := l.Baseline - b.Baseline.Points()
				if !dimension(math.Abs(x)) || !dimension(math.Abs(y)) {
					return invalidInput("generated placement overflow")
				}
				v.generated = append(v.generated, layout.GeneratedPlacement{ID: id, Line: l.Index, X: x, Y: y})
			}
			var err error
			pen, err = addPen(pen, int64(k.W))
			if err != nil {
				return err
			}
		}
	}
	return nil
}
