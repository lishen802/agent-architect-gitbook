package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Run is one teaching run record: one task, one variant. The numbers are
// constructed to show the analysis; they are not measurements.
type Run struct {
	Task       string
	Kind       string // "sequential" or "breadth"
	Variant    string // "single", "fanout", "subagents"
	Correct    bool
	LatencySec float64
	Tokens     int
	CallBudget int
	Located    bool // for a failed run: the trace points to the step that went wrong
}

// Rule holds the teaching thresholds of the decision. They are not recommendations.
type Rule struct {
	Baseline      string
	MinTasks      int
	MinNetWins    int     // quality gain that justifies the change on its own
	MaxLatency    float64 // latency ratio that justifies the change without a quality gain
	MaxTokenRatio float64
}

func DefaultRule() Rule {
	return Rule{Baseline: "single", MinTasks: 4, MinNetWins: 2, MaxLatency: 0.8, MaxTokenRatio: 3.0}
}

// Arm summarises one variant within one scope of tasks.
type Arm struct {
	Variant      string  `json:"variant"`
	Correct      int     `json:"correct"`
	Tasks        int     `json:"tasks"`
	Wins         int     `json:"wins_vs_baseline"`
	Losses       int     `json:"losses_vs_baseline"`
	MeanLatency  float64 `json:"mean_latency_s"`
	LatencyRatio float64 `json:"latency_ratio"`
	Tokens       int     `json:"tokens"`
	TokenRatio   float64 `json:"token_ratio"`
	Failures     int     `json:"failures"`
	Located      int     `json:"failures_located"`
	Decision     string  `json:"decision"`
}

// Scope is the comparison on one subset of tasks.
type Scope struct {
	Name   string `json:"name"`
	Tasks  int    `json:"tasks"`
	Arms   []Arm  `json:"arms"`
	Choice string `json:"choice"`
	Reason string `json:"reason"`
}

// Experiment is the experiment section of report.json.
type Experiment struct {
	Note   string   `json:"note"`
	Rule   Rule     `json:"rule"`
	Errors []string `json:"errors"`
	Scopes []Scope  `json:"scopes"`
}

func r(task, kind, variant string, ok bool, lat float64, tok, budget int, located bool) Run {
	return Run{task, kind, variant, ok, lat, tok, budget, located}
}

// TeachingRuns: 8 sequential alert investigations like chapter 10, and 4
// breadth tasks (independent checks over several services).
var TeachingRuns = []Run{
	r("T01", "sequential", "single", true, 92, 38000, 12, false),
	r("T01", "sequential", "fanout", true, 54, 50000, 12, false),
	r("T01", "sequential", "subagents", true, 81, 132000, 12, false),
	r("T02", "sequential", "single", true, 88, 41000, 12, false),
	r("T02", "sequential", "fanout", true, 52, 53000, 12, false),
	r("T02", "sequential", "subagents", true, 86, 141000, 12, false),
	r("T03", "sequential", "single", false, 104, 44000, 12, true),
	r("T03", "sequential", "fanout", false, 58, 55000, 12, true),
	r("T03", "sequential", "subagents", false, 90, 150000, 12, false),
	r("T04", "sequential", "single", true, 96, 39000, 12, false),
	r("T04", "sequential", "fanout", true, 56, 51000, 12, false),
	r("T04", "sequential", "subagents", true, 84, 138000, 12, false),
	r("T05", "sequential", "single", true, 99, 42000, 12, false),
	r("T05", "sequential", "fanout", true, 57, 54000, 12, false),
	r("T05", "sequential", "subagents", false, 88, 146000, 12, false),
	r("T06", "sequential", "single", true, 90, 37000, 12, false),
	r("T06", "sequential", "fanout", true, 53, 49000, 12, false),
	r("T06", "sequential", "subagents", true, 80, 135000, 12, false),
	r("T07", "sequential", "single", false, 101, 43000, 12, true),
	r("T07", "sequential", "fanout", false, 59, 56000, 12, true),
	r("T07", "sequential", "subagents", false, 92, 144000, 12, true),
	r("T08", "sequential", "single", true, 94, 40000, 12, false),
	r("T08", "sequential", "fanout", true, 55, 52000, 12, false),
	r("T08", "sequential", "subagents", true, 83, 139000, 12, false),
	r("T09", "breadth", "single", true, 230, 58000, 24, false),
	r("T09", "breadth", "fanout", true, 126, 72000, 24, false),
	r("T09", "breadth", "subagents", true, 104, 151000, 24, false),
	r("T10", "breadth", "single", false, 251, 62000, 24, true),
	r("T10", "breadth", "fanout", true, 133, 76000, 24, false),
	r("T10", "breadth", "subagents", true, 112, 162000, 24, false),
	r("T11", "breadth", "single", false, 244, 61000, 24, true),
	r("T11", "breadth", "fanout", false, 129, 74000, 24, true),
	r("T11", "breadth", "subagents", true, 109, 158000, 24, false),
	r("T12", "breadth", "single", false, 238, 59000, 24, true),
	r("T12", "breadth", "fanout", false, 131, 77000, 24, false),
	r("T12", "breadth", "subagents", true, 115, 165000, 24, false),
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// Analyze compares every variant with the baseline on the given runs.
// A scope is skipped when its tasks are not budget-matched or incomplete.
func Analyze(runs []Run, rule Rule) Experiment {
	exp := Experiment{Rule: rule, Errors: []string{},
		Note: "teaching run records; the numbers are constructed to show the analysis, not measured"}
	scopes := []struct{ name, kind string }{{"all", ""}, {"sequential", "sequential"}, {"breadth", "breadth"}}
	for _, sc := range scopes {
		s, errs := analyzeScope(sc.name, sc.kind, runs, rule)
		exp.Errors = append(exp.Errors, errs...)
		exp.Scopes = append(exp.Scopes, s)
	}
	return exp
}

func analyzeScope(name, kind string, runs []Run, rule Rule) (Scope, []string) {
	var errs []string
	byTask := map[string]map[string]Run{}
	variants := map[string]bool{}
	for _, x := range runs {
		if kind != "" && x.Kind != kind {
			continue
		}
		if byTask[x.Task] == nil {
			byTask[x.Task] = map[string]Run{}
		}
		if _, dup := byTask[x.Task][x.Variant]; dup {
			errs = append(errs, fmt.Sprintf("%s: task %s has two %s runs", name, x.Task, x.Variant))
		}
		byTask[x.Task][x.Variant] = x
		variants[x.Variant] = true
	}
	// Baseline first, then the others in name order.
	vs := []string{rule.Baseline}
	for _, v := range sorted(variants) {
		if v != rule.Baseline {
			vs = append(vs, v)
		}
	}
	tasks := make([]string, 0, len(byTask))
	for t := range byTask {
		tasks = append(tasks, t)
	}
	sort.Strings(tasks)
	s := Scope{Name: name, Tasks: len(tasks), Choice: rule.Baseline}
	if !variants[rule.Baseline] {
		errs = append(errs, fmt.Sprintf("%s: baseline %s missing", name, rule.Baseline))
		s.Reason = "not comparable: " + errs[len(errs)-1]
		return s, errs
	}
	// Paired comparison needs every variant on every task, with the same budget.
	for _, t := range tasks {
		budget := -1
		for _, v := range vs {
			x, ok := byTask[t][v]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: task %s has no %s run", name, t, v))
				continue
			}
			if budget >= 0 && x.CallBudget != budget {
				errs = append(errs, fmt.Sprintf("%s: task %s budgets differ (%d vs %d)", name, t, budget, x.CallBudget))
			}
			budget = x.CallBudget
		}
	}
	if len(errs) > 0 {
		s.Reason = "not comparable: " + errs[0]
		return s, errs
	}
	if len(tasks) < rule.MinTasks {
		s.Reason = fmt.Sprintf("too few tasks (%d < %d)", len(tasks), rule.MinTasks)
		return s, errs
	}
	base := armFor(rule.Baseline, tasks, byTask, rule.Baseline)
	best := base
	for _, v := range vs {
		a := armFor(v, tasks, byTask, rule.Baseline)
		if v == rule.Baseline {
			a.Decision = "baseline"
			a.LatencyRatio, a.TokenRatio = 1, 1
		} else {
			a.LatencyRatio = round2(a.MeanLatency / base.MeanLatency)
			a.TokenRatio = round2(float64(a.Tokens) / float64(base.Tokens))
			net := a.Wins - a.Losses
			switch {
			case net < 0:
				a.Decision = "reject: loses quality"
			case a.TokenRatio > rule.MaxTokenRatio:
				a.Decision = "reject: token cost"
			case net >= rule.MinNetWins:
				a.Decision = "adopt: quality"
			case a.LatencyRatio <= rule.MaxLatency:
				a.Decision = "adopt: latency"
			default:
				a.Decision = "reject: no clear gain"
			}
			if strings.HasPrefix(a.Decision, "adopt") && (best.Variant == rule.Baseline || a.Correct > best.Correct ||
				(a.Correct == best.Correct && a.Tokens < best.Tokens)) {
				best = a
			}
		}
		s.Arms = append(s.Arms, a)
	}
	s.Choice = best.Variant
	if best.Variant == rule.Baseline {
		s.Reason = "no variant passes the rule; keep the baseline"
	} else {
		s.Reason = fmt.Sprintf("%s: %s, %d/%d correct, token ratio %.2f, latency ratio %.2f",
			best.Variant, best.Decision, best.Correct, best.Tasks, best.TokenRatio, best.LatencyRatio)
	}
	return s, errs
}

func armFor(v string, tasks []string, byTask map[string]map[string]Run, baseline string) Arm {
	a := Arm{Variant: v, Tasks: len(tasks)}
	lat := 0.0
	for _, t := range tasks {
		x, b := byTask[t][v], byTask[t][baseline]
		lat += x.LatencySec
		a.Tokens += x.Tokens
		if x.Correct {
			a.Correct++
		} else {
			a.Failures++
			if x.Located {
				a.Located++
			}
		}
		if x.Correct && !b.Correct {
			a.Wins++
		}
		if !x.Correct && b.Correct {
			a.Losses++
		}
	}
	a.MeanLatency = round2(lat / float64(len(tasks)))
	return a
}

// RunExperiment analyses the teaching runs with the default rule.
func RunExperiment() *Experiment {
	e := Analyze(TeachingRuns, DefaultRule())
	return &e
}
