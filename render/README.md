# render

Context policy (2026-11-19): typesetting, geometry, retained proofs, replay,
and document execution are synchronous and have no context argument. Contexts
are confined to streaming coordination and font discovery/loading. Streaming
callers create a local background context; consumer failure still cancels and
joins the producer before cleanup. Errors publish no partial result and preserve
previous immutable output. TUI layout jobs finish serially; stale results are
discarded, while font work remains cancellable. This supersedes earlier
cancellation requirements for typesetting in this document.

Immutable fragment drawing results, retained outline proofs and paint-source
mapping through neutral services. There is no glyphing dependency.

## Positioned fragment result

```go
drawing := renderot.New() // render/adapter/opentype; ordering needs no font parser
result, err := render.BuildFragmentResult(fragment, render.TextPaint{
    Default: color.NRGBA{A: 255}, // explicit opaque black
}, drawing)
```

`BuildFragmentResult` takes a selected `layout.Fragment`, already-resolved solid
paint and a `GlyphOrderer`. The orderer returns a bijective permutation of input
ordinals for each nonempty directional text piece. It borrows input without
mutation or retention; construction rejects invalid permutations and mutation.
It needs no outline or font-identity capability. Construction is synchronous and
publishes a complete result or `nil, error`; original service causes survive,
with line/knot context. Invalid input wraps `contracts.ErrIllegalArguments`.
A nonnil orderer is required even for an empty selection, where it is not called.

`Box`, `LineCount`/`Line`, `GlyphCount`/`Glyph`, `FontCount`/`Font` and
`AtomicCount`/`Atomic` expose value records, never mutable slices. Invalid indexes
return zero and false; nil/zero results can be inspected as empty. Glyphs contain
GID, result-local font index, final X/Y and `color.NRGBA`. Lines retain logical
allocation and half-open ranges partitioning the glyph/atomic tables. Empty
selected ranges produce no glyphs, fonts, anchors or baseline.

Geometry is fractional big points, Y downward. The shared line/knot walker and
glyph pen accumulation also serve outline proofs. Shaped signed advances and
offsets determine origins within a text piece; the next knot starts after the
frozen knot advance, including glue/fill and silent material. Rendering never
reloads fonts, reshapes, rebreaks, restacks, queries metrics or rebinds size.

Each nonempty text piece currently contributes one `RetainedFont`: the exact
existing `contracts.FontInstance` and captured positive `UnitsToBP`. Entries are
not deduplicated; opaque face interfaces need not be comparable. These services
remain strongly referenced and borrowed, stable for the result's lifetime.
Read-only numeric/color inspection is concurrency-safe and calls no services.
Callers may release the fragment, frozen content, source, paint and orderer after
construction. None is retained by the result.

`TextPaint.Spans` use ordered, nonoverlapping, nonempty full processed-paragraph
UTF-8 byte ranges, including for suffix fragments. Gaps use `Default`; transparent
zero is a real color. When spans are present, construction temporarily reads the
frozen source and uses shared `PaintSources` to resolve ordinary anchors and the
explicit soft-hyphen replacement policy. One glyph receives one color; ligatures
are not split at internal paint boundaries. Unsupported mappings fail when needed
for paint. Uniform default paint reads/maps no source; glyphless pieces need no
paint or font entry. No source text, clusters, direction or replacement spellings
survive in this result. Repainting requires construction with new paint inputs.

Atomic records copy authoritative `Fragment.AtomicPlacements()` border origins.
`BeforeGlyph` is a boundary within the owning line's glyph range, including its
end. Adjacent anchors can share it; their traversal order survives coincident or
decreasing X. IDs remain paragraph-local. The external bridge owns occurrence
qualification, child composition and transforms. CSS paint traversal ownership
and display-list design remain open; semantic PDF text remains deferred.

The tests in `integration/fragment_result_test.go` cover real RTL/ligature/SHY
input, selected suffixes, atomic anchors, failures/retry and collection of inputs.

## Outline proofs

    drawing := renderot.New() // render/adapter/opentype
    proof, err := render.BuildParagraphProof(render.ParagraphInput{
        Frozen: result.Frozen, VList: result.VList,
        Text: processedText, Paint: style.ProjectPaint(spans),
    }, render.Services{Backend: drawing, Identity: drawing})

BuildParagraphProof consumes layout.VList and matching frozen content. It never
queries line metrics, reshapes, rebreaks or restacks. Outline parsers can lazily
read retained bytes, never discover fonts or reopen original files.

`BuildFragmentProof(FragmentInput{Fragment: fragment, Text: processedText,
Paint: paint}, services)` uses the same retained walker for just that fragment's
line range. Text and paint still address the complete original paragraph.
Horizontal records come from `FragmentLine.OriginalIndex`; vertical coordinates
come from the local placement. `Glyph.Line` indexes the proof's local lines;
knot indexes and UTF-8 source anchors stay in the original frozen owner.
An empty fragment produces an empty proof without outline/order calls.

Render a sequence of flow fragments separately, even when they have different
frozen owners. The application translates each proof by its frame plus local
paragraph origin, and draws only its retained `AtomicPlacements`. Do not render
the whole intermediate owner, which would repeat accepted prefix lines. Finished
fragments need no preparation or continuation handle; source/font services remain
stable under their existing contracts. Tytui/documentlayout provides positioned
fragment proof/SVG composition, including retained fixed opaque child interiors.
Its `Document.LayoutFlow` and `tycli --frames` APIs now schedule a bounded single
paragraph through supplied frames. This proof API only renders given placements;
it does not choose frames or cuts. See [application flow guidance](../../tytui/documentlayout/README.md#bounded-paragraph-frame-flow-p5)
and the [production cost report](../doc/FLOW_COSTS.md).

Text/paint ranges use processed UTF-8 bytes. PaintSources maps scalar anchors to
source bytes including supported soft-hyphen replacements. Shared anchors share
paint; unknown generated transformations are rejected. There is no paint-policy
selector or legacy paint mode.

Placements use fractional big points, Y downward. Outlines use font units;
FontInstance supplies conversion. Bounds include logical rectangles and outline
control points, not tight ink. VisualOrder applies once to detached fragments;
knots remain physical.

Inputs/services stay stable during rendering; outputs are detached and failures
publish no partial proof. Document transforms, atomic drawing and SVG serialization
remain consumer work. Cross-phase proofs live in integration; render adapter
tests operate without a glyphing backend.


Run `go test ./render` and `go test -race ./render` from the module root.
[Integration tests](../integration/README.md) cover both branches, retained
fragment output after preparation collection, and real-font proof consistency.
The [OpenType renderer](adapter/opentype/README.md) supplies outlines/identity;
alternative backends implement the same neutral service contracts.
