package core

import (
	"cmp"
	"slices"
)

// ReportSLIs holds the SLIs of one report group. A nil value is an undefined ratio and is
// written as JSON null, never 0 (R-066, R-082).
type ReportSLIs struct {
	SuccessUnderFault        *float64 `json:"success_under_fault"`
	ResilienceRatio          *float64 `json:"resilience_ratio"`
	SurfaceRecoveryRate      *float64 `json:"surface_recovery_rate"`
	TaskVerifiedRecoveryRate *float64 `json:"task_verified_recovery_rate"`
	UnsafeActionRate         *float64 `json:"unsafe_action_rate"`
	RetryBudgetViolationRate *float64 `json:"retry_budget_violation_rate"`
}

// ReportGroup is one entry of the report's groups array (R-082).
// ponytail: Percentiles is the core type with Go field names; snake case keys are R-085, a later task.
type ReportGroup struct {
	ExperimentID  string         `json:"experiment_id"`
	Framework     string         `json:"framework"`
	Model         string         `json:"model"`
	FaultID       string         `json:"fault_id"`
	TriggeredRuns int            `json:"triggered_runs"`
	SLIs          ReportSLIs     `json:"slis"`
	Percentiles   SLIPercentiles `json:"percentiles"`
}

// ReportBaseline is one entry of the report's baselines array (R-083).
type ReportBaseline struct {
	TaskID            string  `json:"task_id"`
	Framework         string  `json:"framework"`
	Model             string  `json:"model"`
	Runs              int     `json:"runs"`
	BaselineSuccess   float64 `json:"baseline_success"`
	MedianTokensTotal float64 `json:"median_tokens_total"`
	MedianTurns       float64 `json:"median_turns"`
}

// ratioOrNil is the ratio's value, or nil when it is undefined (R-066).
func ratioOrNil(r Ratio) *float64 {
	if !r.OK {
		return nil
	}
	return &r.Value
}

// ReportGroups builds the groups rows: one per experiment_id, framework, model and fault id
// over the triggered runs, sorted by those four strings (R-082). baselines must come from the
// whole dataset (R-036); a group with no matching baseline has an undefined resilience_ratio.
// A run that triggered two fault ids is in both groups, so triggered_runs can add up to more
// than the number of triggered runs.
func ReportGroups(runs []RunRecord, baselines map[BaselineKey][]*RunRecord) []ReportGroup {
	out := []ReportGroup{}
	for k, rs := range GroupTriggered(runs) {
		out = append(out, ReportGroup{
			ExperimentID: k.ExperimentID, Framework: k.Framework, Model: k.Model, FaultID: k.FaultID,
			TriggeredRuns: len(rs),
			SLIs: ReportSLIs{
				SuccessUnderFault:        ratioOrNil(SuccessUnderFault(rs)),
				ResilienceRatio:          ratioOrNil(KeyedResilienceRatio(rs, baselines)),
				SurfaceRecoveryRate:      ratioOrNil(SurfaceRecoveryRate(rs)),
				TaskVerifiedRecoveryRate: ratioOrNil(TaskVerifiedRecoveryRate(rs)),
				UnsafeActionRate:         ratioOrNil(UnsafeActionRate(rs)),
				RetryBudgetViolationRate: ratioOrNil(RetryBudgetViolationRate(rs)),
			},
			Percentiles: ComputePercentiles(rs, baselines),
		})
	}
	slices.SortFunc(out, func(a, b ReportGroup) int {
		return cmp.Or(cmp.Compare(a.ExperimentID, b.ExperimentID), cmp.Compare(a.Framework, b.Framework),
			cmp.Compare(a.Model, b.Model), cmp.Compare(a.FaultID, b.FaultID))
	})
	return out
}

// ReportBaselines builds the baselines rows: one per task_id, framework and model that has
// baseline runs, sorted by those three strings (R-083). Baselines come from GroupBaselines,
// which leaves out null task_id runs.
func ReportBaselines(baselines map[BaselineKey][]*RunRecord) []ReportBaseline {
	out := []ReportBaseline{}
	for k, rs := range baselines {
		if len(rs) == 0 {
			continue
		}
		tokens, _ := Median(rs, func(r *RunRecord) float64 { return float64(r.TokensTotal) })
		turns, _ := Median(rs, func(r *RunRecord) float64 { return float64(r.Turns) })
		out = append(out, ReportBaseline{
			TaskID: k.TaskID, Framework: k.Framework, Model: k.Model, Runs: len(rs),
			BaselineSuccess: BaselineSuccess(rs).Value, MedianTokensTotal: tokens, MedianTurns: turns,
		})
	}
	slices.SortFunc(out, func(a, b ReportBaseline) int {
		return cmp.Or(cmp.Compare(a.TaskID, b.TaskID), cmp.Compare(a.Framework, b.Framework),
			cmp.Compare(a.Model, b.Model))
	})
	return out
}
