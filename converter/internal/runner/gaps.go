package runner

import (
	"fmt"
	"slices"

	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/translate"
)

func weakened(asked, kept sc.Command) string {
	if asked.ID != "sketch.dimension" || fmt.Sprint(asked.Params) == fmt.Sprint(kept.Params) {
		return ""
	}
	return fmt.Sprintf("dimension %v kept only as %v", asked.Params["value"], kept.Params)
}

func (st *state) noteWeakened(asked, kept sc.Command) {
	if gap := weakened(asked, kept); gap != "" {
		st.gaps = append(st.gaps, gap)
	}
}

func (st *state) missing(cand translate.Candidate) []string {
	return slices.Concat(cand.Missing, st.gaps, st.refused, st.drawn)
}

func resultOf(rep report.Report) report.Verdict {
	switch {
	case rep.Count(report.Incomplete) > 0:
		return report.Incomplete
	case rep.Count(report.Differs) > 0:
		return report.DiffersResult
	case rep.Count(report.Frozen) > 0:
		return report.FrozenResult
	case rep.Count(report.Deferred) > 0:
		return report.GeometryExact
	}
	return report.Exact
}
