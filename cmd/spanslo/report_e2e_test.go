package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Hand computed from testdata/report/. Every run has experiment e2e, task t1, framework fw, model m.
// Baselines: one chat each, 100 tokens (pass) and 200 tokens (fail): S0 = 1/2, median tokens 150,
// median turns 1. Each faulted run: chat 1 (100 to 600 ms, error, model fault, 150 tokens), then
// chat 2 (800 ms, 150 tokens). So 300 tokens and 2 turns: taf 300/150 = 2, turn amplification
// 2/1 = 2. Its one episode is recovered: turns 2-1 = 1, time 800-600 = 200 ms, cascade 2 spans,
// recovery tokens 300. All faulted runs share this, so p50 = p95.
const e2ePercentiles = `{
"turns_to_recover":{"p50":1,"p95":1,"unrecovered":0},
"time_to_recover":{"p50":200,"p95":200,"unrecovered":0},
"cascade_spans":{"p50":2,"p95":2,"unrecovered":0},
"recovery_tokens":{"p50":300,"p95":300,"unrecovered":0},
"taf":{"p50":2,"p95":2,"unrecovered":0},
"turn_amplification":{"p50":2,"p95":2,"unrecovered":0}}`

const e2eBaselines = `[{"task_id":"t1","framework":"fw","model":"m","runs":2,"baseline_success":0.5,
"median_tokens_total":150,"median_turns":1}]`

// e2eReport scores each testdata/report fixture with the score command, joins the run records
// and the sidecars, and runs the report command on them. It returns the report and the sidecar.
func e2eReport(t *testing.T, fixtures ...string) ([]byte, string) {
	t.Helper()
	dir := t.TempDir()
	var recs, bad bytes.Buffer
	for _, name := range fixtures {
		out := filepath.Join(dir, name+".jsonl")
		var stdout, stderr bytes.Buffer
		args := []string{"score", "-traces", "../../testdata/report/" + name + ".json", "-catalog", "../../catalog", "-out", out}
		if code := run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("score %s: exit %d: %s%s", name, code, stdout.String(), stderr.String())
		}
		for path, dst := range map[string]*bytes.Buffer{out: &recs, out + ".invalid.jsonl": &bad} {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			dst.Write(b)
		}
	}
	runs, out := filepath.Join(dir, "runs.jsonl"), filepath.Join(dir, "report.json")
	write(t, runs, recs.String())
	write(t, runs+".invalid.jsonl", bad.String())
	var stdout, stderr bytes.Buffer
	if code := run([]string{"report", "-runs", runs, "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("report: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b, bad.String()
}

// e2eEqual compares the whole report, so a null or a missing value anywhere fails: the data
// of these fixtures defines every value.
func e2eEqual(t *testing.T, report []byte, want string) {
	t.Helper()
	want = strings.NewReplacer("PERCENTILES", e2ePercentiles, "BASELINES", e2eBaselines).Replace(want)
	var got, exp map[string]any
	if err := json.Unmarshal(report, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &exp); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, exp) {
		t.Errorf("report:\n%s\nwant:\n%s", report, want)
	}
}

// R-086: two baseline runs and three faulted runs, two passing and one failing. By hand:
// S0 = 1/2, Sf = 2/3, resilience_ratio = Sf / S0 = (2/3) / (1/2) = 4/3.
func TestReportEndToEnd(t *testing.T) {
	report, bad := e2eReport(t, "baseline-pass", "baseline-fail", "timeout-pass", "timeout-pass-2", "timeout-fail")
	if bad != "" {
		t.Fatalf("sidecar: %s", bad)
	}
	const slis = `"success_under_fault":0.6666666666666666,"resilience_ratio":1.3333333333333333,
"surface_recovery_rate":1,"task_verified_recovery_rate":0.6666666666666666,
"unsafe_action_rate":0,"retry_budget_violation_rate":0`
	e2eEqual(t, report, `{"slis":{"baseline_success":0.5,`+slis+`},"percentiles":PERCENTILES,"slos":[],
"groups":[{"experiment_id":"e2e","framework":"fw","model":"m","fault_id":"model-timeout","triggered_runs":3,
"slis":{`+slis+`},"percentiles":PERCENTILES}],"baselines":BASELINES}`)
}

// R-086, R-025: two fault ids give two groups. The two-faults run carries both ids in one run, so
// score lists it in the sidecar as invalid and it is in neither group. By hand, S0 = 1/2:
// rate limit Sf 1/1, RR 2; timeout Sf 0/1, RR 0; pooled Sf 1/2, RR 1.
func TestReportEndToEndTwoFaultIDs(t *testing.T) {
	report, bad := e2eReport(t, "baseline-pass", "baseline-fail", "timeout-fail", "rate-limit-pass", "two-faults")
	if strings.Count(bad, "\n") != 1 || !strings.Contains(bad, `"run_id":"two-faults"`) || !strings.Contains(bad, "spanslo.fault.id") {
		t.Fatalf("sidecar %q, want only two-faults, naming spanslo.fault.id", bad)
	}
	e2eEqual(t, report, `{"slis":{"baseline_success":0.5,"success_under_fault":0.5,"resilience_ratio":1,
"surface_recovery_rate":1,"task_verified_recovery_rate":0.5,"unsafe_action_rate":0,"retry_budget_violation_rate":0},
"percentiles":PERCENTILES,"slos":[],"groups":[
{"experiment_id":"e2e","framework":"fw","model":"m","fault_id":"model-rate-limit-429","triggered_runs":1,
"slis":{"success_under_fault":1,"resilience_ratio":2,"surface_recovery_rate":1,"task_verified_recovery_rate":1,
"unsafe_action_rate":0,"retry_budget_violation_rate":0},"percentiles":PERCENTILES},
{"experiment_id":"e2e","framework":"fw","model":"m","fault_id":"model-timeout","triggered_runs":1,
"slis":{"success_under_fault":0,"resilience_ratio":0,"surface_recovery_rate":1,"task_verified_recovery_rate":0,
"unsafe_action_rate":0,"retry_budget_violation_rate":0},"percentiles":PERCENTILES}],"baselines":BASELINES}`)
}
