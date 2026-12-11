# Configuring report-tui

The config lives at `$XDG_CONFIG_HOME/report-tui/config.yaml`, else
`~/.config/report-tui/config.yaml`. Every key is optional and a missing file
means the defaults. A mistake never stops startup: it is a toast, the setting
keeps its default and a broken chain is left out until it is fixed. Only
`true` and `false` are booleans (YAML 1.2); `yes` and `no` are words, as a
choice like `[yes, no]` wants.

```yaml
theme: light
file_picker: "fzf --height 100%"
keys:
  palette: [":", ctrl-k]
history: { max_runs: 200, max_days: 30, max_transcript_mib: 10 }
notify: { desktop: true, bell: false, after_secs: 30, command: null }
images: auto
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

`history:`, `notify:`, `images:` and `checkers:` are described below.
`file_picker:` and `theme:` apply now.

## Chains

`chains:` holds commands keyed by name, in palette order. A name is lowercase
letters, digits and hyphens. It may not be a report built-in or a plugin name;
such a chain is left out with a toast once `report help` lists them.

| Key | Value |
| --- | --- |
| `steps` | **required**: shell lines run by `bash -o pipefail -c` |
| `description` | shown in the palette and help |
| `key` | a hotkey that runs it from anywhere |
| `params` | values asked for in a form first |
| `needs` | `finding`, `problem`, `page` or `any` |
| `ephemeral` | `true`: the run disappears when it ends |
| `display` | `pane` (default) or `takeover` |
| `takeover` | `emulated` (default) or `raw` |
| `notify` | `true` or `false`: override the global notification rule |

A step is a line or `{ run: <line>, allow_failure: true }`. Steps run in order
in one terminal in the report folder; with two or more, each gets a
`── step N/M: <line>` header. The chain stops at the first failure and is
marked `✘ step N: <code>`; an allowed failure prints
`── step N/M failed (<code>), continuing`. `report` in a step is the report binary that
report-tui uses. Parameters reach the steps as environment variables; `RUN_TMP` is a
scratch folder deleted when the run ends.

`chains.d/*.yaml` and `*.yml` beside the config add chains in file-name order
after `config.yaml`. `config.yaml`'s chain wins a name clash, even a broken
one, then the earlier file. Only `config.yaml` can replace `edit`; included
hotkeys that clash or do not parse are dropped with a toast.

A chain file is executable shell, and chains may run report plugins that are
executables too. Both are trusted code: every step runs with your permissions
in the report folder, and no sandbox is claimed. Install and run only code you
trust.

### Chain packs

`report-tui` owns the `chains.d` pack format. A pack may declare its format and
the report-tui versions it works with:

```yaml
format: 1
requires:
  report_tui: ">=0.3.0 <1.0.0"
chains:
  check:
    steps: [report validate]
```

A file with no `format:` is read as legacy format 1. A newer `format:`, an
unknown `requires:` member, or a `requires.report_tui` this build does not
satisfy leaves the whole file out with a toast; no chain from it loads.
`report-tui --check-chain-pack FILE` performs the same check for an installer
and exits 1 with the reason when the pack is not usable. Pack authors
(`report-plugins`, `knowledgebase`) should write both members; the installed
file remains usable when it has neither.

### Parameters

A parameter name is letters, digits and `_`, not starting with a digit. Kinds
are `text`, `file`, `scope`, `choice` and `flag`. `glob` belongs to `file`:
without `/` it matches file names at any depth, with `/` the path from the
report folder. It uses `path.Match` syntax: `*` and `?` stay inside one path
segment, `[a-z]` classes and `\` escapes work, and `**` is not recursive. A
malformed pattern is a toast and offers no files. A `choice` needs `options`
and its default must be one of them;
a `flag` is `yes` or `no` and starts at `no`. A parameter is required unless it
has a default or `optional: true`.

The form keys: `tab`/`down` and `shift-tab`/`up` move, `left`/`right` cycle a
choice, `space` toggles a flag, `ctrl-f` picks a file or scope rows, `enter`
runs and `esc` goes back. A `scope` value holds IDs separated by `, `; picked
IDs are not added twice.

### Built-in chains

`new-finding`, `set-severity`, `remove-finding`, `new-page`, `remove-page`,
`add-scope`, `remove-scope`, `add-evidence` and `prune-evidence` change the
report through report and are on the views' keys. Deletions ask first. The chains
that change a selected finding, page or scope row pass `--if-rev`, so report
refuses a write if it changed since it was read. A `config.yaml` chain of one of
these names replaces it and keeps the view key; its own `key:` also works.

## Keys

`keys:` binds an action to one key, a list, or `null` to unbind it. Notation:
single characters are case-sensitive; named keys are `enter`, `esc`, `tab`,
`shift-tab`, `space`, `backspace`, `up`, `down`, `left`, `right`, `home`,
`end`, `pgup`, `pgdn` and `f1`–`f12`; modifiers join with `-` (`ctrl-n`,
`alt-i`).

A chain hotkey works in every panel and may not take a key an action or panel
uses. Clashes and unreadable keys open the key guide at startup, one problem at
a time; rebind or unbind either side and the fix is saved to `config.yaml`.
`esc` skips a problem for the session (the action keeps its default, the chain
loses its hotkey), and `fix-keys` in the palette opens the guide again. Press
`?` for every key as currently bound, grouped by context; changes are marked
`*`.

## Themes

`theme:` is `charm` (default), `terminal` (the terminal's own colours), `light`,
or a map with `base`, `colors`, `severity` and `severity_scale`. A theme file
`themes/<name>.yaml` beside the config is selected by name and may build on
another theme. Built-in names are reserved. Tokens are `bg`, `surface`, `text`,
`muted`, `border`, `border_focus`, `border_run`, `accent`, `ok`, `warn` and
`err`. Colours are `#rrggbb`, one of the 16 names, an index `0`–`255`, or
`default`.

`theme` in the palette previews each theme live: `enter` keeps it and writes
only the `theme:` line (or its `base:` when it is a map), preserving comments;
`esc` restores the previous theme. With `NO_COLOR` set or `TERM=dumb`, every
theme draws in default colours; the selection stays reverse video and critical
and high stay bold. Runs are told the theme's text and background.

## The file picker

The default is `fzf` when it is on `PATH`, else a built-in list that filters as
you type. `file_picker:` is a command line that gets the matching files on
stdin; its first stdout line is the value when it exits 0, and a failure leaves
the field unchanged. Matching uses `path.Match` as above; a malformed `glob`
is reported once when the picker opens and no files are offered.

## History

Runs are kept between sessions, per report, outside the report folder. Each
report has the same history folder in a later session, so finished runs stay
in Runs, dimmed until selected.

```yaml
history:
  dir: ~/.local/state/report-tui
  max_runs: 200
  max_days: 30
  max_transcript_mib: 10
```

| Key | Value | Default |
| --- | --- | --- |
| `off` | `true` keeps no history for this run (or write `history: off`) | `false` |
| `dir` | where history goes; a leading `~/` is your home | `$XDG_STATE_HOME/report-tui`, else `~/.local/state/report-tui` |
| `max_runs` | runs kept per report | `200` |
| `max_days` | days a run is kept | `30` |
| `max_transcript_mib` | the last this many MiB of each run's output are kept | `10` |

Each run's command, values, times, how it ended and its coloured output are
kept. **A transcript can contain report findings, host names and tool output.**
The files are `0600` and the folders `0700`. Set `history: off` (or
`history: { off: true }`) before starting report-tui to keep no run records,
recent commands or remembered values; a change to the setting waits for the
next start, like the other history settings. `x` deletes one run and
`clear-history` empties the listed runs. With neither `HOME` nor
`XDG_STATE_HOME`, history is off and a toast says so.

History's recent-command and remembered-value files and `config.yaml` edits
use an advisory writer lock, so two report-tui processes cannot interleave a
read-modify-write. A setting changed in two sessions at once still ends with a
last-writer-wins value; the report itself is never written by these files.

`r` reruns a finished run, including one from an earlier session: a chain opens
its form with the values it used; a plugin or report command opens its argument
line with the same text. `x` deletes a finished run after a yes.
`clear-history` empties the runs this session listed after a yes, leaving live
runs and another session's new runs. `export-transcript` asks for a path, never
writes inside the report, and asks before overwriting.

## Refresh

Every refresh after a run is a full read of the report through report: config,
findings, pages, scope, evidence, validate and version. There is no
summary-only or per-panel refresh path. If one read fails, the last good data
for that part stays on screen and is marked stale; a part that never read is
marked unavailable instead of looking empty. A complete read clears the mark.

## Notifications

A run that ends while you are not looking at it gets a toast and a "new" dot.
It also asks for a desktop notification when it lasted at least `after_secs`
and the terminal did not have focus; a run you kill never does.

```yaml
notify:
  desktop: true
  bell: false
  after_secs: 30
  command: null
```

| Key | Value | Default |
| --- | --- | --- |
| `desktop` | OSC 9, or OSC 777 where that is the one that works | `true` |
| `bell` | ring the terminal bell | `false` |
| `after_secs` | only runs this long notify; `0` means every unwatched run | `30` |
| `command` | run this instead of the desktop notification | none |

A chain's `notify: true` or `notify: false` overrides `after_secs` and watching;
a killed run still never notifies. Inside tmux, passthrough must be on
(`set -g allow-passthrough on`); report-tui does not change tmux settings.

`notify.command` runs through `bash -c` in the background, never as a run. Its
output is discarded and a failure becomes a toast. It gets `RUN_NAME`,
`RUN_STATUS` (`ok` or `failed`), `RUN_EXIT` (the code, or 128 + the signal),
`RUN_DURATION` in whole seconds, and `REPORT_REPORT_DIR`. Toasts last four seconds,
ten for a failure, and at most three stack with the newest last.

## Images

Every evidence image gets a caption: type, dimensions, size and modified time.
Where a graphics protocol can be used, the image is drawn below it.

```yaml
images: auto   # auto (default), off, kitty, sixel or iterm2
```

`auto` uses kitty in kitty and Ghostty, iTerm2 in iTerm2 and WezTerm, and
otherwise shows the caption. `kitty`, `sixel` and `iterm2` name the protocol;
sixel cannot be recognised from the environment, so set it where needed.
`off` shows captions only. report-tui reads the environment and never queries the
terminal. Without a pixel size (`TIOCGWINSZ`), inside tmux or screen, inside
its own run pane, or with no room, it shows only the caption. An image is
hidden while a toast or popup is open; with sixel and iTerm2 a change asks for
a full redraw. A file that does not decode draws no image. `reload-config`
applies an `images:` change.

## Checkers

`c` in Findings or Problems runs the checker plugins over the report: plugins
whose `--describe` has `"roles": ["checker"]`, except `validate`. Each runs in
the background as `report <name>` with no selection; their `problem` records join
Problems with the rule named `<checker>/<rule>`, and a rule already named after
the checker is not doubled. A refresh after a run never runs checkers.

```yaml
checkers: [lint, secrets]   # only these; omit for every checker
```

A name that is not a checker plugin gets a toast once report lists its plugins. An
empty `checkers:` list is a config error. Checker problems stay until the next
`c`; a file changed since the check, or one that is gone, is shown as stale,
and problems from a checker that failed at the next `c` stay with a stale note.
A checker left out of `checkers:` is forgotten at the next `c`. A checker that
fails (exit 2 or more, cannot start, or still runs after five minutes) gets a
toast with the first line of its error output; non-record lines are skipped
with a toast. With no checker plugins, `c` says how a plugin becomes one.

## Editing

`e` opens the selected finding, problem (at its line), page (at its body or
scrolled heading) or scope row in `$VISUAL`, else `$EDITOR`, else the first of
`nvim`, `vim`, `vi` and `nano`. A text evidence file opens too; an image is
refused. A failed editor is a toast with its exit code. A `config.yaml` chain
named `edit` replaces the built-in for findings and problems.
