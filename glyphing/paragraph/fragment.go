package paragraph

import (
	"fmt"
	"math"

	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/typography/layout"
)

// Fragment makes a whole-VList immutable view without recomputing geometry.
// It retains the frozen owner, including diagnostic content for suppressed empty
// source. Custom material arrangements unsupported by layout.NewFragment fail.
func Fragment(v *layout.VList) (*layout.Fragment, error) {
	if v == nil {
		return nil, fmt.Errorf("%w: fragment requires context and vlist", contracts.ErrIllegalArguments)
	}

	lines := v.Lines()
	local := make([]layout.FragmentLine, len(lines))
	for i, l := range lines {
		local[i] = layout.FragmentLine{Line: l, OriginalIndex: i}
	}
	return layout.NewFragment(v.Frozen(), layout.LineRange{End: len(lines)}, v.Box(), local, v.Materials(), v.AtomicPlacements(), v.GeneratedPlacements()...)
}

// SplitFragment partitions at an interior, fragment-local line boundary.
// All CSS line boxes, including their leading, are preserved. The second
// fragment is rebased by its first line's former top. Frozen
// content, source coordinates and horizontal order remain unchanged; no metrics,
// shaping or rendering services are called. Both results are nil on failure.
func SplitFragment(f *layout.Fragment, at int) (*layout.Fragment, *layout.Fragment, error) {
	if f == nil || f.Frozen() == nil || at <= 0 || at >= f.Range().End-f.Range().Start {
		return nil, nil, fmt.Errorf("%w: split requires an interior line boundary", contracts.ErrIllegalArguments)
	}

	lines, materials, atomics := f.Lines(), f.Materials(), f.AtomicPlacements()
	// Partition by material order, not Top: zero-height lines can coincide.
	cut := 0
	for cut < len(materials) && !(materials[cut].Kind == layout.LineBox && materials[cut].Child == at) {
		cut++
	}
	acut := 0
	for acut < len(atomics) && atomics[acut].Line < at {
		acut++
	}
	first, err := fragmentPart(f, 0, lines[:at], materials[:cut], atomics[:acut])
	if err != nil {
		return nil, nil, err
	}
	second, err := fragmentPart(f, at, lines[at:], materials[cut:], atomics[acut:])
	if err != nil {
		return nil, nil, err
	}

	return first, second, nil
}

// fragmentPart consumes private detached slices. Extent follows the final
// retained material, avoiding a new sum of rounded line heights.
func fragmentPart(owner *layout.Fragment, offset int, lines []layout.FragmentLine, materials []layout.Material, atomics []layout.AtomicPlacement) (*layout.Fragment, error) {
	origin := lines[0].Top
	box := layout.Box{HasBaseline: true}
	for i := range lines {
		l := &lines[i]
		l.Index = i
		l.Top -= origin
		l.Baseline -= origin
		box.Width = math.Max(box.Width, math.Max(l.Horizontal.Width.Points(), l.Horizontal.TargetWidth.Points()))
	}
	for i := range materials {
		materials[i].Top -= origin
		if materials[i].Kind == layout.LineBox {
			materials[i].Child -= offset
		}
	}
	for i := range atomics {
		atomics[i].Line -= offset
		atomics[i].Y -= origin
	}
	box.Baseline = lines[0].Baseline
	last := materials[len(materials)-1]
	box.Extent = last.Top + last.Extent
	var generated []layout.GeneratedPlacement
	for _, g := range owner.GeneratedPlacements() {
		if g.Line >= offset && g.Line < offset+len(lines) {
			g.Line -= offset
			g.Y -= origin
			generated = append(generated, g)
		}
	}
	start := owner.Range().Start + offset
	return layout.NewFragment(owner.Frozen(), layout.LineRange{Start: start, End: start + len(lines)}, box, lines, materials, atomics, generated...)
}
