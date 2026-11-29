package core

import (
	"encoding/json"
	"slices"
)

// Percentiles is p50 and p95 of one SLI, reported with the count of unrecovered episodes
// (R-046). OK is false when no value is left: the percentiles are undefined (R-066).
type Percentiles struct {
	P50, P95    float64
	OK          bool
	Unrecovered int
}

// MarshalJSON writes the report form of one percentile object: p50 and p95 are null, never 0,
// when they are undefined, and there is no ok key (R-085, R-066).
func (p Percentiles) MarshalJSON() ([]byte, error) {
	out := struct {
		P50         *float64 `json:"p50"`
		P95         *float64 `json:"p95"`
		Unrecovered int      `json:"unrecovered"`
	}{Unrecovered: p.Unrecovered}
	if p.OK {
		out.P50, out.P95 = &p.P50, &p.P95
	}
	return json.Marshal(out)
}

// percentile is the linear interpolation percentile p (0 to 1) of sorted values; at 0.5 it
// equals Median.
// ponytail: R-046 names no percentile method; linear interpolation, swap here if design.md says nearest rank.
func percentile(sorted []float64, p float64) float64 {
	h := p * float64(len(sorted)-1)
	lo := int(h)
	if lo+1 >= len(sorted) {
		return sorted[lo]
	}
	return sorted[lo] + (h-float64(lo))*(sorted[lo+1]-sorted[lo])
}

func summarize(vals []float64, unrecovered int) Percentiles {
	p := Percentiles{Unrecovered: unrecovered}
	if len(vals) == 0 {
		return p
	}
	v := slices.Clone(vals)
	slices.Sort(v)
	p.P50, p.P95, p.OK = percentile(v, 0.5), percentile(v, 0.95), true
	return p
}

// SLIPercentiles holds the percentiles of the four episode SLIs and of taf and
// turn_amplification. Every field carries the same unrecovered episode count; the JSON form
// writes it as 0 for taf and turn_amplification (R-085).
type SLIPercentiles struct {
	TurnsToRecover    Percentiles `json:"turns_to_recover"`
	TimeToRecoverMS   Percentiles `json:"time_to_recover"`
	CascadeSpans      Percentiles `json:"cascade_spans"`
	RecoveryTokens    Percentiles `json:"recovery_tokens"`
	TAF               Percentiles `json:"taf"`
	TurnAmplification Percentiles `json:"turn_amplification"`
}

// MarshalJSON writes unrecovered as 0 for taf and turn_amplification, which are per run (R-085).
func (s SLIPercentiles) MarshalJSON() ([]byte, error) {
	s.TAF.Unrecovered, s.TurnAmplification.Unrecovered = 0, 0
	type plain SLIPercentiles // drops this method, so Marshal does not recurse
	return json.Marshal(plain(s))
}

// ComputePercentiles reports p50 and p95 over the triggered runs (R-035, R-046). Unrecovered
// episodes are left out of the four episode SLIs and counted in Unrecovered. taf and
// turn_amplification are per run and skip runs where they are undefined (R-066).
func ComputePercentiles(runs []*RunRecord, baselines map[BaselineKey][]*RunRecord) SLIPercentiles {
	var turns, ttr, cascade, tokens, taf, amp []float64
	unrecovered := 0
	for _, r := range runs {
		if !IsTriggered(r) {
			continue
		}
		for _, e := range r.Episodes {
			if !e.SurfaceRecovered {
				unrecovered++
				continue
			}
			cascade = append(cascade, float64(e.CascadeSpans))
			tokens = append(tokens, float64(e.RecoveryTokens))
			if e.TurnsToRecover != nil {
				turns = append(turns, float64(*e.TurnsToRecover))
			}
			if e.TimeToRecoverMS != nil {
				ttr = append(ttr, float64(*e.TimeToRecoverMS))
			}
		}
		if v := TAF(r, baselines); v.OK {
			taf = append(taf, v.Value)
		}
		if v := TurnAmplification(r, baselines); v.OK {
			amp = append(amp, v.Value)
		}
	}
	return SLIPercentiles{
		summarize(turns, unrecovered), summarize(ttr, unrecovered),
		summarize(cascade, unrecovered), summarize(tokens, unrecovered),
		summarize(taf, unrecovered), summarize(amp, unrecovered),
	}
}
