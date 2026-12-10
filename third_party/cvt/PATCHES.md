# Local cvt patches

This is `charm.land/cvt` v1.0.0 (commit `dc8a47660f0521d839f9c19921797ea61a0efe17`),
copied under `third_party/cvt` because the released module has no version with
the fixes report-tui needs. The source is unmodified apart from the three patches
below. Its licence and notice are beside this file.

1. **Tab sequences with huge counts** (`csi_cursor.go`). `CSI 999999999 I` and
   `Z` looped over the requested count even after reaching the last tab stop,
   so a child's output could freeze the TUI. Each loop is now bounded by the
   screen width and stops when a tab stop does not move the cursor. This is the
   fix carried from cvt PR #5.
2. **Terminal query replies** (`handlers.go`, `osc.go`). DA1, DA2, DSR 5 and
   the OSC 10/11 colour replies now answer exactly as the Rust report-tui's
   responder did: `ESC[?62;22c`, `ESC[>0;10;1c`, `ESC[0n`, and OSC strings
   ended with `ESC \` rather than BEL.
3. **Scrollback eviction hook** (`scrollback.go`). `Scrollback.SetOnEvict`
   reports each line the ring buffer drops, so a run can keep a transcript
   beyond the emulator's 10,000-line scrollback. This is the hook cvt PR #3
   proposes.
