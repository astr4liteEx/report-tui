<div align="center">

# report-tui

**A terminal interface for working on one report**

[![CI](https://github.com/astr4liteEx/report-tui/actions/workflows/ci.yml/badge.svg)](https://github.com/astr4liteEx/report-tui/actions/workflows/ci.yml)
![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white)
![Linux amd64/arm64](https://img.shields.io/badge/platform-linux%20amd64%20%7C%20arm64-lightgrey)
[![License: MIT](https://img.shields.io/badge/license-MIT-yellow.svg)](LICENSE)

[Overview](#overview) • [Install](#install) • [Quick start](#quick-start) • [Commands](#commands) • [Input and output](#input-and-output) • [Extensions](#extensions) • [Settings](#settings) • [Exit codes](#exit-codes) • [Recipes](#recipes) • [Development](#development) • [License](#license)

</div>

## Overview

report-tui is a text user interface for one [report](https://github.com/astr4liteEx/report). It opens the report that report would act on and shows findings, problems, pages, scope rows and evidence in one terminal. It runs report commands, report plugins and configurable chains without leaving the screen.

report-tui does not read or write report files itself. Every read goes through report, and every change goes through a report command, an editor, or a chain, so report's checks and revision rules still apply. It is not a renderer and does not replace the command line.

- **Five views.** Findings and Problems, Pages, Scope, Evidence, and Runs, with a preview panel beside each list.
- **Command palette.** `/` or `ctrl-p` runs report built-ins, plugins and your chains from the report folder.
- **Chains.** YAML chains with parameters, forms, hotkeys, panes and optional takeover of the terminal.
- **Safe writes.** Changes use report's write commands and `--if-rev`, and deletions ask first.
- **Local and offline.** report-tui keeps history on disk and makes no network calls.

## Install

This release is `v0.3.0`. report-tui needs `report` on `PATH`. It works with report `v0.2.0` or newer that uses finding record schema 3; the suite pins report `v0.3.0`.

**From a release archive:** download `report-tui_0.3.0_linux_amd64.tar.gz` (or `report-tui_0.3.0_linux_arm64.tar.gz`) and `SHA256SUMS`, check the checksum, extract the archive and run its installer:

```sh
sha256sum --check --ignore-missing SHA256SUMS
tar xzf report-tui_0.3.0_linux_amd64.tar.gz
sh report-tui_0.3.0_linux_amd64/install.sh --bin-dir ~/.local/bin
```

**From a checkout** (Go 1.27): keep this repository beside `chainkit` and `report`; `go.mod` has local `replace` directives for both. `scripts/install.sh` builds and installs `report-tui` into `~/.local/bin`, `$PREFIX/bin`, or a folder you pass:

```sh
scripts/install.sh --bin-dir ~/.local/bin
```

`scripts/release.sh --snapshot` builds the same local Linux archives without a tag or publication.

Part of the [suite](https://github.com/astr4liteEx/suite); once the first release is published, install it with `suite install report-tui`.

> [!IMPORTANT]
> report-tui is developed and tested on Linux, and releases are Linux only.

## Quick start

Start a report and open it:

```sh
report new acme-external
cd acme-external
report scope add --host 10.0.0.5 --port 443 --protocol tcp
report finding add --title "SQL injection in login" --severity high --target S-001
report-tui
```

The TUI finds the report from the current folder or `REPORT_REPORT_DIR`. Press `?` for the keys as they are bound, `v` to run `report validate`, and `c` to run the checker plugins over the report. Use the palette to add findings, pages, scope rows and evidence, or to run any report command.

## Commands

| Command | Reads | Does |
| --- | --- | --- |
| `report-tui` | the report found from the current folder, `REPORT_REPORT_DIR` or report's own lookup | Opens the terminal interface on that report, or explains why it cannot. |
| `report-tui --check-chain-pack FILE` | a `chains.d` pack file | Checks its format and the report-tui versions it requires. Exits 1 when the pack is not usable. |
| `report-tui --describe` | nothing | Prints the report plugin description as one JSON line. |
| `report-tui --version` | the build | Prints the version. |
| `report-tui --help` | nothing | Prints the command summary and the quick start. |
| `report tui` | the same as `report-tui` | Runs the TUI through report's plugin lookup when `report-tui` is on `PATH`. |

The keys:

| Key | Action |
| --- | --- |
| `1`–`4` | Findings, Pages, Scope and Evidence views. |
| `/`, `ctrl-p` | Open the command palette. |
| `?` | Show every key, grouped by context. |
| `tab`, `shift-tab` | Move between a view's panels. |
| `enter`, `esc` | Open or expand the selected item, or go back. |
| `v` | Run `report validate`. |
| `c` | Run the checker plugins over the report and add their problems. |
| `e` | Edit the selected item in `$VISUAL`, `$EDITOR`, or `nvim`, `vim`, `vi` or `nano`. |
| `n` | Add a finding, page or scope row, depending on the view. |
| `s` | Set the selected finding's severity. |
| `d` | Remove the selected finding, page or row, after a confirmation. |
| `a`, `P` | Add evidence to the selected finding or page; prune orphaned evidence. |
| `r`, `x` | Rerun or delete a finished run. |
| `f`, `ctrl-g`, `ctrl-t` | Take over a run, give the keys back, or switch between pane and takeover. |

## Input and output

**Input.** report-tui asks `report` for the current report and its records through `report ls --current`, `report validate --records` and `report version`. It also reads `config.yaml`, `chains.d/*.yaml`, and its own run history. It never reads a finding, page, scope file or evidence file directly.

**Output.** The terminal is the output: the views, previews, palette, forms, toasts and run transcripts. A change is written by report, a plugin or the editor, never by report-tui. History keeps each run's command, values, times, status and coloured transcript per report, outside the report folder; set `history: off` to keep none.

**Records.** report-tui understands report's config, finding, page, scope and evidence records at schema version 3 and report format 2. A report whose finding schema is older is refused at startup with exit 2; a failed refresh keeps the last good data and marks that part stale instead of showing it as empty.

## Extensions

Chains are report-tui's extension point. A chain is a named list of shell steps in `config.yaml` or in `chains.d/*.yaml`; it can take parameters through a form, have a hotkey, run in a pane or take over the terminal, and use a finding, page or problem as its selection. A chain pack declares `format: 1` and `requires.report_tui`; `report-tui --check-chain-pack` tests a pack before installing it.

report plugins extend the palette too. Any plugin `report help` lists can run from the palette, and a plugin whose `--describe` role is `checker` joins the Problems view when you press `c`. [report-plugins](https://github.com/astr4liteEx/report-plugins) ships checkers and six ready-made chains: `report plugins-setup chains` installs its pack, and `report-tui --check-chain-pack` checks it.

Chains are shell lines and plugins are executables. Both run with your permissions in the report folder, and report-tui claims no sandbox. Install and run only code you trust.

## Settings

The config lives at `$XDG_CONFIG_HOME/report-tui/config.yaml`, else `~/.config/report-tui/config.yaml`. Every key is optional and a missing file means the defaults. A mistake is a toast: the setting keeps its default and a broken chain is left out. Only `true` and `false` are booleans; `yes` and `no` are words.

```yaml
theme: light
file_picker: "fzf --height 100%"
keys:
  palette: [":", ctrl-k]
history: { max_runs: 200, max_days: 30, max_transcript_mib: 10 }
notify: { desktop: true, bell: false, after_secs: 30, command: null }
images: auto
checkers: [lint, secrets]
chains:
  import-nessus:
    description: Parse a Nessus scan, match scope, add findings
    key: ctrl-n
    params:
      SCAN:   { kind: file, glob: "*.nessus", remember: true }
      STRICT: { kind: choice, options: [yes, no], default: no }
    steps:
      - report parse-nessus "$SCAN" > "$RUN_TMP/records.jsonl"
      - report scope match < "$RUN_TMP/records.jsonl" > "$RUN_TMP/scoped.jsonl"
      - report finding add < "$RUN_TMP/scoped.jsonl"
```

`chains.d/*.yaml` and `*.yml` beside the config add chains in file-name order after `config.yaml`; `config.yaml` wins a name clash. `checkers:` narrows `c` to the named checker plugins. `history:` keeps run transcripts in `$XDG_STATE_HOME/report-tui` by default; a transcript can contain report content, so set `history: off` before starting when you need none. See [`docs/config.md`](docs/config.md) for chains, chain packs, parameters, keys, themes, the file picker, history, notifications, images and checkers.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Clean exit, including exiting the TUI normally. |
| 1 | A runtime failure, or an incompatible chain pack from `--check-chain-pack`. |
| 2 | A startup or usage error: report is missing or too old, no report was found, or an argument is wrong. |

A checker or command that fails inside the TUI is a toast or a stale mark; it does not set the process exit code.

## Recipes

**Review a finding before it goes out.** Open the report, select the finding, press `v` to validate, then `c` to run the installed checkers. Problems that belong to a file open at their line when you press `e`.

**Gate an export.** With [report-plugins](https://github.com/astr4liteEx/report-plugins) installed, open the palette and run `export-report`. It runs `report check` first, so an error-level problem stops the export; `export-redacted` masks secrets and optionally client names and hosts.

**Bind a checker chain to a key.** Add the built-in name to `config.yaml`; the chain replaces the built-in but keeps its view key, and its own `key:` also works:

```yaml
chains:
  check-finding:
    key: ctrl-k
    needs: finding
    steps:
      - { run: 'report lint "$REPORT_FINDING_ID"', allow_failure: true }
      - { run: 'report spag "$REPORT_FINDING_ID"', allow_failure: true }
```

**Open another report** without changing folder:

```sh
REPORT_REPORT_DIR=~/reports/acme-external report-tui
```

## Development

```sh
scripts/check.sh
```

The check validates the documentation and test manifest, runs shellcheck, gofmt, `go build`, `go vet` and `go test -race`, then the shared chainkit conformance check and the packaging test. Tests use real PTYs and skip only programs this machine does not have; no test uses real report data.

[`docs/config.md`](docs/config.md) covers chains, parameters, keys, themes, the picker, history, notifications, images and checkers. [`docs/report-read.md`](docs/report-read.md) covers the read path and its batch baseline.

## License

[MIT](LICENSE).
