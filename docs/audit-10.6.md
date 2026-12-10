# Step 10.6 audit

The audit behind the checked boxes in
[`behaviour-checklist.md`](behaviour-checklist.md), against the Rust v0.2.0
implementation at `b76a036` (`README.md`, `docs/config.md`, 490 integration
tests and 9 inline unit tests).

## Result

| | Total | Covered | Missing |
| --- | ---: | ---: | ---: |
| Behaviour items | 290 | 282 | 8 |
| Rust tests | 499 | 489 | 10 |

Every checked item and test was matched to a Go test or to a chainkit test the
rewrite depends on. The audit read the Go implementation as well as the tests;
it did not infer coverage from names alone. The exact unchecked entries are
listed below.

## Fixed while auditing

- **report exit 3 is asked once more.** `Client.call` now retries once, as the
  Rust client did; a second exit 3 remains an error. Test: `TestExitThreeIsAskedOnceMore`.
- **Evidence counts separate orphans from referenced files.** The header no
  longer counts an orphan as one of the report's files. Test:
  `TestEvidenceListsFilesUnderOwnersThenOrphans`.
- **A page is selected only once Pages is shown, or when Evidence selects its
  file.** This makes `needs: page` wait as the Rust TUI did, and makes
  `add-evidence` on an orphan still say it needs an owner. Tests:
  `TestNeedsPageWaitsUntilThePagesViewIsShown`,
  `TestAddEvidenceOnAnOrphanNeedsAnOwner`.
- **Images are hidden under toasts, confirmations, notices and the run pane.**
  A sixel/iTerm2 image asks for a full redraw when hidden, shown or replaced.
  Captions and references wrap, so the image is pushed down instead of being
  covered. Tests: `TestProofLeavingImagesHideUnderToastsAndTheRunPane`,
  `TestSixelUnderAToastHidesAndRedraws`,
  `TestAWrappedCaptionPushesTheImageDown`.
- **Included chains' lost hotkeys are toasts, not key-guide items.** Test:
  `TestAnIncludedChainsClashingHotkeyIsDroppedWithAToast`.
- **Unknown markdown code uses the code colour**, known code gets the theme's
  surface background, and tables wrap cells to the preview width instead of
  truncating whole rows. Tests: `TestRenderUnknownCodeStaysInTheCodeColour`,
  `TestRenderTableWrapsCellsInANarrowPreview`.
- **Evidence sizes use the Rust rounding** (`10 KiB`, `1.0 MiB`). Test:
  `TestEvidenceSizesRoundIntoTheNextUnit`.
- **The real terminal's mouse is enabled only while a run that asked for it
  has the keys**, and forwarded coordinates are relative to the current right
  pane rather than a fixed origin. Test:
  `TestMouseIsOnOnlyWhileTheRunHasKeysAndAsked`.
- **Checker refreshes never rerun checkers and checkers get no selection.**
  Test: `TestCheckersSeeNoSelectionAndARefreshDoesNotRerunThem`.
- **Pruning after a save keeps a taken-over run taken over.** Test:
  `TestPruneAfterASaveKeepsTheTakenOverRun`.
- **tmux notification instructions are documented and tested.** Test:
  `TestDesktopNotificationsWrapForTmuxAndTheDocsSayWhy`.
- **Colour reaches the terminal again.** Bubble Tea 2.2.0 detected the colour
  profile from `m.Term`'s `Fd`, which is the input pipe, so it chose NoTTY and
  stripped all SGR. `Model.Run` now passes
  `tea.WithColorProfile(colorprofile.Detect(os.Stdout, os.Environ()))`, keeping
  `tea.WithOutput(m.Term)` and the transcript gate. `NO_COLOR`, `TERM` and
  `COLORTERM` are still respected. A PTY test runs the model on an invented
  report and requires colour SGR with a colour TERM and none under `NO_COLOR`,
  for both the default charm and terminal themes. Test:
  `TestColoursReachTheRealTerminal`.

## Post-audit visual fix: panel padding

The user reported that content sat directly on the top and bottom borders of
every box. The Rust screen draws its lists flush too, so this is a deliberate
visual change rather than copied Rust behaviour. `panelBottom` now keeps one
blank row inside each border when a box has at least seven rows; a shorter box
drops the padding rather than a content row. The layout heights reserve those
rows, so Problems still shows both rows at 80x24, and the emulated run pane is
18 rows rather than 20 to match the right panel's content. Previews, overlays
and the run pane share the rule. Tests:
`TestPanelsKeepVerticalPaddingAt80x24` and
`TestShortTerminalDropsPaddingInsteadOfRows`; the layout goldens and
`TestHostInARealPTY` pane sizes were updated. The colour PTY test now uses one
reader that writes the raw capture before the emulator, so a screen match
cannot race the colour check.

## Missing: write-chain end-to-end round-trips

The view keys, forms, confirmations, built-in steps, `--if-rev` arguments and
new-item selection are tested. What is not tested is the complete round-trip
through a fake report that applies the write and returns the changed report.

Behaviour items:

- `n`/`s`/`d` in Findings add, set severity and remove (line 89).
- `n` in Pages adds and selects a page (line 104).
- `d` in Pages removes a page (line 105).
- `add-evidence` on a page copies the file in (line 106).
- `n` in Scope adds a row (line 117).
- `d` in Scope removes a row after naming its findings (line 118).
- `a` in Evidence adds a file to its owner (line 135).
- `P` in Evidence prunes orphans with the count (line 136).

Rust tests left unchecked for the same reason:

- `tests/pages_view.rs::n_in_pages_adds_a_page_and_selects_it`
- `tests/pages_view.rs::d_in_pages_removes_the_page_after_a_yes_and_takes_it_out_of_the_order`
- `tests/pages_view.rs::add_evidence_on_a_page_s_file_copies_the_file_in_as_that_page_s_evidence`
- `tests/write_actions.rs::n_in_findings_adds_a_finding_with_a_report_severity_and_selects_it`
- `tests/write_actions.rs::s_sets_the_selected_findings_severity`
- `tests/write_actions.rs::d_removes_the_selected_finding_after_a_yes`
- `tests/write_actions.rs::n_in_scope_adds_a_row`
- `tests/write_actions.rs::d_in_scope_names_the_findings_that_cite_the_row_and_removes_it_on_yes`
- `tests/write_actions.rs::p_in_evidence_prunes_the_orphans_after_a_yes_and_says_when_there_are_none`
- `tests/write_actions.rs::a_in_evidence_opens_the_file_form_for_the_files_finding`

Follow-up: add one scripted report fixture per write record kind (finding, page,
scope, evidence) whose state changes on the write and whose `get` commands
return the change. The existing `fakeUIRpt` helper can host the state.

## Different, accepted

- **Image encoders are deliberately small.** Kitty sends the PNG bytes,
  iTerm2 sends the file bytes and sixel draws a 6×6×6 cube sampled to the
  available cells. They are not pixel-identical to `ratatui-image`'s resizing
  and dithering. Fallbacks, hiding, redraw and room fitting are tested; pixel
  fidelity remains a follow-up if screenshots become important. This extends
  the 10.5 decision.
- **Markdown and syntax highlighting are a subset.** Headings, emphasis,
  lists, links, images, tables, fences and six languages are handled; the Rust
  version used pulldown-cmark, tui-markdown and syntect, so a fence in a
  language outside the Go set is plain code (in the code colour) rather than
  highlighted.
- **Release packaging is not in this repository yet.** `GOOS=linux
  GOARCH=arm64 go build` succeeds and the host build is amd64; archives, CI and
  static musl binaries belong to the phase-12 release work.

## Checks

`scripts/check.sh` passes with `GOMAXPROCS=1 GOFLAGS=-p=1` after the additions:
documentation and manifest validation, shellcheck (skipped here because it is
not installed), gofmt, build, vet and `go test -race -count=1 ./...`.
