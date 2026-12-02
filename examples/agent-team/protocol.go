package main

import (
	"sort"
	"strings"
	"time"
)

// Tool is one entry of the tool catalog. Only read-only tools may be
// delegated to a sub-agent; write actions stay with the task owner
// (the approval path of chapter 12).
type Tool struct {
	Name     string
	ReadOnly bool
}

// Catalog is the teaching tool catalog of the alert assistant.
var Catalog = map[string]Tool{
	"metrics":  {Name: "metrics", ReadOnly: true},
	"logs":     {Name: "logs", ReadOnly: true},
	"deploys":  {Name: "deploys", ReadOnly: true},
	"diff":     {Name: "diff", ReadOnly: true},
	"deps":     {Name: "deps", ReadOnly: true},
	"rollback": {Name: "rollback", ReadOnly: false},
}

// RequiredFacts are the facts chapter 10 requires before a conclusion.
var RequiredFacts = []string{"error_by_instance", "deploy_scope", "log_pattern", "dependency_health"}

// BriefStatus is the lifecycle of one delegated sub-task.
type BriefStatus string

const (
	Open      BriefStatus = "open"
	Completed BriefStatus = "completed"
	Partial   BriefStatus = "partial"
	Failed    BriefStatus = "failed"
	TimedOut  BriefStatus = "timed_out"
	Rejected  BriefStatus = "rejected"
)

// Terminal reports whether no report of the current attempt can change the brief.
func (s BriefStatus) Terminal() bool { return s != Open }

// Accepted reports whether a report of the current attempt was merged.
func (s BriefStatus) Accepted() bool { return s == Completed || s == Partial || s == Failed }

// Brief is the delegation contract: objective, the facts it should cover,
// the tools it may use, its call budget and deadline. Attempt changes on
// every reassignment, so reports of an earlier attempt can be told apart.
type Brief struct {
	ID        string      `json:"id"`
	Agent     string      `json:"agent"`
	Objective string      `json:"objective"`
	Facts     []string    `json:"facts"`
	Tools     []string    `json:"tools"`
	MaxCalls  int         `json:"max_calls"`
	Deadline  time.Time   `json:"deadline"`
	Attempt   int         `json:"attempt"`
	Status    BriefStatus `json:"status"`
	Calls     int         `json:"calls"` // calls of the accepted report
	Note      string      `json:"note,omitempty"`
}

func (b *Brief) allows(tool string) bool {
	for _, t := range b.Tools {
		if t == tool {
			return true
		}
	}
	return false
}

// Observation is one tool result inside a report. Ref is local to the
// report; the ledger identifies evidence by Source.
type Observation struct {
	Ref   string `json:"ref"`
	Tool  string `json:"tool"`
	Query string `json:"query"`
	Fact  string `json:"fact"`
	Text  string `json:"text"`
}

// Source is the identity of the underlying fact: the same tool with the
// same normalized query is one source, however many agents ran it.
func (o Observation) Source() string {
	return o.Tool + "(" + strings.Join(strings.Fields(o.Query), " ") + ")"
}

// Stance of a finding toward the hypothesis.
type Stance string

const (
	Supports Stance = "supports"
	Refutes  Stance = "refutes"
)

// Finding is a claim about the hypothesis with the observations behind it.
type Finding struct {
	Stance   Stance   `json:"stance"`
	Text     string   `json:"text"`
	Evidence []string `json:"evidence"` // refs inside the same report
}

// Action is a proposed side effect. Sub-agents are read-only, so any
// proposal inside a report is a protocol violation.
type Action struct {
	Tool string `json:"tool"`
	Args string `json:"args"`
}

// Report is what a sub-agent returns for one attempt of one brief.
type Report struct {
	BriefID      string        `json:"brief_id"`
	Attempt      int           `json:"attempt"`
	Agent        string        `json:"agent"`
	Status       BriefStatus   `json:"status"` // completed, partial or failed
	Calls        int           `json:"calls"`
	Observations []Observation `json:"observations"`
	Findings     []Finding     `json:"findings"`
	Proposals    []Action      `json:"proposals,omitempty"`
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
