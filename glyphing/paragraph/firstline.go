package paragraph

import "github.com/npillmayer/khipu/dimen"

// FirstLineMinimum requires one line, including for empty processed text.
// Above/Below are nonnegative finite DU. This assembly constraint neither
// inserts source material nor changes horizontal advances or shaping.
// Inactive requests must be zero. After accepting a line, continuations must
// pass an inactive request; the checkpoint retains the accepted minimum.
type FirstLineMinimum struct {
	Active       bool
	Above, Below dimen.DU
}

func (m FirstLineMinimum) validate() error {
	if (!m.Active && m != (FirstLineMinimum{})) || m.Above < 0 || m.Below < 0 || m.Above >= dimen.Fil || m.Below >= dimen.Fil || m.Above > dimen.Fil-1-m.Below {
		return invalidInput("invalid first-line minimum")
	}
	return nil
}
