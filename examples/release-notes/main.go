package main

import (
	"encoding/json"
	"os"
)

type ScenarioOut struct {
	Name      string   `json:"name"`
	Stage     string   `json:"stage"`
	Point     string   `json:"point"`
	Status    string   `json:"status"`
	Issues    []string `json:"issues"`
	Error     string   `json:"error,omitempty"`
	Approved  string   `json:"approved_by,omitempty"`
	Channels  []string `json:"approved_channels,omitempty"`
	Published []string `json:"published,omitempty"`
	Notes     []string `json:"notes,omitempty"`
	Log       []string `json:"log"`
	Pass      bool     `json:"pass"`
	Problems  []string `json:"problems,omitempty"`
}

type Report struct {
	Scenarios []ScenarioOut `json:"scenarios"`
	Passed    int           `json:"passed"`
	Total     int           `json:"total"`
	Detection Detection     `json:"detection"`
	Baselines []Baseline    `json:"baselines"`
	Rendered  string        `json:"rendered_model_draft"`
}

func BuildReport() Report {
	rep := Report{}
	for _, s := range Scenarios() {
		p, err := s.Run()
		bad := Judge(s.Want, p, err)
		o := ScenarioOut{Name: s.Name, Stage: s.Stage, Point: s.Point, Pass: len(bad) == 0, Problems: bad}
		if err != nil {
			o.Error = err.Error()
		}
		if p != nil {
			o.Status, o.Notes, o.Log = p.Status, p.Notes, p.Log
			for _, i := range p.Issues {
				o.Issues = append(o.Issues, i.String())
			}
			if p.Approval != nil {
				o.Approved, o.Channels = p.Approval.By, p.Approval.Channels
			}
			for _, pub := range p.Published {
				o.Published = append(o.Published, pub.Channel+"@"+pub.Digest)
			}
		}
		if o.Issues == nil {
			o.Issues = []string{}
		}
		if o.Pass {
			rep.Passed++
		}
		rep.Scenarios = append(rep.Scenarios, o)
	}
	rep.Total = len(rep.Scenarios)
	rep.Detection = Detect()
	rep.Baselines = Compare()
	rep.Rendered = Render(ModelDraft())
	return rep
}

func main() {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	rep := BuildReport()
	if err := enc.Encode(rep); err != nil {
		panic(err)
	}
	if rep.Passed != rep.Total || len(rep.Detection.Missed) > 0 || rep.Detection.CleanAlarms > 0 {
		os.Exit(1)
	}
}
