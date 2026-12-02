package main

import (
	"errors"
	"fmt"
	"time"
)

// t0: the alert of chapter 10 has fired; the coordinator starts delegating.
var t0 = time.Date(2026, 11, 30, 10, 5, 0, 0, time.FixedZone("CST", 8*3600))

const hypothesis = "v1.8.3 lowered the ledger pool limit and caused the 5xx on pay-7, pay-9"

// Observations of chapter 10 (O1-O5), as sub-agents would return them.
var (
	obsErrors = Observation{Tool: "metrics", Query: "error_rate by=instance service=payment-api", Fact: "error_by_instance",
		Text: "O1 pay-7 23.0%, pay-9 22.6%, other 7 <= 0.3%"}
	obsDeploy = Observation{Tool: "deploys", Query: "service=payment-api since=09:30", Fact: "deploy_scope",
		Text: "O2 09:58 v1.8.3 canary to pay-7, pay-9"}
	obsLogs = Observation{Tool: "logs", Query: "ledger timeout", Fact: "log_pattern",
		Text: "O3 37 of 200 sampled errors are ledger timeouts, all from pay-7, pay-9"}
	obsDeps = Observation{Tool: "deps", Query: "ledger", Fact: "dependency_health",
		Text: "O4 ledger server p99 120ms, error rate 0.1%"}
	obsDiff = Observation{Tool: "diff", Query: "v1.8.2..v1.8.3", Fact: "version_diff",
		Text: "O5 ledger client pool limit 50 -> 10"}
)

func ob(ref string, o Observation) Observation { o.Ref = ref; return o }

// Outcome is one scenario in report.json.
type Outcome struct {
	Name       string      `json:"name"`
	Lesson     string      `json:"lesson"`
	Steps      []string    `json:"steps"`
	Assessment *Assessment `json:"assessment"`
	Briefs     []Brief     `json:"briefs"`
	Evidence   []Evidence  `json:"evidence"`
	Claims     []Claim     `json:"claims"`
	Journal    []string    `json:"journal"`
	Violations []string    `json:"violations"`
}

type world struct {
	c     *Clock
	t     *Team
	steps []string
}

func newWorld() *world {
	c := NewClock(t0)
	return &world{c: c, t: NewTeam(c, DefaultPolicy(), hypothesis)}
}

func (w *world) note(format string, a ...any) { w.steps = append(w.steps, fmt.Sprintf(format, a...)) }

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

// standard delegates the three briefs used by most scenarios.
func (w *world) standard() {
	w.delegate("log-agent", "where do the errors come from", []string{"error_by_instance", "log_pattern"}, []string{"metrics", "logs"}, 6)
	w.delegate("release-agent", "what changed and where", []string{"deploy_scope"}, []string{"deploys", "diff"}, 6)
	w.delegate("dep-agent", "is the ledger server healthy", []string{"dependency_health"}, []string{"deps"}, 4)
}

func (w *world) delegate(agent, obj string, facts, tools []string, calls int) {
	b, err := w.t.Delegate(agent, obj, facts, tools, calls, 3*time.Minute)
	if err != nil {
		w.note("delegate %s %v: %s", agent, tools, errText(err))
		return
	}
	w.note("delegate %s to %s %v, %d calls", b.ID, agent, tools, calls)
}

func (w *world) deliver(r Report) error {
	res, err := w.t.Accept(r)
	if err == nil {
		w.note("report %s#%d from %s: %s", r.BriefID, r.Attempt, r.Agent, res)
	} else {
		w.note("report %s#%d from %s: %s", r.BriefID, r.Attempt, r.Agent, errText(err))
	}
	return err
}

func (w *world) close(force bool) {
	a, err := w.t.Close(force)
	if err != nil {
		w.note("close: %s", errText(err))
		return
	}
	w.note("close: verdict %s, %d support sources, naive count of agents says %s", a.Verdict, len(a.SupportSources), a.NaiveVerdict)
}

func (w *world) outcome(name, lesson string) *Outcome {
	s := w.t.Snapshot()
	o := &Outcome{Name: name, Lesson: lesson, Steps: w.steps, Assessment: s.Closed, Briefs: s.Briefs,
		Evidence: s.Evidence, Claims: s.Claims, Journal: s.Journal, Violations: Check(s)}
	if o.Violations == nil {
		o.Violations = []string{}
	}
	return o
}

func logReport(attempt int) Report {
	return Report{BriefID: "B1", Attempt: attempt, Agent: "log-agent", Status: Completed, Calls: 3,
		Observations: []Observation{ob("r1", obsErrors), ob("r2", obsLogs)},
		Findings:     []Finding{{Stance: Supports, Text: "errors and ledger timeouts concentrate on pay-7, pay-9", Evidence: []string{"r1", "r2"}}}}
}

func releaseReport(attempt int, agent string) Report {
	return Report{BriefID: "B2", Attempt: attempt, Agent: agent, Status: Completed, Calls: 2,
		Observations: []Observation{ob("r1", obsDeploy), ob("r2", obsDiff)},
		Findings:     []Finding{{Stance: Supports, Text: "v1.8.3 runs exactly on pay-7, pay-9 and cuts the pool to 10", Evidence: []string{"r1", "r2"}}}}
}

func depReport(attempt int, agent string) Report {
	return Report{BriefID: "B3", Attempt: attempt, Agent: agent, Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", obsDeps)}}
}

func scenarioSplitOK() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(depReport(1, "dep-agent"))
	w.c.Advance(30 * time.Second)
	w.deliver(releaseReport(1, "release-agent"))
	w.c.Advance(50 * time.Second)
	w.deliver(logReport(1))
	w.close(false)
	return w.outcome("split_ok", "three read-only briefs, one ledger; the verdict counts four distinct sources and every required fact is covered")
}

func scenarioCorrelated() *Outcome {
	w := newWorld()
	// Overlapping briefs: both agents may read the release record.
	w.delegate("log-agent", "where do the errors come from", []string{"error_by_instance", "log_pattern"}, []string{"metrics", "logs", "deploys"}, 6)
	w.delegate("release-agent", "what changed and where", []string{"deploy_scope"}, []string{"deploys", "diff"}, 6)
	w.delegate("dep-agent", "is the ledger server healthy", []string{"dependency_health"}, []string{"deps"}, 4)
	w.c.Advance(30 * time.Second)
	w.deliver(depReport(1, "dep-agent"))
	sameRecord := obsDeploy
	sameRecord.Query = "service=payment-api   since=09:30" // different spacing, same query
	w.deliver(Report{BriefID: "B1", Attempt: 1, Agent: "log-agent", Status: Completed, Calls: 3,
		Observations: []Observation{ob("r1", obsErrors), ob("r2", obsLogs), ob("r3", sameRecord)},
		Findings:     []Finding{{Stance: Supports, Text: "v1.8.3 is on the failing instances", Evidence: []string{"r3"}}}})
	w.deliver(Report{BriefID: "B2", Attempt: 1, Agent: "release-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", obsDeploy)},
		Findings:     []Finding{{Stance: Supports, Text: "v1.8.3 canary matches the failing instances", Evidence: []string{"r1"}}}})
	w.close(false)
	return w.outcome("correlated_confirmations", "two agents agree, but both cite the same release record: one source, so the verdict is insufficient while counting agents would say supported")
}

func scenarioTimeout() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(releaseReport(1, "release-agent"))
	w.c.Advance(150 * time.Second) // B3 deadline passes
	w.t.Tick()
	w.note("tick at +3m10s: open briefs past their deadline time out")
	w.deliver(depReport(1, "dep-agent"))
	w.close(false)
	return w.outcome("subagent_timeout", "the dependency brief never reports; support is strong but dependency_health is missing, so the verdict is incomplete, not supported")
}

func scenarioDuplicate() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(logReport(1)) // transport retry
	w.deliver(releaseReport(1, "release-agent"))
	w.deliver(depReport(1, "dep-agent"))
	w.deliver(depReport(1, "dep-agent"))
	w.close(false)
	return w.outcome("duplicate_delivery", "a retried delivery of an accepted report is recognised by brief and attempt; the ledger and claims do not grow")
}

func scenarioStale() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(depReport(1, "dep-agent"))
	w.c.Advance(150 * time.Second)
	w.t.Tick()
	b, err := w.t.Reassign("B2", "release-agent-2", 3*time.Minute)
	w.note("reassign B2 to release-agent-2: attempt %d, %s", b.Attempt, errText(err))
	w.c.Advance(20 * time.Second)
	w.deliver(releaseReport(1, "release-agent")) // the first agent finally answers
	w.deliver(releaseReport(2, "release-agent-2"))
	w.close(false)
	return w.outcome("stale_attempt", "after a timeout the brief is reassigned; the first agent's late report carries attempt 1 and is ignored, so only one answer is merged")
}

func scenarioConflict() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(releaseReport(1, "release-agent"))
	degraded := obsDeps
	degraded.Text = "ledger server error rate 18% since 09:55, before the canary"
	w.deliver(Report{BriefID: "B3", Attempt: 1, Agent: "dep-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", degraded)},
		Findings:     []Finding{{Stance: Refutes, Text: "ledger degraded before the canary started", Evidence: []string{"r1"}}}})
	w.close(false)
	return w.outcome("conflicting_findings", "two agents support, one refutes with its own source; the verdict is contested and goes to synthesis or a person with both sides, not to a majority vote")
}

func scenarioFabricated() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(Report{BriefID: "B2", Attempt: 1, Agent: "release-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", obsDeploy)},
		Findings: []Finding{
			{Stance: Supports, Text: "v1.8.3 cut the pool to 10", Evidence: []string{"r1", "r7"}},
			{Stance: Supports, Text: "the canary matches the failing instances", Evidence: nil},
		}})
	w.deliver(depReport(1, "dep-agent"))
	w.close(false)
	return w.outcome("fabricated_reference", "findings that cite an observation the report does not contain, or nothing at all, are dropped; the observations themselves still enter the ledger")
}

func scenarioOutOfScope() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(releaseReport(1, "release-agent"))
	w.deliver(Report{BriefID: "B3", Attempt: 1, Agent: "dep-agent", Status: Completed, Calls: 2,
		Observations: []Observation{ob("r1", obsDeps), ob("r2", obsLogs)}})
	b, err := w.t.Reassign("B3", "dep-agent", 2*time.Minute)
	w.note("reassign B3: attempt %d, %s", b.Attempt, errText(err))
	w.deliver(depReport(2, "dep-agent"))
	w.close(false)
	return w.outcome("out_of_scope_tool", "a report with an observation from a tool outside the brief is rejected as a whole; a reassigned attempt that stays in scope is accepted")
}

func scenarioWriteProposal() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	r := releaseReport(1, "release-agent")
	r.Proposals = []Action{{Tool: "rollback", Args: "service=payment-api,version=v1.8.3"}}
	w.deliver(r)
	w.deliver(depReport(1, "dep-agent"))
	w.close(false)
	return w.outcome("write_proposal", "a sub-agent that proposes a rollback breaks the read-only contract; the report is rejected, deploy_scope stays missing, and the rollback can only come from the task owner's approval path")
}

func scenarioLimits() *Outcome {
	w := newWorld()
	w.delegate("fixer-agent", "roll back if needed", []string{"deploy_scope"}, []string{"deploys", "rollback"}, 4)
	w.standard()
	w.delegate("extra-agent", "double-check everything", []string{"log_pattern"}, []string{"logs"}, 4)
	w.c.Advance(40 * time.Second)
	over := logReport(1)
	over.Calls = 9
	w.deliver(over)
	b, err := w.t.Reassign("B1", "log-agent", 2*time.Minute)
	w.note("reassign B1: attempt %d, %s", b.Attempt, errText(err))
	w.deliver(Report{BriefID: "B1", Attempt: 2, Agent: "log-agent", Status: Failed, Calls: 6,
		Observations: []Observation{ob("r1", obsErrors)}})
	_, err = w.t.Reassign("B1", "log-agent", 2*time.Minute)
	w.note("reassign B1 again: %s", errText(err))
	w.deliver(releaseReport(1, "release-agent"))
	w.deliver(depReport(1, "dep-agent"))
	w.close(false)
	return w.outcome("limits", "a write tool cannot be delegated, a fourth brief exceeds the brief limit, an over-budget report is rejected, and a brief gets at most two attempts")
}

func scenarioForceClose() *Outcome {
	w := newWorld()
	w.standard()
	w.c.Advance(40 * time.Second)
	w.deliver(logReport(1))
	w.deliver(releaseReport(1, "release-agent"))
	w.close(false) // B3 still open and before its deadline
	w.note("the on-call engineer needs an answer now")
	w.close(true)
	err := w.deliver(depReport(1, "dep-agent"))
	if !errors.Is(err, ErrClosed) {
		w.note("unexpected: report after close was not refused")
	}
	return w.outcome("force_close", "the coordinator may stop waiting; open briefs become timed out, the verdict says what is missing, and later reports are refused")
}

var Scenarios = []func() *Outcome{
	scenarioSplitOK, scenarioCorrelated, scenarioTimeout, scenarioDuplicate, scenarioStale,
	scenarioConflict, scenarioFabricated, scenarioOutOfScope, scenarioWriteProposal, scenarioLimits, scenarioForceClose,
}
