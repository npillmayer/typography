# render/adapter/opentype

This adapter supplies OpenType ordering, retained font identity and outline
extraction to [`render`](../../README.md). `New()` returns one `*Services` that
implements all three capabilities; clients use those their output needs:

| Client | Capability used | Font requirement |
| --- | --- | --- |
| `render.BuildFragmentResult` | `render.GlyphOrderer` via `VisualPermutation` | None for ordering; no outlines or identity lookup |
| `render.BuildFragmentProof` / `BuildParagraphProof` | `render.Backend` and `font.IdentityProvider` | `font.ResourceFace` with matching retained bytes and identity |

No shaper, font discovery or file loader is initialized. For explicit loading
and shaping, see the separate
[glyphing OpenType adapter](../../../glyphing/adapter/opentype/README.md).
Rendering accepts any conforming `font.ResourceFace`, not just that adapter's
concrete face type.

## Order glyphs without outlines

`VisualPermutation` returns logical indexes in physical drawing order. This
ordering-only example uses illustrative records and needs no font:

```go
package main

import (
    "fmt"

    "github.com/npillmayer/khipu/contracts"
    renderot "github.com/npillmayer/typography/render/adapter/opentype"
    "golang.org/x/text/unicode/bidi"
)

func main() {
    drawing := renderot.New()
    logical := []contracts.ShapedGlyph{
        {GlyphID: 9, Cluster: 0},
        {GlyphID: 9, Cluster: 0, YOffset: 7},
        {GlyphID: 12, Cluster: 1},
    }
    order, err := drawing.VisualPermutation(logical, bidi.RightToLeft)
    if err != nil {
        panic(err)
    }
    fmt.Println(order)               // [2 1 0]
    fmt.Println(logical[0].GlyphID)  // 9: input is unchanged.
}
```

Normally, pass `drawing` directly to `render.BuildFragmentResult`; the constructor
handles ordering and positioning. Input must be one complete retained directional
piece in logical shaping order. Left-to-right order is unchanged; right-to-left
reverses complete records, including those sharing an anchor. Invalid directions
return an error. This does not resolve bidi levels, reorder knots or change
advances/offsets. Apply once per piece, not separately to arbitrary streaming
chunks or again to a finished result.

`VisualOrder`, used by outline proofs, instead reorders a caller-owned glyph slice
**in place**. Copy any shared records first. `VisualPermutation` neither mutates
nor retains glyphs and returns a caller-owned index slice. Neither operation
initializes the font or identity caches. Both have executable
[godoc examples](example_test.go).

## Inspect retained identity and outlines

For outline proofs, pass the same service as both
`render.Services{Backend: drawing, Identity: drawing}`; the
[parent usage guide](../../README.md#build-an-outline-proof) shows the complete
call. For direct inspection, this helper takes an already retained face and a
GID belonging to it:

```go
package example

import (
    "fmt"
    "io"

    "github.com/npillmayer/khipu/contracts"
    renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

func WriteOutline(out io.Writer, drawing *renderot.Services,
    face contracts.FontFace, gid uint32) error {
    identity, err := drawing.Identify(face)
    if err != nil {
        return err
    }
    outline, err := drawing.Outline(face, gid)
    if err != nil {
        return err
    }
    _, err = fmt.Fprintf(out, "font %s, glyph %d, path in font units: %s\n",
        identity.SHA256, gid, outline.Path)
    return err
}
```

Paths and control points use font units with Y downward. The consumer applies
its retained size conversion and glyph origin. An outline can be empty for a
glyph without contours. Returned control-point slices and identity warning
slices belong to the caller and remain usable after the service is released.

`Identify` validates retained identity without parsing font tables. `Outline`
lazily parses immutable resource bytes with `sfnt`, using its own parser/cache
and lock. It never reopens the original path, invokes a glyphing parser, queries
line metrics or binds a size. Resource identity is validated once per service;
face metadata is checked on each call. Cache keys preserve resource provenance.
Unsupported resources, missing capabilities, mismatched identity and invalid
glyphs fail explicitly. Failed parses are not cached.

## Lifetime, examples and integration

Reuse one pointer across fragments to share the cache. A nonnil pointer to a
zero-value `Services`, such as `new(Services)`, also works. Do not copy after
first use, and do not use a nil receiver. Methods are concurrency-safe; keep
borrowed faces and resource metadata stable during calls. There is no global
cache or close operation: releasing the service releases its cache.

The [real-font integration examples](../../../integration/render_example_test.go)
show both outline-free fragment construction and outline proofs with explicit
loading from the sibling OpenType fixtures. Package-local examples need no
shaping backend. Run them from the typography module root:

```sh
go test ./render/adapter/opentype -run '^Example' -v
go test ./integration -run '^Example_fragment' -v
```

For actual page-layout output, the
[pagelayout typography bridge](../../../../pagelayout/paint/typography/README.md)
uses this adapter only as an orderer. The runnable
[tytui/demo](../../../../tytui/demo/README.md) adds
[docrender PDF output](../../../../docrender/pdf/README.md) and decorations:

```sh
# From the sibling tytui module:
go run ./demo/cmd/two-page-pdf
```

Paragraph painting decisions stay in the existing khipu/typography pipeline.
Semantic text and display-list design are outside this adapter's responsibilities.
