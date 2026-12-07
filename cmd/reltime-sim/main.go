package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"reltime/internal/reltime"
)

func main() {
	reference := flag.String("reference", "2026-12-08T12:00:00+08:00", "reference time in RFC3339")
	timezone := flag.String("timezone", reltime.DefaultTZ, "IANA timezone")
	out := flag.String("out", "", "output JSON path (default stdout)")
	flag.Parse()

	report, err := reltime.Simulate(*reference, *timezone)
	if err != nil {
		fmt.Fprintf(os.Stderr, "simulator: %v\n", err)
		os.Exit(1)
	}
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
	payload = append(payload, '\n')
	if *out == "" {
		fmt.Print(string(payload))
		return
	}
	if err := os.WriteFile(*out, payload, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *out, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d cases, %d checks passed, %d failed)\n", *out, report.Summary.TotalCases, report.Summary.ChecksPassed, report.Summary.ChecksFailed)
}
