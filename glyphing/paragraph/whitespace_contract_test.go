package paragraph_test

import (
	_ "embed"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

// WS-00: reviewed target output, not generated from the engine. Tests below
// check fixture integrity; whitespace_integration_test.go compares actual
// frozen lines, assembly and checkpoint-based continuation against these values.
//
//go:embed testdata/whitespace/explicit-breaks.json
var explicitBreakFixtures string

type explicitBreakCase struct {
	Name, Text string
	Width      int
	Lines      []struct {
		Ink     string
		Source  [2]int
		Control *[2]int
	}
}

type explicitBreakContract struct {
	Cases         []explicitBreakCase
	Continuations []struct {
		Name, Case              string
		Before, Selected, After int
		Commit                  bool
		Height, Width           int
		LineHeight              int `json:"line_height"`
		Consumed, Remaining     [2]int
	}
}

func explicitBreakContractData(t *testing.T) explicitBreakContract {
	t.Helper()
	var data explicitBreakContract
	d := json.NewDecoder(strings.NewReader(explicitBreakFixtures))
	d.DisallowUnknownFields()
	if err := d.Decode(&data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) != 11 || len(data.Continuations) != 13 {
		t.Fatal("explicit-break fixture inventory changed")
	}
	return data
}

func TestExplicitBreakContractFixtures(t *testing.T) {
	seen := make(map[string]bool)
	for _, tc := range explicitBreakContractData(t).Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if seen[tc.Name] || tc.Width <= 0 || !utf8.ValidString(tc.Text) {
				t.Fatal("invalid fixture input")
			}
			seen[tc.Name] = true
			end := 0
			for i, line := range tc.Lines {
				// Line consumption partitions source bytes. No EOF/fill-only
				// line, invented blank glyph or repeated control is permitted.
				if line.Source[0] != end || line.Source[1] <= end || line.Source[1] > len(tc.Text) {
					t.Fatalf("line %d source partition: %+v after %d", i, line, end)
				}
				segment := tc.Text[line.Source[0]:line.Source[1]]
				if !utf8.ValidString(segment) || strings.ContainsRune(line.Ink, '\n') {
					t.Fatal("glyph/control coordinate confusion", line)
				}
				if line.Control != nil {
					b := *line.Control
					if b != [2]int{line.Source[1] - 1, line.Source[1]} || tc.Text[b[0]:b[1]] != "\n" || segment != line.Ink+"\n" {
						t.Fatal("control must be owned by the terminating line", line)
					}
				} else if i != len(tc.Lines)-1 || segment != line.Ink || line.Ink == "" {
					t.Fatal("EOF only closes remaining material", line)
				}
				// Font-free fixture model only: five units per visible scalar.
				// In particular exact-width + LF must not add another line.
				if utf8.RuneCountInString(line.Ink)*5 > tc.Width {
					t.Fatal("fixture unexpectedly needs soft wrapping")
				}
				end = line.Source[1]
			}
			if end != len(tc.Text) {
				t.Fatal("unconsumed source", end, len(tc.Text))
			}
		})
	}
}

func TestExplicitBreakContinuationFixtures(t *testing.T) {
	data := explicitBreakContractData(t)
	cases := make(map[string]explicitBreakCase)
	for _, tc := range data.Cases {
		cases[tc.Name] = tc
	}
	seen := make(map[string]bool)
	for _, a := range data.Continuations {
		t.Run(a.Name, func(t *testing.T) {
			tc, ok := cases[a.Case]
			if !ok || seen[a.Name] || a.Before < 0 || a.Selected < 0 || a.Before+a.Selected > len(tc.Lines) || a.Height < 0 || a.LineHeight < 0 || a.Width <= 0 {
				t.Fatal("invalid continuation fixture", a)
			}
			seen[a.Name] = true
			// Validate the reviewed ledger, not a byte-offset continuation
			// implementation. Real resumption must use retained checkpoints.
			after := a.Before
			if a.Commit {
				after += a.Selected
			}
			if a.After != after || a.Selected*a.LineHeight > a.Height {
				t.Fatal("acceptance/height ledger", a)
			}
			endAt := func(lines int) int {
				if lines == 0 {
					return 0
				}
				return tc.Lines[lines-1].Source[1]
			}
			if a.Consumed != [2]int{endAt(a.Before), endAt(a.After)} || a.Remaining != [2]int{endAt(a.After), len(tc.Text)} {
				t.Fatal("committed control repeated, skipped or consumed before selection", a)
			}
			for _, line := range tc.Lines[a.Before:] {
				if utf8.RuneCountInString(line.Ink)*5 > a.Width {
					t.Fatal("suffix requires a different soft-wrap oracle", a)
				}
			}
		})
	}
}

// This baseline executes the current pipeline for the two already-supported
// non-control cases. It does NOT run the desired blank-line fixtures through a
// shaper which emits a fictional LF glyph to make them appear supported.
func TestWhitespaceEmptyAndEOFBaseline(t *testing.T) {
	for _, b := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		for _, tc := range explicitBreakContractData(t).Cases {
			if strings.ContainsRune(tc.Text, '\n') {
				continue
			}
			t.Run(string(b)+"/"+tc.Name, func(t *testing.T) {
				out, err := layoutText(paragraph.Input{Text: styled.TextFromString(tc.Text)}, params(b, 20*dimen.BP), synthetic())
				if err != nil {
					t.Fatal(err)
				}
				if len(out.VList.Lines()) != len(tc.Lines) || out.Frozen.SourceLen() != uint64(len(tc.Text)) {
					t.Fatal("empty/EOF assembled lines or source changed", out.VList.Lines())
				}
				for i, line := range out.VList.Lines() {
					want := tc.Lines[i].Source
					if line.Horizontal.Source != (khipu.ByteRange{Start: uint64(want[0]), End: uint64(want[1])}) {
						t.Fatal("source consumption", line.Horizontal.Source, want)
					}
				}
				reader, err := out.Frozen.SourceReader(khipu.ByteRange{End: out.Frozen.SourceLen()})
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(reader)
				if err != nil || string(raw) != tc.Text {
					t.Fatal("retained source", string(raw), err)
				}
			})
		}
	}
}
