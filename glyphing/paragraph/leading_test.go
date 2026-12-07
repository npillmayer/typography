package paragraph_test

import (
	"io"
	"reflect"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/layout"
	"github.com/npillmayer/uax/bidi"
)

func TestLeadingGeneratedMaterial(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, s := range []string{"", "aa aa", "ab אב 12"} {
			for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
				in := paragraph.Input{Text: styled.TextFromString(s), Direction: dir, Leading: &paragraph.LeadingBox{ID: 1, Width: 7 * dimen.BP, Gap: 10 * dimen.BP, Height: 12 * dimen.BP, Baseline: 9 * dimen.BP}}
				p, err := paragraph.Prepare(in, khipu.PrepareOptions{}, synthetic())
				if err != nil {
					t.Fatal(err)
				}
				in.Leading.Width = 0 // copied, not borrowed
				req := paragraph.LayoutRequest{Params: params(b, 17*dimen.BP)}
				trial, err := p.Trial(paragraph.TrialRequest{Layout: req})
				if err != nil {
					t.Fatalf("%s %q %v: %v", b, s, dir, err)
				}
				r, err := trial.Assemble()
				if err != nil {
					t.Fatalf("%s %q %v: %v", b, s, dir, err)
				}
				g := r.VList.GeneratedPlacements()
				if len(g) != 1 || g[0].ID != 1 || g[0].Line != 0 {
					t.Fatal(g)
				}
				if g[0].Y != 0 || r.VList.Lines()[0].Height != 12 {
					t.Fatal(g, r.VList.Lines())
				}
				if dir == bidi.LeftToRight && g[0].X != 0 || dir == bidi.RightToLeft && g[0].X != 10 {
					t.Fatal(g)
				}
				if r.Frozen.SourceLen() != uint64(len(s)) {
					t.Fatal("invented source")
				}
				rd, err := r.Frozen.SourceReader(khipu.ByteRange{End: uint64(len(s))})
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(rd)
				if err != nil || string(raw) != s {
					t.Fatal(string(raw), err)
				}
				g[0].X = 999
				if r.VList.GeneratedPlacements()[0].X == 999 {
					t.Fatal("mutable placement")
				}
				f, err := paragraph.Fragment(r.VList)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(f.GeneratedPlacements(), r.VList.GeneratedPlacements()) {
					t.Fatal("lost generated fragment")
				}
				if s == "" {
					if len(r.VList.Lines()) != 1 {
						t.Fatal(r.VList.Lines())
					}
					continue
				}
				choices, err := trial.FitPrefixes(12)
				if err != nil {
					t.Fatal(err)
				}
				first, err := choices.Select(1)
				if err != nil {
					t.Fatal(err)
				}
				if first.Checkpoint() == nil {
					t.Fatal("no marker checkpoint", choices.Prefixes())
				}
				req.Params.Breaker = paragraph.FirstFit
				req.Params.Constraints.Width = 100 * dimen.BP
				tail, err := p.Trial(paragraph.TrialRequest{Layout: req, Prefix: first.Checkpoint()})
				if err != nil {
					t.Fatal(err)
				}
				all, err := tail.Assemble()
				if err != nil {
					t.Fatal(err)
				}
				if len(all.VList.GeneratedPlacements()) != 1 || all.VList.GeneratedPlacements()[0] != r.VList.GeneratedPlacements()[0] {
					t.Fatal("repeated marker", all.VList.GeneratedPlacements())
				}
			}
		}
	}
}

func TestLeadingRetainedRefitAndInvalid(t *testing.T) {
	in := paragraph.Input{Text: styled.TextFromString("aa aa"), Leading: &paragraph.LeadingBox{ID: 1, Width: 7 * dimen.BP, Gap: 10 * dimen.BP, Height: 12 * dimen.BP, Baseline: 9 * dimen.BP}}
	v, key, calls := fitFixture(t, in, paragraph.FirstFit, 17*dimen.BP, 1, nil)
	before := calls.snapshot()
	calls.sealed.Store(true)
	f, err := paragraph.Fragment(v)
	if err != nil {
		t.Fatal(err)
	}
	k := key.public()
	rejected, err := paragraph.FitFragment(f, k, k, 11.9)
	if err != nil || len(rejected.Placed.GeneratedPlacements()) != 0 || len(rejected.Remainder.GeneratedPlacements()) != 1 {
		t.Fatal(err)
	}
	fit, err := paragraph.FitFragment(f, k, k, 12)
	if err != nil || len(fit.Placed.GeneratedPlacements()) != 1 || len(fit.Remainder.GeneratedPlacements()) != 0 {
		t.Fatal(err)
	}
	items, err := layout.Unbox(v)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := items.Item(0)
	g := item.GeneratedPlacements()
	if len(g) != 1 {
		t.Fatal(g)
	}
	g[0].X = 99
	if item.GeneratedPlacements()[0].X == 99 {
		t.Fatal("mutable unboxed placement")
	}
	if calls.snapshot() != before {
		t.Fatal("refit/unbox called services")
	}
	if r, err := layout.NewVList(v.Frozen(), layout.Box{}, nil, nil, nil); err == nil || r != nil {
		t.Fatal("suppressed generated material")
	}
	for _, bad := range []paragraph.LeadingBox{{}, {ID: 1, Width: -1}, {ID: 1, Height: 1, Baseline: 2}, {ID: 1, Gap: dimen.Fil}, {ID: 1, Height: dimen.Fil}} {
		in.Leading = &bad
		if p, err := paragraph.Prepare(in, khipu.PrepareOptions{}, synthetic()); err == nil || p != nil {
			t.Fatal("invalid geometry prepared")
		}
	}
}

func TestLeadingAtomicDiscretionaryAndIsolates(t *testing.T) {
	var calls measurementCalls
	cfg := measurementConfig(&calls)
	cfg.Hyphenator = measureExplicitPolicy(func(_ string, _ *khipu.Params) ([]khipu.HyphenationFragment, error) {
		calls.hyphenate++
		return []khipu.HyphenationFragment{{PreBreak: "-"}}, nil
	})
	in := paragraph.Input{Text: styled.TextFromString("ab\u00adcd\uFFFC"), Leading: &paragraph.LeadingBox{ID: 1, Width: 5 * dimen.BP, Gap: 5 * dimen.BP, Height: 5 * dimen.BP, Baseline: 5 * dimen.BP}, Atomics: []contracts.AtomicAnchor{{ID: 1, ByteOffset: 6}}}
	p, err := paragraph.Prepare(in, khipu.PrepareOptions{Hyphenation: khipu.ExplicitHyphenation}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := paragraph.LayoutRequest{Params: params(paragraph.FirstFit, 15*dimen.BP), Atomics: []paragraph.AtomicBox{{ID: 1, BorderWidth: 5 * dimen.BP, BorderHeight: 5 * dimen.BP, Alignment: paragraph.AlignBottomMarginEdge}}}
	trial, err := p.Trial(paragraph.TrialRequest{Layout: req})
	if err != nil {
		t.Fatal(err)
	}
	r, err := trial.Assemble()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.VList.GeneratedPlacements()) != 1 || len(r.VList.AtomicPlacements()) != 1 || r.Frozen.SourceLen() != 9 {
		t.Fatal("namespace/source mismatch")
	}
	replacement := false
	for i := 0; i < r.Frozen.KnotCount(); i++ {
		tx, ok := r.Frozen.CopyText(i)
		replacement = replacement || ok && tx.IsReplacement
	}
	if !replacement {
		t.Fatal("no discretionary exercised")
	}
	choices, err := trial.FitPrefixes(100)
	if err != nil {
		t.Fatal(err)
	}
	prefix, err := choices.Select(2)
	if err != nil {
		t.Fatal(err)
	}
	req.Params.Constraints.Width = 30 * dimen.BP
	tail, err := p.Trial(paragraph.TrialRequest{Layout: req, Prefix: prefix.Checkpoint()})
	if err != nil {
		t.Fatal(err)
	}
	out, err := tail.Assemble()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.VList.GeneratedPlacements()) != 1 || out.VList.GeneratedPlacements()[0] != r.VList.GeneratedPlacements()[0] {
		t.Fatal("changed marker with discretionary carry")
	}
	// An isolate begins exactly at text offset zero, independently of generated material.
	st := styled.TextFromString("אב ab")
	for _, dir := range []bidi.Direction{bidi.LeftToRight, bidi.RightToLeft} {
		input := paragraph.Input{Text: st, Direction: dir, Markup: func(at uint64) int {
			if at == 0 {
				return bidi.MarkupRLI
			}
			if at == 4 {
				return bidi.MarkupPDI
			}
			return 0
		}}
		plain, err := paragraph.Prepare(input, khipu.PrepareOptions{}, synthetic())
		if err != nil {
			t.Fatal(err)
		}
		input.Leading = in.Leading
		marked, err := paragraph.Prepare(input, khipu.PrepareOptions{}, synthetic())
		if err != nil {
			t.Fatal(err)
		}
		request := paragraph.LayoutRequest{Params: params(paragraph.FirstFit, 100*dimen.BP)}
		a, err := plain.Layout(request)
		if err != nil {
			t.Fatal(err)
		}
		b, err := marked.Layout(request)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a.BidiRuns, b.BidiRuns) {
			t.Fatal("leading box changed bidi")
		}
		var left, right []khipu.FrozenText
		for k := 0; k < a.Frozen.KnotCount(); k++ {
			if x, ok := a.Frozen.CopyText(k); ok {
				left = append(left, x)
			}
		}
		for k := 0; k < b.Frozen.KnotCount(); k++ {
			if x, ok := b.Frozen.CopyText(k); ok {
				right = append(right, x)
			}
		}
		if !reflect.DeepEqual(left, right) {
			t.Fatal("generated item changed glyphs or source anchors")
		}
	}
}
