package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

type Report struct {
	Note      string      `json:"note"`
	Now       string      `json:"now"`
	Snapshot  string      `json:"snapshot"`
	Scenarios []*Scenario `json:"scenarios"`
	Passed    int         `json:"passed"`
	Total     int         `json:"total"`
}

func BuildReport() Report {
	r := Report{
		Note:     "teaching data and constructed model intents; no model, database or network is used",
		Now:      Now.Format("2006-01-02 15:04 MST"),
		Snapshot: NewSnapshot().ID,
	}
	r.Scenarios = RunScenarios()
	for _, s := range r.Scenarios {
		if s.Render != nil {
			continue
		}
		r.Total++
		if len(s.Verdict) == 0 {
			r.Passed++
		}
	}
	return r
}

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
