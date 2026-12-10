package main

import (
	"encoding/json"
	"os"
)

type CaseView struct {
	State        string   `json:"state"`
	Outcome      string   `json:"outcome,omitempty"`
	Mode         string   `json:"mode"`
	MaterialsVer int      `json:"materials_ver"`
	WaitingFor   []string `json:"waiting_for"`
	Approvals    []string `json:"approvals,omitempty"`
	Ops          []string `json:"ops,omitempty"`
	OpenTasks    []string `json:"open_tasks,omitempty"`
	Outbox       []string `json:"outbox"`
	Suggestions  []string `json:"suggestions,omitempty"`
	Compensation []string `json:"compensation,omitempty"`
	Log          []string `json:"log"`
}

type ScenarioOut struct {
	Name       string   `json:"name"`
	Stage      string   `json:"stage"`
	Point      string   `json:"point"`
	Steps      []string `json:"steps"`
	Case       CaseView `json:"case"`
	Invariants []string `json:"invariant_violations"`
	Pass       bool     `json:"pass"`
	Problems   []string `json:"problems,omitempty"`
}

type Report struct {
	Scenarios []ScenarioOut `json:"scenarios"`
	Passed    int           `json:"passed"`
	Total     int           `json:"total"`
	Detection Detection     `json:"detection"`
}

func view(c *Case) CaseView {
	v := CaseView{State: c.State, Outcome: c.Outcome, Mode: c.Mode, MaterialsVer: c.MaterialsVer,
		WaitingFor: WaitOwner(c), Outbox: templates(c.Outbox), Suggestions: templates(c.Suggestions),
		Compensation: c.Compensation, Log: c.Log}
	if v.WaitingFor == nil {
		v.WaitingFor = []string{}
	}
	if v.Outbox == nil {
		v.Outbox = []string{}
	}
	for _, a := range c.Approvals {
		v.Approvals = append(v.Approvals, a.ID+":"+a.Dept+":"+a.State)
	}
	for _, o := range c.Ops {
		v.Ops = append(v.Ops, o.ID+":"+o.State)
	}
	for _, t := range c.Tasks {
		if !t.Done {
			v.OpenTasks = append(v.OpenTasks, t.ID+":"+t.Kind+":"+t.Role)
		}
	}
	return v
}

// Judge 对照期望检查一个场景，并要求不变量全部成立。
func JudgeScenario(sc Scenario, r *Run) []string {
	var p []string
	c := r.C()
	if c == nil {
		return []string{"流程不存在"}
	}
	if c.State != sc.Want.State {
		p = append(p, "状态为 "+c.State+"，期望 "+sc.Want.State)
	}
	if c.Outcome != sc.Want.Outcome {
		p = append(p, "结论为 "+c.Outcome+"，期望 "+sc.Want.Outcome)
	}
	if sc.Want.Check != nil {
		p = append(p, sc.Want.Check(r)...)
	}
	p = append(p, CheckInvariants(r.S)...)
	return p
}

func BuildReport() Report {
	rep := Report{}
	for _, sc := range Scenarios() {
		r := sc.Run()
		probs := JudgeScenario(sc, r)
		inv := CheckInvariants(r.S)
		if inv == nil {
			inv = []string{}
		}
		o := ScenarioOut{Name: sc.Name, Stage: sc.Stage, Point: sc.Point, Steps: r.Steps, Case: view(r.C()),
			Invariants: inv, Pass: len(probs) == 0, Problems: probs}
		if o.Pass {
			rep.Passed++
		}
		rep.Scenarios = append(rep.Scenarios, o)
	}
	rep.Total = len(rep.Scenarios)
	rep.Detection = Detect()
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
	if rep.Passed != rep.Total || len(rep.Detection.Mismatches) > 0 {
		os.Exit(1)
	}
}
