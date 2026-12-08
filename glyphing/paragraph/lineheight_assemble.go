package paragraph

import (
	"fmt"
	"math"
	"sort"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/layout"
)

// assembleLineHeight measures the strut, source styles and frozen lines in that
// order. Only a fully assembled vlist is published.
func assembleLineHeight(f *khipu.FrozenKhipu, l *LineLayout, text styled.Text, cfg khipu.Config, atomics map[contracts.AtomicID]AtomicBox, first FirstLineMinimum, leading LeadingBox) (*assembly, error) {
	// The caller supplies CSS-processed text. An empty source has no text,
	// preserved whitespace/newline, or atomic content. Unless an active first-line
	// constraint requires a line, keep only the frozen diagnostic material.
	if text.Raw().Len() == 0 && len(atomics) == 0 && !first.Active && leading.ID == 0 {
		return &assembly{frozen: f}, nil
	}
	strut, err := cssFaceMetrics(cfg.Streaming.Defaults)
	if err != nil {
		return nil, err
	}
	sa, sd, err := l.Default.extents(strut)
	if err != nil {
		return nil, err
	}
	runs, err := lineHeightSourceMetrics(f, text, cfg)
	if err != nil {
		return nil, err
	}
	v := &assembly{frozen: f}
	top := 0.0
	for i := 0; i < f.LineCount(); i++ {
		line, _ := f.Line(i)
		extents, err := measureLineHeight(f, line, l, runs, atomics, lineHeightExtents{sa, sd})
		if err != nil {
			return nil, err
		}
		for k := line.FirstKnot; k < line.FirstKnot+line.KnotCount; k++ {
			if id, ok := f.Generated(k); ok {
				if id != leading.ID {
					return nil, invalidInput("leading geometry identity")
				}
				extents.ascent = math.Max(extents.ascent, leading.Baseline.Points())
				extents.descent = math.Max(extents.descent, (leading.Height - leading.Baseline).Points())
			}
		}
		if i == 0 && first.Active {
			extents.ascent = math.Max(extents.ascent, first.Above.Points())
			extents.descent = math.Max(extents.descent, first.Below.Points())
		}
		top, err = appendLineHeight(v, i, line, top, extents)
		if err != nil {
			return nil, err
		}
	}

	v.box.Extent = top
	return v, nil
}

// lineHeightSourceMetrics excludes attached marker-only styles before resolving
// source metrics for surviving spaces and explicit LF controls. Frozen glyphs retain their own metrics.
func lineHeightSourceMetrics(f *khipu.FrozenKhipu, text styled.Text, cfg khipu.Config) ([]metricRun, error) {
	var excluded []khipu.ByteRange
	for i := 0; i < f.KnotCount(); i++ {
		if _, ok := f.Atomic(i); ok {
			knot, _ := f.Knot(i)
			excluded = append(excluded, knot.Source.Bytes)
		}
	}
	sort.Slice(excluded, func(i, j int) bool { return excluded[i].Start < excluded[j].Start })
	return sourceMetrics(text, cfg, excluded)
}

// lineHeightExtents holds signed effective distances above and below the baseline.
// Each line starts with the strut and takes maxima in frozen traversal order.
type lineHeightExtents struct{ ascent, descent float64 }

// includeText applies every intersecting override and the default in uncovered
// source intervals. Layout ranges do not split shaping or reset source origins.
func (e *lineHeightExtents) includeText(l *LineLayout, start, end uint64, m fontExtents) error {
	add := func(h LineHeight) error {
		x, y, err := h.extents(m)
		if err != nil {
			return err
		}
		e.ascent = math.Max(e.ascent, x)
		e.descent = math.Max(e.descent, y)
		return nil
	}
	at := start
	j := sort.Search(len(l.Runs), func(j int) bool { return l.Runs[j].End > start })
	for ; j < len(l.Runs) && l.Runs[j].Start < end; j++ {
		s := l.Runs[j]
		if s.Start > at {
			if e := add(l.Default); e != nil {
				return e
			}
		}
		if e := add(s.Height); e != nil {
			return e
		}
		at = min(end, s.End)
	}
	if at < end {
		return add(l.Default)
	}
	return nil
}

// measureLineHeight combines atomic geometry, frozen glyph metrics and surviving
// source spaces and LF controls. Generated fill and silent discretionary text do not contribute.
func measureLineHeight(f *khipu.FrozenKhipu, line khipu.FrozenLine, l *LineLayout, runs []metricRun, atomics map[contracts.AtomicID]AtomicBox, extents lineHeightExtents) (lineHeightExtents, error) {
	for k := line.FirstKnot; k < line.FirstKnot+line.KnotCount; k++ {
		if id, ok := f.Atomic(k); ok {
			box, exists := atomics[id]
			if !exists {
				return lineHeightExtents{}, fmt.Errorf("%w: missing atomic box", contracts.ErrIllegalArguments)
			}
			extents.ascent = math.Max(extents.ascent, float64(box.above())/float64(dimen.BP))
			extents.descent = math.Max(extents.descent, 0)
			continue
		}
		knot, _ := f.Knot(k)
		src := knot.Source.Bytes
		if src.End <= src.Start {
			continue
		} // generated paragraph fill
		tx, ok := f.CopyText(k)
		if ok {
			if len(tx.Glyphs) == 0 {
				continue
			} // silent discretionary material
			m, e := cssMetrics(tx.Context.Params.Font)
			if e != nil {
				return lineHeightExtents{}, e
			}
			if e = extents.includeText(l, src.Start, src.End, m); e != nil {
				return lineHeightExtents{}, e
			}
		} else {
			// Glue and LF have no glyph context. Use their own source fonts and
			// line-height spans, including on a glyphless break-produced line.
			j := sort.Search(len(runs), func(j int) bool { return runs[j].end > src.Start })
			for ; j < len(runs) && runs[j].start < src.End; j++ {
				r := runs[j]
				if e := extents.includeText(l, max(src.Start, r.start), min(src.End, r.end), r.metrics); e != nil {
					return lineHeightExtents{}, e
				}
			}
		}
	}
	return extents, nil
}

// appendLineHeight validates completed geometry before retaining a line box.
// Keep the float64 operation order and signed baseline; no compatibility kern
// or integer-DU rounding belongs in CSS line-height placement.
func appendLineHeight(v *assembly, i int, line khipu.FrozenLine, top float64, extents lineHeightExtents) (float64, error) {
	height := extents.ascent + extents.descent
	baseline := top + extents.ascent
	end := top + height
	width := math.Max(line.Width.Points(), line.TargetWidth.Points())
	if !dimension(height) || !dimension(end) || !dimension(math.Abs(baseline)) || !dimension(width) || line.Width < 0 || line.TargetWidth < 0 {
		return 0, fmt.Errorf("%w: line-height line %d: geometry outside finite dimension range", contracts.ErrIllegalArguments, i)
	}
	v.lines = append(v.lines, layout.Line{Index: i, Top: top, Baseline: baseline, Ascent: extents.ascent, Descent: extents.descent, Height: height, Horizontal: line})
	v.material = append(v.material, layout.Material{Kind: layout.LineBox, Child: i, Top: top, Extent: height})
	v.box.Width = math.Max(v.box.Width, width)
	if i == 0 {
		v.box.Baseline = baseline
		v.box.HasBaseline = true
	}
	return end, nil
}
