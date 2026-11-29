package render_test

import (
	"fmt"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/typography/render"
)

// Paint mapping uses logical scalar anchors and processed UTF-8 byte offsets.
// Shared anchors select the same paint, regardless of later drawing order.
func ExamplePaintSources() {
	snapshot := khipu.FrozenText{Glyphs: []contracts.ShapedGlyph{
		{Cluster: 0}, {Cluster: 1}, {Cluster: 1}, {Cluster: 2},
	}}
	sources, err := render.PaintSources("AéB", khipu.FrozenKnot{}, snapshot)
	if err != nil {
		panic(err)
	}
	for _, glyph := range snapshot.Glyphs {
		fmt.Printf("anchor %d: byte %d\n", glyph.Cluster, sources[glyph.Cluster])
	}
	// Output:
	// anchor 0: byte 0
	// anchor 1: byte 1
	// anchor 1: byte 1
	// anchor 2: byte 3
}
