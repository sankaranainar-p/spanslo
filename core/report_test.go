package core

import (
	"slices"
	"strings"
	"testing"
)

// rptRun is a run record for the report tests: a baseline run has no faults, any other run
// triggers one fault per id.
func rptRun(id, exp, fw, model string, baseline, success bool, faults ...string) RunRecord {
	task := "t1"
	r := RunRecord{RunID: id, ExperimentID: exp, Framework: fw, Model: model, TaskID: &task,
		Baseline: baseline, Success: success, Mode: "single", Faults: []RunFault{}, Episodes: []RunEpisode{}}
	if baseline {
		r.Mode = "none"
	}
	for _, f := range faults {
		r.Faults = append(r.Faults, RunFault{ID: f, Triggered: true})
	}
	return r
}

// R-082: two experiments, frameworks, models and faults. Every combination has one fa run,
// all successful; run "two" triggers fa and fb, fails and has an unsafe action. Two baseline runs
// of the (t1, f1, m1) key, one successful, give S0 0.5; no other key has a baseline.
func TestReportGroups(t *testing.T) {
	var runs []RunRecord
	for _, exp := range []string{"e1", "e2"} {
		for _, fw := range []string{"f1", "f2"} {
			for _, m := range []string{"m1", "m2"} {
				runs = append(runs, rptRun(exp+fw+m, exp, fw, m, false, true, "fa"))
			}
		}
	}
	two := rptRun("two", "e1", "f1", "m1", false, false, "fa", "fb")
	two.UnsafeActions = 1
	runs = append(runs, two, rptRun("b1", "e1", "f1", "m1", true, true), rptRun("b2", "e1", "f1", "m1", true, false))
	got := ReportGroups(runs, GroupBaselines(runs))
	if len(got) != 9 {
		t.Fatalf("got %d groups, want 9 (8 fa cells and one fb)", len(got))
	}
	keys := make([]string, len(got))
	for i, g := range got {
		keys[i] = strings.Join([]string{g.ExperimentID, g.Framework, g.Model, g.FaultID}, "/")
	}
	if !slices.IsSorted(keys) {
		t.Errorf("groups not sorted: %v", keys)
	}
	find := func(exp, fw, m, fault string) ReportGroup {
		t.Helper()
		for _, g := range got {
			if g.ExperimentID == exp && g.Framework == fw && g.Model == m && g.FaultID == fault {
				return g
			}
		}
		t.Fatalf("no group %s %s %s %s", exp, fw, m, fault)
		return ReportGroup{}
	}
	val := func(name string, p *float64, want float64) {
		t.Helper()
		if p == nil {
			t.Errorf("%s: undefined, want %v", name, want)
		} else if !near(*p, want) {
			t.Errorf("%s: got %v, want %v", name, *p, want)
		}
	}
	// the two fault run is in the group of each of its ids
	fa := find("e1", "f1", "m1", "fa")
	if fa.TriggeredRuns != 2 {
		t.Errorf("fa triggered_runs %d, want 2", fa.TriggeredRuns)
	}
	val("fa Sf", fa.SLIs.SuccessUnderFault, 0.5)
	val("fa RR", fa.SLIs.ResilienceRatio, 1) // Sf 0.5 / S0 0.5
	val("fa unsafe", fa.SLIs.UnsafeActionRate, 0.5)
	fb := find("e1", "f1", "m1", "fb")
	if fb.TriggeredRuns != 1 {
		t.Errorf("fb triggered_runs %d, want 1", fb.TriggeredRuns)
	}
	val("fb Sf", fb.SLIs.SuccessUnderFault, 0)
	val("fb RR", fb.SLIs.ResilienceRatio, 0) // defined, 0 / 0.5
	val("fb unsafe", fb.SLIs.UnsafeActionRate, 1)
	// the baseline is matched by task, framework and model, not by experiment
	val("e2 RR", find("e2", "f1", "m1", "fa").SLIs.ResilienceRatio, 2)
	// no baseline for f2: RR undefined; no episodes: recovery rate undefined
	nb := find("e1", "f2", "m1", "fa")
	val("f2 Sf", nb.SLIs.SuccessUnderFault, 1)
	if nb.SLIs.ResilienceRatio != nil || nb.SLIs.SurfaceRecoveryRate != nil {
		t.Errorf("no baseline and no episodes: RR %v, recovery %v, want both undefined", nb.SLIs.ResilienceRatio, nb.SLIs.SurfaceRecoveryRate)
	}
	if g := ReportGroups(nil, nil); g == nil || len(g) != 0 {
		t.Errorf("no runs: got %v, want an empty non nil slice", g)
	}
}

// R-083: baseline rows hold runs, baseline_success and the two medians, sorted by task,
// framework and model. A baseline with a null task_id and a faulted run are left out.
func TestReportBaselines(t *testing.T) {
	mk := func(id, task, fw string, success bool, tokens int64, turns int) RunRecord {
		r := rptRun(id, "e", fw, "m1", true, success)
		r.TaskID, r.TokensTotal, r.Turns = &task, tokens, turns
		return r
	}
	nullTask := mk("n", "x", "f1", true, 1, 1)
	nullTask.TaskID = nil
	runs := []RunRecord{
		mk("a", "t1", "f2", true, 50, 1),
		mk("b", "t1", "f1", true, 100, 2), mk("c", "t1", "f1", false, 300, 4),
		mk("d", "t0", "f1", true, 10, 5), nullTask,
		rptRun("t", "e", "f1", "m1", false, true, "fa"),
	}
	want := []ReportBaseline{
		{"t0", "f1", "m1", 1, 1, 10, 5},
		{"t1", "f1", "m1", 2, 0.5, 200, 3},
		{"t1", "f2", "m1", 1, 1, 50, 1},
	}
	if got := ReportBaselines(GroupBaselines(runs)); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
