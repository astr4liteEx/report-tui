// report-tui is a terminal UI for one report. It asks report which report it
// would act on and never reads report files itself.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/astr4liteEx/chainkit/extension"

	"github.com/astr4liteEx/report-tui/internal/buildinfo"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/ui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; arg {
		case "--describe":
			enc := json.NewEncoder(stdout)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(report.Description())
			return 0
		case "-h", "--help":
			printHelp(stdout)
			return 0
		case "--version":
			fmt.Fprintln(stdout, buildinfo.Version())
			return 0
		case "--check-chain-pack":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "report-tui: --check-chain-pack needs a file")
				return 2
			}
			i++
			if problems := config.CheckChainPack(args[i]); len(problems) > 0 {
				for _, problem := range problems {
					fmt.Fprintln(stderr, "report-tui: "+problem)
				}
				return 1
			}
			fmt.Fprintln(stdout, "ok: "+args[i]+" is a compatible chain pack")
			fmt.Fprintln(stderr, "report-tui: warning: "+extension.Trust)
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

// printHelp is report-tui's own --help as well as `report tui --help`.
func printHelp(w io.Writer) {
	fmt.Fprintln(w, `report-tui: a terminal UI for one report

Usage:
  report-tui                 open the report found from the current folder
  report-tui --describe      print the report plugin description as one JSON line
  report-tui --check-chain-pack FILE
                             check a chains.d pack's format and host compatibility
  report-tui --version       print the version
  report-tui --help          show this help

The report is $REPORT_REPORT_DIR, or the nearest folder at or above the
current folder that holds report.yaml. report-tui finds "report" on PATH and
asks it for every record; it never reads report files itself.

Quick start:
  report new demo
  cd demo
  report-tui

Press ? in the TUI for the keys. Config and chains live in
$XDG_CONFIG_HOME/report-tui (default ~/.config/report-tui); see docs/config.md.

`+extension.Trust)
}
