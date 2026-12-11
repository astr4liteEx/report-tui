# shellcheck shell=bash
# Sourced by chainkit's shared release and install scripts.
# shellcheck disable=SC2034
package_name=report-tui
# report-tui versions keep their v prefix; the archive and --version use it.
# shellcheck disable=SC2034
package_strip_v=0
# shellcheck disable=SC2034
package_version_var=github.com/astr4liteEx/report-tui/internal/buildinfo.BuildVersion
# shellcheck disable=SC2034
package_builds=("bin/report-tui=./")
# shellcheck disable=SC2034
package_files=("README.md=README.md" "LICENSE=LICENSE")

package_stage() {
	local stage=$1
	find "$stage" -type d -exec chmod 755 {} +
}
