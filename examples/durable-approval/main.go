package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// Report is the full output of `go run .`.
type Report struct {
	Note      string     `json:"note"`
	Scenarios []*Outcome `json:"scenarios"`
}

func BuildReport() Report {
	rep := Report{Note: "teaching scenarios; approvers, times, contracts and faults are constructed, no model or network is used"}
	for _, f := range Scenarios {
		rep.Scenarios = append(rep.Scenarios, f())
	}
	return rep
}

// RenderReport returns the report exactly as `go run .` prints it.
func RenderReport() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(BuildReport()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func main() {
	b, err := RenderReport()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Stdout.Write(b)
}
