package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"runtime"
	"testing"
	"weak"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
	"golang.org/x/text/language"
)

type whitespaceCapture struct {
	calls int
	pad   [128]byte
}

func realWhitespace(t *testing.T, text string, b paragraph.Breaker, dir bidi.Direction, hebrew bool) (render.ParagraphInput, weak.Pointer[paragraph.Prepared], weak.Pointer[whitespaceCapture]) {
	t.Helper()
	services := glyphot.Services{}
	latin, e := services.Load(context.Background(), "../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if e != nil {
		t.Fatal(e)
	}
	// The neutral fixture includes Greek, beyond the mapper's Latin/Hebrew
	// profile. Exercise that fixture through the lower-level explicit font service.
	input := styled.TextFromString(text)
	cfg := khipu.Config{Streaming: &khipu.StreamingConfig{Resolver: helpers.DefaultStyleResolver{}, Defaults: contracts.ResolvedRunStyle{Font: latin.Face, EmSize: 10 * dimen.BP, Script: language.MustParseScript("Latn")}, NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(8) }}}
	if hebrew {
		face, e := services.Load(context.Background(), "../../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf", nil)
		if e != nil {
			t.Fatal(e)
		}
		mapper, e := glyphing.NewStyleMapper(glyphing.SelectedFonts{Faces: []glyphing.FaceEntry{latin, face}, Default: latin.Info.ResourceID, Fallbacks: []string{face.Info.ResourceID}, Size: 10 * dimen.BP}, services)
		if e != nil {
			t.Fatal(e)
		}
		input, _, e = mapper.Itemize(text, nil)
		if e != nil {
			t.Fatal(e)
		}
		cfg.Streaming.Resolver = mapper
		cfg.Streaming.Defaults = mapper.Defaults()
	}
	capture := &whitespaceCapture{}
	p, e := paragraph.Prepare(paragraph.Input{Text: input, Direction: dir, Markup: func(uint64) int { capture.calls++; return 0 }}, khipu.PrepareOptions{}, cfg)
	if e != nil {
		t.Fatal(e)
	}
	r, e := p.Layout(paragraph.LayoutRequest{Params: paragraph.Params{Constraints: paragraph.Constraints{Width: 200 * dimen.BP}, Breaker: b, Assembly: paragraph.Options{Policy: paragraph.CSSLineHeight}, LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.LengthHeight, Length: 10 * dimen.BP}}}, Horizontal: &paragraph.HorizontalLayout{}})
	if e != nil {
		t.Fatal(e)
	}
	return render.ParagraphInput{Frozen: r.Frozen, VList: r.VList, Text: text, Paint: []style.PaintSpan{{Start: 0, End: uint64(len(text)), Paint: style.Paint{Color: "red"}}}}, weak.Make(p), weak.Make(capture)
}
func TestRealFontExplicitBreakFixturesAndRetainedProof(t *testing.T) {
	raw, e := os.ReadFile("../glyphing/paragraph/testdata/whitespace/explicit-breaks.json")
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Cases []struct {
			Name, Text string
			Lines      []struct {
				Ink    string
				Source [2]uint64
			}
		}
	}
	if e = json.Unmarshal(raw, &data); e != nil {
		t.Fatal(e)
	}
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, tc := range data.Cases {
			t.Run(string(b)+"/"+tc.Name, func(t *testing.T) {
				input, p, capture := realWhitespace(t, tc.Text, b, bidi.LeftToRight, false)
				for range 5 {
					runtime.GC()
				}
				if p.Value() != nil || capture.Value() != nil {
					t.Fatal("frozen output retains execution or markup")
				}
				backend := renderot.New()
				svc := render.Services{Backend: backend, Identity: backend}
				proof, e := render.BuildParagraphProof(input, svc)
				if e != nil {
					t.Fatal(e)
				}
				if len(proof.Lines) != len(tc.Lines) {
					t.Fatal("blank/EOF proof lines", proof.Lines)
				}
				for i, line := range proof.Lines {
					if line.Top != float64(i*10) || line.Height != 10 {
						t.Fatal("retained geometry", line)
					}
				}
				for _, g := range proof.Glyphs {
					if g.SourceByte >= uint64(len(tc.Text)) || tc.Text[g.SourceByte] == '\n' || g.Color != "red" || tc.Lines[g.Line].Ink == "" {
						t.Fatal("control glyph/paint", g)
					}
				}
				for i, want := range tc.Lines {
					line, _ := input.Frozen.Line(i)
					if line.Source != (khipu.ByteRange{Start: want.Source[0], End: want.Source[1]}) {
						t.Fatal("proof source", line)
					}
				}
				again, e := render.BuildParagraphProof(input, svc)
				if e != nil || !reflect.DeepEqual(proof, again) {
					t.Fatal("repeat proof changed", e)
				}
				runtime.KeepAlive(input)
			})
		}
	}
}

// A pointed Hebrew cluster remains intact on either side of a blank line;
// numbers resolve LTR within the new scope, with original source anchors.
func TestExplicitBreakHebrewRetainedProof(t *testing.T) {
	const source = "אְב\n\n1 אְב"
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
			t.Run(string(b)+"/"+dir.String(), func(t *testing.T) {
				input, p, capture := realWhitespace(t, source, b, dir, true)
				for range 5 {
					runtime.GC()
				}
				if p.Value() != nil || capture.Value() != nil {
					t.Fatal("retained execution")
				}
				backend := renderot.New()
				proof, e := render.BuildParagraphProof(input, render.Services{Backend: backend, Identity: backend})
				if e != nil {
					t.Fatal(e)
				}
				if len(proof.Lines) != 3 {
					t.Fatal(proof.Lines)
				}
				anchors := map[uint64]int{}
				for i, g := range proof.Glyphs {
					if g.Line == 1 || source[g.SourceByte] == '\n' || g.Color != "red" {
						t.Fatal("blank line/control/paint", g)
					}
					if _, ok := anchors[g.SourceByte]; !ok {
						anchors[g.SourceByte] = i
					}
				}
				for _, a := range []uint64{0, 4, 8, 10, 14} {
					if _, ok := anchors[a]; !ok {
						t.Fatal("missing source cluster", a, proof.Glyphs)
					}
				}
				if anchors[4] >= anchors[0] || anchors[14] >= anchors[10] {
					t.Fatal("Hebrew cluster order", proof.Glyphs)
				}
				if dir == bidi.LeftToRight && anchors[8] >= anchors[14] || dir == bidi.RightToLeft && anchors[8] <= anchors[10] {
					t.Fatal("number scope order", proof.Glyphs)
				}
				for i, want := range []khipu.ByteRange{{Start: 0, End: 7}, {Start: 7, End: 8}, {Start: 8, End: 16}} {
					line, _ := input.Frozen.Line(i)
					if line.Source != want {
						t.Fatal("source gap", line)
					}
				}
				runtime.KeepAlive(input)
			})
		}
	}
}
