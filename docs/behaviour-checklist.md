# report-tui behaviour checklist

This is the behaviour contract for the Go rewrite of `report-tui`. It was taken
from the Rust implementation at commit `b76a036` (Cargo version 0.2.0):
`README.md`, `docs/config.md`, and the test suite (490 integration tests in
`tests/` and 9 inline unit tests in `src/`). Every item below is deliberately
observable behaviour, not a Rust implementation detail. Use it as the
acceptance list for steps 10.2–10.6; an unchecked box means the Go version has
not yet been shown to behave the same way.

A checked box means the Go code in this repository has a test for it. Step
10.2 checked the terminal-hosting items in section 7; step 10.3 checked the
discovery, view, selection and preview items its tests cover; step 10.4 checked
palette, chains, forms and themes; step 10.5 checked history, notifications,
images and checkers. Step 10.6 audited every item and every Rust test: 282 of
the 290 behaviour items and 489 of the 499 tests are checked. The remaining
eight behaviour items and ten tests are the write chains' end-to-end report
round-trips, listed with the accepted differences and follow-ups in
[`audit-10.6.md`](audit-10.6.md). Step 05.3 added the checked read-failure,
history-off, chain-pack, writer-lock, `--help`/`requires` and full-refresh
items marked `[test: internal/...]`; they extend the Rust contract rather than
changing its 290 items.

Sources are marked:

- **[README]** — the Rust `README.md`.
- **[config]** — the Rust `docs/config.md`.
- A test path in the appendix pins the behaviour in code. The appendix lists
  all 499 tests one by one; `docs/rust-tests.tsv` is the machine-readable
  manifest used by `scripts/check.sh`.

## 1. Process contract, startup and report discovery

- [x] `report-tui --describe` exits 0 and prints exactly one line of JSON for report's plugin protocol. [README]
- [x] The description has summary `Terminal UI for a report: run report, plugins and chains`, usage `report tui`, the TUI's own version (the stamped archive version, else the documented interface version `v0.3.0`), and no `input` or `output` members. [README, test: main_test.go]
- [x] report-tui is usable both as an report plugin (`report tui`) and directly (`report-tui`). [README]
- [x] The build targets Linux amd64 and arm64 and requires report v0.2.0 or newer with record schema 3. [README]
- [x] The report is the one report itself would use: `$REPORT_REPORT_DIR` when set, otherwise the nearest folder at or above the working directory that holds `report.yaml`. [README]
- [x] The report is discovered by asking report (`report ls --current` / `--json`), not by reading report files directly. [test: tests/report_root.rs]
- [x] A stuck report is stopped at a deadline instead of hanging report-tui. [test: tests/report_root.rs]
- [x] Outside a report, report-tui exits 2 with a message beginning `report-tui: no report:` and explains `report new <dir>` and `--like <report>`. [README]
- [x] Outside a report, if reports exist under the current folder, it lists up to ten with their absolute paths and finding counts, then `… and N more (report ls lists them all)`, and tells the user to set `REPORT_REPORT_DIR`. [test: tests/startup.rs]
- [x] A listed report whose `report.yaml` does not parse is marked `report.yaml doesn't parse`. [test: tests/startup.rs]
- [x] Without report on `PATH`, it exits 2 and says `report not found on PATH`. [README]
- [x] An report older than record schema 3 is refused with both found values: `report-tui needs report v0.2.0 or newer, with record schema 3 (found <version>, schema <n>)`. [test: tests/startup.rs]
- [x] The version check does not depend on `REPORT_REPORT_DIR`: an old version is still diagnosed when report would reject that variable. [test: tests/startup.rs]
- [x] When report rejects `REPORT_REPORT_DIR`, its reason is shown after `REPORT_REPORT_DIR is set, but report says:`. [test: tests/startup.rs]
- [x] When `report ls --current` fails for another reason, its stderr is shown and the message explains that report from before `ls --current` fails this way. [test: tests/startup.rs]
- [x] If the fallback report listing also fails, startup still uses the plain no-report message. [test: tests/startup.rs]
- [x] An unknown newer record schema shows a banner naming the schema rather than crashing. [test: tests/home_screen.rs]
- [x] A broken `report.yaml` is reported as a toast, not a crash. [test: tests/home_screen.rs]
- [x] Startup never blocks on a config mistake: bad parts fall back to defaults and are reported. [README, config]
- [x] `report-tui` never writes report files itself; every report change goes through report, a plugin or the editor. [README]
- [x] `--describe` carries `requires` for the config, finding, page, scope and evidence schemas (version 3) and report format 2, so report hides the TUI on an older host. [README, test: main_test.go]
- [x] `--help` prints real usage, the report/discovery contract, quick start commands, `--check-chain-pack`, the trusted-code warning and where the config lives; `--version` prints the same version as `--describe`. [README, test: main_test.go]

## 2. Screen shell, views and navigation

- [x] The header names the four views in order: `1 Findings  2 Pages  3 Scope  4 Evidence`. [README, test: tests/views_ui.rs]
- [x] Runs is present at the bottom left in every view. [README]
- [x] Each view has a main panel and, except where empty, a right-hand preview/detail panel. [README]
- [x] `1`–`4` switch views; pressing the key of the current view focuses its main panel. [README, config]
- [x] `tab` and `shift-tab` move focus only between the current view's panels. [README, test: tests/views_ui.rs]
- [x] Each view remembers its focused panel when the user leaves and returns. [README, test: tests/views_ui.rs]
- [x] The right-hand side follows the focused/selected item. [README]
- [x] `back`/`esc` leaves an expanded item or transcript and returns to the list, staying in the current view. [README, test: tests/views_ui.rs]
- [x] Runs navigation does not switch the app back to the Findings view. [test: tests/views_ui.rs]
- [x] `enter` expands the selected item to the full right side; `enter` or `esc` leaves it. [README]
- [x] `enter` on an empty panel expands nothing. [test: tests/views_ui.rs]
- [x] The footer hints change with focus and name the keys that work there. [README, test: tests/home_screen.rs]
- [x] `?` shows every key as currently bound, grouped by context, with chain hotkeys, and marks user changes with `*`. [README, config]
- [x] `q` and `ctrl-c` quit; quitting with live runs asks first, and with nothing live does not ask. [README, test: tests/keys_ui.rs]
- [x] Quitting kills live runs, including children that ignore SIGHUP, and restores the terminal. [test: tests/binary_pty.rs]
- [x] Lists use `j`/`k` and arrows, `g`/`G` for top/bottom, and stop at the ends. [README, test: tests/home_screen.rs]
- [x] The old focus actions are no longer valid and produce a config error naming the action. [test: tests/views_ui.rs]
- [x] The interface works without colour and with narrow and wide terminals; markdown and tables wrap rather than crashing. [README, config]

## 3. Findings and Problems

- [x] Findings are listed most severe first, using the report's own configured severity order; ties keep report's order. [README, test: tests/home_screen.rs]
- [x] The header shows counts for each severity and the number of problems. [test: tests/home_screen.rs]
- [x] If `report config get` fails, findings fall back to report's default severity order and default headings, and a toast carries report's error. [test: tests/home_screen.rs]
- [x] A finding row shows its ID and title; the Problems rows show severity, rule, message and `file:line`. [README, test: tests/home_screen.rs]
- [x] `report validate` runs on `v`, in the pane; its problems are refreshed after every run as well. [README]
- [x] `report validate` exiting 1 with problem records is a normal result, not a failed run; other exit codes are errors. [test: tests/report_client.rs]
- [x] A finding written in report's old format is left out of Findings and appears as a problem at its line, carrying report's own reason. [test: tests/home_screen.rs]
- [x] A failed read never turns the panel into a clean-looking empty report: the last good data stays and the part is marked stale in the header, or a first failed read is marked unavailable, then the mark clears on a complete read. [test: internal/ui/step053_test.go, test: tests/report_client.rs]
- [x] Problem records from a checker are joined with `report validate`'s problems once, without duplicate identical problems. [test: tests/report_client.rs]
- [x] Finding and page previews render Markdown: emphasis, lists, links, tables and fenced code. [README]
- [x] A coloured theme renders the supported Markdown through Glamour; a no-colour theme and code, table, image, HTML, quote and rule documents use the plain fallback, whose text matches for supported Markdown. [test: internal/markdown/glamour_test.go]
- [x] Image links in previews show as a caption and file path instead of raw Markdown. [test: tests/markdown_preview.rs]
- [x] Code blocks in a known language are syntax-highlighted in the theme's colours; unknown languages stay in the code colour. [README, test: tests/markdown_preview.rs]
- [x] Without colour, code is plain but comments keep their italics, fences stay, and surrounding text is unchanged. [test: tests/markdown_preview.rs]
- [x] Preview section headings use the report's configured section names. [test: tests/home_screen.rs]
- [x] Sections appear in report's configured order first (fixed and required custom sections), then remaining sections alphabetically. [test: tests/home_screen.rs]
- [x] `e` opens the selected finding in the editor; on Problems it opens the problem's file at its line, including a plugin-settings problem at its `x-<plugin>` section. [README]
- [x] `REPORT_FINDING_LINE`, and the line `e` uses, is 1 unless the expanded preview is scrolled, in which case it is the heading line of the section at the top. [README, test: tests/section_jump.rs]
- [x] Wrapped rows count toward the section line, and the blank row above a heading belongs to that heading's section. [test: tests/section_jump.rs]
- [x] The line follows the scroll immediately, even before the next frame is drawn. [test: tests/section_jump.rs]
- [ ] `n` adds a finding through the built-in `new-finding` chain and selects it; `s` sets its severity; `d` removes it after a yes. [README, config]
- [x] Writes to a selected finding pass `REPORT_FINDING_REV` as `--if-rev`; a changed item changes nothing, refreshes, and says `<chain>: <id> changed since it was read; refreshed, try again`. [README, config, test: tests/write_actions.rs]
- [x] A write exiting 3 is treated the same way as a changed rev. [config]
- [x] A guarded built-in's stale refusal is read from the command's typed report problem records (rule `rev`); the exit-code/transcript match remains only as the fallback for an older report, and a user chain printing `error[rev]` is not stale. [config, test: internal/ui/step053_test.go, test: internal/run/result_test.go]
- [x] `n` then `esc` leaves the selection alone even if a later run adds a finding. [test: tests/write_actions.rs]
- [x] The selection is the highlighted row of whichever of Findings and Problems was used last; choosing the other clears the first kind's variables. [README, config]

## 4. Pages view

- [x] Pages is the second view and lists the report's pages in report order, with a dim marker row showing where findings go. [README, test: tests/pages_view.rs]
- [x] The right side shows the selected page's body and renders its Markdown. [README]
- [x] `e` opens the page at its body, or at the `##` heading the expanded preview was scrolled to. [README, test: tests/pages_view.rs]
- [x] `REPORT_PAGE_LINE` is the body line (the line after frontmatter) or the scrolled heading line; `REPORT_PAGE_FILE` is absolute; `REPORT_PAGE_REV` is the page's rev. [README, config, test: tests/pages_view.rs]
- [x] Page variables reach a run only after the Pages view has been shown; a run started from Findings before that gets none. [README, test: tests/pages_view.rs]
- [x] Showing Pages does not change the Findings selection, and both can be passed to a run. [test: tests/pages_view.rs]
- [x] A chain with `needs: page` says it needs a page until one is selected. [README, test: tests/pages_view.rs]
- [ ] `n` in Pages asks for a title, runs `report page add --title …`, and selects the new page. [README, config, test: tests/pages_view.rs]
- [ ] `d` in Pages asks `remove <id> <title>? y/n` before `report page remove --yes --cleanup --if-rev <rev>`, which also removes the page from `report.yaml`'s page lists. [README, config]
- [ ] `add-evidence` on a page's file copies the chosen file in as that page's evidence. [test: tests/pages_view.rs]
- [x] Pages with no evidence are not listed in the Evidence view. [test: tests/pages_view.rs]

## 5. Scope view

- [x] Scope is the third view; it lists `scope.csv` rows with their columns, then any scope ID cited by a finding but missing from `scope.csv`. [README, test: tests/scope_view.rs]
- [x] The right side shows the selected row and the findings on it; a missing ID says which findings cite it. [README, test: tests/scope_view.rs]
- [x] `e` opens `scope.csv` at the selected row. [README]
- [x] A run gets `REPORT_SCOPE_ID` and `REPORT_SCOPE_REV` only after the Scope view has been shown, and only for a real CSV row; a missing ID sets no `REPORT_SCOPE_ID`. [README, config, test: tests/scope_view.rs]
- [x] Rows added by a run appear after it ends, and a selected missing ID stays selected if a later run adds that row. [test: tests/scope_view.rs]
- [x] A finding that targets the whole row plus a port is shown as both. [test: tests/scope_view.rs]
- [ ] `n` in Scope asks for host, port and protocol (port and protocol optional) and runs `report scope add`. [README, config]
- [ ] `d` in Scope asks first, naming the findings that cite the row, then runs `report scope remove --yes --force --if-rev <rev>`. [README, config]
- [x] Removing a missing scope ID says there is no row to remove. [test: tests/write_actions.rs]
- [x] The selected scope row's rev is passed to runs. [test: tests/write_actions.rs]
- [x] Scope target values are read as a scope ID followed by where inside it; a target report would flag is still listed. [test: tests/report_client.rs]

## 6. Evidence view

- [x] Evidence is the fourth view; it lists each finding's and page's evidence files in report order, missing files marked `✘`, then orphan files nothing references. [README, test: tests/evidence_view.rs]
- [x] A page's evidence is not an orphan. [test: tests/evidence_view.rs]
- [x] A file used by two findings is listed under each of them; the selected copy stays selected after a run. [test: tests/evidence_view.rs]
- [x] A reference outside the report is listed and marked as outside; an unreadable file says so rather than pretending it is missing. [test: tests/evidence_view.rs]
- [x] The right side shows type, size, dimensions (for images), modified time and the files/findings that reference it, plus the first lines of a text file. [README]
- [x] Images show a caption; when a graphics protocol is available the image itself is drawn under it. [README, test: tests/evidence_images.rs]
- [x] `enter` expands the selected evidence file. [test: tests/evidence_view.rs]
- [x] `e` edits a text evidence file; on an image it is refused as not a text file. [README, test: tests/evidence_view.rs]
- [x] Looking at Evidence leaves the Findings view's selection untouched. [test: tests/evidence_view.rs]
- [x] A run started in Evidence gets `REPORT_EVIDENCE_FILE` (absolute) and the file's finding as `REPORT_FINDING_*`, or its page as `REPORT_PAGE_*`, and neither for an orphan. [README, config, test: tests/evidence_view.rs]
- [ ] `a` adds a file to the selected file's finding or page; on an orphan it says a finding or page is needed and opens no form. [README, config, test: tests/pages_view.rs]
- [ ] `P` prunes orphan evidence after asking with the number of orphans, using `report evidence prune --yes`. [README, config]
- [x] report-tui decides the image protocol from the environment and never queries the terminal; `reload-config` applies an `images` change. [config]
- [x] Image protocols: `auto` uses kitty in kitty/Ghostty and iTerm2 in iTerm2/WezTerm; explicit `kitty`, `sixel` or `iterm2` is honoured; `off` shows captions only. [config]
- [x] Without a pixel size, inside tmux/screen, or inside a run pane, only the caption is shown; images are hidden while a popup/toast is open and a sixel/iTerm2 image asks for a full redraw when it changes. [config, test: tests/evidence_images.rs]
- [x] A wrapped caption pushes the image down rather than covering it, and an image ready under a popup waits for it to close. [test: tests/evidence_images.rs]
- [x] A file that does not decode as an image draws no image. [test: tests/evidence_images.rs]

## 7. Runs, terminal hosting and transcripts

- [x] Each run is a real terminal (PTY) in a pane, can go full screen, and keeps its transcript. [README]
- [x] Runs start in the report folder, with `REPORT_REPORT_DIR` and the selected finding/problem/page/scope/evidence variables and `RUN_TMP`. [README, config]
- [x] Only the selected kind's variables are set: a finding sets no problem variables and the reverse. [config]
- [x] Selection variables inherited by report-tui itself do not reach its runs; report-tui sets its own values or omits them. [test: tests/inherited_selection.rs]
- [x] Every run gets the selected finding's ID, absolute file and line, and `REPORT_FINDING_REV`; the selected problem gets file/line (no line when absent); the selected page and scope row get their IDs/files/lines/revs once shown. [README, config]
- [x] `REPORT_EVIDENCE_FILE` is absolute, unset for a reference outside the report, and a run started in Evidence gets the owning finding/page instead of the Findings/Pages selection. [README, config]
- [x] `RUN_TMP` is a scratch folder for the run and is deleted when the run ends. [README, config, test: tests/chain_run.rs]
- [x] A new run gets the keys straight away, so a plugin's menu works at once. [README]
- [x] While a run has the keys, only `leave_run` (`ctrl-g`) and `toggle_takeover` (`ctrl-t`) are caught; every other key goes to the run. [config]
- [x] `ctrl-t` switches between pane and full-screen takeover, including during raw takeover; leaving raw takeover does not wait for a reply from the terminal. [README, test: tests/binary_pty.rs]
- [x] `ctrl-t` in the Runs panel does nothing when no run holds the keys. [test: tests/runs_ui.rs]
- [x] `enter` on a live run gives it the keys; `enter` on a finished run shows its full transcript. [README]
- [x] `f` takes over the selected run; at the end of the run the app returns to the pane. [README, test: tests/runs_ui.rs]
- [x] `r` re-runs a finished run with the same values, including one from an earlier session; for a chain it opens the form filled in, for a plugin the argument line with the same text. [README, test: tests/history_ui.rs]
- [x] `r` on a live run says it is still running; `r` on a chain no longer in the config says so. [test: tests/history_ui.rs]
- [x] `x` kills a live run or deletes a finished one after asking; quitting kills live runs and marks them killed, keeping their output so far. [README, test: tests/history_ui.rs]
- [x] Runs are marked `● live`, `◆ quiet 12s` after at least 3 s of silence, `✔ 0`, `✘ 1`, `✘ step 2: 1` for the failing chain step, `killed`, or `✘ <signal>`. [README]
- [x] A run row shows the time it started; a run from another day shows its date; the pane shows how long ago it ended. [test: tests/history_ui.rs]
- [x] Live runs are listed first, then finished runs newest first; runs from earlier sessions are dimmed. [README, test: tests/history_ui.rs]
- [x] An idle screen still shows a live run going quiet. [test: tests/binary_pty.rs]
- [x] Emulated takeover follows terminal resizes; raw takeover tees the child, repaints, passes output through, suppresses alternate-screen switches and does not answer terminal queries itself. [test: tests/run_host.rs]
- [x] Raw takeover handles bytes after `ctrl-t` in the same read, nvim starts without E1568, resizes, and quits cleanly. [test: tests/binary_pty.rs]
- [x] Terminal queries from a child are answered in the pane; the child gets a colour terminal, its folder and the extra environment. [test: tests/run_host.rs]
- [x] A flood of output never starves the screen reader; huge insert-line/char counts stay fast. [test: tests/run_host.rs]
- [x] Focus reports are taken out of raw input and the last one kept; a run that asks for focus reports is known to want them. [test: tests/run_host.rs, tests/encode.rs]
- [x] Alternate-screen switches are dropped from the transcript, including switches split across reads; look-alike byte sequences pass through whole. [test: tests/encode.rs]
- [x] Bracketed paste is sent only when the child enabled it. [test: tests/encode.rs]
- [x] Keys are encoded as xterm: printable UTF-8, control/alt, editing keys, application cursor mode, modified cursor/tilde keys and function keys. [test: tests/encode.rs]
- [x] Mouse events are sent only when the child asked; SGR coordinates are one-based relative to the pane; X10 offsets by 32 and releases as button 3; press-only mode drops releases/motion; motion, wheel and modifiers work; events outside the pane are dropped. [test: tests/encode.rs]
- [x] The transcript contains every line once in order, keeps colours, and saves plain text when exported. [test: tests/run_transcript.rs]
- [x] A transcript keeps only its last bytes from a line start and keeps the colour state in force at the cut. [config, test: tests/run_transcript.rs]
- [x] Full-screen programs leave only what they print after their alternate-screen output in the transcript. [test: tests/run_transcript.rs]
- [x] The child's default foreground and background are the theme's `text` and `bg`, and it is told those values if it asks. [config, test: tests/theme_ui.rs]

## 8. Command palette

- [x] `/` or `ctrl-p` opens the palette; `esc` on the list closes it, while `esc` on an argument line goes back to the list with the query kept and a second `esc` closes the palette. [README, test: tests/palette_ui.rs]
- [x] The palette lists chains, report plugins, report built-ins, and report-tui's own actions. [README]
- [x] With an empty query it lists recently used commands first, then the groups. [README, test: tests/palette_rank.rs]
- [x] While plugins load, the plugins group shows a loading row; when loading fails a toast says why and there are no plugin rows. [test: tests/palette_ui.rs, tests/palette_rank.rs]
- [x] report rows come from `report help` with report's own summary and usage. [test: tests/palette_ui.rs]
- [x] `new`, `ls`, `help`, `completion` and forms that read records from stdin are not offered as report rows. [README, test: tests/palette_ui.rs]
- [x] A noun command (`finding`, `scope`, `page`, `evidence`, `config`) is one folded row; `enter`/`→` unfolds it, `←` folds it, and typing searches every action (`fset` finds `finding set`). [README, test: tests/palette_ui.rs]
- [x] Choosing a plugin or report action opens an argument line under its usage; the line starts empty unless the usage has a hint, and says `ctrl-f` picks a file. [README, test: tests/palette_ui.rs, tests/paste_ui.rs]
- [x] `enter` on an untouched argument line runs the command bare; a command whose usage takes no placeholder runs at once. [test: tests/palette_ui.rs]
- [x] `ctrl-f` inserts a shell-quoted file path, using fzf when installed. [README, test: tests/file_picker.rs]
- [x] Pasting works in the palette, argument lines and forms; a pasted line break becomes a space and never runs the line. [README, test: tests/paste_ui.rs]
- [x] Typing filters and ranks matches case-insensitively: name, letters in order, summary, then kind; ties go to the most recent. [test: tests/palette_rank.rs]
- [x] Typing a kind name lists that kind. [test: tests/palette_rank.rs]
- [x] A command used this session moves to the top of Recent and stays in its group when unfolded. [test: tests/palette_ui.rs, tests/palette_rank.rs]
- [x] A plugin that a built-in shadows is left out. [test: tests/report_client.rs]
- [x] `v` runs `report validate` in the pane; built-in chains run from the palette with their keys shown. [README, test: tests/palette_ui.rs]
- [x] `plugin-settings` asks which plugin, listing ones with settings first then the other installed ones, and with neither settings nor plugins says so; it opens `report.yaml` at the chosen plugin's `x-<plugin>` section through the editor, starts a missing section through `report config set`, and a changed `report.yaml` or a failure says why and opens nothing. [README, test: tests/palette_ui.rs, tests/binary_pty.rs]
- [x] After a write action the report refreshes and the palette/help reflects the change. [README, test: tests/palette_ui.rs]
- [x] When `report help` fails, a toast says why and there are no report rows or chain-name checks against report commands. [test: tests/palette_ui.rs]

## 9. Chains

- [x] `chains:` holds commands keyed by name, in palette order; names are lowercase letters, digits and hyphens. [config]
- [x] A chain name may not be an report built-in or a plugin name; a clash is left out with a toast once report lists them, and an included chain is also dropped when it matches a built-in. [config, test: tests/chain_includes.rs]
- [x] A chain's keys are `steps`, `description`, `key`, `params`, `needs`, `ephemeral`, `display`, `takeover` and `notify`; steps is required and unknown keys break only that chain. [config]
- [x] Each step is a shell string or a map `{ run: <line>, allow_failure: true }`. [config, test: tests/config_rules.rs]
- [x] Steps are shell lines run by `bash -o pipefail -c` in the report folder, in order, in one terminal; a single step has no header, multiple steps get `── step N/M: <line>`. [config, test: tests/chain_run.rs]
- [x] The chain stops at the first failing step and is marked `✘ step N: <code>`; `allow_failure: true` prints `── step N/M failed (<code>), continuing` and continues. [config, test: tests/chain_run.rs]
- [x] `report` in a step is the report report-tui itself uses. [config]
- [x] Parameters reach the steps as environment variables; `RUN_TMP` is a fresh scratch folder deleted at the end; step lines are shown and run exactly as written. [config, test: tests/chain_run.rs]
- [x] `needs: finding`, `problem`, `page` or `any` blocks the chain with a message when that selection is absent; its palette row is greyed out and its hotkey says why. [config, test: tests/keys_ui.rs]
- [x] `ephemeral: true` hides the run when it ends, keeps no history, and returns focus to where it was. [config, test: tests/chains_ui.rs, tests/keys_ui.rs]
- [x] `display: pane|takeover` chooses where a run opens (default `pane`); `takeover: emulated|raw` chooses how (default `emulated`). [config]
- [x] A chain's `notify: true|false` overrides the global notification rule. [config]
- [x] A chain with parameters opens a form first; one with none runs at once. [config, test: tests/chains_ui.rs]
- [x] A failing one-step chain is marked with its code alone. [test: tests/chains_ui.rs]
- [x] Chains from `chains.d/*.yaml` beside `config.yaml` load in file-name order after `config.yaml`; `.yml` also counts. [config, test: tests/chain_includes.rs]
- [x] A chain pack may declare `format: 1` and `requires: { report_tui: <range> }`; a newer format, unknown requirement member or unsatisfied range leaves the whole file out with a toast, a file without `format:` reads as legacy format 1, and `--check-chain-pack FILE` reports the same result. [config, test: internal/config/config_test.go, test: main_test.go]
- [x] An included file may contain only `chains:`, `format:` and `requires:`; any other key is an error for that file. [config, test: tests/chain_includes.rs]
- [x] Name clashes prefer `config.yaml`, even a broken chain there, then the earlier file, and a toast names both. [config, test: tests/chain_includes.rs]
- [x] An included chain's clashing, invalid or non-parseable hotkey is dropped with a toast and no key-guide fix. [config, test: tests/chain_includes.rs]
- [x] `reload-config` and a run that changes a `chains.d` file re-read the includes. [config, test: tests/chain_includes.rs]
- [x] Only `config.yaml` can replace the built-in `edit`. [config, test: tests/chain_includes.rs]
- [x] report-tui has ten built-in chains: `edit` and nine write chains (`new-finding`, `set-severity`, `remove-finding`, `new-page`, `remove-page`, `add-scope`, `remove-scope`, `add-evidence`, `prune-evidence`). [config]
- [x] Built-in write chain details and prompts match the table in `docs/config.md`; each is in the palette with its key. [config]
- [x] A user chain with a built-in's name replaces it, keeps its view key, and its own `key:` also works; a replacing chain may take the built-in's view key. [config, test: tests/write_actions.rs]
- [x] The built-in `edit` and replaceable-chain behaviour on `e` match the config documentation. [config]
- [x] A chain hotkey works in every view; clashes with panel actions open the key guide, and only `config.yaml` can resolve built-in replacement. [config]
- [x] The example chains from the docs (`import-nessus`, `pdf-draft`, `preview`) run with their parameters as documented. [test: tests/example_chains.rs]

## 10. Parameters, forms and pickers

- [x] Parameter names are letters, digits and `_`, not starting with a digit, and become environment variables of the same name. [config]
- [x] Kinds are `text`, `file`, `scope`, `choice` and `flag`; unknown kinds break that chain. [config]
- [x] `glob` belongs to `file`; without `/` it matches file names at any depth, with `/` it is the path from the report folder. It uses `path.Match`: `*` and `?` stay in one segment, `[a-z]` classes and `\` escapes work, `**` is not recursive, and a malformed pattern is a toast with no files. [config, test: internal/ui/step054_test.go]
- [x] `choice` has `options` and its default must be one of them; a `flag` default is `true`/`false` or `yes`/`no`. [config, test: tests/config_rules.rs]
- [x] A parameter is required unless it has a default or `optional: true`; an empty required field is marked and nothing runs. [config, test: tests/chains_ui.rs]
- [x] `remember: true` starts from the last value used in this report, including in a later session. [config, test: tests/history_ui.rs]
- [x] A `scope` parameter holds scope IDs separated by `, `; typing works, and `ctrl-f` picks rows (fzf allows several with tab, the built-in list one at a time); an ID is not added twice. [config, test: tests/scope_picker.rs]
- [x] The form keys are `tab`/`down` and `shift-tab`/`up` to move, `left`/`right` to cycle a choice, `space` to toggle a flag, `ctrl-f` to pick, `enter` to run, `esc` to go back to the palette or the view that opened it. [config]
- [x] `shift-tab`/`up` move back and `left` cycles a choice backwards. [test: tests/chains_ui.rs]
- [x] A paste goes into the form's current field and does not run it. [test: tests/paste_ui.rs]
- [x] The file picker offers matching files and symlinks; with no glob it offers every file but never files under `.git`. [test: tests/file_picker.rs]
- [x] The default picker is fzf when on `PATH`, otherwise a built-in filtered list; the built-in list filters as you type, accepts a typed path that matches nothing, and `esc` leaves the field unchanged. [config, test: tests/file_picker.rs]
- [x] A custom `file_picker:` command gets the matching files on stdin; exit 0's first stdout line is the value, and a failure leaves the field unchanged. [config, test: tests/file_picker.rs]
- [x] `ctrl-f` in an argument line inserts the path shell-quoted and says so; a long argument line shows its end where you type. [test: tests/file_picker.rs, tests/paste_ui.rs]
- [x] fzf picks a file in a pane when fzf is on `PATH`. [test: tests/file_picker.rs]
- [x] The built-in scope list never accepts typed text that matches no row; fzf can pick several rows at once. [test: tests/scope_picker.rs]
- [x] `new-finding` targets are scope IDs and `ctrl-f` lists scope rows. [test: tests/scope_picker.rs]

## 11. Configuration and reloading

- [x] The config lives at `$XDG_CONFIG_HOME/report-tui/config.yaml`, else `~/.config/report-tui/config.yaml`; a missing file means defaults. [config]
- [x] Every key is optional and a mistake never stops startup: it shows a toast, uses the default for that setting, and leaves a broken chain out of the palette until fixed. [config]
- [x] There is one error per unparseable file; unknown top-level keys are errors but the rest loads; unknown chain keys break only that chain; a config that is not a map is one error. [test: tests/config_rules.rs]
- [x] YAML 1.2 booleans apply: only `true`/`false` are booleans; `yes`/`no` are words. [config, test: tests/config_rules.rs]
- [x] `file_picker` must be a command line; `display`, `takeover`, `needs`, `images` and history/notify limits take only their documented values. [test: tests/config_rules.rs]
- [x] Config is read again when a run ends and `config.yaml`, `chains.d` or a theme file changed, or when `reload-config` is chosen; files are never watched. [config]
- [x] A reload brings in the theme, chains, keys, `file_picker`, `notify`, `images`, `checkers` and report plugins; live runs are left alone; `history:` changes wait for the next start with a toast. [config]
- [x] report-tui itself edits `config.yaml` only in the theme picker and key guide; each edit touches only the needed line and keeps comments, and the first edit copies the file to `config.yaml.bak`. [config]
- [x] If the file cannot be edited safely, it is left alone; the change lasts for the session and a toast gives the line to add. [config]
- [x] The whole config examples in `README.md` and `docs/config.md` load cleanly. [test: tests/docs_examples.rs]
- [x] All settings read by other parts of the TUI load without errors with their documented defaults. [test: tests/config_rules.rs]

## 12. Keys

- [x] Key notation is shared by `keys:` and a chain's `key:`: single characters are case-sensitive; named keys are `enter`, `esc`, `tab`, `shift-tab`, `space`, `backspace`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdn`, `f1`–`f12`; modifiers join with `-`. [config]
- [x] `ctrl-` punctuation matches what crossterm reports; a key is written back in the same notation; a one-byte key is a character or a ctrl key. [test: tests/keys_notation.rs, tests/key_bindings.rs]
- [x] The default keys are exactly the table in `docs/config.md`: palette `/` `ctrl-p`; quit `q` `ctrl-c`; help `?`; focus `tab` `shift-tab`; views `1`–`4`; validate `v`; lists `j`/`k`/`down`/`up`, `g`/`G`, `enter`/`esc`, `y`/`Y`; edit `e`; findings `n`/`s`/`d`; check `c`; pages `n`/`d`; scope `n`/`d`; evidence `a`/`P`; runs `r`/`x`/`f`; run keys `ctrl-g`/`ctrl-t`. [config, test: tests/key_bindings.rs]
- [x] `keys:` rebinds an action to one key, a list, or `null` to unbind; a rebound action answers only on its new key. Keys inside the palette, forms and pickers cannot be changed. [config, test: tests/key_bindings.rs]
- [x] A chain hotkey works in every panel; it may use a run key because runs take those only while they have the keys; the first of two chains on a key keeps it, and rebinding an action frees its old key for a chain. [test: tests/key_bindings.rs]
- [x] A chain hotkey on a panel key is dropped with the chain kept; an action rebound onto a taken key keeps its default; a swap is judged as a whole; panel keys clash only within a panel they share. [test: tests/key_bindings.rs]
- [x] Actions that do not work yet still hold their keys; `toggle_takeover` must be a single byte for raw takeover. [config, test: tests/key_bindings.rs]
- [x] Bad notation keeps the default or drops the hotkey; an unknown action is a config error; `keys:` must be a map of keys or lists; every action has a name and round-trips. [config, test: tests/key_bindings.rs]
- [x] Two rebound actions on one key both keep their defaults; an action rebound onto a chain's hotkey keeps its default and the chain keeps its hotkey; a user `edit` chain may take the edit key. [test: tests/key_bindings.rs]
- [x] A key that is not one value drops the hotkey, not the chain. [test: tests/key_bindings.rs]
- [x] Key clashes and unreadable keys open a guide before anything else at startup, showing one problem at a time; the user rebinds or unbinds either side and the fix is saved to `config.yaml`. [config]
- [x] `esc` skips a problem for the session: the action keeps its default and the chain loses its hotkey; `fix-keys` in the palette reopens the guide. [config, test: tests/key_guide.rs]
- [x] The guide backs up the config on its first edit, removes a chain's key line when unbinding, refuses a new clashing key, can move the action off the key or unbind it, and handles a file it cannot safely edit with the session-only fallback. [test: tests/key_guide.rs]
- [x] `?` lists every key as currently bound, grouped by context with chain hotkeys and user changes marked `*`; the footer names the live keys. [config, test: tests/keys_ui.rs]

## 13. Themes

- [x] `theme:` is `charm` (default, for dark true-colour terminals), `terminal` (the terminal's own colours), `light` (light backgrounds), or a mapping with `base`, `colors`, `severity` and `severity_scale`; a theme file `themes/<name>.yaml` can be selected by name. A mapping's `base` defaults to `charm`. [config]
- [x] Built-in names are reserved: a theme file named like a built-in is ignored with a toast. [config, test: tests/theme_rules.rs]
- [x] A theme file may base itself on another theme file; unknown names, cycles and unreadable files fall back with an error. [config, test: tests/theme_rules.rs]
- [x] The built-in themes have the documented colours, and the terminal theme uses the terminal's own colours: severities red, orange (256-colour 208), yellow, blue and grey; critical and high are bold; the selected row is reverse video. [config, test: tests/theme_rules.rs]
- [x] Theme tokens are `bg`, `surface`, `text`, `muted`, `border`, `border_focus`, `border_run`, `accent`, `ok`, `warn`, `err`; a mapping layers its colours over its base. [config, test: tests/theme_rules.rs]
- [x] A bad colour or unknown key is an error and the base value stays; the startup toast reports it. [config, test: tests/theme_rules.rs, tests/theme_ui.rs]
- [x] Without a surface colour, the selection is drawn in reverse video. [test: tests/theme_rules.rs]
- [x] Colours are `#rrggbb`, one of the 16 names (with `bright-`, in any case), an index `0`–`255`, or `default`. [config]
- [x] Without true colour, `#rrggbb` maps to the nearest fixed 256-colour palette colour (16–255), never the terminal's own 16. [config, test: tests/theme_rules.rs]
- [x] Severity colour resolution is: the theme's own names (case-insensitive), then its globs in order, then the base theme's names/globs, then the report's severity rank via `severity_scale`; the last scale colour repeats. [config, test: tests/theme_rules.rs]
- [x] The built-in severity names are the first to fifth places on the scale, so a new `severity_scale` also recolours them. [config, test: tests/theme_rules.rs]
- [x] With `NO_COLOR` non-empty or `TERM=dumb`, every theme draws in default colours; the selection stays reverse video and critical/high stay bold. [config, test: tests/theme_rules.rs]
- [x] `theme` in the palette previews each theme live; `enter` keeps it and writes only the `theme:` line preserving comments; `esc` restores the previous theme. [config, test: tests/theme_ui.rs]
- [x] A theme map chosen in the picker keeps its overrides on each choice, and a previewed bad colour says so. [test: tests/theme_ui.rs]
- [x] A run asking for the background is told the theme's background. [test: tests/theme_ui.rs]

## 14. History

- [x] Runs are kept between sessions per report, outside the report folder, under `history.dir` (default `$XDG_STATE_HOME/report-tui`, else `~/.local/state/report-tui`); a leading `~/` means home. [config]
- [x] A saved run keeps its command, values, times, exit status and coloured output; a later session reads it back; a run that cannot be read is skipped, counted, and kept. [test: tests/history_store.rs]
- [x] Each report has its own history named after its folder; runs are listed newest first; a finished run is dimmed after a restart. [test: tests/history_store.rs, tests/history_ui.rs]
- [x] Pruning keeps the newest `max_runs` runs younger than `max_days`, at startup and after each save; the defaults are `max_runs: 200`, `max_days: 30` and `max_transcript_mib: 10`. [config, test: tests/history_store.rs]
- [x] A transcript over the cap keeps its end from a line start and keeps the colour in force where it was cut. [config, test: tests/history_store.rs]
- [x] Recent commands are newest first, once each, up to fifty; remembered values are kept per chain and parameter. [test: tests/history_store.rs]
- [x] A remembered value fills the form in a later session; recently used commands lead the palette in a later session. [test: tests/history_ui.rs]
- [x] `x` deletes a finished run after a yes; `clear-history` empties it after a yes, leaving live runs and removing only the runs it counted. [test: tests/history_ui.rs]
- [x] `export-transcript` saves the selected run's output as plain text; it asks before overwriting, refuses a path inside the report, and says so with no run selected. [test: tests/history_ui.rs]
- [x] Pruning after a save keeps the taken-over run taken over. [test: tests/history_ui.rs]
- [x] With neither `HOME` nor `XDG_STATE_HOME`, history is off and a toast says so. [config]
- [x] `history: off` (or `history: { off: true }`) opens no store, creates no state folder, and keeps no run, recent-command or remembered-value file; a change applies at the next start. [config, test: internal/config/config_test.go, test: internal/ui/step053_test.go]
- [x] History files are `0600` and folders `0700`; the docs state that transcripts can contain report content and that chain packs are trusted shell. [config, test: tests/history_store.rs]
- [x] A completed run is still listed when report-tui starts again. [test: tests/binary_pty.rs]
- [x] Config edits and history recent/remembered writes take an advisory writer lock, so two processes cannot interleave a read-modify-write; the docs state the remaining last-writer-wins setting choice. [config, test: internal/lockfile/lockfile_test.go, test: internal/ui/step053_test.go]

## 15. Notifications

- [x] A run that ends while the user is not looking gets a toast and a "new" dot counted in the Runs title. [README]
- [x] A run that lasted at least `notify.after_secs` (default 30) and ended while unwatched (not on screen or terminal not focused) sends a desktop notification; a run killed by the user never notifies. [config, test: tests/notify_rules.rs]
- [x] `notify.desktop` uses OSC 9, or OSC 777 where that is the one that works; `notify.bell` rings the bell when asked; a chain's `notify` overrides the watching and duration rule. [config, test: tests/notify_rules.rs]
- [x] Toasts last four seconds for a normal end and ten for a failure naming the step; at most three stack, newest last. [test: tests/notify_ui.rs]
- [x] An in-view run raises no toast or dot; a long unwatched run notifies the desktop and rings when asked; short runs and `desktop: false` stay quiet. [test: tests/notify_ui.rs]
- [x] Unviewed dots stay until viewed and are counted in the title. [test: tests/notify_ui.rs]
- [x] A run in view notifies only while the terminal is unfocused. [test: tests/notify_ui.rs]
- [x] During raw takeover, notifications and toast time wait for takeover to end. [test: tests/notify_ui.rs]
- [x] `notify.command` runs through `bash -c` in the background, never as a run; its output is discarded and a failure produces a toast. [config]
- [x] The command gets `RUN_NAME`, `RUN_STATUS` (`ok`/`failed`), `RUN_EXIT` (exit code or 128+signal), `RUN_DURATION` in whole seconds, and `REPORT_REPORT_DIR`. [config, test: tests/notify_rules.rs]
- [x] The message says how the run went; the command replaces the desktop notification. [config, test: tests/notify_rules.rs, tests/notify_ui.rs]
- [x] Inside tmux, notifications need `set -g allow-passthrough on`; report-tui does not change tmux settings itself. [config]

## 16. Copying and mouse

- [x] `y` copies the selected item's clean text and `Y` its reference: Findings/Pages the file then ID; Problems `path:line: level rule: message` then `path:line`; Scope the CSV line then ID (missing ID: the ID); Evidence a text file's contents else path, then absolute path; Runs plain output then label. [README, test: tests/copy_ui.rs]
- [x] Copying uses OSC 52 and supports up to 1 MiB at once; longer transcripts are saved with `export-transcript`. [README]
- [x] OSC 52 base64 padding and the clipboard escape match the standard. [test: src/ui/copy.rs]
- [x] The terminal's own mouse selection works in report-tui; the mouse goes to a run only while that run has the keys and asked for the mouse, so the terminal selects elsewhere. [README, test: tests/copy_ui.rs]
- [x] Terminal selection is whole rows, so the right preview must be expanded to copy only its text; block selection remains the user's terminal feature. [README]

## 17. Editor

- [x] `$VISUAL` wins over `$EDITOR`; both may carry arguments; without either, the first of `nvim`, `vim`, `vi`, `nano` on `PATH` is used; with none, editing is unavailable. [README, test: tests/editor.rs]
- [x] Known editors get the line before the file; unknown editors get the file. [test: tests/editor.rs]
- [x] `e` opens the selected finding, problem (at its line), page (at its body/heading), or scope.csv row. [README, test: tests/binary_pty.rs]
- [x] Editing an image evidence file is refused as not a text file. [test: tests/evidence_view.rs]
- [x] An editor that fails leaves a toast with its exit code and no run; a user `edit` chain can replace the built-in. [test: tests/binary_pty.rs, tests/keys_ui.rs]

## 18. Checkers

- [x] `c` in Findings runs checker plugins: plugins whose `--describe` has `roles: ["checker"]`, except `validate`. [README, config, test: tests/report_client.rs]
- [x] Each checker runs in the background as `report <name>` with no selection; its `problem` records join Problems named `<checker>/<rule>`, and a rule already named after the checker is not doubled. [config, test: tests/checker_problems.rs, tests/report_client.rs]
- [x] `checkers:` limits the set; a name that is not a checker gets a toast once plugins are listed; an empty list is a config error. [config, test: tests/checker_problems.rs]
- [x] Checker problems stay until the next `c`; a refresh after a run never runs checkers. [config, test: tests/checker_problems.rs]
- [x] A problem whose file changed after the check is dimmed and says why; a problem whose file is gone is stale; old problems from a checker that failed at the next `c` stay, dimmed as stale; a checker left out of `checkers:` is forgotten at the next `c`. [config, test: tests/checker_problems.rs]
- [x] A checker that fails (exit 2+, cannot start, or still runs after five minutes) gets a toast with the first line of its error output; non-record lines are skipped with a toast while the rest are kept. [config, test: tests/checker_problems.rs]
- [x] With no checker plugins, `c` says how a plugin becomes one. [test: tests/checker_problems.rs]

## 19. Report data, report interoperability and compatibility

- [x] Findings come back in report's order with unknown record members preserved; problems are a result even when validate exits 1; report exit 2 is an error carrying its message; a missing binary is a spawn error. [test: tests/report_client.rs]
- [x] `find_on_path` finds report and skips relative entries; without it, none. [test: tests/report_client.rs]
- [x] The report config gives severity levels most severe first and its rev; custom levels are followed. [test: tests/report_client.rs]
- [x] The report config gives the fixed sections with the report's headings, then required custom sections. [test: tests/report_client.rs]
- [x] `report help` supplies built-ins with summary, usage and roles; a plugin a built-in shadows is left out. [test: tests/report_client.rs]
- [x] `report ls` finds reports under a folder, including one with a broken config, and gives up on one that takes too long. [test: tests/report_client.rs]
- [x] An report before record schema 3 is too old whatever its version string says. [test: tests/report_client.rs]
- [x] Scope rows come back with their columns and lines. [test: tests/report_client.rs]
- [x] A snapshot reads the whole report including its pages through `report validate --records` in one process plus `report version`, and falls back to the seven `get`/`validate` calls when the batch is unavailable. [test: internal/report/client_test.go]
- [x] Every refresh after a run reads the whole report (config, findings, pages, scope, evidence, validate and version); there is no summary-only or per-panel refresh path, and the read runs off the Bubble Tea update loop. [test: internal/ui/step053_test.go, test: internal/report/client_test.go]
- [x] Problems a `get` reports join validate's problems once; an report exiting 3 is asked once more. [test: tests/report_client.rs]
- [x] A newer refresh cancels an older read, only the newest result is applied, and a read in flight does not block the update loop. [test: internal/ui/step053_test.go, test: internal/report/client_test.go]
- [x] A plugin's settings start as an empty section unless `report.yaml` changed since its rev. [test: tests/report_client.rs]
- [x] The PATH given to runs puts this report first. [test: tests/report_client.rs]
- [x] The version record is read for its record schema and format; a plugin description is read from `--describe`. [test: tests/report_client.rs]
- [x] The `--describe` answer is one line of JSON and has no `input`/`output` for this TUI. [test: tests/startup.rs]

## Appendix: test-suite checklist (499 tests)

The Rust test suite is archived here because the Go rewrite starts without the
Rust tests. Each entry is one test in the Rust repository at v0.2.0. Step 10.6
can tick these when the equivalent Go behaviour is covered; they are the
detailed evidence for the contract above. `docs/rust-tests.tsv` contains the
same list as `path<TAB>test_name` for `scripts/check.sh`.

### `tests/binary_pty.rs`

> report-tui itself in a PTY, hosted by our own run host: what a real terminal would see.

- [x] `tests/binary_pty.rs::a_plugin_from_the_palette_opens_in_the_pane_and_quitting_restores_the_terminal`
- [x] `tests/binary_pty.rs::e_edits_the_selected_finding_in_raw_takeover_which_tees_the_child_and_cleans_up_after_it`
- [x] `tests/binary_pty.rs::ctrl_t_leaves_raw_takeover_while_the_run_lives`
- [x] `tests/binary_pty.rs::leaving_raw_takeover_needs_no_reply_from_the_terminal`
- [x] `tests/binary_pty.rs::an_idle_screen_still_shows_a_run_going_quiet`
- [x] `tests/binary_pty.rs::quitting_kills_runs_that_ignore_sighup`
- [x] `tests/binary_pty.rs::bytes_after_ctrl_t_in_the_same_read_still_reach_the_run`
- [x] `tests/binary_pty.rs::e_on_a_problem_opens_its_file_at_its_line`
- [x] `tests/binary_pty.rs::e_in_the_scope_view_opens_scope_csv_at_the_row`
- [x] `tests/binary_pty.rs::an_editor_failing_leaves_a_toast_with_its_code_and_no_run`
- [x] `tests/binary_pty.rs::a_rebound_toggle_takeover_leaves_raw_takeover`
- [x] `tests/binary_pty.rs::a_finished_run_is_still_listed_when_rpt_tui_starts_again`
- [x] `tests/binary_pty.rs::plugin_settings_opens_rpt_yaml_at_the_chosen_plugin_s_section`
- [x] `tests/binary_pty.rs::plugin_settings_starts_a_missing_section_through_rpt_then_opens_it`
- [x] `tests/binary_pty.rs::plugin_settings_starts_no_section_when_rpt_yaml_changed_while_it_asked`
- [x] `tests/binary_pty.rs::plugin_settings_says_why_when_rpt_cant_start_the_section_and_opens_nothing`
- [x] `tests/binary_pty.rs::e_on_a_page_opens_the_editor_at_its_body`

### `tests/chain_includes.rs`

> Chains from `chains.d/*.yaml` beside `config.yaml`: read in file-name order, `config.yaml` winning a name clash, then the earlier file; an included chain's clashing hotkey dropped with a toast (the key guide only edits `config.yaml`).

- [x] `tests/chain_includes.rs::included_chains_follow_config_yamls_in_file_name_order`
- [x] `tests/chain_includes.rs::a_name_clash_keeps_config_yamls_chain_then_the_earlier_files`
- [x] `tests/chain_includes.rs::an_included_file_holds_chains_only`
- [x] `tests/chain_includes.rs::an_included_chains_clashing_hotkey_is_dropped_with_a_message_not_a_fix`
- [x] `tests/chain_includes.rs::reload_config_and_a_run_changing_chains_d_bring_in_its_chains`
- [x] `tests/chain_includes.rs::only_config_yaml_can_replace_edit`
- [x] `tests/chain_includes.rs::a_broken_chain_in_config_yaml_still_overrides_an_included_one`
- [x] `tests/chain_includes.rs::yml_files_count_too`
- [x] `tests/chain_includes.rs::an_included_chain_dropped_for_a_builtins_name_says_which_file`

### `tests/chain_run.rs`

> A chain's steps as one run in one PTY: headers, stopping on failure, parameters, `RUN_TMP`.

- [x] `tests/chain_run.rs::steps_run_in_order_in_one_run_with_a_header_before_each`
- [x] `tests/chain_run.rs::a_single_step_has_no_header`
- [x] `tests/chain_run.rs::the_chain_stops_at_the_first_failing_step_and_names_it`
- [x] `tests/chain_run.rs::an_allowed_failure_is_noted_and_the_chain_goes_on`
- [x] `tests/chain_run.rs::a_step_runs_with_pipefail`
- [x] `tests/chain_run.rs::parameters_reach_the_steps_as_environment_variables`
- [x] `tests/chain_run.rs::run_tmp_is_a_folder_for_the_run_deleted_with_its_scratch`
- [x] `tests/chain_run.rs::a_step_line_is_shown_and_run_exactly_as_written`
- [x] `tests/chain_run.rs::a_one_step_failure_is_not_named_by_step`

### `tests/chains_ui.rs`

> Chains from the config in the app: listed in the palette, the parameter form, running.

- [x] `tests/chains_ui.rs::chains_are_listed_in_the_palette_with_their_descriptions`
- [x] `tests/chains_ui.rs::a_chain_without_parameters_runs_when_chosen`
- [x] `tests/chains_ui.rs::a_failing_chain_names_its_step_in_runs`
- [x] `tests/chains_ui.rs::a_chain_with_parameters_opens_its_form`
- [x] `tests/chains_ui.rs::enter_with_a_required_field_empty_marks_it_and_runs_nothing`
- [x] `tests/chains_ui.rs::a_failing_one_step_chain_is_marked_with_its_code_alone`
- [x] `tests/chains_ui.rs::the_form_fills_text_choice_and_flag_fields_and_runs_with_them_as_variables`
- [x] `tests/chains_ui.rs::shift_tab_and_up_move_back_and_left_cycles_a_choice_backwards`
- [x] `tests/chains_ui.rs::esc_in_the_form_goes_back_to_the_palette_with_the_query_kept`
- [x] `tests/chains_ui.rs::a_chain_named_like_a_plugin_is_dropped_with_a_toast_once_plugins_are_listed`
- [x] `tests/chains_ui.rs::config_errors_show_in_the_startup_toast`
- [x] `tests/chains_ui.rs::an_ephemeral_chain_leaves_no_run_and_a_takeover_chain_opens_full_screen`
- [x] `tests/chains_ui.rs::run_tmp_is_gone_once_the_chain_ends`
- [x] `tests/chains_ui.rs::a_chain_named_like_an_rpt_command_is_left_out_with_a_toast_once_they_are_listed`

### `tests/checker_problems.rs`

> Checker plugins' problems: plugins whose `--describe` gives `roles: [checker]`, run on `c` in the Findings view, their problems joining Problems with their rule as `name/rule`.

- [x] `tests/checker_problems.rs::c_runs_the_checker_plugins_and_their_problems_join_problems`
- [x] `tests/checker_problems.rs::checkers_narrows_the_set_and_names_one_that_isnt_a_checker`
- [x] `tests/checker_problems.rs::a_failing_checker_says_why_and_keeps_its_old_problems_marked_stale`
- [x] `tests/checker_problems.rs::a_problem_goes_stale_once_its_file_changes_after_the_check`
- [x] `tests/checker_problems.rs::c_without_checkers_says_how_a_plugin_becomes_one`
- [x] `tests/checker_problems.rs::a_line_that_isnt_a_record_is_skipped_and_the_rest_kept`
- [x] `tests/checker_problems.rs::a_problem_whose_file_is_gone_is_stale`
- [x] `tests/checker_problems.rs::a_checker_left_out_of_checkers_is_forgotten_at_the_next_c`
- [x] `tests/checker_problems.rs::an_empty_checkers_list_is_a_config_error`

### `tests/config_rules.rs`

> `config.yaml`: chains with every key and rule, and the errors the startup toast lists.

- [x] `tests/config_rules.rs::the_spec_example_loads_every_chain_and_key`
- [x] `tests/config_rules.rs::no_config_text_means_no_chains_and_no_errors`
- [x] `tests/config_rules.rs::yaml_that_does_not_parse_is_one_error_and_no_chains`
- [x] `tests/config_rules.rs::an_unknown_top_level_key_is_an_error_but_the_rest_loads`
- [x] `tests/config_rules.rs::an_unknown_chain_key_breaks_only_that_chain`
- [x] `tests/config_rules.rs::a_chain_needs_steps`
- [x] `tests/config_rules.rs::a_step_is_a_string_or_a_run_with_allow_failure`
- [x] `tests/config_rules.rs::a_parameter_kind_must_be_known`
- [x] `tests/config_rules.rs::a_parameter_name_must_be_an_environment_variable_name`
- [x] `tests/config_rules.rs::an_unknown_parameter_key_breaks_the_chain`
- [x] `tests/config_rules.rs::a_choice_needs_options_and_its_default_must_be_one_of_them`
- [x] `tests/config_rules.rs::a_flag_default_is_yes_or_no`
- [x] `tests/config_rules.rs::a_parameter_is_required_unless_it_has_a_default_or_is_optional`
- [x] `tests/config_rules.rs::a_chain_name_is_lowercase_letters_digits_and_hyphens`
- [x] `tests/config_rules.rs::a_chain_named_like_one_of_rpt_s_commands_is_left_out`
- [x] `tests/config_rules.rs::without_rpt_s_commands_no_chain_name_is_checked_against_them`
- [x] `tests/config_rules.rs::display_takeover_and_needs_take_only_their_values`
- [x] `tests/config_rules.rs::the_config_lives_under_xdg_config_home_else_home`
- [x] `tests/config_rules.rs::a_missing_config_file_is_no_config`
- [x] `tests/config_rules.rs::scalars_are_read_as_written_true_is_a_step_and_yes_is_a_word`
- [x] `tests/config_rules.rs::a_true_or_false_key_takes_only_true_or_false`
- [x] `tests/config_rules.rs::file_picker_must_be_a_command_line`
- [x] `tests/config_rules.rs::a_config_that_is_not_a_map_is_one_error`
- [x] `tests/config_rules.rs::settings_read_by_other_parts_of_the_tui_load_without_errors`
- [x] `tests/config_rules.rs::history_settings_load_and_fill_in_defaults`
- [x] `tests/config_rules.rs::the_history_dir_takes_a_leading_tilde_and_defaults_to_the_state_dir`
- [x] `tests/config_rules.rs::history_limits_are_positive_whole_numbers_and_keys_are_known`
- [x] `tests/config_rules.rs::a_named_theme_is_rewritten_in_place_keeping_comments`
- [x] `tests/config_rules.rs::a_theme_map_has_only_its_base_changed`
- [x] `tests/config_rules.rs::a_config_without_a_theme_gets_one_at_the_end`
- [x] `tests/config_rules.rs::a_theme_line_that_cannot_be_edited_safely_is_left_alone`
- [x] `tests/config_rules.rs::notify_settings_load_and_fill_in_defaults`
- [x] `tests/config_rules.rs::bad_notify_settings_keep_their_defaults_and_say_why`
- [x] `tests/config_rules.rs::images_is_auto_unless_set_and_a_bad_value_is_reported`

### `tests/copy_ui.rs`

> Copying: `copy` (y) puts the selected item's text on the clipboard and `copy_ref` (Y) its ID or path, through OSC 52. The mouse is captured only while a run that asked for it has the keys, so the terminal's own selection works the rest of the time.

- [x] `tests/copy_ui.rs::y_copies_the_selected_findings_file_and_shift_y_its_id`
- [x] `tests/copy_ui.rs::y_on_a_problem_copies_where_and_what`
- [x] `tests/copy_ui.rs::y_on_a_scope_row_copies_its_csv_line`
- [x] `tests/copy_ui.rs::y_on_a_finished_run_copies_its_transcript_as_plain_text`
- [x] `tests/copy_ui.rs::the_mouse_is_captured_only_while_a_run_that_asked_for_it_has_the_keys`
- [x] `tests/copy_ui.rs::a_run_that_never_asked_for_the_mouse_leaves_it_to_the_terminal`

### `tests/docs_examples.rs`

> The config examples in README.md and docs/config.md load without errors.

- [x] `tests/docs_examples.rs::every_whole_config_example_in_the_docs_loads_cleanly`

### `tests/editor.rs`

> Which editor `edit` runs, and how it is told the file and line.

- [x] `tests/editor.rs::visual_wins_over_editor`
- [x] `tests/editor.rs::editor_is_used_without_visual_and_may_carry_arguments`
- [x] `tests/editor.rs::known_editors_get_the_line_before_the_file`
- [x] `tests/editor.rs::without_either_variable_the_first_of_nvim_vim_vi_nano_on_path_is_used`
- [x] `tests/editor.rs::no_editor_at_all_is_none`

### `tests/encode.rs`

> Byte translation: keys and mouse events to what xterm would send, and the raw-tee filter. Expected bytes are from xterm's ctlseqs reference.

- [x] `tests/encode.rs::printable_characters_are_their_utf8`
- [x] `tests/encode.rs::control_and_alt_combinations`
- [x] `tests/encode.rs::editing_keys`
- [x] `tests/encode.rs::cursor_keys_follow_application_cursor_mode`
- [x] `tests/encode.rs::modified_cursor_and_tilde_keys_carry_the_modifier_parameter`
- [x] `tests/encode.rs::function_keys`
- [x] `tests/encode.rs::nothing_is_sent_unless_the_child_asked_for_the_mouse`
- [x] `tests/encode.rs::sgr_coordinates_are_one_based_and_relative_to_the_pane`
- [x] `tests/encode.rs::x10_encoding_offsets_by_32_and_releases_as_button_3`
- [x] `tests/encode.rs::press_only_mode_drops_releases_and_motion`
- [x] `tests/encode.rs::motion_wheel_and_modifiers`
- [x] `tests/encode.rs::events_outside_the_pane_are_dropped`
- [x] `tests/encode.rs::paste_is_bracketed_only_when_the_child_enabled_it`
- [x] `tests/encode.rs::every_alternate_screen_switch_is_dropped`
- [x] `tests/encode.rs::a_switch_split_across_reads_is_still_dropped`
- [x] `tests/encode.rs::look_alikes_pass_through_whole_even_when_split`
- [x] `tests/encode.rs::focus_reports_are_taken_out_of_raw_input_and_the_last_one_kept`

### `tests/evidence_images.rs`

> Evidence images through a graphics protocol, when the app has a picker (report-tui sets one up from the terminal it runs in; tests never do unless they ask, so they get the caption).

- [x] `tests/evidence_images.rs::without_a_picker_an_image_gets_the_caption_only`
- [x] `tests/evidence_images.rs::with_kitty_the_image_is_drawn_below_the_caption_once_loaded`
- [x] `tests/evidence_images.rs::a_file_that_does_not_decode_as_an_image_draws_none`
- [x] `tests/evidence_images.rs::with_sixel_an_open_popup_hides_the_image_and_its_closing_asks_for_a_full_redraw`
- [x] `tests/evidence_images.rs::a_wrapped_caption_pushes_the_image_down_rather_than_being_covered`
- [x] `tests/evidence_images.rs::a_kitty_image_first_ready_under_a_popup_waits_for_it_to_close`
- [x] `tests/evidence_images.rs::with_sixel_a_new_version_of_the_file_asks_for_a_full_redraw`

### `tests/evidence_view.rs`

> The Evidence view (`3`): the findings' evidence files from `report evidence get --orphans`, under their finding, missing ones marked, then the orphans; the selected file's details.

- [x] `tests/evidence_view.rs::files_are_listed_under_their_finding_then_the_orphans`
- [x] `tests/evidence_view.rs::a_page_s_evidence_is_not_an_orphan`
- [x] `tests/evidence_view.rs::a_text_file_shows_its_first_lines_and_where_it_is_referenced`
- [x] `tests/evidence_view.rs::an_image_shows_a_caption_with_its_type_and_dimensions`
- [x] `tests/evidence_view.rs::a_missing_file_says_so`
- [x] `tests/evidence_view.rs::a_run_gets_the_evidence_file_and_its_finding`
- [x] `tests/evidence_view.rs::e_on_an_image_is_refused_as_not_a_text_file`
- [x] `tests/evidence_view.rs::enter_expands_the_selected_file`
- [x] `tests/evidence_view.rs::the_evidence_view`
- [x] `tests/evidence_view.rs::a_file_two_findings_use_lists_both_under_each`
- [x] `tests/evidence_view.rs::a_reference_outside_the_report_is_listed_and_says_so`
- [x] `tests/evidence_view.rs::a_file_that_cannot_be_read_says_so_not_missing`
- [x] `tests/evidence_view.rs::an_orphan_gives_a_run_no_finding`
- [x] `tests/evidence_view.rs::looking_at_the_evidence_view_leaves_the_findings_views_selection_alone`
- [x] `tests/evidence_view.rs::the_selected_copy_of_a_shared_file_stays_selected_after_a_run`

### `tests/example_chains.rs`

> The spec's §11 example chains, run against the fixture report with stand-in plugins.

- [x] `tests/example_chains.rs::import_nessus_parses_matches_scope_and_adds_a_finding`
- [x] `tests/example_chains.rs::pdf_draft_goes_on_past_validate_failing_and_renders_with_its_parameters`
- [x] `tests/example_chains.rs::preview_runs_ephemeral_and_leaves_nothing_behind`

### `tests/file_picker.rs`

> The file picker: which files it offers, the built-in list, fzf, and a `file_picker:` command.

- [x] `tests/file_picker.rs::a_glob_without_a_slash_matches_file_names_at_any_depth`
- [x] `tests/file_picker.rs::a_glob_with_a_slash_matches_the_path_from_the_report`
- [x] `tests/file_picker.rs::a_symlinked_file_is_offered`
- [x] `tests/file_picker.rs::no_glob_offers_every_file_but_never_git`
- [x] `tests/file_picker.rs::without_fzf_ctrl_f_opens_the_built_in_list_of_matching_files`
- [x] `tests/file_picker.rs::the_built_in_list_filters_as_you_type_and_enter_fills_the_field`
- [x] `tests/file_picker.rs::the_built_in_list_takes_a_typed_path_that_matches_nothing`
- [x] `tests/file_picker.rs::esc_in_the_built_in_list_leaves_the_field_as_it_was`
- [x] `tests/file_picker.rs::a_file_picker_command_gets_the_matching_files_and_its_first_line_is_the_value`
- [x] `tests/file_picker.rs::a_file_picker_that_fails_leaves_the_field_as_it_was`
- [x] `tests/file_picker.rs::ctrl_f_in_an_argument_line_inserts_the_path_shell_quoted`
- [x] `tests/file_picker.rs::fzf_picks_a_file_in_a_pane_when_it_is_on_path`

### `tests/history_store.rs`

> Run history on disk: one store per report under `history.dir`, read back by later sessions.

- [x] `tests/history_store.rs::a_saved_run_is_read_back_by_a_later_session`
- [x] `tests/history_store.rs::runs_are_listed_newest_first`
- [x] `tests/history_store.rs::each_report_has_its_own_history_named_after_its_folder`
- [x] `tests/history_store.rs::pruning_keeps_the_newest_max_runs_younger_than_max_days`
- [x] `tests/history_store.rs::a_transcript_over_the_cap_keeps_its_end_from_a_line_start`
- [x] `tests/history_store.rs::a_run_that_cannot_be_read_is_skipped_counted_and_kept`
- [x] `tests/history_store.rs::a_run_can_be_deleted`
- [x] `tests/history_store.rs::recent_commands_are_newest_first_once_each_up_to_fifty`
- [x] `tests/history_store.rs::remembered_values_are_kept_per_chain_and_parameter`
- [x] `tests/history_store.rs::a_cut_transcript_keeps_the_colour_in_force_where_it_was_cut`

### `tests/history_ui.rs`

> Run history in the app: runs survive a restart, and can be opened, re-run, deleted, cleared and exported; remembered values and recent commands carry over too.

- [x] `tests/history_ui.rs::a_finished_run_is_listed_after_a_restart_dimmed`
- [x] `tests/history_ui.rs::live_runs_come_first_then_finished_runs_newest_first`
- [x] `tests/history_ui.rs::a_finished_row_shows_its_duration_and_the_pane_how_long_ago`
- [x] `tests/history_ui.rs::a_run_from_another_day_shows_its_date`
- [x] `tests/history_ui.rs::open_expands_a_finished_runs_transcript_and_back_returns`
- [x] `tests/history_ui.rs::a_run_from_an_earlier_session_shows_its_transcript_too`
- [x] `tests/history_ui.rs::r_runs_a_chain_without_parameters_again_even_from_an_earlier_session`
- [x] `tests/history_ui.rs::r_opens_a_chains_form_filled_with_the_values_it_ran_with`
- [x] `tests/history_ui.rs::r_opens_a_plugins_argument_line_with_the_text_it_ran_with`
- [x] `tests/history_ui.rs::r_says_so_when_the_chain_is_no_longer_in_the_config`
- [x] `tests/history_ui.rs::r_on_a_live_run_says_it_is_still_running`
- [x] `tests/history_ui.rs::x_deletes_a_finished_run_after_a_yes`
- [x] `tests/history_ui.rs::clear_history_empties_it_after_a_yes_leaving_live_runs`
- [x] `tests/history_ui.rs::a_remembered_value_fills_the_form_in_a_later_session`
- [x] `tests/history_ui.rs::recently_used_commands_lead_the_palette_in_a_later_session`
- [x] `tests/history_ui.rs::a_run_killed_on_quit_is_saved_as_killed_with_its_output_so_far`
- [x] `tests/history_ui.rs::a_run_history_cannot_read_is_counted_in_a_toast_at_startup`
- [x] `tests/history_ui.rs::export_transcript_writes_the_selected_runs_text_where_you_say`
- [x] `tests/history_ui.rs::export_asks_before_writing_over_a_file`
- [x] `tests/history_ui.rs::export_refuses_a_path_inside_the_report`
- [x] `tests/history_ui.rs::export_without_a_run_says_so`
- [x] `tests/history_ui.rs::pruning_after_a_save_keeps_the_taken_over_run_taken_over`
- [x] `tests/history_ui.rs::clear_history_removes_only_the_runs_it_counted`

### `tests/home_screen.rs`

- [x] `tests/home_screen.rs::home_shows_findings_problems_runs_and_the_selected_preview`
- [x] `tests/home_screen.rs::j_moves_down_and_the_preview_follows`
- [x] `tests/home_screen.rs::g_and_shift_g_jump_to_the_ends_and_k_stops_at_the_top`
- [x] `tests/home_screen.rs::focusing_problems_shows_the_selected_problem_on_the_right`
- [x] `tests/home_screen.rs::tab_cycles_findings_problems_runs`
- [x] `tests/home_screen.rs::an_unknown_schema_version_shows_a_banner`
- [x] `tests/home_screen.rs::a_broken_rpt_yaml_is_a_toast_not_a_crash`
- [x] `tests/home_screen.rs::a_problem_row_shows_level_message_and_file_line`
- [x] `tests/home_screen.rs::the_footer_hints_follow_focus`
- [x] `tests/home_screen.rs::findings_are_listed_most_severe_first`
- [x] `tests/home_screen.rs::when_rpt_config_get_fails_findings_sort_by_the_default_levels_and_a_toast_says_why`
- [x] `tests/home_screen.rs::the_preview_titles_sections_with_the_report_s_own_headings`
- [x] `tests/home_screen.rs::the_preview_orders_sections_as_rpt_lists_them_then_the_rest_by_name`
- [x] `tests/home_screen.rs::when_rpt_config_get_fails_the_preview_uses_default_headings_and_a_toast_says_so`
- [x] `tests/home_screen.rs::a_finding_in_rpts_old_format_is_a_problem_at_its_line`

### `tests/inherited_selection.rs`

> Selection variables report-tui itself inherited (started from a run, say) never reach its runs. Alone in its binary: it sets the process environment.

- [x] `tests/inherited_selection.rs::a_selection_variable_rpt_tui_inherited_does_not_reach_a_run`

### `tests/key_bindings.rs`

> The live bindings: defaults, `keys:` rebinding, chain hotkeys, and the clashes found.

- [x] `tests/key_bindings.rs::the_defaults_bind_each_action_in_its_context`
- [x] `tests/key_bindings.rs::keys_rebinds_an_action_to_a_key_a_list_or_nothing`
- [x] `tests/key_bindings.rs::a_chain_hotkey_works_in_every_panel`
- [x] `tests/key_bindings.rs::a_chain_hotkey_on_a_panel_key_is_dropped_and_the_chain_kept`
- [x] `tests/key_bindings.rs::a_chain_may_use_a_run_key_since_runs_take_those_only_while_they_have_the_keys`
- [x] `tests/key_bindings.rs::of_two_chains_on_one_key_the_first_keeps_it`
- [x] `tests/key_bindings.rs::rebinding_an_action_frees_its_old_key_for_a_chain`
- [x] `tests/key_bindings.rs::an_action_rebound_onto_a_taken_key_keeps_its_default`
- [x] `tests/key_bindings.rs::a_swap_is_judged_as_a_whole`
- [x] `tests/key_bindings.rs::panel_keys_clash_only_within_a_panel_they_share`
- [x] `tests/key_bindings.rs::actions_that_do_not_work_yet_still_hold_their_keys`
- [x] `tests/key_bindings.rs::toggle_takeover_must_be_one_byte_for_raw_takeover`
- [x] `tests/key_bindings.rs::bad_notation_keeps_the_default_or_drops_the_hotkey`
- [x] `tests/key_bindings.rs::an_unknown_action_is_a_trouble`
- [x] `tests/key_bindings.rs::keys_must_be_a_map_of_keys_or_lists`
- [x] `tests/key_bindings.rs::every_action_has_a_name_and_round_trips`
- [x] `tests/key_bindings.rs::two_rebound_actions_on_one_key_both_keep_their_defaults`
- [x] `tests/key_bindings.rs::an_action_rebound_onto_a_chains_hotkey_keeps_its_default_and_the_chain_its_hotkey`
- [x] `tests/key_bindings.rs::a_user_edit_chain_may_take_the_edit_key`
- [x] `tests/key_bindings.rs::a_key_that_is_not_one_value_drops_the_hotkey_not_the_chain`

### `tests/key_guide.rs`

> The guide that fixes key clashes at startup, and the fixes it saves to `config.yaml`.

- [x] `tests/key_guide.rs::a_clash_opens_the_guide_at_startup`
- [x] `tests/key_guide.rs::leaving_the_chain_without_a_hotkey_removes_its_key_line_and_backs_up_the_file`
- [x] `tests/key_guide.rs::a_new_key_that_clashes_again_is_refused_and_another_taken`
- [x] `tests/key_guide.rs::moving_the_action_off_the_key_frees_it_for_the_chain`
- [x] `tests/key_guide.rs::unbinding_the_key_from_the_action_frees_it_too`
- [x] `tests/key_guide.rs::a_rebound_action_in_a_clash_can_drop_the_key_and_keep_its_default`
- [x] `tests/key_guide.rs::esc_skips_and_fix_keys_in_the_palette_reopens_the_guide`
- [x] `tests/key_guide.rs::a_file_that_cannot_be_edited_safely_is_fixed_for_the_session_with_the_line_to_add`
- [x] `tests/key_guide.rs::problems_are_taken_one_at_a_time`
- [x] `tests/key_guide.rs::toggle_takeover_takes_only_a_one_byte_key`

### `tests/keys_notation.rs`

> Key notation, shared by `keys:` and a chain's `key:`: parsing, and matching terminal keys.

- [x] `tests/keys_notation.rs::single_characters_are_case_sensitive`
- [x] `tests/keys_notation.rs::named_keys_match_their_terminal_keys`
- [x] `tests/keys_notation.rs::modifiers_are_joined_with_hyphens`
- [x] `tests/keys_notation.rs::ctrl_punctuation_matches_what_crossterm_reports_for_it`
- [x] `tests/keys_notation.rs::bad_notation_says_what_is_wrong`
- [x] `tests/keys_notation.rs::a_key_is_written_back_in_notation`
- [x] `tests/keys_notation.rs::one_byte_keys_are_characters_and_ctrl_keys`

### `tests/keys_ui.rs`

> Keys in the app: chain hotkeys, `needs:`, the selection variables, rebinding, a user `edit`.

- [x] `tests/keys_ui.rs::a_chain_hotkey_runs_the_chain`
- [x] `tests/keys_ui.rs::a_run_gets_the_selected_finding`
- [x] `tests/keys_ui.rs::a_run_gets_the_selected_problem_once_problems_was_focused_last`
- [x] `tests/keys_ui.rs::needs_greys_the_chain_out_and_its_hotkey_says_why`
- [x] `tests/keys_ui.rs::the_palette_shows_a_chains_hotkey`
- [x] `tests/keys_ui.rs::a_rebound_action_answers_on_its_new_key_only`
- [x] `tests/keys_ui.rs::a_user_edit_chain_replaces_the_built_in_on_e`
- [x] `tests/keys_ui.rs::a_hotkey_with_parameters_opens_the_form`
- [x] `tests/keys_ui.rs::open_again_leaves_the_expanded_item`
- [x] `tests/keys_ui.rs::open_again_leaves_a_finished_runs_transcript`
- [x] `tests/keys_ui.rs::open_expands_a_finding_and_back_returns_to_the_list`
- [x] `tests/keys_ui.rs::open_expands_a_problem`
- [x] `tests/keys_ui.rs::e_on_an_expanded_item_edits_it`
- [x] `tests/keys_ui.rs::back_in_runs_returns_to_the_list_focused_last`
- [x] `tests/keys_ui.rs::help_lists_the_live_bindings_by_context_with_chain_hotkeys_and_changes_marked`
- [x] `tests/keys_ui.rs::the_footer_names_the_live_keys`
- [x] `tests/keys_ui.rs::quitting_with_runs_live_asks_first`
- [x] `tests/keys_ui.rs::quitting_with_nothing_live_does_not_ask`
- [x] `tests/keys_ui.rs::a_run_is_listed_with_the_time_it_started`
- [x] `tests/keys_ui.rs::when_an_ephemeral_run_ends_focus_returns_to_where_it_was`

### `tests/markdown_preview.rs`

> The finding and page previews render their markdown, keeping the `##` headings report-tui tracks for `e`.

- [x] `tests/markdown_preview.rs::a_findings_section_shows_its_markdown_rendered`
- [x] `tests/markdown_preview.rs::an_image_link_shows_as_its_caption_and_file`
- [x] `tests/markdown_preview.rs::scrolling_an_expanded_finding_still_names_the_section_at_the_top_for_e`
- [x] `tests/markdown_preview.rs::a_code_block_in_a_known_language_is_highlighted_in_the_theme_s_colours`
- [x] `tests/markdown_preview.rs::the_fixture_s_shell_proof_of_concept_is_highlighted`
- [x] `tests/markdown_preview.rs::a_code_block_in_an_unknown_language_stays_in_the_code_colour`
- [x] `tests/markdown_preview.rs::without_colours_code_is_plain_but_a_comment_keeps_its_italics`
- [x] `tests/markdown_preview.rs::a_highlighted_block_keeps_its_fences_and_the_text_around_it`

### `tests/notify_rules.rs`

> Telling a run's end: when it notifies, what it says, the OSC bytes and the command's env.

- [x] `tests/notify_rules.rs::only_long_unwatched_runs_notify`
- [x] `tests/notify_rules.rs::a_chains_notify_overrides_the_rule`
- [x] `tests/notify_rules.rs::the_message_says_how_it_went`
- [x] `tests/notify_rules.rs::desktop_notifications_use_osc_777_where_it_is_known_and_9_elsewhere`
- [x] `tests/notify_rules.rs::the_command_is_told_about_the_run`
- [x] `tests/notify_rules.rs::the_command_runs_detached_and_a_failure_is_reported`

### `tests/notify_ui.rs`

> Telling run ends in the app: toasts, "new" dots, desktop notifications, the bell and the user's command.

- [x] `tests/notify_ui.rs::a_run_ending_unviewed_toasts_for_four_seconds`
- [x] `tests/notify_ui.rs::a_failure_toasts_for_ten_seconds_naming_the_step`
- [x] `tests/notify_ui.rs::toasts_stack_three_at_most_newest_last`
- [x] `tests/notify_ui.rs::a_run_ending_in_view_raises_no_toast_and_no_dot`
- [x] `tests/notify_ui.rs::unviewed_ends_get_new_dots_counted_in_the_title_until_viewed`
- [x] `tests/notify_ui.rs::a_long_unwatched_run_notifies_the_desktop_and_rings_when_asked`
- [x] `tests/notify_ui.rs::a_run_in_view_notifies_only_while_the_terminal_is_unfocused`
- [x] `tests/notify_ui.rs::short_runs_and_desktop_off_stay_quiet`
- [x] `tests/notify_ui.rs::a_chains_notify_overrides_the_rule`
- [x] `tests/notify_ui.rs::the_notify_command_replaces_the_desktop_notification_and_its_failure_toasts`
- [x] `tests/notify_ui.rs::during_a_raw_takeover_notifications_and_toast_time_wait_for_its_end`

### `tests/pages_view.rs`

- [x] `tests/pages_view.rs::the_pages_view_is_the_second_and_lists_pages_in_report_order_around_the_findings`
- [x] `tests/pages_view.rs::the_views_are_numbered_findings_pages_scope_evidence`
- [x] `tests/pages_view.rs::runs_get_the_selected_page_only_once_the_pages_view_has_been_shown`
- [x] `tests/pages_view.rs::a_page_s_rev_file_and_body_line_reach_runs`
- [x] `tests/pages_view.rs::a_page_s_line_is_its_body_or_the_heading_scrolled_to_in_the_expanded_preview`
- [x] `tests/pages_view.rs::a_chain_that_needs_a_page_says_so_until_one_is_selected`
- [x] `tests/pages_view.rs::the_evidence_view_groups_files_by_owner_in_report_order_pages_included`
- [ ] `tests/pages_view.rs::n_in_pages_adds_a_page_and_selects_it`
- [ ] `tests/pages_view.rs::d_in_pages_removes_the_page_after_a_yes_and_takes_it_out_of_the_order`
- [ ] `tests/pages_view.rs::add_evidence_on_a_page_s_file_copies_the_file_in_as_that_page_s_evidence`
- [x] `tests/pages_view.rs::add_evidence_on_an_orphan_needs_a_finding_or_page`

### `tests/palette_rank.rs`

> The palette's order: groups for an empty query, ranked matches for a typed one.

- [x] `tests/palette_rank.rs::an_empty_query_lists_recent_commands_then_each_group`
- [x] `tests/palette_rank.rs::while_plugins_load_their_group_shows_a_loading_row`
- [x] `tests/palette_rank.rs::a_typed_query_ranks_name_then_letters_in_order_then_summary_then_kind`
- [x] `tests/palette_rank.rs::a_query_naming_a_kind_lists_that_kind`
- [x] `tests/palette_rank.rs::matching_is_case_insensitive_and_ties_go_to_the_most_recent`
- [x] `tests/palette_rank.rs::an_rpt_command_with_several_actions_is_one_folded_row`
- [x] `tests/palette_rank.rs::an_open_fold_lists_its_actions_under_it`
- [x] `tests/palette_rank.rs::a_typed_query_lists_matching_actions_unfolded`
- [x] `tests/palette_rank.rs::a_recent_action_is_listed_under_recent_and_stays_in_its_fold`

### `tests/palette_ui.rs`

> The command palette in the app: plugins loading in the background, the argument line, launching, recents and refreshing the report after a run.

- [x] `tests/palette_ui.rs::slash_opens_the_palette_with_each_group_and_the_plugins_once_listed`
- [x] `tests/palette_ui.rs::the_plugins_group_shows_loading_until_rpt_plugins_returns`
- [x] `tests/palette_ui.rs::choosing_a_plugin_opens_an_empty_argument_line_under_its_usage`
- [x] `tests/palette_ui.rs::a_usage_not_starting_with_its_name_is_a_hint_and_the_line_starts_empty`
- [x] `tests/palette_ui.rs::enter_on_the_argument_line_runs_the_plugin_in_the_pane_through_the_shell`
- [x] `tests/palette_ui.rs::esc_on_the_argument_line_goes_back_to_the_list_with_the_query_kept_and_esc_again_closes`
- [x] `tests/palette_ui.rs::finding_set_from_the_palette_changes_the_report_and_the_findings_refresh`
- [x] `tests/palette_ui.rs::an_action_row_s_usage_shows_above_an_empty_argument_line`
- [x] `tests/palette_ui.rs::enter_on_an_untouched_argument_line_runs_the_command_bare`
- [x] `tests/palette_ui.rs::finding_add_from_flags_writes_a_blank_finding`
- [x] `tests/palette_ui.rs::a_tui_action_runs_from_the_palette`
- [x] `tests/palette_ui.rs::a_command_used_this_session_is_listed_first_under_recent`
- [x] `tests/palette_ui.rs::v_runs_validate_in_the_pane`
- [x] `tests/palette_ui.rs::report_rows_come_from_rpt_help_with_rpt_s_own_summary`
- [x] `tests/palette_ui.rs::a_noun_is_offered_as_its_actions_not_as_itself`
- [x] `tests/palette_ui.rs::new_ls_help_completion_and_stdin_only_forms_are_not_offered_as_rpt_rows`
- [x] `tests/palette_ui.rs::a_command_whose_usage_takes_no_placeholder_runs_at_once`
- [x] `tests/palette_ui.rs::when_rpt_help_fails_a_toast_says_why_and_there_are_no_rpt_rows_or_name_checks`
- [x] `tests/palette_ui.rs::rows_follow_any_usage_rpt_gives_a_built_in`
- [x] `tests/palette_ui.rs::plugin_settings_offers_the_plugins_with_settings_first_then_the_other_installed_ones`
- [x] `tests/palette_ui.rs::plugin_settings_with_no_plugins_and_no_settings_says_so`
- [x] `tests/palette_ui.rs::report_s_commands_are_folded_to_one_row_each_listing_their_actions`
- [x] `tests/palette_ui.rs::enter_unfolds_a_command_and_its_action_opens_the_argument_line`
- [x] `tests/palette_ui.rs::left_folds_the_command_again_from_any_of_its_actions`

### `tests/paste_ui.rs`

> Pasting into report-tui's own text boxes: the palette, argument lines, forms and the file list.

- [x] `tests/paste_ui.rs::a_paste_goes_into_the_argument_line_and_runs_with_it`
- [x] `tests/paste_ui.rs::a_pasted_line_break_becomes_a_space_and_never_runs_the_line`
- [x] `tests/paste_ui.rs::a_paste_filters_the_palette`
- [x] `tests/paste_ui.rs::a_paste_goes_into_the_forms_current_field`
- [x] `tests/paste_ui.rs::a_paste_filters_the_built_in_file_list`
- [x] `tests/paste_ui.rs::the_argument_line_says_ctrl_f_picks_a_file`
- [x] `tests/paste_ui.rs::a_long_argument_line_shows_its_end_where_you_type`

### `tests/reload_ui.rs`

> Reading the config again: on `reload-config`, and after a run when config.yaml or a theme file changed.

- [x] `tests/reload_ui.rs::reload_config_takes_in_new_chains_keys_and_theme`
- [x] `tests/reload_ui.rs::reload_config_toasts_the_new_configs_errors`
- [x] `tests/reload_ui.rs::history_settings_wait_for_the_next_start`
- [x] `tests/reload_ui.rs::new_key_clashes_open_the_guide`
- [x] `tests/reload_ui.rs::a_run_that_changes_a_theme_file_reloads_when_it_ends`
- [x] `tests/reload_ui.rs::reload_config_leaves_out_a_chain_named_like_an_rpt_command`

### `tests/report_root.rs`

> Finding the report: report itself answers, through `report ls --current --json`.

- [x] `tests/report_root.rs::finds_the_nearest_report_above_a_subfolder`
- [x] `tests/report_root.rs::report_report_dir_wins_over_the_current_folder`
- [x] `tests/report_root.rs::no_report_anywhere_above_is_none`
- [x] `tests/report_root.rs::report_report_dir_without_rpt_yaml_is_none`
- [x] `tests/report_root.rs::an_rpt_that_fails_otherwise_is_an_error_with_its_message`
- [x] `tests/report_root.rs::no_report_carries_rpts_reason`
- [x] `tests/report_root.rs::a_stuck_rpt_is_stopped_at_the_deadline`

### `tests/report_client.rs`

- [x] `tests/report_client.rs::version_reports_record_schema_and_format`
- [x] `tests/report_client.rs::findings_come_back_in_rpt_order_with_unknown_members_kept`
- [x] `tests/report_client.rs::problems_are_a_result_even_though_validate_exits_1`
- [x] `tests/report_client.rs::report_exiting_2_is_an_error_carrying_its_message`
- [x] `tests/report_client.rs::a_missing_rpt_binary_is_a_spawn_error`
- [x] `tests/report_client.rs::find_on_path_finds_rpt_and_skips_relative_entries`
- [x] `tests/report_client.rs::find_on_path_is_none_without_rpt`
- [x] `tests/report_client.rs::the_config_gives_the_levels_most_severe_first_and_its_rev`
- [x] `tests/report_client.rs::the_config_follows_a_report_s_custom_levels`
- [x] `tests/report_client.rs::plugins_come_from_rpt_help_with_their_describe_answers`
- [x] `tests/report_client.rs::a_plugin_a_built_in_shadows_is_left_out`
- [x] `tests/report_client.rs::the_path_runs_get_puts_this_rpt_first`
- [x] `tests/report_client.rs::the_config_gives_the_fixed_sections_with_the_report_s_headings_then_required_custom_ones`
- [x] `tests/report_client.rs::report_help_lists_rpt_s_built_ins_with_their_summary_usage_and_roles`
- [x] `tests/report_client.rs::list_reports_finds_the_reports_under_a_folder_even_one_whose_config_is_broken`
- [x] `tests/report_client.rs::list_reports_gives_up_on_an_rpt_that_takes_too_long`
- [x] `tests/report_client.rs::an_rpt_before_record_schema_3_is_too_old_whatever_its_version_says`
- [x] `tests/report_client.rs::a_target_reads_as_its_scope_id_then_where_inside_it`
- [x] `tests/report_client.rs::a_finding_with_a_target_rpt_would_flag_is_still_listed`
- [x] `tests/report_client.rs::scope_rows_come_back_with_their_columns_and_lines`
- [x] `tests/report_client.rs::a_snapshot_reads_the_whole_report_with_its_pages`
- [x] `tests/report_client.rs::problems_a_get_reports_join_validate_s_once`
- [x] `tests/report_client.rs::an_rpt_exiting_3_is_asked_once_more`
- [x] `tests/report_client.rs::checkers_are_the_built_ins_and_plugins_with_the_role_but_never_validate`
- [x] `tests/report_client.rs::a_plugin_s_settings_start_as_an_empty_section_unless_rpt_yaml_changed_since_its_rev`
- [x] `tests/report_client.rs::a_checker_s_rule_is_named_after_it_once_even_when_it_already_names_itself`

### `tests/run_host.rs`

> The run host: real children in a PTY, observed through `run::Run`'s screen and status.

- [x] `tests/run_host.rs::a_child_s_output_lands_on_the_screen_and_its_exit_code_is_kept`
- [x] `tests/run_host.rs::terminal_queries_are_answered`
- [x] `tests/run_host.rs::the_child_gets_a_colour_terminal_its_folder_and_extra_environment`
- [x] `tests/run_host.rs::an_interactive_plugin_is_driven_by_encoded_keys`
- [x] `tests/run_host.rs::kill_reaches_grandchildren_and_marks_the_run_killed`
- [x] `tests/run_host.rs::nvim_starts_without_e1568_redraws_on_resize_and_quits`
- [x] `tests/run_host.rs::a_flood_of_output_never_starves_the_reader_of_the_screen`
- [x] `tests/run_host.rs::huge_insert_line_and_insert_char_counts_stay_fast`
- [x] `tests/run_host.rs::quiet_counts_from_the_last_output`
- [x] `tests/run_host.rs::the_raw_tee_repaints_then_passes_output_through_without_alternate_screen_switches`
- [x] `tests/run_host.rs::queries_go_unanswered_while_teeing_because_the_real_terminal_answers`
- [x] `tests/run_host.rs::a_run_that_asks_for_focus_reports_is_known_to_want_them`

### `tests/run_transcript.rs`

> A run's transcript: rows evicted from scrollback, then the scrollback, then the screen, with colours, capped to its end.

- [x] `tests/run_transcript.rs::every_line_is_in_the_transcript_once_and_in_order`
- [x] `tests/run_transcript.rs::colours_are_kept_and_plain_text_drops_them`
- [x] `tests/run_transcript.rs::the_transcript_keeps_only_its_last_bytes_from_a_line_start`
- [x] `tests/run_transcript.rs::full_screen_programs_leave_only_what_they_print_after`

### `tests/runs_ui.rs`

> The UI with runs: real short-lived children drawn into ratatui's TestBackend.

- [x] `tests/runs_ui.rs::a_launched_run_is_listed_and_drawn_in_the_pane`
- [x] `tests/runs_ui.rs::a_finished_run_shows_its_exit_code`
- [x] `tests/runs_ui.rs::keys_go_to_the_run_until_ctrl_g_gives_them_back`
- [x] `tests/runs_ui.rs::enter_gives_the_keys_back_to_a_live_run`
- [x] `tests/runs_ui.rs::ctrl_t_takes_the_run_over_full_screen_and_back`
- [x] `tests/runs_ui.rs::f_takes_over_and_the_end_of_the_run_returns_to_the_pane`
- [x] `tests/runs_ui.rs::x_kills_the_selected_run`
- [x] `tests/runs_ui.rs::j_and_k_choose_which_run_the_pane_shows`
- [x] `tests/runs_ui.rs::a_quiet_live_run_is_marked_quiet`
- [x] `tests/runs_ui.rs::an_emulated_takeover_follows_a_terminal_resize`
- [x] `tests/runs_ui.rs::ctrl_t_in_the_runs_panel_does_nothing_without_a_run_holding_the_keys`

### `tests/scope_picker.rs`

> `scope` parameters: scope IDs, typed or picked from scope.csv's rows with `ctrl-f` (fzf, several at once, when it's on PATH; else the built-in list, one at a time).

- [x] `tests/scope_picker.rs::a_scope_parameter_is_a_kind_of_its_own`
- [x] `tests/scope_picker.rs::a_new_findings_targets_are_scope_ids_and_ctrl_f_lists_the_scope_rows`
- [x] `tests/scope_picker.rs::each_pick_from_the_list_adds_an_id_to_the_targets`
- [x] `tests/scope_picker.rs::the_list_never_takes_typed_text_that_matches_no_row`
- [x] `tests/scope_picker.rs::fzf_picks_several_scope_rows_at_once`

### `tests/scope_view.rs`

> The Scope view (`2`): scope.csv's rows through `report scope`, IDs findings cite but scope.csv lacks, and what the selected row is to the findings.

- [x] `tests/scope_view.rs::the_scope_panel_lists_the_rows_with_their_columns_then_the_missing_ids`
- [x] `tests/scope_view.rs::the_right_side_shows_the_selected_row_and_the_findings_on_it`
- [x] `tests/scope_view.rs::a_missing_id_says_which_findings_cite_it`
- [x] `tests/scope_view.rs::a_run_gets_the_selected_scope_row`
- [x] `tests/scope_view.rs::rows_added_by_a_run_show_after_it_ends`
- [x] `tests/scope_view.rs::enter_expands_the_selected_row`
- [x] `tests/scope_view.rs::the_scope_view`
- [x] `tests/scope_view.rs::runs_get_no_scope_row_until_the_scope_view_is_used`
- [x] `tests/scope_view.rs::a_selected_missing_id_stays_selected_after_a_run_adds_a_row`
- [x] `tests/scope_view.rs::a_finding_on_the_whole_row_and_a_port_says_both`

### `tests/section_jump.rs`

> `e` and `REPORT_FINDING_LINE` on a finding: the heading line of the section at the top of the expanded, scrolled preview; line 1 otherwise.

- [x] `tests/section_jump.rs::an_unscrolled_finding_is_line_1`
- [x] `tests/section_jump.rs::scrolled_into_the_description_it_is_the_description_heading`
- [x] `tests/section_jump.rs::scrolled_to_remediation_it_is_the_remediation_heading`
- [x] `tests/section_jump.rs::wrapped_lines_count_as_the_rows_they_take`
- [x] `tests/section_jump.rs::the_blank_row_above_a_heading_belongs_to_its_section`
- [x] `tests/section_jump.rs::the_line_follows_the_scroll_even_before_the_next_frame`

### `tests/startup.rs`

- [x] `tests/startup.rs::describe_answers_the_plugin_protocol`
- [x] `tests/startup.rs::outside_a_report_it_exits_2_with_a_message_pointing_at_rpt_new`
- [x] `tests/startup.rs::without_rpt_on_path_it_exits_2_with_a_message`
- [x] `tests/startup.rs::outside_a_report_it_lists_the_reports_under_the_folder_with_their_paths`
- [x] `tests/startup.rs::a_listed_report_whose_config_doesnt_parse_says_so`
- [x] `tests/startup.rs::the_listing_stops_at_ten_reports_and_says_how_many_more`
- [x] `tests/startup.rs::when_rpt_ls_fails_the_message_is_the_plain_one`
- [x] `tests/startup.rs::when_rpt_cannot_say_where_the_report_is_its_message_is_shown`
- [x] `tests/startup.rs::without_rpt_and_outside_a_report_it_says_rpt_is_missing`
- [x] `tests/startup.rs::an_rpt_before_record_schema_3_is_refused_with_the_version_it_found`
- [x] `tests/startup.rs::an_rpt_report_dir_rpt_rejects_shows_rpts_reason`
- [x] `tests/startup.rs::the_version_is_asked_without_rpt_report_dir`

### `tests/theme_rules.rs`

> Themes: colours, the built-ins, theme files and overrides, and severity colours.

- [x] `tests/theme_rules.rs::colours_are_hex_names_indexes_or_default`
- [x] `tests/theme_rules.rs::without_true_colour_hex_maps_to_the_nearest_of_the_cube_or_greys`
- [x] `tests/theme_rules.rs::the_built_ins_have_the_colours_the_spec_gives`
- [x] `tests/theme_rules.rs::a_mapping_layers_its_colours_over_its_base`
- [x] `tests/theme_rules.rs::a_bad_colour_or_key_is_an_error_and_the_base_value_stays`
- [x] `tests/theme_rules.rs::a_theme_file_is_named_like_a_built_in_and_may_base_on_another_file`
- [x] `tests/theme_rules.rs::unknown_names_loops_and_files_named_like_built_ins_fall_back_with_errors`
- [x] `tests/theme_rules.rs::severity_colours_go_by_exact_name_then_glob_then_rank`
- [x] `tests/theme_rules.rs::the_built_in_severity_names_are_their_place_on_the_scale`
- [x] `tests/theme_rules.rs::a_theme_answers_colour_queries_in_rgb`
- [x] `tests/theme_rules.rs::the_default_is_charm`
- [x] `tests/theme_rules.rs::the_terminal_theme_is_the_terminals_own_colours_as_rpt_uses_them`
- [x] `tests/theme_rules.rs::critical_and_high_are_bold_on_the_terminal_theme_as_in_rpt`
- [x] `tests/theme_rules.rs::without_a_surface_colour_the_selection_is_reverse_video`
- [x] `tests/theme_rules.rs::with_no_colour_every_theme_draws_plain_and_keeps_its_emphasis`
- [x] `tests/theme_rules.rs::no_color_or_a_dumb_terminal_means_no_colour_as_rpt_reads_them`

### `tests/theme_ui.rs`

> Themes in the app: the built-ins and theme files drawn, bad colours, the live picker, and the colours a run is told.

- [x] `tests/theme_ui.rs::each_built_in_theme_draws_with_its_colours`
- [x] `tests/theme_ui.rs::a_theme_file_beside_the_config_draws_too`
- [x] `tests/theme_ui.rs::a_bad_colour_is_in_the_startup_toast_and_the_base_colour_is_used`
- [x] `tests/theme_ui.rs::the_picker_previews_each_theme_and_esc_puts_it_back`
- [x] `tests/theme_ui.rs::enter_in_the_picker_keeps_the_theme_and_writes_only_its_line`
- [x] `tests/theme_ui.rs::the_picker_keeps_a_theme_maps_overrides_on_each_choice`
- [x] `tests/theme_ui.rs::a_run_asking_for_the_background_is_told_the_themes`
- [x] `tests/theme_ui.rs::a_previewed_theme_with_a_bad_colour_says_so`
- [x] `tests/theme_ui.rs::on_the_terminal_theme_the_selected_row_is_one_reverse_bar_and_critical_and_high_are_bold`

### `tests/views_ui.rs`

> Views: `1`/`2`/`3` switch between Findings, Scope and Evidence; `tab`/`shift-tab` move between the current view's panels; Runs is in every view.

- [x] `tests/views_ui.rs::the_header_names_the_views`
- [x] `tests/views_ui.rs::three_shows_the_scope_view_with_runs_and_without_findings`
- [x] `tests/views_ui.rs::four_shows_the_evidence_view_with_runs`
- [x] `tests/views_ui.rs::tab_moves_between_the_current_view_s_panels_only`
- [x] `tests/views_ui.rs::shift_tab_moves_backwards`
- [x] `tests/views_ui.rs::each_view_keeps_its_focused_panel`
- [x] `tests/views_ui.rs::the_old_focus_actions_are_unknown`
- [x] `tests/views_ui.rs::back_on_runs_in_the_scope_view_stays_in_the_scope_view`
- [x] `tests/views_ui.rs::enter_on_an_empty_evidence_panel_expands_nothing`

### `tests/write_actions.rs`

> The views' write actions: built-in chains on view keys (`n`/`s`/`d` in Findings, `n`/`d` in Scope, `a`/`P` in Evidence) that run report's write commands, each replaceable by a chain of the same name.

- [ ] `tests/write_actions.rs::n_in_findings_adds_a_finding_with_a_report_severity_and_selects_it`
- [x] `tests/write_actions.rs::esc_in_a_form_opened_by_a_key_goes_back_to_the_view`
- [x] `tests/write_actions.rs::esc_in_a_form_chosen_in_the_palette_goes_back_to_the_palette`
- [ ] `tests/write_actions.rs::s_sets_the_selected_findings_severity`
- [ ] `tests/write_actions.rs::d_removes_the_selected_finding_after_a_yes`
- [ ] `tests/write_actions.rs::n_in_scope_adds_a_row`
- [ ] `tests/write_actions.rs::d_in_scope_names_the_findings_that_cite_the_row_and_removes_it_on_yes`
- [x] `tests/write_actions.rs::d_on_a_missing_scope_id_says_there_is_no_row`
- [ ] `tests/write_actions.rs::p_in_evidence_prunes_the_orphans_after_a_yes_and_says_when_there_are_none`
- [ ] `tests/write_actions.rs::a_in_evidence_opens_the_file_form_for_the_files_finding`
- [x] `tests/write_actions.rs::a_chain_of_the_same_name_replaces_a_built_in_and_keeps_its_key`
- [x] `tests/write_actions.rs::the_palette_lists_the_built_ins_with_their_keys`
- [x] `tests/write_actions.rs::y_removes_nothing_when_the_selection_moved_while_asked`
- [x] `tests/write_actions.rs::a_replacing_chain_may_take_the_built_ins_view_key`
- [x] `tests/write_actions.rs::n_then_esc_leaves_the_selection_alone_when_a_later_run_adds_a_finding`
- [x] `tests/write_actions.rs::s_on_a_finding_changed_since_it_was_read_changes_nothing_and_says_so`
- [x] `tests/write_actions.rs::runs_get_the_selected_finding_s_and_scope_row_s_revs`

### Inline unit tests (`src/`)

These pin small internals that are still observable: OSC 52, built-in chain loading, run selection, image protocol choice and evidence size formatting.

- [x] `src/ui/builtins.rs::every_built_in_loads_with_the_given_levels`
- [x] `src/ui/copy.rs::base64_pads_like_the_standard`
- [x] `src/ui/copy.rs::osc52_sets_the_clipboard`
- [x] `src/ui/evidence.rs::sizes_round_into_the_next_unit`
- [x] `src/ui/images.rs::auto_knows_kitty_ghostty_iterm2_and_wezterm_from_the_environment`
- [x] `src/ui/images.rs::a_setting_names_the_protocol_and_off_turns_images_off`
- [x] `src/ui/images.rs::no_pixel_size_or_a_multiplexer_means_the_caption`
- [x] `src/ui/runs.rs::removing_a_run_keeps_the_selection_and_takeover_on_the_same_runs`
- [x] `src/ui/runs.rs::removing_the_selected_or_taken_over_run_moves_the_selection_and_ends_takeover`
