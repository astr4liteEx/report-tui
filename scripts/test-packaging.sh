#!/usr/bin/env bash
# Exercise both Linux archives and both installation paths without tagging or
# publishing. The archive version must match --version and --describe.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
cd "$root"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

scripts/release.sh --snapshot --output "$tmp/one" >/dev/null
(umask 077; scripts/release.sh --snapshot --output "$tmp/two" >/dev/null)
for name in SHA256SUMS report-tui_snapshot_linux_amd64.tar.gz \
	report-tui_snapshot_linux_arm64.tar.gz; do
	cmp "$tmp/one/$name" "$tmp/two/$name"
done
(cd "$tmp/one" && sha256sum -c SHA256SUMS >/dev/null)
for arch in amd64 arm64; do
	name="report-tui_snapshot_linux_$arch"
	tar -tzf "$tmp/one/$name.tar.gz" >"$tmp/contents"
	for entry in bin/report-tui install.sh .chainkit/package.sh README.md LICENSE \
		docs/config.md docs/behaviour-checklist.md; do
		grep -Fx "$name/$entry" "$tmp/contents" >/dev/null
	done
	mkdir -p "$tmp/unpacked-$arch"
	tar -xzf "$tmp/one/$name.tar.gz" -C "$tmp/unpacked-$arch"
done

arch=$(go env GOARCH)
case $arch in amd64 | arm64) ;; *) echo "unsupported test architecture: $arch" >&2; exit 1 ;; esac
archive="$tmp/unpacked-$arch/report-tui_snapshot_linux_$arch"
bash "$archive/install.sh" --bin-dir "$tmp/archive-bin" >/dev/null
got=$("$tmp/archive-bin/report-tui" --version)
[ "$got" = "snapshot" ] || { echo "archive --version: got '$got'" >&2; exit 1; }
case $("$tmp/archive-bin/report-tui" --describe) in
*'"version":"snapshot"'*) ;;
*) echo "archive --describe does not report snapshot" >&2; exit 1 ;;
esac

scripts/install.sh --bin-dir "$tmp/source-bin" >/dev/null
source_version=$("$tmp/source-bin/report-tui" --version)
desc_version=$("$tmp/source-bin/report-tui" --describe | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
if [ -z "$source_version" ] || [ "$source_version" != "$desc_version" ]; then
	echo "source install identity differs: --version '$source_version', --describe '$desc_version'" >&2
	exit 1
fi
