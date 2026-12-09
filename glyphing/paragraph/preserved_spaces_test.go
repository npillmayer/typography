package paragraph_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/uax/bidi"
)

func preservedInput(source string) paragraph.Input {
	input := paragraph.Input{Text: styled.TextFromString(source)}
	if source != "" {
		input.Whitespace.Ranges = []khipu.WhitespaceRange{{End: uint64(len(source)), PreserveSpaces: true, NoWrap: true}}
	}
	return input
}

func TestPreservedExplicitBreakFixtures(t *testing.T) {
	// Reuse WS-00 source/EOF controls without rewriting their expectations.
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, tc := range explicitBreakContractData(t).Cases {
			t.Run(string(b)+"/"+tc.Name, func(t *testing.T) {
				p, e := paragraph.Prepare(preservedInput(tc.Text), khipu.PrepareOptions{}, whitespaceConfig())
				if e != nil {
					t.Fatal(e)
				}
				out, e := p.Layout(whitespaceRequest(b, tc.Width, 10))
				if e != nil {
					t.Fatal(e)
				}
				lines := out.VList.Lines()
				if len(lines) != len(tc.Lines) {
					t.Fatal(lines)
				}
				for i, want := range tc.Lines {
					f := lines[i].Horizontal
					if f.Source != (khipu.ByteRange{Start: uint64(want.Source[0]), End: uint64(want.Source[1])}) {
						t.Fatal(f, want)
					}
					if want.Control != nil && f.HardBreak.Bytes != (khipu.ByteRange{Start: uint64(want.Control[0]), End: uint64(want.Control[1])}) {
						t.Fatal("LF consumed incorrectly")
					}
				}
			})
		}
	}
}

func TestPreservedSpaceMetricsAndMixedRanges(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		// The middle line has no ink, but its source spaces must supply its metrics.
		input := preservedInput(" a \n  \nb ")
		var e error
		input.Text, e = input.Text.Style(sizeStyle{30 * dimen.BP, 17}, 4, 6)
		if e != nil {
			t.Fatal(e)
		}
		cfg := whitespaceConfig()
		cfg.Streaming.Resolver = resolver{}
		p, e := paragraph.Prepare(input, khipu.PrepareOptions{}, cfg)
		if e != nil {
			t.Fatal(e)
		}
		input.Whitespace.Ranges[0] = khipu.WhitespaceRange{} // input metadata is consumed
		req := whitespaceRequest(b, 1, 10)
		req.Params.LineLayout.Default = factor(1)
		out, e := p.Layout(req)
		if e != nil {
			t.Fatal(e)
		}
		if out.VList.Box().Extent != 50 {
			t.Fatal(out.VList.Box())
		}
		for i, w := range []dimen.DU{15 * dimen.BP, 30 * dimen.BP, 10 * dimen.BP} {
			line := out.VList.Lines()[i]
			if line.Horizontal.Width != w || line.Horizontal.Residual != dimen.BP-w {
				t.Fatal(line)
			}
			if i == 1 && line.Height != 30 {
				t.Fatal("space font metrics lost", line)
			}
		}
		widths, e := p.MeasureIntrinsic(paragraph.MeasureRequest{})
		if e != nil || widths.MinContent != 30*dimen.BP || widths.MaxContent != 30*dimen.BP {
			t.Fatal(widths, e)
		}
		// A preserved middle space shelters adjacent normal spaces between it and
		// the text. Outer ordinary spaces still trim. All still reach one shaper run.
		input = paragraph.Input{Text: styled.TextFromString("   a   "), Whitespace: khipu.WhitespacePolicy{Ranges: []khipu.WhitespaceRange{{Start: 1, End: 2, PreserveSpaces: true}, {Start: 5, End: 6, PreserveSpaces: true}}}}
		p, e = paragraph.Prepare(input, khipu.PrepareOptions{}, whitespaceConfig())
		if e != nil {
			t.Fatal(e)
		}
		widths, e = p.MeasureIntrinsic(paragraph.MeasureRequest{})
		if e != nil || widths.MaxContent != 25*dimen.BP {
			t.Fatal("mixed trimming", widths, e)
		}
		out, e = p.Layout(whitespaceRequest(b, 100, 10))
		if e != nil {
			t.Fatal(e)
		}
		var ranges []khipu.ByteRange
		for n := 0; n < out.Frozen.KnotCount(); n++ {
			k, _ := out.Frozen.Knot(n)
			if k.Source.Bytes.End > k.Source.Bytes.Start {
				ranges = append(ranges, k.Source.Bytes)
			}
		}
		if ranges[0].Start != 1 || ranges[len(ranges)-1].End != 6 {
			t.Fatal("mixed preserved edges", ranges)
		}
	}
}

func TestPreservedSpacesContinuationRefitAndCoverage(t *testing.T) {
	const source = "  ab\n  \n\n cd  "
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
			calls := new(fitServiceCalls)
			input := preservedInput(source)
			input.Direction = dir
			p, e := paragraph.Prepare(input, khipu.PrepareOptions{}, flowConfig(calls))
			if e != nil {
				t.Fatal(e)
			}
			req := whitespaceRequest(b, 1, 10)
			fit := mustPrefixes(t, mustTrial(t, p, paragraph.TrialRequest{Layout: req}), 40)
			if got := fit.Prefixes()[0]; got.Lines != 4 || got.To.Offset != uint64(len(source)) {
				t.Fatal(got)
			}
			first := selectPrefix(t, fit, 1)
			before := calls.snapshot()
			calls.sealed.Store(true)
			for _, n := range []int{0, 1, 2, 3, 4} {
				rest := refit(t, fit, n, 40)
				if rest.Prefixes()[0].Lines != 4-n || calls.snapshot() != before {
					t.Fatal("refit executes services")
				}
			}
			all := selectPrefix(t, fit, 4)
			var spaces uint64
			for _, c := range all.Coverage() {
				if c.Kind == paragraph.SpaceCoverage {
					spaces += c.Source.End - c.Source.Start
				}
				for _, v := range source[c.Source.Start:c.Source.End] {
					if v == '\n' {
						t.Fatal("LF in rendered coverage")
					}
				}
			}
			if spaces != 7 {
				t.Fatal("lost preserved coverage", spaces, all.Coverage())
			}
			calls.sealed.Store(false)
			req.Params.Breaker = paragraph.FirstFit
			req.Params.Constraints.Width = 2 * dimen.BP
			next := mustPrefixes(t, mustTrial(t, p, paragraph.TrialRequest{Layout: req, Prefix: first.Checkpoint()}), 40)
			if next.Prefixes()[0].From.Offset != 5 || next.Prefixes()[0].Lines != 3 {
				t.Fatal(next.Prefixes())
			}
			resumed := selectPrefix(t, next, 3).Fragment().Frozen()
			old, _ := first.Fragment().Frozen().Line(0)
			got, _ := resumed.Line(0)
			if !reflect.DeepEqual(old, got) {
				t.Fatal("prefix geometry changed")
			}
			noFlowShaping(t, before, calls.snapshot())
		}
	}
}
