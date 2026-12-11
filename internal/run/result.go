// Typed step results: a built-in guarded write keeps its JSON records so the
// UI can tell a stale-revision refusal from any other failure.
package run

import (
	"encoding/json/v2"
	"os"

	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/report/sdk"
)

// StepResult is what one typed step's records say.
type StepResult struct {
	// Stale is true when report refused the write because the thing changed
	// since it was read (an error-level problem with rule rev).
	Stale    bool
	Problems []sdk.Problem
}

// ReadStepResult reads path. A missing or unreadable file is an error, so the
// caller can fall back to the exit-code/transcript contract of older reports.
func ReadStepResult(path string) (*StepResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := &StepResult{}
	for rec, err := range sdk.Records(f) {
		if err != nil {
			return nil, err
		}
		if rec.Kind != record.KindProblem {
			continue
		}
		var p sdk.Problem
		if err := json.Unmarshal(rec.Raw, &p); err != nil {
			return nil, err
		}
		out.Problems = append(out.Problems, p)
		if p.Rule == "rev" && p.Level == record.Error {
			out.Stale = true
		}
	}
	return out, nil
}
