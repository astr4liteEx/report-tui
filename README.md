# report-tui (Go rewrite)

This repository is the Go rewrite of the historical Rust `report-tui`. It is
part of the tools rebuild described in `PLAN.md` in the `refactor` worktree,
and replaces that implementation when the rebuild is accepted.

**Status: implemented.** Report discovery, `--describe`, the Findings and
Problems, Pages, Scope and Evidence views, their navigation and previews, and
the selection variables runs get are implemented. The command palette, chains
and their forms, the file and scope pickers, `config.yaml`, `chains.d`, keys
and the key guide, themes and the built-in editor are implemented; every report
change goes through report, a plugin or the editor. Run history and rerun/clear/
export, notifications, evidence images and checker plugins are implemented.
The checklist audit is complete: 282 of 290 behaviour items and 489 of 499
Rust tests are covered; the remaining write-chain end-to-end tests, accepted
differences and follow-ups are in [`docs/audit-10.6.md`](docs/audit-10.6.md).

Previews render Markdown through Glamour when the theme has colour. A
deterministic plain renderer is the fallback for `NO_COLOR`/`TERM=dumb` and for
fenced code, tables, images, raw HTML, block quotes and horizontal rules,
whose exact output is pinned. Glamour is MIT and renders locally; no preview
content leaves the process. File-picker globs use `path.Match`; a malformed
pattern is a toast and offers no files. Report reads and writes are unchanged.

## Start here

- [`docs/behaviour-checklist.md`](docs/behaviour-checklist.md) is the complete
  behaviour checklist taken from the Rust v0.2.0 README, `docs/config.md` and
  test suite. It has 290 documented behaviour items and all 499 Rust tests as
  individual checkboxes. Items checked in sections 1-18 are covered by this
  repository's tests; step 10.6 audits the unchecked ones.
- [`docs/config.md`](docs/config.md) covers chains, parameters, keys, themes,
  the file picker, history, notifications, images and checkers.
- [`docs/report-read.md`](docs/report-read.md) records the read adapter, its
  measured batch baseline and the public read surface.
- [`docs/rust-tests.tsv`](docs/rust-tests.tsv) is the machine-readable test
  manifest (`path<TAB>test_name`) used by the check.
- [`third_party/cvt/PATCHES.md`](third_party/cvt/PATCHES.md) lists the three
  local changes carried from cvt PR #5, #3 and the Rust query replies.

## Quick start

Build from a checkout and open a report:

```sh
go build -o ../bin/report-tui .
report new demo
cd demo
report-tui
```

`report-tui --help` shows the options; `--describe` is the one-line report
plugin answer; `--version` prints the one build identity (the interface version
`v0.3.0` from a checkout, or the stamped tag from a local archive). The TUI finds
`report` on `PATH`, discovers the report through `report ls --current`, and
never reads report files itself. A refresh reads the report through
`report validate --records` plus `report version`, off the update loop; see
[`docs/report-read.md`](docs/report-read.md). Press `?` in the TUI for every
key. To open a report from elsewhere, set `REPORT_REPORT_DIR` or use
`report tui` from inside it.

To build a local release archive without tagging or publishing, run
`scripts/release.sh --snapshot`; `scripts/install.sh` installs from the
checkout. Both use chainkit's shared release rule. This project is
checkout-only for now: no `go install` path or published module exists.

## Configure

`$XDG_CONFIG_HOME/report-tui/config.yaml` or `~/.config/report-tui/config.yaml`
holds your chains, keys, theme and file picker; `chains.d/*.yaml` beside it
adds chains. Every key is optional: a mistake is a toast, the setting keeps its
default and a broken chain is left out. The TUI edits only `theme:` and the
key guide's `keys:`/`key:` lines, keeps comments and makes
`config.yaml.bak` before its first write. Config edits and the history's
recent/remembered files take an advisory writer lock. See
[`docs/config.md`](docs/config.md).

History keeps each finished run's command, values, times, status and coloured
transcript (up to 10 MiB per run, 200 runs and 30 days by default) outside the
report folder. Transcripts can contain report content; set `history: off` to
keep none. Files are `0600` and folders `0700`. Chain packs under
`chains.d/` are shell lines and report plugins are executables: both are
trusted code that runs with your permissions, and no sandbox is claimed.
Install and run only code you trust. Declare a pack's `format` and `requires`
as described in [`docs/config.md`](docs/config.md).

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
docs/audit-10.6.md            the checklist audit, missing items and differences
docs/config.md                chains, parameters, keys, themes and the picker
docs/rust-tests.tsv           the Rust v0.2.0 test inventory
internal/config/              config.yaml, chains.d, chain validation and safe edits
internal/history/             per-report run history, recent commands, remembered values
internal/notify/              run-end messages, OSC/bell/notify.command
internal/images/              terminal graphics protocol choice and image output
internal/report/              report client, report discovery, the report model, checkers
internal/markdown/            report previews: Glamour, with a plain fallback
internal/run/                 PTYs, the emulator, status, keys, chains, transcripts, scratch folders
internal/atomicfile/          whole-file writes
internal/buildinfo/          interface/build version and pack version ranges
internal/lockfile/           advisory writer locks
internal/terminal/            the real terminal's input routing and output gate
internal/ui/                  views, palette, forms, pickers, theme picker, key guide, Runs
main.go                       startup, --describe and exit codes
third_party/cvt/              cvt v1.0.0 with the PR #5 tab fix and related patches
scripts/check.sh              documentation and code check
```

The repository is on branch `rebuild` and has no remote.
