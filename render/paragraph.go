package render

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/layout"
	typestyle "github.com/npillmayer/typography/style"
	"golang.org/x/image/colornames"
)

// Services supplies both capabilities required by outline proof construction.
// Backend and Identity must be nonnil; no default is installed. One adapter may
// implement both. Keep them stable and usable during construction; a completed
// proof retains neither service. [BuildFragmentResult] only needs [GlyphOrderer].
type Services struct {
	Backend  Backend
	Identity fontmeta.IdentityProvider
}

// ParagraphInput borrows completed immutable placements and frozen content.
// Text and Paint address the same processed UTF-8 stream used for layout.
// Each glyph receives the paint at its retained logical source anchor.
// Frozen must be VList.Frozen(). Text is required for source mapping even when
// Paint is empty. Paint uses the first covering span, with black for uncovered
// anchors; supported colors are named, hex or transparent. Keep inputs stable
// during construction; the proof retains none of them.
type ParagraphInput struct {
	Frozen *khipu.FrozenKhipu
	VList  *layout.VList
	Text   string
	Paint  []typestyle.PaintSpan
}

// Glyph is one positioned outline record in physical drawing order.
// Line indexes the returned proof's local Lines; Knot indexes its frozen owner.
// X/Y use big points; Scale converts font units to big points.
// Path uses font units with downward Y; apply Scale and then translate by X/Y.
// Color is a validated named, hex or transparent color. FaceSHA256 identifies
// the retained font bytes. SourceByte is an anchor in the complete processed
// UTF-8 paragraph; Cluster is the shaper's scalar anchor (replacement-local for
// replacement material). These diagnostic anchors are not semantic text output.
type Glyph struct {
	Line, Knot       int
	SourceByte       uint64 // original UTF-8 anchor
	GlyphID, Cluster uint32
	X, Y, Scale      float64
	Color, Path      string
	FaceSHA256       string
}

// Line contains logical line geometry in big points with downward-positive Y.
// Width is occupied width; TargetWidth is the requested line width, not ink bounds.
type Line struct{ X, Baseline, Top, Height, Width, TargetWidth float64 }

// ParagraphProof owns detached, caller-mutable glyph and line slices. It retains
// no font services, layout input or source text. Bounds include the origin,
// logical line rectangles and outline control points in big points; they are
// conservative proof bounds, not tight glyph-ink bounds.
type ParagraphProof struct {
	Glyphs                 []Glyph
	Lines                  []Line
	MinX, MinY, MaxX, MaxY float64
}

var hexColor = regexp.MustCompile(`^#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$`)

// proofColor implements the proof API's string-color contract. Unlike TextPaint,
// uncovered anchors default to black; this path does not resolve CSS styles.
func proofColor(spans []typestyle.PaintSpan, pos uint64) (string, error) {
	color := "black"
	for _, s := range spans {
		if s.Start <= pos && pos < s.End {
			color = strings.ToLower(strings.TrimSpace(s.Paint.Color))
			break
		}
	}
	if color == "transparent" || hexColor.MatchString(color) {
		return color, nil
	}
	if _, ok := colornames.Map[color]; ok {
		return color, nil
	}
	return "", fmt.Errorf("unsupported proof color %q: use a named or hex color", color)
}

// BuildParagraphProof builds detached outline paths for all lines in input.VList.
// Vertical placement comes from retained layout; no shaping, line breaking,
// metric queries, restacking or file loading occurs. Outline backends may parse
// retained resource bytes lazily.
//
// Knots are already in physical order. Backend.VisualOrder converts each detached
// directional glyph fragment once, preserving its supplied advances and offsets.
// Atomic interiors and document transforms belong to the consumer. Use
// [BuildFragmentProof] when painting a selected page fragment to avoid repeating
// lines from its original owner.
//
// Construction is synchronous. Errors return nil, with no partial proof; service
// causes are preserved. A completed proof owns its records and needs no inputs
// or services to remain alive.
func BuildParagraphProof(input ParagraphInput, services Services) (*ParagraphProof, error) {
	if input.Frozen == nil || input.VList == nil || input.VList.Frozen() != input.Frozen || services.Backend == nil || services.Identity == nil {
		return nil, fmt.Errorf("glyph proof requires retained placements, matching frozen content and rendering services")
	}

	return buildRetainedProof(input, services, input.VList.Lines())
}

// Both public entry points supply validated immutable placements. Keep source
// coordinates and frozen knot indexes intact while selecting only these lines.
func buildRetainedProof(input ParagraphInput, services Services, placements []layout.Line) (*ParagraphProof, error) {
	p := &ParagraphProof{}
	err := walkRetained(input.Frozen, placements, retainedVisitor{
		line: func(placement layout.Line) {
			line := placement.Horizontal
			p.Lines = append(p.Lines, Line{placement.X, placement.Baseline, placement.Top, placement.Height, line.Width.Points(), line.TargetWidth.Points()})
			p.include(placement.X, placement.Top)
			p.include(placement.X+math.Max(line.Width.Points(), line.TargetWidth.Points()), placement.Top+placement.Height)
		},
		text: func(placement layout.Line, k int, knot khipu.FrozenKnot, t khipu.FrozenText, x float64) error {
			return p.appendText(input, services, knot, t, Glyph{Line: placement.Index, Knot: k, X: x, Y: placement.Baseline})
		},
	})
	if err != nil {
		return nil, err
	}

	for _, v := range []float64{p.MinX, p.MinY, p.MaxX, p.MaxY} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("non-finite outline bounds")
		}
	}
	return p, nil
}

// include expands conservative bounds from their initial origin. Preserve the
// min/max order, including non-finite values checked after the complete walk.
func (p *ParagraphProof) include(x, y float64) {
	p.MinX = math.Min(p.MinX, x)
	p.MaxX = math.Max(p.MaxX, x)
	p.MinY = math.Min(p.MinY, y)
	p.MaxY = math.Max(p.MaxY, y)
}

// appendText resolves identity and paint before ordering a detached fragment.
// origin supplies its line/knot indexes and initial pen position. Glyph advances
// affect only this fragment; the enclosing line advances by the frozen knot width.
func (p *ParagraphProof) appendText(input ParagraphInput, services Services, knot khipu.FrozenKnot, t khipu.FrozenText, origin Glyph) error {
	if !t.Context.Params.Font.Valid() {
		return fmt.Errorf("invalid retained font instance")
	}
	identity, err := services.Identity.Identify(t.Context.Params.Font.Face())
	if err != nil {
		return err
	}
	// Validate paint before invoking ordering/outline services, preserving failure precedence.
	if _, err := proofColor(input.Paint, knot.Source.Bytes.Start); err != nil {
		return err
	}
	sources, err := PaintSources(input.Text, knot, t)
	if err != nil {
		return err
	}
	scale := t.Context.Params.Font.Scale().ToDU(1) / float64(dimen.BP)
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return fmt.Errorf("invalid retained glyph scale")
	}
	// CopyText owns these slices; in-place ordering leaves frozen data intact.
	visual, err := services.Backend.VisualOrder(t.Glyphs, t.Context.Params.Direction)
	if err != nil {
		return fmt.Errorf("glyph proof line %d knot %d: %w", origin.Line, origin.Knot, err)
	}
	return walkGlyphs(visual, nil, scale, origin.X, origin.Y, func(_ int, g contracts.ShapedGlyph, gx, gy float64) error {
		source := sources[g.Cluster]
		color, err := proofColor(input.Paint, source)
		if err != nil {
			return err
		}
		glyph := Glyph{Line: origin.Line, Knot: origin.Knot, SourceByte: source, GlyphID: g.GlyphID, Cluster: g.Cluster, X: gx, Y: gy, Scale: scale, Color: color, FaceSHA256: identity.SHA256}
		return p.appendGlyph(services.Backend, t.Context.Params.Font.Face(), glyph)
	})
}

// appendGlyph validates the physical origin before querying retained outlines,
// then records conservative control-point bounds and the detached glyph value.
func (p *ParagraphProof) appendGlyph(backend Backend, face contracts.FontFace, glyph Glyph) error {
	if math.IsNaN(glyph.X) || math.IsNaN(glyph.Y) || math.IsInf(glyph.X, 0) || math.IsInf(glyph.Y, 0) {
		return fmt.Errorf("non-finite glyph origin")
	}
	outline, err := backend.Outline(face, glyph.GlyphID)
	if err != nil {
		return err
	}
	for _, point := range outline.Points {
		p.include(glyph.X+point.X*glyph.Scale, glyph.Y+point.Y*glyph.Scale)
	}
	glyph.Path = outline.Path
	p.Glyphs = append(p.Glyphs, glyph)
	return nil
}
