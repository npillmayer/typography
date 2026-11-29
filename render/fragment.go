package render

import (
	"fmt"

	"github.com/npillmayer/typography/layout"
	typestyle "github.com/npillmayer/typography/style"
)

// FragmentInput borrows an immutable positioned line range. Text and Paint
// address the complete original processed UTF-8 paragraph, not a sliced suffix.
// Text is needed for source mapping even with no paint spans. Paint uses the
// string-color and default-black rules of [ParagraphInput].
// Keep these values and the rendering services stable during proof construction.
type FragmentInput struct {
	Fragment *layout.Fragment
	Text     string
	Paint    []typestyle.PaintSpan
}

// BuildFragmentProof renders only the fragment's published lines. It looks up
// horizontal content by OriginalIndex and uses retained fragment-local vertical
// geometry, without restacking, metrics, shaping, binding or breaking. Glyph.Line
// is local to the returned proof; knot indexes and source anchors stay original.
// VisualOrder runs once per detached directional glyph fragment. Atomic drawing
// and frame transforms remain application-owned; use Fragment.AtomicPlacements.
// Errors return no partial proof. No working preparation is retained.
// The completed proof owns caller-mutable slices and needs no input or service
// to remain alive. An empty fragment produces no glyphs or lines and makes no
// outline or ordering calls; rendering services must still be supplied.
func BuildFragmentProof(input FragmentInput, services Services) (*ParagraphProof, error) {
	f := input.Fragment
	if f == nil || f.Frozen() == nil || services.Backend == nil || services.Identity == nil {
		return nil, fmt.Errorf("fragment proof requires retained placements and rendering services")
	}

	placements, err := fragmentLines(f)
	if err != nil {
		return nil, err
	}
	return buildRetainedProof(ParagraphInput{Frozen: f.Frozen(), Text: input.Text, Paint: input.Paint}, services, placements)
}
