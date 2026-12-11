# The report read path

report-tui learns a report only through report commands; it never opens
`report.yaml`, findings, pages or scope files. This page records the read
adapter's cost and the Q3/A3 decision for plan 06.1.

## Baseline: seven calls

Before 06.1 one snapshot ran seven report processes: `config get --lines`,
`finding get --lines`, `page get --lines`, `scope get --lines`,
`evidence get --orphans`, `validate` and `version`. Each of the first six loads
the whole report. Measured with `BenchmarkSnapshot` in
`internal/report/bench_test.go` on the `report` fixture and a synthetic report
(2,000 findings, 20 pages, 200 scope rows, 8.0 MiB):

| Report | Seven calls | `validate --records` + version |
| --- | --- | --- |
| `report/testdata/fixture` (3 findings) | 67.0 ms/op, 566 KB/op | 22.7 ms/op, 184 KB/op |
| synthetic large report | 1,226.9 ms/op, 22.7 MB/op | 552.1 ms/op, 16.0 MB/op |

Machine: Intel Xeon E5-2690 v4, Go 1.27.5 in the rebuild container; 30
iterations for the fixture and 10 for the large report. Reproduce with:

```sh
REPORT_TUI_BENCH_REPORT=/path/to/report REPORT_TUI_BENCH_ROOT=/path/to/report \
  go test ./internal/report -run '^$' -bench . -benchtime 10x -benchmem
```

## Decision

The measured cost is material for a large report, so the read adapter uses the
existing one-read batch, `report validate --records`, plus `report version`.
That is option B in the review and adds no report command or public library.
`report validate --records` is already the documented whole-report read: it
prints the config, findings, pages, scope rows and evidence with `--lines`, and
the validation problems from the same load. If it is unavailable (the command
errors, or prints no config record), the adapter keeps the seven-call path. The
batch's records and problems are compared with the seven-call snapshot in
`TestSnapshotBatchMatchesTheSevenReads`.

The read also runs away from the Bubble Tea update loop. Starting a refresh
cancels an older one; only the newest result is applied. A failed read keeps the
last good data and marks the part stale, as step 05.3 established. This fixes
the blocking part of A+ without changing report writes, chains, checkers or the
process boundary.

## Public read surface

The public contract stays the command and record protocol. `internal/report` is
private and does not become an SDK, and this plan adds no read/write library or
daemon. A public read adapter, if any, is decided with Q4/A4 in plan 07.1 when
there is a named consumer. The batch above is internal to report-tui's process
adapter.
