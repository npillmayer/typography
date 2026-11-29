package integration_test

import (
	"fmt"
	"image/color"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/layout"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
	"golang.org/x/text/language"
)

// Capture a real laid-out fragment without extracting glyph outlines. Preparation
// is local to exampleRenderFragment; the result borrows only its sized fonts.
func Example_fragmentResult() {
	fragment, err := exampleRenderFragment("Office affinity.")
	if err != nil {
		panic(err)
	}
	red := color.NRGBA{R: 128, A: 255}
	result, err := render.BuildFragmentResult(fragment, render.TextPaint{
		Default: color.NRGBA{A: 255},
		Spans:   []render.SolidPaintSpan{{Start: 0, End: 6, Color: red}},
	}, renderot.New())
	if err != nil {
		panic(err)
	}
	fmt.Println("lines:", result.LineCount())
	fmt.Println("has glyphs:", result.GlyphCount() > 0)
	first, ok := result.Glyph(0)
	if !ok {
		panic("expected a glyph")
	}
	font, _ := result.Font(first.Font)
	fmt.Printf("font size: %.0f bp\n", font.Instance.EmSize().Points())
	fmt.Println("first glyph is red:", first.Color == red)
	// Glyph origins already include font scaling; consumers only add placement.
	fmt.Printf("page origin: (%.2f, %.2f) bp\n", 12+first.X, 24+first.Y)
	// Output:
	// lines: 1
	// has glyphs: true
	// font size: 18 bp
	// first glyph is red: true
	// page origin: (12.00, 43.78) bp
}

// Outline proofs use the same retained layout, with extra outline and identity
// services. The full processed text is a temporary source-mapping input.
func Example_fragmentProof() {
	const text = "Office affinity."
	fragment, err := exampleRenderFragment(text)
	if err != nil {
		panic(err)
	}
	drawing := renderot.New()
	proof, err := render.BuildFragmentProof(render.FragmentInput{
		Fragment: fragment,
		Text:     text,
		Paint:    []style.PaintSpan{{Start: 0, End: 6, Paint: style.Paint{Color: "navy"}}},
	}, render.Services{Backend: drawing, Identity: drawing})
	if err != nil {
		panic(err)
	}
	fmt.Println("lines:", len(proof.Lines))
	fmt.Println("has outline:", len(proof.Glyphs) > 0 && proof.Glyphs[0].Path != "")
	fmt.Println("first color:", proof.Glyphs[0].Color)
	fmt.Println("first source byte:", proof.Glyphs[0].SourceByte)
	// Output:
	// lines: 1
	// has outline: true
	// first color: navy
	// first source byte: 0
}

// exampleRenderFragment shows the application-side setup shared by both examples.
// The explicit sibling fixture avoids installed fonts and network discovery.
func exampleRenderFragment(text string) (*layout.Fragment, error) {
	face, err := glyphot.LoadFile("../../opentype/testdata/fonts/GentiumPlus-R.ttf")
	if err != nil {
		return nil, err
	}
	prepared, err := paragraph.Prepare(paragraph.Input{
		Text: styled.TextFromString(text), Direction: bidi.LeftToRight,
	}, khipu.PrepareOptions{}, khipu.Config{
		Streaming: &khipu.StreamingConfig{
			Resolver: helpers.DefaultStyleResolver{},
			Defaults: contracts.ResolvedRunStyle{
				Font: face, EmSize: 18 * dimen.BP,
				Script: language.MustParseScript("Latn"), Language: language.English,
				Features: []contracts.ShapeFeature{{Tag: [4]byte{'l', 'i', 'g', 'a'}, Enabled: true}},
			},
			NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(16) },
		},
	})
	if err != nil {
		return nil, err
	}
	laidOut, err := prepared.Layout(paragraph.LayoutRequest{
		Params: paragraph.Params{
			Constraints: paragraph.Constraints{Width: 240 * dimen.BP},
			Breaker:     paragraph.FirstFit,
			Assembly:    paragraph.Options{Policy: paragraph.CSSLineHeight},
			LineLayout:  &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}},
		},
		Horizontal: &paragraph.HorizontalLayout{},
	})
	if err != nil {
		return nil, err
	}
	return paragraph.Fragment(laidOut.VList)
}
