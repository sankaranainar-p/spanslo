#!/bin/sh
# End to end smoke test: build the CLI, then run score, report, slo and gate on the fixtures
# and check the exit codes. Prints each command, its output and its exit code, then one ok or
# FAIL line per check. Exits 1 if any check fails.
set -u
cd "$(dirname "$0")/.." || exit 1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0

# step NAME WANT_EXIT COMMAND...: run, show the command, up to 12 lines of stdout, stderr, exit code.
step() {
  name=$1; want=$2; shift 2
  echo "\$ $*"
  "$@" > "$tmp/out.txt" 2> "$tmp/err.txt"
  got=$?
  head -12 "$tmp/out.txt" | sed 's/^/  | /'
  sed 's/^/  ! /' "$tmp/err.txt"
  if [ "$got" = "$want" ]; then echo "ok   $name (exit $got)"; else echo "FAIL $name: exit $got, want $want"; fail=1; fi
}
# qstep NAME WANT_EXIT COMMAND...: like step, but prints only the ok or FAIL line (and the output on FAIL).
qstep() {
  name=$1; want=$2; shift 2
  "$@" > "$tmp/out.txt" 2> "$tmp/err.txt"
  got=$?
  if [ "$got" = "$want" ]; then echo "ok   $name (exit $got)"; else echo "FAIL $name: exit $got, want $want"; cat "$tmp/out.txt" "$tmp/err.txt"; fail=1; fi
}
# expect NAME COMMAND...: ok when the command succeeds.
expect() {
  name=$1; shift
  if "$@" >/dev/null 2>&1; then echo "ok   $name"; else echo "FAIL $name"; fail=1; fi
}

go build -o "$tmp/spanslo" ./cmd/spanslo || exit 1
S="$tmp/spanslo"
SLO=spec/examples/slo/valid/design-example.yaml

# 1. every golden fixture, joined
: > "$tmp/all.jsonl"
: > "$tmp/all.jsonl.invalid.jsonl"
for f in testdata/traces/*.json; do
  case "$f" in *.expected.json) continue ;; esac
  qstep "score $f" 0 "$S" score -traces "$f" -catalog catalog -out "$tmp/one.jsonl"
  cat "$tmp/one.jsonl" >> "$tmp/all.jsonl"
  cat "$tmp/one.jsonl.invalid.jsonl" >> "$tmp/all.jsonl.invalid.jsonl"
done
step "report with --slo, all golden fixtures" 0 "$S" report -runs "$tmp/all.jsonl" -out "$tmp/report-all.json" -slo "$SLO"
expect "report slos not empty" grep -q '"name"' "$tmp/report-all.json"
step "slo, all golden fixtures (prints verdicts)" 0 "$S" slo -runs "$tmp/all.jsonl" -slo "$SLO"
step "gate, all golden fixtures breach" 1 "$S" gate -runs "$tmp/all.jsonl" -slo "$SLO"

# 2. one fixture passes the gate
step "score one fixture" 0 "$S" score -traces testdata/traces/tool-timeout-30s.json -catalog catalog -out "$tmp/one.jsonl"
step "gate, one fixture passes" 0 "$S" gate -runs "$tmp/one.jsonl" -slo "$SLO"

# 3. gate and sidecar rules
rm -f "$tmp/one.jsonl.invalid.jsonl"
step "gate, sidecar missing" 2 "$S" gate -runs "$tmp/one.jsonl" -slo "$SLO"
echo '{"run_id":"x","reason":"y"}' > "$tmp/one.jsonl.invalid.jsonl"
step "gate, sidecar not empty" 2 "$S" gate -runs "$tmp/one.jsonl" -slo "$SLO"

# 4. invalid run goes to the sidecar and score still exits 0
step "score, run with two fault ids is invalid" 0 "$S" score -traces testdata/report/two-faults.json -catalog catalog -out "$tmp/bad.jsonl"
echo "sidecar content:"; cat "$tmp/bad.jsonl.invalid.jsonl"
expect "sidecar names the run" grep -q 'two-faults' "$tmp/bad.jsonl.invalid.jsonl"

# 5. bad input exits 2, and score removes a stale sidecar
echo '{"stale":true}' > "$tmp/stale.jsonl.invalid.jsonl"
step "score, traces file missing" 2 "$S" score -traces "$tmp/none.json" -catalog catalog -out "$tmp/stale.jsonl"
expect "stale sidecar removed" test ! -e "$tmp/stale.jsonl.invalid.jsonl"
step "score, unknown flag" 2 "$S" score -bogus
step "slo, runs file missing" 2 "$S" slo -runs "$tmp/none.jsonl" -slo "$SLO"
step "report, runs file missing" 2 "$S" report -runs "$tmp/none.jsonl" -out "$tmp/r.json"
step "gate, runs file missing" 2 "$S" gate -runs "$tmp/none.jsonl" -slo "$SLO"
echo 'not json' > "$tmp/garbage.jsonl"
: > "$tmp/garbage.jsonl.invalid.jsonl"
step "gate, runs file unparseable" 2 "$S" gate -runs "$tmp/garbage.jsonl" -slo "$SLO"

# 6. grouped report: two baselines and three faulted runs
: > "$tmp/rep.jsonl"
: > "$tmp/rep.jsonl.invalid.jsonl"
for n in baseline-pass baseline-fail timeout-pass timeout-pass-2 timeout-fail; do
  qstep "score testdata/report/$n.json" 0 "$S" score -traces "testdata/report/$n.json" -catalog catalog -out "$tmp/one.jsonl"
  cat "$tmp/one.jsonl" >> "$tmp/rep.jsonl"
  cat "$tmp/one.jsonl.invalid.jsonl" >> "$tmp/rep.jsonl.invalid.jsonl"
done
step "report, two baselines and three faulted runs" 0 "$S" report -runs "$tmp/rep.jsonl" -out "$tmp/report.json"
expect "report has groups" grep -q '"groups"' "$tmp/report.json"
expect "report has baselines" grep -q '"baselines"' "$tmp/report.json"
expect "resilience ratio is 4/3" grep -q '"resilience_ratio": 1.3333333333333333' "$tmp/report.json"
echo "report.json:"; cat "$tmp/report.json"
if [ "$fail" = 0 ]; then echo "SMOKE PASS"; else echo "SMOKE FAIL"; fi
exit "$fail"
