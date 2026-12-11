package run

import (
	"fmt"
	"path/filepath"

	"github.com/astr4liteEx/report-tui/internal/config"
)

// chainDriver runs each step in bash -o pipefail, printing the headers of a
// chain with two or more steps and stopping at a failure it isn't told to
// allow. $1 is where the failing step's number is written.
const chainDriver = `result=$1; shift; n=$(( $# / 3 )); i=0
while [ $# -gt 0 ]; do
  i=$((i + 1)); step=$1; allow=$2; records=$3; shift 3
  [ "$n" -gt 1 ] && printf '\033[2m── step %d/%d: %s\033[0m\n' "$i" "$n" "$step"
  if [ -n "$records" ]; then
    out="$records"; err="$records.err"
    bash -o pipefail -c "$step" > "$out" 2> "$err"; code=$?
    if [ -s "$out" ]; then
      report table < "$out"
    elif [ -s "$err" ]; then
      cat "$err" >&2
    fi
  else
    bash -o pipefail -c "$step"; code=$?
  fi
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
// to the scratch folder's tmp. A step with TypedResult writes its JSON records
// under the scratch folder so the UI can type a refusal.
func StepsLaunch(steps []config.Step, env []string, cwd string, scratch *Scratch) *Launch {
	argv := []string{"bash", "-c", chainDriver, "report-tui-chain", filepath.Join(scratch.Dir(), "failed-step")}
	l := NewLaunch(argv, cwd)
	for i, s := range steps {
		allow, records := "0", ""
		if s.AllowFailure {
			allow = "1"
		}
		if s.TypedResult {
			records = filepath.Join(scratch.Dir(), fmt.Sprintf("step-%d.jsonl", i+1))
		}
		l.ResultFiles = append(l.ResultFiles, records)
		argv = append(argv, s.Run, allow, records)
	}
	l.Argv = argv
	l.Env = append(l.Env, env...)
	l.Env = append(l.Env, "RUN_TMP="+scratch.RunTmp())
	return l
}
