package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type FieldOut struct {
	Value  string `json:"value"`
	Source string `json:"source"`
	Where  string `json:"where,omitempty"`
	By     string `json:"by,omitempty"`
}

type ScenarioOut struct {
	Name     string              `json:"name"`
	Stage    string              `json:"stage"`
	Point    string              `json:"point"`
	Status   string              `json:"status"`
	Reasons  []string            `json:"open_review_items"`
	Error    string              `json:"error,omitempty"`
	Notes    []string            `json:"notes,omitempty"`
	Approved string              `json:"approved_by,omitempty"`
	Sample   bool                `json:"sample_audit,omitempty"`
	Fields   map[string]FieldOut `json:"fields"`
	Log      []string            `json:"log"`
	Pass     bool                `json:"pass"`
	Problems []string            `json:"problems,omitempty"`
}

type Report struct {
	Today      string        `json:"today"`
	Scenarios  []ScenarioOut `json:"scenarios"`
	Passed     int           `json:"passed"`
	Total      int           `json:"total"`
	FieldScore FieldScore    `json:"field_score"`
	Routing    Routing       `json:"routing"`
}

func BuildReport() Report {
	rep := Report{Today: Today}
	for _, s := range Scenarios() {
		p, err := s.Run()
		bad := Judge(s.Want, p, err)
		o := ScenarioOut{Name: s.Name, Stage: s.Stage, Point: s.Point, Status: p.Status, Reasons: reasonKeys(p),
			Notes: p.Notes, Sample: p.SampleAudit, Fields: map[string]FieldOut{}, Log: p.Log, Pass: len(bad) == 0, Problems: bad}
		if err != nil {
			o.Error = err.Error()
		}
		if p.Approval != nil {
			o.Approved = p.Approval.By
		}
		for _, name := range FieldOrder {
			if f, ok := p.Fields[name]; ok {
				fo := FieldOut{Value: f.Value, Source: f.Source, By: f.By}
				if f.Source == "原文" {
					fo.Where = where(f)
				}
				o.Fields[name] = fo
			}
		}
		if o.Pass {
			rep.Passed++
		}
		rep.Scenarios = append(rep.Scenarios, o)
	}
	rep.Total = len(rep.Scenarios)
	rep.FieldScore, rep.Routing = Score(Cases())
	return rep
}

// where 给出依据位置：第几页第几行与引文，页码和行号从 1 开始。
func where(f *Field) string {
	return fmt.Sprintf("p%d#%d %s", f.Page+1, f.Line+1, f.Quote)
}

func main() {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	rep := BuildReport()
	if err := enc.Encode(rep); err != nil {
		panic(err)
	}
	if rep.Passed != rep.Total {
		os.Exit(1)
	}
}
