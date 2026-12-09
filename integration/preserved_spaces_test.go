package integration_test

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"weak"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
)

func retainedPre(t *testing.T, b paragraph.Breaker, dir bidi.Direction) (render.ParagraphInput, weak.Pointer[paragraph.Prepared]) {
	t.Helper()
	const source = "  fi אְב  \n   \nend  "
	services := glyphot.Services{}
	latin, e := services.Load(context.Background(), "../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if e != nil {
		t.Fatal(e)
	}
	hebrew, e := services.Load(context.Background(), "../../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf", nil)
	if e != nil {
		t.Fatal(e)
	}
	mapper, e := glyphing.NewStyleMapper(glyphing.SelectedFonts{Faces: []glyphing.FaceEntry{latin, hebrew}, Default: latin.Info.ResourceID, Fallbacks: []string{hebrew.Info.ResourceID}, Size: 10 * dimen.BP}, services)
	if e != nil {
		t.Fatal(e)
	}
	text, _, e := mapper.Itemize(source, nil)
	if e != nil {
		t.Fatal(e)
	}
	cfg := khipu.Config{Streaming: &khipu.StreamingConfig{Resolver: mapper, Defaults: mapper.Defaults(), NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(8) }}}
	p, e := paragraph.Prepare(paragraph.Input{Text: text, Direction: dir, Whitespace: khipu.WhitespacePolicy{Ranges: []khipu.WhitespaceRange{{End: uint64(len(source)), PreserveSpaces: true, NoWrap: true}}}}, khipu.PrepareOptions{}, cfg)
	if e != nil {
		t.Fatal(e)
	}
	req := paragraph.LayoutRequest{Params: paragraph.Params{Constraints: paragraph.Constraints{Width: 1}, Breaker: b, Assembly: paragraph.Options{Policy: paragraph.CSSLineHeight}, LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}}}, Horizontal: &paragraph.HorizontalLayout{}}
	r, e := p.Layout(req)
	if e != nil {
		t.Fatal(e)
	}
	if r.Frozen.LineCount() != 3 {
		t.Fatal("wrapped preserved text")
	}
	// The two original trailing spaces are at the base-direction trailing edge
	// after L1 reset, even though the previous strong text is Hebrew.
	line, _ := r.Frozen.Line(0)
	first, last := line.FirstKnot, line.FirstKnot+line.KnotCount-1
	for last >= first {
		v, _ := r.Frozen.Knot(last)
		if v.Kind != khipu.KTHardBreak {
			break
		}
		last--
	}
	for first <= last {
		v, _ := r.Frozen.Knot(first)
		if v.Kind != khipu.KTHardBreak {
			break
		}
		first++
	}
	edge := last
	if dir == bidi.RightToLeft {
		edge = first
	}
	v, _ := r.Frozen.Knot(edge)
	if v.Kind != khipu.KTGlue || !strings.HasSuffix(source[:v.Source.Bytes.End], "  ") || v.Source.Bytes.End != 13 {
		t.Fatal("preserved bidi L1 edge", v)
	}
	paint := []style.PaintSpan{{Start: 0, End: 3, Paint: style.Paint{Color: "red"}}, {Start: 3, End: uint64(len(source)), Paint: style.Paint{Color: "blue"}}}
	return render.ParagraphInput{Frozen: r.Frozen, VList: r.VList, Text: source, Paint: paint}, weak.Make(p)
}
func TestPreservedRealFontRetainedRendering(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
			input, p := retainedPre(t, b, dir)
			for range 5 {
				runtime.GC()
			}
			if p.Value() != nil {
				t.Fatal("retains execution")
			}
			backend := renderot.New()
			svc := render.Services{Backend: backend, Identity: backend}
			proof, e := render.BuildParagraphProof(input, svc)
			if e != nil {
				t.Fatal(e)
			}
			if len(proof.Lines) != 3 {
				t.Fatal(proof.Lines)
			}
			for _, g := range proof.Glyphs {
				if g.Line == 1 || input.Text[g.SourceByte] == '\n' {
					t.Fatal("space-only line has ink", g)
				}
				want := "blue"
				if g.SourceByte < 3 {
					want = "red"
				}
				if g.Color != want {
					t.Fatal("paint bypass", g)
				}
			}
			again, e := render.BuildParagraphProof(input, svc)
			if e != nil || !reflect.DeepEqual(proof, again) {
				t.Fatal("retained proof changed", e)
			}
			runtime.KeepAlive(input)
		}
	}
}
