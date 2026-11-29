# render

`render` consumes completed typography layout and produces drawing data without
reshaping, rebreaking lines or changing placement. It offers two outputs:

| Output | Use | Required services |
| --- | --- | --- |
| `FragmentResult` | Positioned glyph IDs, resolved colors and sized fonts for a drawing backend | `GlyphOrderer` only; no outlines or font identity lookup |
| `ParagraphProof` | Detached outline paths, line geometry and diagnostic source anchors for a proof such as SVG | `Backend` and `font.IdentityProvider` |

Both paths preserve the existing paragraph painting rules and share retained
knot traversal and glyph pen accumulation. Page composition, box painting,
atomic interiors and output serialization belong to consumers. The package has
no dependency on `glyphing` or a concrete backend.

## Capture and inspect a fragment

Pass a selected `layout.Fragment` and an explicit orderer, such as
[`render/adapter/opentype.New`](adapter/opentype/README.md). This complete helper
prints positions; it does not draw atomic interiors or compose a page:

```go
package example

import (
    "fmt"
    "image/color"
    "io"

    "github.com/npillmayer/typography/layout"
    "github.com/npillmayer/typography/render"
)

func WriteGlyphPositions(out io.Writer, fragment *layout.Fragment,
    orderer render.GlyphOrderer) error {
    result, err := render.BuildFragmentResult(fragment, render.TextPaint{
        Default: color.NRGBA{A: 255}, // Explicit opaque black.
    }, orderer)
    if err != nil {
        return err
    }
    for i := 0; i < result.GlyphCount(); i++ {
        glyph, _ := result.Glyph(i)
        font, _ := result.Font(glyph.Font)
        if _, err := fmt.Fprintf(out, "gid %d, font %d, em %.2f bp, origin (%.2f, %.2f) bp\n",
            glyph.GlyphID, glyph.Font, font.Instance.EmSize().Points(), glyph.X, glyph.Y); err != nil {
            return err
        }
    }
    return nil
}
```

The [executable integration example](../integration/render_example_test.go) shows
explicit font loading, preparation, layout, fragment construction and inspection.
It lives in `integration` because it combines the independent glyphing and
rendering branches. Run it from the typography module root:

```sh
go test ./integration -run '^Example_fragmentResult$' -v
```

### Geometry and ownership

Positions are fragment-local fractional big points (1/72 inch), Y downward.
Glyph origins already include shaping offsets and font scaling. A consumer adds
its page/frame translation; it does not recompute advances from nominal widths.
`RetainedFont.UnitsToBP` scales font-unit data such as outlines, not these origins.
Lines and `Box()` describe logical allocation, not glyph ink bounds.

`Line`, `Glyph`, `Font` and `Atomic` return values, never mutable table slices.
Their indexes and half-open `IndexRange` values are local to this result. Each
line's ranges partition the glyph and atomic tables. Invalid indexes return a
zero value and `false`; nil or zero results inspect as empty but are not
constructed results. Empty selected ranges have no records or baseline.

After construction, release the fragment, frozen content, source, paint and
orderer if no longer needed. The result retains none of them. It strongly
references the exact sized font services through `RetainedFont.Instance`; keep
those services stable and usable while consuming the result. It never closes or
rebinds them. Font entries need not be deduplicated. Numeric/color inspection is
concurrency-safe; calling borrowed services follows their own concurrency rules.

### Foreground paint and ordering

`TextPaint.Default` covers gaps; its zero value is transparent, not black.
`Spans` are ordered, nonoverlapping, nonempty UTF-8 byte ranges in the **complete
processed paragraph**, even for a selected suffix. Their boundaries must be valid
UTF-8 boundaries. Repainting requires constructing a new result.

Uniform default paint needs no source mapping. With spans, construction reads
source temporarily and uses `PaintSources` to resolve retained scalar anchors
and supported soft-hyphen replacements. Shared anchors share paint; one glyph
gets one color, and ligatures are not split at internal paint boundaries. Unknown
generated spellings fail when mapping is needed. The result retains no source
text, clusters, direction or replacement spelling. Semantic text remains deferred.
See the small [paint-mapping example](example_test.go).

A `GlyphOrderer` receives each nonempty directional text piece in logical order
and returns a permutation of its indexes without mutating or retaining input.
Frozen knots are already in physical order. Construction validates the
permutation and rejects input mutation. Do not sort the resulting glyphs by X,
GID or source anchor, or apply directional ordering again.

### Atomic boundaries and page integration

`AtomicAnchor` carries a paragraph-local ID and the selected fragment's border
origin in big points. `BeforeGlyph` is a boundary in the **result's** glyph table,
within its owning line's range, including the end. Several anchors may share a
boundary; table order survives coincident or decreasing X. It contains no child
content. A bridge qualifies IDs, selects interiors and enters their box traversal.

[`pagelayout/paint/typography`](../../pagelayout/paint/typography/README.md) implements
that join for actual page-layout output. It delivers glyph ranges around existing
atomic anchors and uses pagelayout's composed origins. Draw only each supplied
range; drawing the whole result on every callback would duplicate glyphs.
[`docrender/pdf`](../../docrender/pdf/README.md) consumes those ranges directly;
[`PDFDecorations`](../../docrender/adapter/pagelayout/README.md) handles page,
frame and box decoration. No glyph-level CSS paint-piece model is introduced.

The runnable [tytui/demo](../../tytui/demo/README.md) integrates all three layers:

```sh
# From the sibling tytui module:
go run ./demo/cmd/two-page-pdf
```

Its [file-based example](../../tytui/demo/testdata/notebook/README.md) also supplies
HTML, page-template, CSS and font-mapping files. Display-list design is outside
this API.

## Build an outline proof

Use `BuildFragmentProof` for a selected fragment. Keep the full processed
paragraph text and its `style.PaintSpan` coordinates, even for a suffix. This
helper uses an explicit OpenType service shared across fragments:

```go
package example

import (
    "github.com/npillmayer/typography/layout"
    "github.com/npillmayer/typography/render"
    renderot "github.com/npillmayer/typography/render/adapter/opentype"
    "github.com/npillmayer/typography/style"
)

func OutlineFragment(fragment *layout.Fragment, processedText string,
    paint []style.PaintSpan, drawing *renderot.Services) (*render.ParagraphProof, error) {
    return render.BuildFragmentProof(render.FragmentInput{
        Fragment: fragment,
        Text: processedText,
        Paint: paint,
    }, render.Services{Backend: drawing, Identity: drawing})
}
```

Create `drawing` with `renderot.New()`. The adapter requires retained resource
faces for outlines and identity; it parses retained bytes without reopening font
files. `BuildParagraphProof` takes `ParagraphInput` with a `VList` and its exact
`Frozen()` owner when all lines are wanted. Rendering that owner instead of a
selected fragment can repeat lines already accepted on earlier pages.

Proof glyph origins and bounds use big points. `Glyph.Path` uses font units;
apply `Glyph.Scale` and then translate by `Glyph.X/Y`. `Glyph.Line` indexes the
proof's local lines; knot indexes and source byte anchors remain original.
Bounds include the origin, logical line rectangles and outline control points,
so they are conservative, not tight ink bounds. Atomic interiors and document
transforms remain consumer work.

Proofs own detached, caller-mutable slices and need no input or font services to
remain alive. Their source anchors are diagnostic, not semantic text output.
Proof colors use the first covering `style.PaintSpan`, accept named/hex colors
and `transparent`, and default to black. This differs from `TextPaint`'s resolved
NRGBA colors and transparent zero. The
[executable proof example](../integration/render_example_test.go) demonstrates
construction; [tytui/documentlayout](../../tytui/documentlayout/README.md) provides
SVG composition of positioned fragment proofs.

## Errors and validation

Construction is synchronous and returns a complete result/proof or `nil, error`.
Inputs and services must stay stable during the call. Empty selections still
require nonnil services but make no ordering or outline calls.
`BuildFragmentResult` wraps invalid input with `contracts.ErrIllegalArguments`
and preserves service causes with line/knot context. Proof errors also preserve
service causes; they do not promise the same argument-error classification.

From the typography module root:

```sh
go test ./render/... ./integration -count=1
go test -race ./render/... ./integration -count=1
```
