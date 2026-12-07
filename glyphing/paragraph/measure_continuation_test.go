package paragraph_test

import (
	"errors"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestMeasureCheckpointWithoutLayoutServices(t *testing.T) {
	var calls measurementCalls
	p, err := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("aaaa bbb cc")}, khipu.PrepareOptions{}, measurementConfig(&calls))
	if err != nil {
		t.Fatal(err)
	}
	trial, err := p.Trial(paragraph.TrialRequest{Layout: paragraph.LayoutRequest{Params: mixedParams(paragraph.FirstFit, 25*dimen.BP), Horizontal: &paragraph.HorizontalLayout{}}})
	if err != nil {
		t.Fatal(err)
	}
	cp, err := trial.Checkpoint(1)
	if err != nil {
		t.Fatal(err)
	}
	before := calls
	w, err := p.MeasureIntrinsic(paragraph.MeasureRequest{Prefix: cp})
	if err != nil || w != (khipu.IntrinsicWidths{MinContent: 15 * dimen.BP, MaxContent: 30 * dimen.BP}) {
		t.Fatal(w, err)
	}
	if calls != before {
		t.Fatal("measurement invoked shaping or vertical services", before, calls)
	}
	if w, e := p.MeasureIntrinsic(paragraph.MeasureRequest{Prefix: &paragraph.TrialCheckpoint{}}); e == nil || w != (khipu.IntrinsicWidths{}) {
		t.Fatal("invalid checkpoint", w, e)
	}
	other, e := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString("aaaa bbb cc")}, khipu.PrepareOptions{}, synthetic())
	if e != nil {
		t.Fatal(e)
	}
	if w, e := other.MeasureIntrinsic(paragraph.MeasureRequest{Prefix: cp}); !errors.Is(e, khipu.ErrIllegalArguments) || w != (khipu.IntrinsicWidths{}) {
		t.Fatal("foreign checkpoint", w, e)
	}
}
