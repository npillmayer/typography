package render

import (
	"fmt"
	"image/color"
	"io"
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/layout"
	"golang.org/x/text/unicode/bidi"
)

// GlyphOrderer selects physical drawing order for one retained directional text
// piece. Input is borrowed for the call: do not mutate or retain it. Return every
// logical index exactly once. The result never retains the service or permutation.
// Direction is the piece's retained left-to-right or right-to-left shaping
// direction; bidi resolution and ordering of knots have already happened.
type GlyphOrderer interface {
	// VisualPermutation returns logical indexes in physical drawing order.
	// It needs no font, outline or identity capability.
	VisualPermutation(logical []contracts.ShapedGlyph, direction bidi.Direction) ([]int, error)
}

// SolidPaintSpan addresses a nonempty half-open UTF-8 byte range in the complete
// processed paragraph, including when constructing a suffix fragment.
type SolidPaintSpan struct {
	Start, End uint64
	Color      color.NRGBA
}

// TextPaint contains already-resolved solid colors. Spans must be ordered,
// nonoverlapping and on source UTF-8 boundaries. Gaps use Default. The zero
// color is transparent; there is no implicit black or CSS interpretation.
type TextPaint struct {
	Default color.NRGBA
	Spans   []SolidPaintSpan
}

// IndexRange is a half-open [Start, End) range in one result-local table.
// An empty range has Start == End; a range does not identify its owning result.
type IndexRange struct{ Start, End int }

// FragmentLine holds logical allocation, not glyph ink bounds. Its ranges
// partition the result's glyph and atomic tables in selected line order.
// Geometry uses fragment-local big points, Y down. X is the line origin, Top is
// the line-box top and Baseline is measured from the fragment origin. Width is
// occupied width; TargetWidth is the requested width. Neither is an ink bound.
type FragmentLine struct {
	X, Top, Height, Baseline float64
	Width, TargetWidth       float64
	Glyphs, Atomics          IndexRange
}

// PositionedGlyph is a selected GID, result-local font index and final local
// origin, including all shaping offsets. Coordinates use big points, Y down.
// Font indexes [FragmentResult.Font]; use that entry's face for GlyphID. X/Y
// already include font scaling and require only the consumer's page translation.
type PositionedGlyph struct {
	GlyphID uint32
	Font    int
	X, Y    float64
	Color   color.NRGBA
}

// RetainedFont preserves an existing sized instance and its captured conversion.
// Face/scale services are strongly referenced but borrowed: callers must keep
// them stable and usable. The result never closes, rebinds or queries metrics.
// Entries need not be deduplicated; arbitrary face interfaces are never compared.
// UnitsToBP converts font units to big points, for example for outline paths;
// positioned glyph origins are already in big points. Returning a font record
// by value does not detach the services contained in Instance.
type RetainedFont struct {
	Instance  contracts.FontInstance
	UnitsToBP float64
}

// AtomicAnchor copies an authoritative fragment-local border origin. ID is
// paragraph-local. BeforeGlyph is a boundary within the owning line's glyph
// range, including its end. Adjacent anchors can share a boundary and retain
// their frozen traversal order, even with coincident or decreasing X positions.
// Line indexes the result's local lines; BeforeGlyph indexes its glyph table,
// not a line-relative slice. X/Y are the border origin in big points, Y down.
// Child contents are absent. The external bridge qualifies IDs, composes children
// and enters their box traversal at these boundaries.
type AtomicAnchor struct {
	ID          contracts.AtomicID
	Line        int
	BeforeGlyph int
	X, Y        float64
}

// FragmentResult owns immutable numeric/color records and borrowed font bindings.
// It retains no fragment, frozen content, source text, clusters, ordering service
// or preparation. Construct with BuildFragmentResult; the zero value is empty
// for inspection but is not a constructed result. Inspection is concurrency-safe.
// A nil pointer is also safe to inspect. This guarantee covers the result's own
// records, not concurrent calls into borrowed font services.
type FragmentResult struct {
	box     layout.Box
	lines   []FragmentLine
	glyphs  []PositionedGlyph
	fonts   []RetainedFont
	atomics []AtomicAnchor
}

// Box returns the fragment's logical allocation in big points, not ink bounds.
// A nil result returns an empty box with no baseline.
func (r *FragmentResult) Box() layout.Box {
	if r == nil {
		return layout.Box{}
	}
	return r.box
}

// LineCount returns the number of selected lines, or zero for a nil result.
func (r *FragmentResult) LineCount() int {
	if r == nil {
		return 0
	}
	return len(r.lines)
}

// GlyphCount returns the number of positioned glyphs, or zero for a nil result.
func (r *FragmentResult) GlyphCount() int {
	if r == nil {
		return 0
	}
	return len(r.glyphs)
}

// FontCount returns the number of font bindings, or zero for a nil result.
// Bindings are not necessarily distinct faces or sizes.
func (r *FragmentResult) FontCount() int {
	if r == nil {
		return 0
	}
	return len(r.fonts)
}

// AtomicCount returns the number of selected atomic anchors, or zero for a nil result.
func (r *FragmentResult) AtomicCount() int {
	if r == nil {
		return 0
	}
	return len(r.atomics)
}

// Line returns selected line i by value. Ranges address the result's glyph and
// atomic tables. Invalid indexes, including on a nil result, return zero and false.
func (r *FragmentResult) Line(i int) (FragmentLine, bool) {
	if r == nil {
		return FragmentLine{}, false
	}
	return resultEntry(r.lines, i)
}

// Glyph returns glyph i by value in physical drawing order. Invalid indexes,
// including on a nil result, return zero and false. Do not sort the table by X.
func (r *FragmentResult) Glyph(i int) (PositionedGlyph, bool) {
	if r == nil {
		return PositionedGlyph{}, false
	}
	return resultEntry(r.glyphs, i)
}

// Font returns binding i by value, retaining borrowed services in Instance.
// Invalid indexes, including on a nil result, return zero and false.
func (r *FragmentResult) Font(i int) (RetainedFont, bool) {
	if r == nil {
		return RetainedFont{}, false
	}
	return resultEntry(r.fonts, i)
}

// Atomic returns anchor i by value in retained traversal order. Invalid indexes,
// including on a nil result, return zero and false.
func (r *FragmentResult) Atomic(i int) (AtomicAnchor, bool) {
	if r == nil {
		return AtomicAnchor{}, false
	}
	return resultEntry(r.atomics, i)
}

func resultEntry[T any](table []T, i int) (T, bool) {
	if i < 0 || i >= len(table) {
		var zero T
		return zero, false
	}
	return table[i], true
}

// BuildFragmentResult captures only selected fragment geometry and paint. It
// never shapes, breaks, restacks, extracts outlines, identifies font resources
// or binds a new font instance. Each nonempty selected text piece is ordered once.
// The fragment and orderer must be nonnil, even for an empty selection.
//
// Inputs/services are borrowed synchronously. With no spans, no source text is
// read or mapped. Otherwise source is read temporarily from the frozen paragraph
// and PaintSources supplies the supported explicit soft-hyphen mapping. Unknown
// generated spelling fails only when mapping is needed to choose glyph color.
// Glyphless material still advances the knot pen but needs no font/paint entry.
// Spans and transient source mappings are discarded after construction; each
// glyph gets one color under the existing paragraph painting rules.
//
// After success, callers may release the fragment, source, paint and orderer.
// The exact sized font services remain borrowed through [RetainedFont]; keep
// them stable and usable for as long as consumers use the result.
//
// Failure returns nil and preserves causes with original line/knot context;
// invalid input wraps contracts.ErrIllegalArguments. An empty selected range
// returns a valid empty result with no baseline and makes no ordering calls.
func BuildFragmentResult(fragment *layout.Fragment, paint TextPaint, orderer GlyphOrderer) (*FragmentResult, error) {
	lines, err := fragmentLines(fragment)
	if err != nil {
		return nil, err
	}
	if nilOrderer(orderer) {
		return nil, invalidRender("missing glyph orderer")
	}
	source, err := paintSource(fragment.Frozen(), paint)
	if err != nil {
		return nil, err
	}
	r := &FragmentResult{box: fragment.Box()}
	b := resultBuilder{result: r, paint: paint, source: source, orderer: orderer}
	atomics, nextAtomic := fragment.AtomicPlacements(), 0
	err = walkRetained(fragment.Frozen(), lines, retainedVisitor{
		line: func(l layout.Line) {
			r.lines = append(r.lines, FragmentLine{
				X: l.X, Top: l.Top, Height: l.Height, Baseline: l.Baseline,
				Width: l.Horizontal.Width.Points(), TargetWidth: l.Horizontal.TargetWidth.Points(),
				Glyphs: IndexRange{len(r.glyphs), len(r.glyphs)}, Atomics: IndexRange{len(r.atomics), len(r.atomics)},
			})
		},
		text: func(l layout.Line, k int, knot khipu.FrozenKnot, snapshot khipu.FrozenText, x float64) error {
			if err := b.appendText(snapshot, knot, x, l.Baseline); err != nil {
				return fmt.Errorf("fragment result line %d (original %d) knot %d: %w", l.Index, fragment.Range().Start+l.Index, k, err)
			}
			r.lines[l.Index].Glyphs.End = len(r.glyphs)
			return nil
		},
		atomic: func(l layout.Line, k int, id contracts.AtomicID) error {
			if nextAtomic >= len(atomics) {
				return invalidRender("line %d knot %d: missing atomic placement", l.Index, k)
			}
			a := atomics[nextAtomic]
			if a.ID != id || a.Line != l.Index || !finitePosition(a.X) || !finitePosition(a.Y) {
				return invalidRender("line %d knot %d: mismatched atomic placement", l.Index, k)
			}
			r.atomics = append(r.atomics, AtomicAnchor{ID: id, Line: l.Index, BeforeGlyph: len(r.glyphs), X: a.X, Y: a.Y})
			r.lines[l.Index].Atomics.End = len(r.atomics)
			nextAtomic++
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if nextAtomic != len(atomics) {
		return nil, invalidRender("unmatched atomic placements")
	}
	return r, nil
}

// resultBuilder holds temporary paint and ordering inputs until a complete result
// can be published. Only detached records and existing font bindings escape.
type resultBuilder struct {
	result  *FragmentResult
	paint   TextPaint
	source  string
	orderer GlyphOrderer
}

// appendText maps paint in logical coordinates before permuting glyph ordinals.
// Font bindings are per text piece; comparing arbitrary face interfaces for
// deduplication would impose an unsupported comparability requirement.
func (b *resultBuilder) appendText(t khipu.FrozenText, knot khipu.FrozenKnot, x, y float64) error {
	if len(t.Glyphs) == 0 {
		return nil
	}
	instance := t.Context.Params.Font
	if !instance.Valid() {
		return invalidRender("invalid retained font instance")
	}
	scale := instance.Scale().ToDU(1) / float64(dimen.BP)
	if !finitePosition(scale) || scale <= 0 {
		return invalidRender("invalid retained glyph scale")
	}
	direction := t.Context.Params.Direction
	if direction != bidi.LeftToRight && direction != bidi.RightToLeft {
		return invalidRender("invalid retained text direction")
	}
	var colors []color.NRGBA
	if len(b.paint.Spans) > 0 {
		sources, err := PaintSources(b.source, knot, t)
		if err != nil {
			return fmt.Errorf("%w: paint mapping: %w", contracts.ErrIllegalArguments, err)
		}
		colors = make([]color.NRGBA, len(t.Glyphs))
		for i, g := range t.Glyphs {
			colors[i] = b.paint.at(sources[g.Cluster])
		}
	}
	// Keep the shaper's records authoritative even if an ordering implementation
	// violates its borrow contract. Nothing from its scratch is retained.
	argument := slices.Clone(t.Glyphs)
	order, err := b.orderer.VisualPermutation(argument, direction)
	if err != nil {
		return err
	}
	if !slices.Equal(argument, t.Glyphs) {
		return invalidRender("glyph orderer mutated input")
	}
	if err := validatePermutation(order, len(t.Glyphs)); err != nil {
		return err
	}
	font := len(b.result.fonts)
	b.result.fonts = append(b.result.fonts, RetainedFont{Instance: instance, UnitsToBP: scale})
	return walkGlyphs(t.Glyphs, order, scale, x, y, func(i int, g contracts.ShapedGlyph, gx, gy float64) error {
		paint := b.paint.Default
		if colors != nil {
			paint = colors[i]
		}
		b.result.glyphs = append(b.result.glyphs, PositionedGlyph{GlyphID: g.GlyphID, Font: font, X: gx, Y: gy, Color: paint})
		return nil
	})
}

func validatePermutation(order []int, n int) error {
	if len(order) != n {
		return invalidRender("glyph order is not a complete permutation")
	}
	seen := make([]bool, n)
	for _, i := range order {
		if i < 0 || i >= n || seen[i] {
			return invalidRender("glyph order is not a bijection")
		}
		seen[i] = true
	}
	return nil
}

// paintSource reads and validates full-paragraph byte coordinates only when a
// span needs them. Uniform paint works without reconstructing source spelling.
func paintSource(frozen *khipu.FrozenKhipu, paint TextPaint) (string, error) {
	if len(paint.Spans) == 0 {
		return "", nil
	}
	r, err := frozen.SourceReader(khipu.ByteRange{End: frozen.SourceLen()})
	if err != nil {
		return "", fmt.Errorf("fragment paint source: %w", err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("fragment paint source: %w", err)
	}
	text := string(data)
	if !utf8.ValidString(text) {
		return "", invalidRender("invalid UTF-8 paint source")
	}
	var end uint64
	for _, s := range paint.Spans {
		if s.Start >= s.End || s.Start < end || s.End > uint64(len(text)) || !byteBoundary(text, s.Start) || !byteBoundary(text, s.End) {
			return "", invalidRender("invalid solid paint span [%d,%d)", s.Start, s.End)
		}
		end = s.End
	}
	return text, nil
}

func (p TextPaint) at(pos uint64) color.NRGBA {
	for _, s := range p.Spans {
		if s.Start > pos {
			break
		}
		if pos < s.End {
			return s.Color
		}
	}
	return p.Default
}

// nilOrderer also rejects typed nils carried by a nonnil interface.
func nilOrderer(orderer GlyphOrderer) bool {
	if orderer == nil {
		return true
	}
	v := reflect.ValueOf(orderer)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Interface, reflect.Chan:
		return v.IsNil()
	}
	return false
}
