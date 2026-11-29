package render

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/khipu"
)

func byteBoundary(text string, pos uint64) bool {
	return pos == uint64(len(text)) || (pos < uint64(len(text)) && utf8.RuneStart(text[pos]))
}

// PaintSources maps the snapshot's logical scalar anchors (ShapedGlyph.Cluster)
// to byte offsets in the complete processed UTF-8 paragraph, including when the
// snapshot belongs to a suffix fragment. The returned map is caller-owned and
// contains one entry per distinct anchor. Inputs are neither mutated nor retained.
// Repeated anchors deliberately share paint; this is not a semantic source map.
//
// Ordinary anchors index the complete paragraph's scalars. Replacement anchors
// index replacement scalars within knot.Source.Bytes. The supported replacement
// policy removes U+00AD, except that the last U+00AD becomes '-' in PreBreakMaterial.
// The reconstructed spelling must match snapshot.ReplacementText. Invalid UTF-8,
// invalid replacement bounds, out-of-range anchors or unsupported generated
// spellings return nil and an error. Other source edits need explicit mappings.
func PaintSources(text string, knot khipu.FrozenKnot, snapshot khipu.FrozenText) (map[uint32]uint64, error) {
	if !utf8.ValidString(text) {
		return nil, invalidRender("invalid UTF-8 paint source")
	}
	var offsets []uint64
	if !snapshot.IsReplacement {
		for pos := range text {
			offsets = append(offsets, uint64(pos))
		}
	} else {
		a, b := knot.Source.Bytes.Start, knot.Source.Bytes.End
		if a > b || b > uint64(len(text)) || !byteBoundary(text, a) || !byteBoundary(text, b) {
			return nil, fmt.Errorf("invalid replacement source range")
		}
		source := text[a:b]
		last := strings.LastIndex(source, "\u00ad")
		var reconstructed strings.Builder
		for pos, c := range source {
			if c == '\u00ad' {
				if knot.Material != khipu.PreBreakMaterial || pos != last {
					continue
				}
				c = '-'
			}
			reconstructed.WriteRune(c)
			offsets = append(offsets, a+uint64(pos))
		}
		if reconstructed.String() != snapshot.ReplacementText {
			return nil, fmt.Errorf("unsupported generated-text paint mapping")
		}
	}
	out := make(map[uint32]uint64)
	for _, g := range snapshot.Glyphs {
		if uint64(g.Cluster) >= uint64(len(offsets)) {
			return nil, fmt.Errorf("glyph anchor %d outside paint source", g.Cluster)
		}
		out[g.Cluster] = offsets[g.Cluster]
	}
	return out, nil
}
