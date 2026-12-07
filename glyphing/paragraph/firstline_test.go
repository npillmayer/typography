package paragraph_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestFirstLineMinimumAssemblyAndContinuation(t *testing.T) {
	p, err := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("aa aa aa")}, khipu.PrepareOptions{}, synthetic())
	if err != nil {
		t.Fatal(err)
	}
	req := paragraph.LayoutRequest{Params: cssParams(paragraph.FirstFit, factor(1)), FirstLine: paragraph.FirstLineMinimum{Active: true, Above: 20 * dimen.BP, Below: 5 * dimen.BP}}
	trial, err := p.Trial(paragraph.TrialRequest{Layout: req})
	if err != nil {
		t.Fatal(err)
	}
	result, err := trial.Assemble()
	if err != nil {
		t.Fatal(err)
	}
	lines := result.VList.Lines()
	if len(lines) != 3 || lines[0].Height != 25 || lines[0].Baseline != 20 || lines[1].Height != 10 || lines[2].Height != 10 {
		t.Fatal(lines)
	}
	control := req
	control.FirstLine = paragraph.FirstLineMinimum{}
	plain, err := p.Layout(control)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.BreakPositions, plain.BreakPositions) {
		t.Fatal("horizontal breaking changed")
	}
	for i := 0; i < plain.Frozen.KnotCount(); i++ {
		a, _ := plain.Frozen.CopyText(i)
		b, _ := result.Frozen.CopyText(i)
		if !reflect.DeepEqual(a, b) {
			t.Fatal("horizontal material changed")
		}
	}
	choices, err := trial.FitPrefixes(24.999)
	if err != nil {
		t.Fatal(err)
	}
	if len(choices.Prefixes()) != 1 || choices.Prefixes()[0].Status != paragraph.FitNoProgress {
		t.Fatal(choices.Prefixes())
	}
	fit, err := choices.Refit(0, 25)
	if err != nil {
		t.Fatal(err)
	}
	first, err := fit.Select(1)
	if err != nil {
		t.Fatal(err)
	}
	control.Params.Constraints.Width = 30 * dimen.BP
	suffix, err := p.Trial(paragraph.TrialRequest{Layout: control, Prefix: first.Checkpoint()})
	if err != nil {
		t.Fatal(err)
	}
	retained, err := suffix.Assemble()
	if err != nil {
		t.Fatal(err)
	}
	if retained.VList.Lines()[0] != lines[0] || retained.VList.Lines()[1].Height != 10 {
		t.Fatal("prefix minimum changed or repeated")
	}
	if _, err := p.Trial(paragraph.TrialRequest{Layout: req, Prefix: first.Checkpoint()}); err == nil {
		t.Fatal("accepted repeated minimum")
	}
}

func TestFirstLineMinimumEmptyAndInvalid(t *testing.T) {
	p, err := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("")}, khipu.PrepareOptions{}, synthetic())
	if err != nil {
		t.Fatal(err)
	}
	req := paragraph.LayoutRequest{Params: cssParams(paragraph.FirstFit, factor(1))}
	plain, err := p.Layout(req)
	if err != nil || len(plain.VList.Lines()) != 0 {
		t.Fatal(plain, err)
	}
	for _, m := range []paragraph.FirstLineMinimum{{Active: true}, {Active: true, Above: 20 * dimen.BP, Below: 5 * dimen.BP}} {
		req.FirstLine = m
		trial, err := p.Trial(paragraph.TrialRequest{Layout: req})
		if err != nil {
			t.Fatal(err)
		}
		r, err := trial.Assemble()
		if err != nil {
			t.Fatal(err)
		}
		if len(r.VList.Lines()) != 1 || r.BreakPositions[0] != 0 {
			t.Fatal("empty minimum invented source or lost line", r)
		}
		for i := 0; i < r.Frozen.KnotCount(); i++ {
			g, _ := r.Frozen.CopyText(i)
			if len(g.Glyphs) != 0 {
				t.Fatal("invented glyph")
			}
		}
		fit, err := trial.FitPrefixes(r.VList.Box().Extent)
		if err != nil {
			t.Fatal(err)
		}
		if fit.Prefixes()[0].Lines != 1 || fit.Prefixes()[0].Status != paragraph.FitComplete {
			t.Fatal(fit.Prefixes())
		}
	}
	for _, m := range []paragraph.FirstLineMinimum{{Above: 1}, {Active: true, Above: -1}, {Active: true, Below: dimen.Fil}, {Active: true, Above: dimen.Fil - 1, Below: 2}} {
		req.FirstLine = m
		if r, err := p.Layout(req); err == nil || r != nil {
			t.Fatal("invalid minimum published", m)
		}
	}
}
