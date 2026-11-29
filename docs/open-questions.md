# Open questions

## OQ-1: Duplicate JSON object keys in canonicalization
`core/canon.go` keeps the last value when a JSON object has a duplicate key. RFC 8785 says to reject such input. Accepted as a known limit for v0.2.0. Revisit after the tag.

## OQ-2: Fault event name is hardcoded
The name `spanslo.fault` is declared in `spec/semconv-mapping.yaml` (`fault_event.name`, mapping_version 9) but core still keeps a constant (`FaultEventName` in `core/turnmismatch.go`). A test (`core/faultname_test.go`) fails if they differ. Load the name from the mapping in v0.3.0.

## OQ-3: gate does not fail on undefined SLOs
`spanslo gate` exits 1 only for an SLO that is defined and not met, or a burn alert. An SLO with no data (for example `resilience_ratio` with no baseline runs) is undefined, so it passes. A runs file where every SLO is undefined exits 0. For CI this is fail open. Decide in v0.3.0 whether `gate` fails on undefined SLOs, or has a flag for it.

## OQ-4: unknown flag before `--out` leaves a stale sidecar
In `spanslo score`, a usage error that stops flag parsing before `--out` is read cannot remove the old `<out>.invalid.jsonl`. The runs file is untouched too, so `gate` still sees a consistent old pair. Fix by scanning for `--out` before parsing, in v0.3.0.

