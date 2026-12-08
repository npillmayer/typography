package paragraph_test

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/uax/bidi"
)

// A control reaching this shaper is an error, never a fictional LF glyph.
type noLFShaper struct {
	*helpers.SyntheticStreamingShaper
}

func (s noLFShaper) Shape(ctx context.Context, p contracts.ShapeParams, r contracts.RuneReader, o contracts.ShapeBufferOptions) error {
	var b strings.Builder
	for {
		c, _, e := r.ReadRune()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if c == '\n' {
			return fmt.Errorf("LF reached shaping")
		}
		b.WriteRune(c)
	}
	return s.SyntheticStreamingShaper.Shape(ctx, p, strings.NewReader(b.String()), o)
}
func whitespaceConfig() khipu.Config {
	c := synthetic()
	c.Streaming.NewShaper = func() (contracts.StreamingShaper, error) {
		s, e := helpers.NewSyntheticStreamingShaper(8)
		return noLFShaper{s}, e
	}
	return c
}
func whitespaceRequest(b paragraph.Breaker, w int, h int) paragraph.LayoutRequest {
	p := params(b, dimen.DU(w)*dimen.BP)
	p.LineLayout.Default = length(dimen.DU(h) * dimen.BP)
	return paragraph.LayoutRequest{Params: p, Horizontal: &paragraph.HorizontalLayout{}}
}
func TestExplicitBreakFixtureAssembly(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
			for _, tc := range explicitBreakContractData(t).Cases {
				t.Run(fmt.Sprintf("%s/%s/%s", b, dir, tc.Name), func(t *testing.T) {
					p, e := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString(tc.Text), Direction: dir}, khipu.PrepareOptions{}, whitespaceConfig())
					if e != nil {
						t.Fatal(e)
					}
					out, e := p.Layout(whitespaceRequest(b, tc.Width, 10))
					if e != nil {
						t.Fatal(e)
					}
					lines := out.VList.Lines()
					if len(lines) != len(tc.Lines) || out.VList.Box().Extent != float64(10*len(tc.Lines)) {
						t.Fatal("line boxes", out.VList.Box(), lines)
					}
					for i, want := range tc.Lines {
						line := lines[i]
						f := line.Horizontal
						if f.Source != (khipu.ByteRange{Start: uint64(want.Source[0]), End: uint64(want.Source[1])}) || line.Top != float64(i*10) || line.Height != 10 {
							t.Fatal("source/height", line)
						}
						if want.Control == nil {
							if f.HardBreak.Bytes != (khipu.ByteRange{}) {
								t.Fatal("invented control")
							}
						} else if f.HardBreak.Bytes != (khipu.ByteRange{Start: uint64(want.Control[0]), End: uint64(want.Control[1])}) {
							t.Fatal("control provenance", f.HardBreak)
						}
						glyphs := 0
						for k := f.FirstKnot; k < f.FirstKnot+f.KnotCount; k++ {
							tx, _ := out.Frozen.CopyText(k)
							glyphs += len(tx.Glyphs)
							for _, g := range tx.Glyphs {
								if g.GlyphID == uint32('\n'+1) {
									t.Fatal("control glyph")
								}
							}
						}
						if want.Ink == "" && glyphs != 0 || want.Ink != "" && glyphs == 0 {
							t.Fatal("ink", glyphs, want.Ink)
						}
					}
					for _, run := range out.BidiRuns {
						if strings.ContainsRune(tc.Text[run.From:run.To], '\n') {
							t.Fatal("LF in shaping interval")
						}
					}
					r, e := out.Frozen.SourceReader(khipu.ByteRange{End: uint64(len(tc.Text))})
					if e != nil {
						t.Fatal(e)
					}
					raw, e := io.ReadAll(r)
					if e != nil || string(raw) != tc.Text {
						t.Fatal("source", string(raw), e)
					}
				})
			}
		}
	}
}
func TestExplicitBreakFixtureFitting(t *testing.T) {
	data := explicitBreakContractData(t)
	cases := map[string]explicitBreakCase{}
	for _, tc := range data.Cases {
		cases[tc.Name] = tc
	}
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, a := range data.Continuations {
			t.Run(string(b)+"/"+a.Name, func(t *testing.T) {
				tc := cases[a.Case]
				p, e := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString(tc.Text)}, khipu.PrepareOptions{}, whitespaceConfig())
				if e != nil {
					t.Fatal(e)
				}
				req := whitespaceRequest(b, tc.Width, a.LineHeight)
				trial := mustTrial(t, p, paragraph.TrialRequest{Layout: req})
				whole := mustPrefixes(t, trial, 1000)
				fit := whole
				if a.Before > 0 || a.Width != tc.Width {
					prefix := selectPrefix(t, whole, a.Before)
					req.Params.Breaker = paragraph.FirstFit
					req.Params.Constraints.Width = dimen.DU(a.Width) * dimen.BP
					trial = mustTrial(t, p, paragraph.TrialRequest{Layout: req, Prefix: prefix.Checkpoint()})
					fit = mustPrefixes(t, trial, float64(a.Height))
				} else {
					fit = mustPrefixes(t, trial, float64(a.Height))
				}
				before := fit.Prefixes()
				chosen := selectPrefix(t, fit, a.Selected)
				if chosen.Info().Height > float64(a.Height) {
					t.Fatal("fit overflow")
				}
				for _, c := range chosen.Coverage() {
					if strings.ContainsRune(tc.Text[c.Source.Start:c.Source.End], '\n') {
						t.Fatal("control claimed glyph/space coverage", c)
					}
				}
				accepted := a.Selected
				if !a.Commit {
					accepted = 0
				}
				tail, e := fit.Refit(accepted, 1000)
				if e != nil {
					t.Fatal(e)
				}
				if !reflect.DeepEqual(before, fit.Prefixes()) {
					t.Fatal("selection changed choices")
				}
				info := tail.Prefixes()[0]
				if info.From.Offset != uint64(a.Remaining[0]) || info.To.Offset != uint64(a.Remaining[1]) || info.Lines != len(tc.Lines)-a.After {
					t.Fatal("continuation ledger", info, a)
				}
				if a.Commit && (chosen.Info().From.Offset != uint64(a.Consumed[0]) || chosen.Info().To.Offset != uint64(a.Consumed[1])) {
					t.Fatal("consumption", chosen.Info(), a)
				}
				if a.Commit && chosen.Checkpoint() != nil {
					// Exact checkpoint, unchanged incarnation, different suffix width; first-fit
					// resumption must agree with the retained whole-line remainder.
					req.Params.Breaker = paragraph.FirstFit
					req.Params.Constraints.Width = 5 * dimen.BP
					resumed := mustPrefixes(t, mustTrial(t, p, paragraph.TrialRequest{Layout: req, Prefix: chosen.Checkpoint()}), 1000)
					if got := resumed.Prefixes()[0]; got.From != info.From || got.To != info.To || got.Lines != info.Lines || got.Height != info.Height {
						t.Fatal("resumed suffix", got, info)
					}
				}
			})
		}
	}
}
func TestExplicitBreakUsesTerminatingSourceMetrics(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		text := styled.TextFromString("\n\nA")
		for i, size := range []int{20, 30, 50} {
			var e error
			text, e = text.Style(sizeStyle{dimen.DU(size) * dimen.BP, 17}, uint64(i), uint64(i+1))
			if e != nil {
				t.Fatal(e)
			}
		}
		c := whitespaceConfig()
		c.Streaming.Resolver = resolver{}
		p, e := paragraph.Prepare(paragraph.Input{Text: text}, khipu.PrepareOptions{}, c)
		if e != nil {
			t.Fatal(e)
		}
		req := whitespaceRequest(b, 100, 10)
		req.Params.LineLayout.Default = factor(1)
		req.Params.LineLayout.Runs = []paragraph.LineHeightSpan{{Start: 1, End: 2, Height: factor(2)}}
		out, e := p.Layout(req)
		if e != nil {
			t.Fatal(e)
		}
		for i, h := range []float64{20, 60, 50} {
			if out.VList.Lines()[i].Height != h {
				t.Fatal("control used following font/height", out.VList.Lines())
			}
		}
		if out.VList.Box().Extent != 130 {
			t.Fatal(out.VList.Box())
		}
	}
}

func TestBlankLinePrefixRefitNeedsNoServices(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		calls := &fitServiceCalls{}
		p, e := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("A\n\nB")}, khipu.PrepareOptions{}, flowConfig(calls))
		if e != nil {
			t.Fatal(e)
		}
		fit := mustPrefixes(t, mustTrial(t, p, paragraph.TrialRequest{Layout: whitespaceRequest(b, 100, 10)}), 30)
		before := calls.snapshot()
		calls.sealed.Store(true)
		for _, n := range []int{0, 1, 2, 3} {
			rest, e := fit.Refit(n, 30)
			if e != nil {
				t.Fatal(e)
			}
			if rest.Prefixes()[0].Lines != 3-n || calls.snapshot() != before {
				t.Fatal("refit changed source or called services", rest.Prefixes())
			}
		}
	}
}
