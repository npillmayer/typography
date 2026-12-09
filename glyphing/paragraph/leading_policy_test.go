package paragraph_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestLeadingNoWrapRetainedContinuation(t *testing.T) {
	for _, breaker := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		t.Run(string(breaker), func(t *testing.T) {
			const source = "aa aa\nbb"
			leading := paragraph.LeadingBox{ID: 1, Width: 7 * dimen.BP, Gap: 10 * dimen.BP, Height: 12 * dimen.BP, Baseline: 9 * dimen.BP, NoWrapAfter: true}
			cfg := synthetic()
			cfg.ParFillSkip = &khipu.KnotCore{}
			p, err := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString(source), Leading: &leading, Whitespace: khipu.WhitespacePolicy{Ranges: []khipu.WhitespaceRange{{End: uint64(len(source)), PreserveSpaces: true, NoWrap: true}}}}, khipu.PrepareOptions{}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			leading.NoWrapAfter = false
			w, err := p.MeasureIntrinsic(paragraph.MeasureRequest{})
			if err != nil || w != (khipu.IntrinsicWidths{MinContent: 42 * dimen.BP, MaxContent: 42 * dimen.BP}) {
				t.Fatal("lost prefix policy", w, err)
			}
			req := paragraph.LayoutRequest{Params: params(breaker, 17*dimen.BP), Horizontal: &paragraph.HorizontalLayout{}}
			trial, err := p.Trial(paragraph.TrialRequest{Layout: req})
			if err != nil {
				t.Fatal(err)
			}
			all, err := trial.Assemble()
			if err != nil {
				t.Fatal(err)
			}
			if len(all.VList.Lines()) != 2 || all.VList.Lines()[0].Horizontal.Source.End != 6 {
				t.Fatal("split generated prefix", all.VList.Lines())
			}
			markers := all.VList.GeneratedPlacements()
			if len(markers) != 1 || markers[0].Line != 0 || markers[0].X != 0 {
				t.Fatal("placement", markers)
			}
			choices, err := trial.FitPrefixes(all.VList.Lines()[0].Height)
			if err != nil {
				t.Fatal(err)
			}
			first, err := choices.Select(1)
			if err != nil {
				t.Fatal(err)
			}
			if len(first.Fragment().GeneratedPlacements()) != 1 {
				t.Fatal("lost retained prefix")
			}
			req.Params.Breaker = paragraph.FirstFit
			req.Params.Constraints.Width = 100 * dimen.BP
			next, err := p.Trial(paragraph.TrialRequest{Prefix: first.Checkpoint(), Layout: req})
			if err != nil {
				t.Fatal(err)
			}
			suffix, err := next.FitPrefixes(100)
			if err != nil {
				t.Fatal(err)
			}
			selected, err := suffix.Select(1)
			if err != nil {
				t.Fatal(err)
			}
			if len(selected.Fragment().GeneratedPlacements()) != 0 || selected.Fragment().Lines()[0].Horizontal.Source.Start != 6 {
				t.Fatal("marker replayed into suffix")
			}
			refit, err := choices.Refit(1, 100)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(refit.Remainder().GeneratedPlacements(), selected.Fragment().GeneratedPlacements()) || !reflect.DeepEqual(all.VList.GeneratedPlacements(), markers) {
				t.Fatal("retained policy/placement changed")
			}
		})
	}
}
