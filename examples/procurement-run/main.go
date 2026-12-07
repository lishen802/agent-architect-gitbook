package main

import (
	"encoding/json"
	"os"
)

type Report struct {
	Note      string      `json:"note"`
	Scenarios []*Scenario `json:"scenarios"`
	Passed    int         `json:"passed"`
	Total     int         `json:"total"`
}

func BuildReport() Report {
	s := RunScenarios()
	n := 0
	for _, x := range s {
		if len(x.Failures) == 0 {
			n++
		}
	}
	return Report{Note: "teaching fixtures: constructed proposals, budget API and supplier portal; no model, browser or network is used",
		Scenarios: s, Passed: n, Total: len(s)}
}

func main() {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(BuildReport())
}
