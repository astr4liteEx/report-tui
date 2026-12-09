# rpt-tui (Go rewrite)

This repository is the Go rewrite of the Rust `rpt-tui`. It is part of the
tools rebuild described in `PLAN.md` in the `refactor` worktree, and will
replace the Rust implementation in `../util/rpt-tui` when the rebuild is
accepted.

**Status: step 10.2.** Terminal hosting is implemented: real PTYs, the pane
and full-screen takeover, raw takeover with the terminal filter, transcripts,
killing runs, the Runs panel and a minimal home screen. Report views (`10.3`),
the palette and configuration (`10.4`), and history, notifications, images and
checkers (`10.5`) are not in the Go code yet. There is deliberately no startup
or `--describe` path until the views and palette exist.

## Start here

- [`docs/behaviour-checklist.md`](docs/behaviour-checklist.md) is the complete
  behaviour checklist taken from the Rust v0.2.0 README, `docs/config.md` and
  test suite. It has 290 documented behaviour items and all 499 Rust tests as
  individual checkboxes. Items checked in section 7 are covered by this
  repository's tests.
- [`docs/rust-tests.tsv`](docs/rust-tests.tsv) is the machine-readable test
  manifest (`path<TAB>test_name`) used by the check.
- [`third_party/cvt/PATCHES.md`](third_party/cvt/PATCHES.md) lists the three
  local changes carried from cvt PR #5, #3 and the Rust query replies.

## Checking

```sh
scripts/check.sh
```

The check validates the documentation and test manifest, runs shellcheck,
gofmt, `go build`, `go vet` and `go test -race`. The tests use real PTYs and
skip only programs this machine does not have, such as `nvim`; Python 3 is used
for a terminal-query probe and is skipped when absent. No test uses real report
data. Builds and tests can be run with `GOMAXPROCS=1 GOFLAGS=-p=1` to keep
parallel resource use low.

## Layout

```text
docs/behaviour-checklist.md   the rewrite's acceptance checklist
docs/rust-tests.tsv           the Rust v0.2.0 test inventory
internal/run/                 PTYs, the emulator, status, keys, transcripts, scratch folders
internal/terminal/            the real terminal's input routing and output gate
internal/ui/                  Runs, keys/takeover, transcripts, the minimal screen and Bubble Tea model
third_party/cvt/              cvt v1.0.0 with the PR #5 tab fix and related patches
scripts/check.sh              documentation and code check
```

The repository is on branch `rebuild` and has no remote.
