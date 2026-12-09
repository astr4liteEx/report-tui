# rpt-tui (Go rewrite)

This repository is the Go rewrite of the Rust `rpt-tui`. It is part of the
tools rebuild described in [`../../refactor/PLAN.md`](../../refactor/PLAN.md) and
will replace the Rust implementation in `../util/rpt-tui` when the rebuild is
accepted.

**Status:** step 10.1 only. There is no Go code yet. This repository currently
holds the behaviour contract for the rewrite, not an implementation.

## Start here

- [`docs/behaviour-checklist.md`](docs/behaviour-checklist.md) is the complete
  behaviour checklist taken from the Rust v0.2.0 README, `docs/config.md` and
  test suite. It has 289 documented behaviour items and all 499 Rust tests as
  individual checkboxes.
- [`docs/rust-tests.tsv`](docs/rust-tests.tsv) is the machine-readable test
  manifest (`path<TAB>test_name`) used by the check.

## Checking

```sh
scripts/check.sh
```

The check validates that the documentation and test manifest are complete and
internally consistent. It does not build anything yet.

## Layout

```text
docs/behaviour-checklist.md   the rewrite's acceptance checklist
docs/rust-tests.tsv           the Rust v0.2.0 test inventory
scripts/check.sh              documentation and checklist consistency check
```

The repository is on branch `rebuild` and has no remote.
