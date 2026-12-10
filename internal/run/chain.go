package run

import (
	"path/filepath"

	"github.com/astr4liteEx/report-tui/internal/config"
)

// chainDriver runs each step in bash -o pipefail, printing the headers of a
// chain with two or more steps and stopping at a failure it isn't told to
// allow. $1 is where the failing step's number is written.
const chainDriver = `result=$1; shift; n=$(( $# / 2 )); i=0
while [ $# -gt 0 ]; do
  i=$((i + 1)); step=$1; allow=$2; shift 2
  [ "$n" -gt 1 ] && printf '\033[2m── step %d/%d: %s\033[0m\n' "$i" "$n" "$step"
  bash -o pipefail -c "$step"; code=$?
  if [ "$code" -ne 0 ]; then
    if [ "$allow" = 1 ]; then
      printf '\033[2m── step %d/%d failed (%d), continuing\033[0m\n' "$i" "$n" "$code"
    else
      [ "$n" -gt 1 ] && printf '%d' "$i" > "$result"; exit "$code"
    fi
  fi
done
exit 0`

// StepsLaunch is a chain's steps as one run, with env added and RUN_TMP set
// to the scratch folder's tmp.
func StepsLaunch(steps []config.Step, env []string, cwd string, scratch *Scratch) *Launch {
	argv := []string{"bash", "-c", chainDriver, "report-tui-chain", filepath.Join(scratch.Dir(), "failed-step")}
	for _, s := range steps {
		allow := "0"
		if s.AllowFailure {
			allow = "1"
		}
		argv = append(argv, s.Run, allow)
	}
	l := NewLaunch(argv, cwd)
	l.Env = append(l.Env, env...)
	l.Env = append(l.Env, "RUN_TMP="+scratch.RunTmp())
	return l
}
