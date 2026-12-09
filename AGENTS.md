# Agent notes

Follow the rebuild rules in [`../AGENTS.md`](../AGENTS.md). This repository is
on branch `rebuild` and has no remote.

Read [`docs/behaviour-checklist.md`](docs/behaviour-checklist.md) before
changing behaviour: it is the contract for the Go rewrite, taken from the Rust
implementation at v0.2.0. Keep it current when a step deliberately changes or
completes behaviour, and run `scripts/check.sh` before committing.
