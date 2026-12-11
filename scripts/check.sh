#!/usr/bin/env bash
# Documentation, format, build, vet and tests for the Go rewrite.
set -euo pipefail

cd "$(dirname "$0")/.."

python3 - <<'PY'
from pathlib import Path
import re
import sys

root = Path.cwd()
errors = []

readme = root / "README.md"
checklist = root / "docs/behaviour-checklist.md"
manifest = root / "docs/rust-tests.tsv"

for path in (readme, checklist, manifest):
    if not path.is_file() or path.stat().st_size == 0:
        errors.append(f"missing or empty: {path.relative_to(root)}")

if errors:
    print("\n".join(errors))
    sys.exit(1)

text = checklist.read_text()
lines = text.splitlines()

required_sections = [
    "## 1. Process contract, startup and report discovery",
    "## 2. Screen shell, views and navigation",
    "## 3. Findings and Problems",
    "## 4. Pages view",
    "## 5. Scope view",
    "## 6. Evidence view",
    "## 7. Runs, terminal hosting and transcripts",
    "## 8. Command palette",
    "## 9. Chains",
    "## 10. Parameters, forms and pickers",
    "## 11. Configuration and reloading",
    "## 12. Keys",
    "## 13. Themes",
    "## 14. History",
    "## 15. Notifications",
    "## 16. Copying and mouse",
    "## 17. Editor",
    "## 18. Checkers",
    "## 19. Report data, report interoperability and compatibility",
    "## Appendix: test-suite checklist (499 tests)",
]
for heading in required_sections:
    if heading not in lines:
        errors.append(f"missing section: {heading}")

rows = []
for number, line in enumerate(manifest.read_text().splitlines(), 1):
    if not line:
        continue
    parts = line.split("\t")
    if len(parts) != 2 or not parts[0] or not parts[1]:
        errors.append(f"manifest line {number} is not path<TAB>name: {line!r}")
    else:
        rows.append((parts[0], parts[1]))

if len(rows) != 499:
    errors.append(f"manifest has {len(rows)} tests, expected 499")
if len(set(rows)) != len(rows):
    errors.append("manifest has duplicate path/name entries")

box = re.compile(r"^- \[[ xX]\] `([^`]+)::([^`]+)`$")
seen = {}
for line in lines:
    m = box.match(line)
    if m:
        key = (m.group(1), m.group(2))
        seen[key] = seen.get(key, 0) + 1

expected = set(rows)
for key in sorted(expected):
    count = seen.get(key, 0)
    if count != 1:
        errors.append(f"checklist has {count} entries for test: {key[0]}::{key[1]}")
for key in sorted(set(seen) - expected):
    errors.append(f"checklist has test absent from manifest: {key[0]}::{key[1]}")

main_boxes = 0
in_appendix = False
for line in lines:
    if line.startswith("## Appendix: test-suite checklist"):
        in_appendix = True
    if line.startswith("- [ ] ") or line.startswith("- [x] ") or line.startswith("- [X] "):
        if in_appendix:
            continue
        main_boxes += 1
        if not any(tag in line for tag in ("[README", "[config", "[test:")):
            errors.append(f"behaviour item has no source marker: {line[:100]}")
if main_boxes < 250:
    errors.append(f"only {main_boxes} documented behaviour items, expected at least 250")

# Relative Markdown links must point at files in this repository.
link = re.compile(r"\]\(([^)]+)\)")
for doc in (readme, checklist):
    for target in link.findall(doc.read_text()):
        target = target.split("#", 1)[0]
        if not target or target.startswith(("http://", "https://", "mailto:", "/")):
            continue
        dest = (doc.parent / target).resolve()
        if not dest.exists():
            errors.append(f"{doc.relative_to(root)}: broken link {target}")

if errors:
    print("check failed:")
    print("\n".join(f"- {e}" for e in errors))
    sys.exit(1)

print(f"ok: {main_boxes} behaviour items, {len(rows)} tests in the manifest")
PY

echo "== shellcheck"
if command -v shellcheck >/dev/null 2>&1; then
	shellcheck scripts/check.sh scripts/release.sh scripts/install.sh scripts/test-packaging.sh
else
	echo "shellcheck is not installed; skipped"
fi

echo "== format"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	printf 'not gofmt'"'"'d:\n%s\n' "$unformatted" >&2
	exit 1
fi

echo "== build and vet"
go build ./...
go vet ./...

echo "== tests"
go test -race -count=1 ./...

echo "== conformance"
runner=${CHAINKIT_CONFORMANCE:-../chainkit/conformance/conformance.py}
if [ ! -f "$runner" ]; then
	echo "chainkit conformance runner not found; set CHAINKIT_CONFORMANCE" >&2
	exit 2
fi
build="$PWD/.tmp"
mkdir -p "$build"
go build -o "$build/report-tui" .
python3 "$runner" "$build/report-tui" --spec "${runner%/*}/specs/report-tui.json" --allow-blocked

echo "== packaging"
scripts/test-packaging.sh
