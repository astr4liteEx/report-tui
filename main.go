// report-tui is a terminal UI for one report report. It asks report which report it
// would act on and never reads report files itself.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/ui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		switch arg {
		case "--describe":
			enc := json.NewEncoder(stdout)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(report.Description())
			return 0
		case "-h", "--help":
			fmt.Fprintln(stdout, "report-tui: a terminal UI for an report report\n\nusage: report-tui")
			return 0
		default:
			fmt.Fprintf(stderr, "report-tui: unknown argument %s\n", arg)
			return 2
		}
	}
	path := os.Getenv("PATH")
	bin := report.FindOnPath(path, "report")
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	discover := report.Discoverer{
		Bin:       bin,
		Cwd:       cwd,
		ReportDir: os.Getenv("REPORT_REPORT_DIR"),
		Path:      path,
	}
	resolved, fail := discover.Resolve()
	if fail != nil {
		fmt.Fprintln(stderr, fail.Text)
		return fail.Code
	}
	client := report.NewClient(bin, resolved.Root)
	if err := ui.Run(resolved.Root, client); err != nil {
		fmt.Fprintf(stderr, "report-tui: %v\n", err)
		return 1
	}
	return 0
}
