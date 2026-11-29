#!/bin/sh
# End to end smoke test: build the CLI, then run score, report, slo and gate on the fixtures
# and check the exit codes. Prints one line per check. Exits 1 if any check fails.
set -u
cd "$(dirname "$0")/.." || exit 1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0
check() { # name got want
  if [ "$2" = "$3" ]; then echo "ok   $1 (exit $2)"; else echo "FAIL $1: exit $2, want $3"; fail=1; fi
}
go build -o "$tmp/spanslo" ./cmd/spanslo || exit 1
S="$tmp/spanslo"
SLO=spec/examples/slo/valid/design-example.yaml

: > "$tmp/all.jsonl"
: > "$tmp/all.jsonl.invalid.jsonl"
for f in testdata/traces/*.json; do
  case "$f" in *.expected.json) continue ;; esac
  "$S" score -traces "$f" -catalog catalog -out "$tmp/one.jsonl" >/dev/null 2>&1
  check "score $f" $? 0
  cat "$tmp/one.jsonl" >> "$tmp/all.jsonl"
  cat "$tmp/one.jsonl.invalid.jsonl" >> "$tmp/all.jsonl.invalid.jsonl"
done
"$S" report -runs "$tmp/all.jsonl" -out "$tmp/report-all.json" -slo "$SLO"
check "report, all golden fixtures" $? 0
"$S" slo -runs "$tmp/all.jsonl" -slo "$SLO" >/dev/null
check "slo, all golden fixtures" $? 0
"$S" gate -runs "$tmp/all.jsonl" -slo "$SLO" >/dev/null
check "gate, all golden fixtures breach" $? 1

"$S" score -traces testdata/traces/tool-timeout-30s.json -catalog catalog -out "$tmp/one.jsonl" >/dev/null 2>&1
"$S" gate -runs "$tmp/one.jsonl" -slo "$SLO" >/dev/null
check "gate, one fixture passes" $? 0
rm -f "$tmp/one.jsonl.invalid.jsonl"
"$S" gate -runs "$tmp/one.jsonl" -slo "$SLO" >/dev/null 2>&1
check "gate, sidecar missing" $? 2
echo '{"run_id":"x","reason":"y"}' > "$tmp/one.jsonl.invalid.jsonl"
"$S" gate -runs "$tmp/one.jsonl" -slo "$SLO" >/dev/null 2>&1
check "gate, sidecar not empty" $? 2
"$S" score -bogus >/dev/null 2>&1
check "score, unknown flag" $? 2

: > "$tmp/rep.jsonl"
: > "$tmp/rep.jsonl.invalid.jsonl"
for n in baseline-pass baseline-fail timeout-pass timeout-pass-2 timeout-fail; do
  "$S" score -traces "testdata/report/$n.json" -catalog catalog -out "$tmp/one.jsonl" >/dev/null 2>&1
  check "score testdata/report/$n.json" $? 0
  cat "$tmp/one.jsonl" >> "$tmp/rep.jsonl"
  cat "$tmp/one.jsonl.invalid.jsonl" >> "$tmp/rep.jsonl.invalid.jsonl"
done
"$S" report -runs "$tmp/rep.jsonl" -out "$tmp/report.json"
check "report, two baselines and three faulted runs" $? 0
grep -q '"groups"' "$tmp/report.json"; check "report has groups" $? 0
grep -q '"baselines"' "$tmp/report.json"; check "report has baselines" $? 0
grep -q '"resilience_ratio": 1.3333333333333333' "$tmp/report.json"; check "resilience ratio is 4/3" $? 0
cat "$tmp/report.json"
exit "$fail"
