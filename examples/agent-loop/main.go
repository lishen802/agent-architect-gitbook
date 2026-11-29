package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

// ScriptedStep is one saved model turn: a proposal, or a simulated call failure.
type ScriptedStep struct {
	Proposal
	Error string `json:"error,omitempty"` // timeout | malformed
}

// ScriptedModel replays saved turns in order and ignores the view, so a
// scenario tests the runtime's handling, not the quality of model decisions.
type ScriptedModel struct {
	Steps []ScriptedStep
	next  int
	Views []View
}

func (m *ScriptedModel) Propose(_ context.Context, v View) (Proposal, error) {
	m.Views = append(m.Views, v)
	if m.next >= len(m.Steps) {
		return Proposal{}, fmt.Errorf("script_exhausted")
	}
	s := m.Steps[m.next]
	m.next++
	switch s.Error {
	case "timeout":
		return Proposal{}, ErrModelTimeout
	case "malformed":
		return Proposal{Tokens: s.Tokens}, ErrModelMalformed
	}
	return s.Proposal, nil
}

type Scenario struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Budget      map[string]int      `json:"budget,omitempty"`
	Faults      map[string][]string `json:"faults,omitempty"`
	Script      []ScriptedStep      `json:"script"`
}

type ScenarioFile struct {
	Task struct {
		ID            string   `json:"id"`
		Goal          string   `json:"goal"`
		Service       string   `json:"service"`
		RequiredFacts []string `json:"required_facts"`
	} `json:"task"`
	Scenarios []Scenario `json:"scenarios"`
}

// DefaultBudget is a teaching configuration, not a recommendation.
func DefaultBudget() Budget {
	return Budget{
		MaxSteps: 8, MaxToolCalls: 10, MaxTokens: 30000, MaxWall: 60 * time.Second,
		ToolQuota:       map[string]int{"search_service_logs": 2, "query_service_metric": 3},
		NoProgressLimit: 3, MaxRejectedFinish: 2, TransientRetries: 1, ModelRetries: 1,
	}
}

const modelLatency = 2 * time.Second

func loadScenarios(path string) (*ScenarioFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f ScenarioFile
	return &f, json.Unmarshal(b, &f)
}

func (f *ScenarioFile) TaskSpec() Task {
	return Task{ID: f.Task.ID, Goal: f.Task.Goal, Service: f.Task.Service, RequiredFacts: f.Task.RequiredFacts}
}

// RunScenario wires a fresh runtime, registry and clock for one scenario.
func RunScenario(w *World, task Task, sc Scenario) (Result, map[string]int) {
	b := DefaultBudget()
	if v, ok := sc.Budget["max_tokens"]; ok {
		b.MaxTokens = v
	}
	if v, ok := sc.Budget["max_steps"]; ok {
		b.MaxSteps = v
	}
	executed := map[string]int{}
	rt := &Runtime{
		Model:        &ScriptedModel{Steps: sc.Script},
		Tools:        NewRegistry(w, sc.Faults, executed),
		Budget:       b,
		Clock:        &SimClock{t: time.Date(2026, 11, 29, 10, 12, 0, 0, time.FixedZone("CST", 8*3600))},
		ModelLatency: modelLatency,
	}
	return rt.Run(context.Background(), task), executed
}

type Summary struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Status       string         `json:"status"`
	Reason       string         `json:"reason"`
	Steps        int            `json:"steps"`
	ToolCalls    int            `json:"tool_calls"`
	Tokens       int            `json:"tokens"`
	WallMS       int64          `json:"wall_ms"`
	Observations []string       `json:"observations"`
	Facts        []string       `json:"facts"`
	Pending      *PendingAction `json:"pending,omitempty"`
	Executed     map[string]int `json:"executed_tools"`
	Trace        []TraceEntry   `json:"trace"`
}

func BuildReport(w *World, f *ScenarioFile) []Summary {
	var out []Summary
	for _, sc := range f.Scenarios {
		r, ex := RunScenario(w, f.TaskSpec(), sc)
		var obs []string
		for _, o := range r.Observations {
			s := o.ID + ":" + o.Status
			if o.Class != "" {
				s += "/" + o.Class
			}
			obs = append(obs, s)
		}
		out = append(out, Summary{Name: sc.Name, Description: sc.Description, Status: r.Status, Reason: r.Reason,
			Steps: r.Steps, ToolCalls: r.ToolCalls, Tokens: r.Tokens, WallMS: r.WallMS, Observations: obs,
			Facts: r.Facts, Pending: r.Pending, Executed: ex, Trace: r.Trace})
	}
	return out
}

func main() {
	world := flag.String("world", "fixtures/world.json", "tool fixture")
	scen := flag.String("scenarios", "fixtures/scenarios.json", "saved model turns")
	flag.Parse()
	w, err := LoadWorld(*world)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f, err := loadScenarios(*scen)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(BuildReport(w, f)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
