// Command dqbench runs the data-quality rule rehearsal boundary suite and the
// invariant scenarios, then writes the structured boundary-data report.
//
// Usage:
//
//	go run ./cmd/dqbench                 # print report JSON to stdout
//	go run ./cmd/dqbench -o artifacts/boundary-data.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"dqrulebench"
)

func main() {
	out := flag.String("o", "", "write report JSON to this file instead of stdout")
	flag.Parse()

	report := dqrulebench.BuildReport()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "marshal report:", err)
		os.Exit(2)
	}
	data = append(data, '\n')

	if *out != "" {
		if err := os.MkdirAll(dirOf(*out), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "create output dir:", err)
			os.Exit(2)
		}
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "write report:", err)
			os.Exit(2)
		}
		fmt.Fprintf(os.Stderr, "boundary report written to %s (%d/%d checks passed)\n",
			*out, report.Passed, report.Total)
	} else {
		if _, err := os.Stdout.Write(data); err != nil {
			fmt.Fprintln(os.Stderr, "write stdout:", err)
			os.Exit(2)
		}
	}

	if !dqrulebench.AllScenariosPass(report) {
		fmt.Fprintln(os.Stderr, "self-check failed:")
		for _, c := range report.Cases {
			if !c.OK {
				fmt.Fprintf(os.Stderr, "  case %s (%s): %s\n", c.ID, c.Status, c.Detail)
			}
		}
		for _, s := range report.Scenarios {
			if !s.OK {
				fmt.Fprintf(os.Stderr, "  scenario %s: %s\n", s.Name, s.Detail)
			}
		}
		os.Exit(1)
	}
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			if i == 0 {
				return "/"
			}
			return p[:i]
		}
	}
	return "."
}
