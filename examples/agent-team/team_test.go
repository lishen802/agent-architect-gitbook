package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func byName(t *testing.T, name string) *Outcome {
	t.Helper()
	for _, f := range Scenarios {
		if o := f(); o.Name == name {
			return o
		}
	}
	t.Fatalf("no scenario %s", name)
	return nil
}

func TestScenariosKeepInvariants(t *testing.T) {
	for _, f := range Scenarios {
		o := f()
		if len(o.Violations) > 0 {
			t.Errorf("%s: %v", o.Name, o.Violations)
		}
		if o.Assessment == nil {
			t.Errorf("%s: team not closed", o.Name)
		}
	}
}

func TestScenarioVerdicts(t *testing.T) {
	want := map[string][2]string{ // verdict, naive verdict
		"split_ok":                 {"supported", "supported"},
		"correlated_confirmations": {"insufficient", "supported"},
		"subagent_timeout":         {"incomplete", "supported"},
		"duplicate_delivery":       {"supported", "supported"},
		"stale_attempt":            {"supported", "supported"},
		"conflicting_findings":     {"contested", "supported"},
		"fabricated_reference":     {"supported", "insufficient"},
		"out_of_scope_tool":        {"supported", "supported"},
		"write_proposal":           {"incomplete", "insufficient"},
		"limits":                   {"incomplete", "insufficient"},
		"force_close":              {"incomplete", "supported"},
	}
	if len(want) != len(Scenarios) {
		t.Fatalf("expected %d scenarios, have %d", len(want), len(Scenarios))
	}
	for _, f := range Scenarios {
		o := f()
		w, ok := want[o.Name]
		if !ok {
			t.Errorf("unexpected scenario %s", o.Name)
			continue
		}
		if o.Assessment.Verdict != w[0] || o.Assessment.NaiveVerdict != w[1] {
			t.Errorf("%s: verdict %s/%s, want %s/%s", o.Name, o.Assessment.Verdict, o.Assessment.NaiveVerdict, w[0], w[1])
		}
	}
}

func TestReportJSONMatchesProgram(t *testing.T) {
	got, err := RenderReport()
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, file) {
		t.Fatal("report.json is stale; run `go run . > report.json`")
	}
}

// ---- helpers for focused tests -------------------------------------------

func team(p Policy) (*Clock, *Team) {
	c := NewClock(t0)
	return c, NewTeam(c, p, hypothesis)
}

func mustDelegate(t *testing.T, tm *Team, agent string, tools []string, calls int) Brief {
	t.Helper()
	b, err := tm.Delegate(agent, "obj", nil, tools, calls, 3*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func three(t *testing.T, tm *Team) {
	mustDelegate(t, tm, "log-agent", []string{"metrics", "logs"}, 6)
	mustDelegate(t, tm, "release-agent", []string{"deploys", "diff"}, 6)
	mustDelegate(t, tm, "dep-agent", []string{"deps"}, 4)
}

func noViolations(t *testing.T, tm *Team) {
	t.Helper()
	if v := Check(tm.Snapshot()); len(v) > 0 {
		t.Fatal(v)
	}
}

// ---- ledger and sources ------------------------------------------------------

func TestSameQueryFromTwoAgentsIsOneSource(t *testing.T) {
	o := byName(t, "correlated_confirmations")
	a := o.Assessment
	if len(a.SupportSources) != 1 || a.SupportSources[0] != "deploys(service=payment-api since=09:30)" {
		t.Fatalf("support sources %v", a.SupportSources)
	}
	if len(a.AgreeingAgents) != 2 {
		t.Fatalf("agreeing agents %v", a.AgreeingAgents)
	}
	var seen []string
	for _, e := range o.Evidence {
		if e.Fact == "deploy_scope" {
			seen = e.SeenBy
		}
	}
	if strings.Join(seen, ",") != "B1#1,B2#1" {
		t.Fatalf("release record seen by %v", seen)
	}
	if len(o.Evidence) != 4 {
		t.Fatalf("want 4 ledger entries, got %d", len(o.Evidence))
	}
}

func TestDuplicateDeliveryChangesNothing(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	if res, err := tm.Accept(logReport(1)); err != nil || res != "accepted" {
		t.Fatal(res, err)
	}
	before := tm.Snapshot()
	res, err := tm.Accept(logReport(1))
	if err != nil || res != "duplicate" {
		t.Fatalf("second delivery: %q %v", res, err)
	}
	after := tm.Snapshot()
	if len(after.Evidence) != len(before.Evidence) || len(after.Claims) != len(before.Claims) {
		t.Fatal("duplicate grew the ledger")
	}
	if len(after.Evidence[0].SeenBy) != 1 {
		t.Fatalf("seen by %v", after.Evidence[0].SeenBy)
	}
}

func TestSameSourceTwiceInOneReportIsSeenOnce(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	r := logReport(1)
	r.Observations = append(r.Observations, ob("r3", obsErrors))
	if _, err := tm.Accept(r); err != nil {
		t.Fatal(err)
	}
	s := tm.Snapshot()
	if len(s.Evidence) != 2 || len(s.Evidence[0].SeenBy) != 1 {
		t.Fatalf("evidence %+v", s.Evidence)
	}
	noViolations(t, tm)
}

func TestFindingsMustCiteTheirOwnObservations(t *testing.T) {
	o := byName(t, "fabricated_reference")
	for _, c := range o.Claims {
		if c.Brief == "B2" {
			t.Fatalf("fabricated claim merged: %+v", c)
		}
	}
	found := false
	for _, e := range o.Evidence {
		if e.Fact == "deploy_scope" {
			found = true
		}
	}
	if !found {
		t.Fatal("observations of the report should still enter the ledger")
	}
	dropped := 0
	for _, j := range o.Journal {
		if strings.Contains(j, "dropped") {
			dropped++
		}
	}
	if dropped != 2 {
		t.Fatalf("want 2 dropped findings, journal %v", o.Journal)
	}
}

func TestFindingMayNotCiteAnotherReportsObservation(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	if _, err := tm.Accept(logReport(1)); err != nil {
		t.Fatal(err)
	}
	// r1 exists in B1's report but not in this one.
	r := Report{BriefID: "B2", Attempt: 1, Agent: "release-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r2", obsDeploy)},
		Findings:     []Finding{{Stance: Supports, Text: "x", Evidence: []string{"r1"}}}}
	if _, err := tm.Accept(r); err != nil {
		t.Fatal(err)
	}
	for _, c := range tm.Snapshot().Claims {
		if c.Brief == "B2" {
			t.Fatalf("claim citing another report merged: %+v", c)
		}
	}
}

func TestUnknownStanceIsDropped(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	r := logReport(1)
	r.Findings[0].Stance = "maybe"
	tm.Accept(r)
	if n := len(tm.Snapshot().Claims); n != 0 {
		t.Fatalf("claims %d", n)
	}
}

// ---- report checks -------------------------------------------------------------

func TestReportRejections(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Report)
		err  error
	}{
		{"proposal", func(r *Report) { r.Proposals = []Action{{Tool: "rollback"}} }, ErrWriteProposal},
		{"wrong agent", func(r *Report) { r.Agent = "imposter" }, ErrWrongAgent},
		{"bad fact", func(r *Report) { r.Observations[0].Fact = "deploy_scope" }, ErrBadFact},
		{"out of scope", func(r *Report) { r.Observations = append(r.Observations, ob("r3", obsDeps)); r.Calls = 3 }, ErrOutOfScope},
		{"over budget", func(r *Report) { r.Calls = 7 }, ErrOverBudget},
		{"more observations than calls", func(r *Report) { r.Calls = 1 }, ErrOverBudget},
		{"duplicate ref", func(r *Report) { r.Observations[1].Ref = "r1" }, ErrMalformed},
		{"empty ref", func(r *Report) { r.Observations[1].Ref = "" }, ErrMalformed},
		{"bad status", func(r *Report) { r.Status = Open }, ErrBadStatus},
	}
	for _, tc := range cases {
		_, tm := team(DefaultPolicy())
		three(t, tm)
		r := logReport(1)
		tc.mod(&r)
		_, err := tm.Accept(r)
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.err)
			continue
		}
		s := tm.Snapshot()
		if s.Briefs[0].Status != Rejected || len(s.Evidence) != 0 || len(s.Claims) != 0 {
			t.Errorf("%s: rejected report left state %+v", tc.name, s.Briefs[0])
		}
		noViolations(t, tm)
	}
}

func TestCallsEqualToBudgetAccepted(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	r := logReport(1)
	r.Calls = 6
	if _, err := tm.Accept(r); err != nil {
		t.Fatal(err)
	}
}

func TestDeadlineBoundary(t *testing.T) {
	c, tm := team(DefaultPolicy())
	three(t, tm)
	c.Advance(3*time.Minute - time.Second)
	if _, err := tm.Accept(logReport(1)); err != nil {
		t.Fatalf("one second before deadline: %v", err)
	}
	c.Advance(time.Second)
	if _, err := tm.Accept(releaseReport(1, "release-agent")); !errors.Is(err, ErrLate) {
		t.Fatalf("at deadline: %v", err)
	}
	if s := tm.Snapshot(); s.Briefs[1].Status != TimedOut {
		t.Fatalf("status %s", s.Briefs[1].Status)
	}
	noViolations(t, tm)
}

func TestStaleAttemptIgnored(t *testing.T) {
	o := byName(t, "stale_attempt")
	for _, c := range o.Claims {
		if c.Brief == "B2" && (c.Attempt != 2 || c.Agent != "release-agent-2") {
			t.Fatalf("claim from stale attempt: %+v", c)
		}
	}
	found := false
	for _, s := range o.Steps {
		if strings.Contains(s, "B2#1") && strings.Contains(s, ErrStaleAttempt.Error()) {
			found = true
		}
	}
	if !found {
		t.Fatal(o.Steps)
	}
}

func TestStaleAttemptAfterReassignDirect(t *testing.T) {
	c, tm := team(DefaultPolicy())
	three(t, tm)
	c.Advance(4 * time.Minute)
	if _, err := tm.Reassign("B1", "log-agent-2", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.Accept(logReport(1)); !errors.Is(err, ErrStaleAttempt) {
		t.Fatalf("stale: %v", err)
	}
	if len(tm.Snapshot().Evidence) != 0 {
		t.Fatal("stale report merged")
	}
	noViolations(t, tm)
}

func TestUnknownBrief(t *testing.T) {
	_, tm := team(DefaultPolicy())
	r := logReport(1)
	r.BriefID = "B9"
	if _, err := tm.Accept(r); !errors.Is(err, ErrUnknownBrief) {
		t.Fatal(err)
	}
	if _, err := tm.Reassign("B9", "x", time.Minute); !errors.Is(err, ErrUnknownBrief) {
		t.Fatal(err)
	}
}

func TestFutureAttemptRejected(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	if _, err := tm.Accept(logReport(2)); !errors.Is(err, ErrStaleAttempt) {
		t.Fatalf("future attempt: %v", err)
	}
	s := tm.Snapshot()
	if len(s.Evidence) != 0 {
		t.Fatal("future attempt merged")
	}
	if s.Briefs[0].Status != Open {
		t.Fatalf("stale future report should leave the brief open, got %s", s.Briefs[0].Status)
	}
	noViolations(t, tm)
}

func TestSameSourceKeepsFirstText(t *testing.T) {
	_, tm := team(DefaultPolicy())
	mustDelegate(t, tm, "log-agent", []string{"metrics"}, 4)
	mustDelegate(t, tm, "also-metrics", []string{"metrics"}, 4)
	mustDelegate(t, tm, "dep-agent", []string{"deps"}, 4)
	first, second := obsErrors, obsErrors
	first.Text = "FIRST pay-7 23.0%"
	second.Text = "SECOND different wording"
	if _, err := tm.Accept(Report{BriefID: "B1", Attempt: 1, Agent: "log-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", first)},
		Findings:     []Finding{{Stance: Supports, Text: "errors on pay-7", Evidence: []string{"r1"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.Accept(Report{BriefID: "B2", Attempt: 1, Agent: "also-metrics", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", second)},
		Findings:     []Finding{{Stance: Supports, Text: "same query, other wording", Evidence: []string{"r1"}}}}); err != nil {
		t.Fatal(err)
	}
	s := tm.Snapshot()
	if len(s.Evidence) != 1 {
		t.Fatalf("want 1 evidence, got %d", len(s.Evidence))
	}
	e := s.Evidence[0]
	if e.Text != first.Text || e.Fact != first.Fact {
		t.Fatalf("kept %+v", e)
	}
	if strings.Join(e.SeenBy, ",") != "B1#1,B2#1" {
		t.Fatalf("seen by %v", e.SeenBy)
	}
	logged := false
	for _, j := range s.Journal {
		if strings.Contains(j, "keeping first fact and text") {
			logged = true
		}
	}
	if !logged {
		t.Fatalf("conflict not logged: %v", s.Journal)
	}
	noViolations(t, tm)
}

func TestSourceEscapesSeparators(t *testing.T) {
	a := Observation{Tool: "logs", Query: "foo) bar(baz"}
	b := Observation{Tool: "logs(foo) bar", Query: "baz"}
	if a.Source() == b.Source() {
		t.Fatalf("parenthesis collision: %s", a.Source())
	}
	c := Observation{Tool: "deploys", Query: "service=payment-api   since=09:30"}
	d := Observation{Tool: "deploys", Query: "service=payment-api since=09:30"}
	if c.Source() != d.Source() {
		t.Fatalf("whitespace should still normalize: %s vs %s", c.Source(), d.Source())
	}
	e := Observation{Tool: "logs", Query: "a%29 b"}
	f := Observation{Tool: "logs", Query: "a) b"}
	if e.Source() == f.Source() {
		t.Fatalf("percent collision: %s", e.Source())
	}
}

func TestDefaultTeamCallLimit(t *testing.T) {
	_, tm := team(DefaultPolicy())
	mustDelegate(t, tm, "a", []string{"logs"}, 12)
	mustDelegate(t, tm, "b", []string{"deploys"}, 12) // exactly the default 24
	if _, err := tm.Delegate("c", "o", nil, []string{"deps"}, 1, time.Minute); !errors.Is(err, ErrTeamBudget) {
		t.Fatalf("one extra call at default limit 24: %v", err)
	}
	noViolations(t, tm)
}

// ---- delegation limits -------------------------------------------------------

func TestDelegateLimits(t *testing.T) {
	_, tm := team(DefaultPolicy())
	if _, err := tm.Delegate("fixer", "o", nil, []string{"deploys", "rollback"}, 2, time.Minute); !errors.Is(err, ErrWriteTool) {
		t.Fatalf("write tool: %v", err)
	}
	if _, err := tm.Delegate("ghost", "o", nil, []string{"shell"}, 2, time.Minute); !errors.Is(err, ErrWriteTool) {
		t.Fatalf("unknown tool: %v", err)
	}
	if _, err := tm.Delegate("zero", "o", nil, []string{"logs"}, 0, time.Minute); !errors.Is(err, ErrTeamBudget) {
		t.Fatalf("zero budget: %v", err)
	}
	three(t, tm)
	if _, err := tm.Delegate("extra", "o", nil, []string{"logs"}, 1, time.Minute); !errors.Is(err, ErrTooManyBriefs) {
		t.Fatalf("fourth brief: %v", err)
	}
	noViolations(t, tm)
}

func TestTeamBudget(t *testing.T) {
	p := DefaultPolicy()
	p.TeamCalls = 12
	c, tm := team(p)
	mustDelegate(t, tm, "a", []string{"logs"}, 6)
	mustDelegate(t, tm, "b", []string{"deps"}, 6) // exactly at the limit
	if _, err := tm.Delegate("c", "o", nil, []string{"metrics"}, 1, time.Minute); !errors.Is(err, ErrTeamBudget) {
		t.Fatalf("over team budget: %v", err)
	}
	c.Advance(4 * time.Minute)
	if _, err := tm.Reassign("B1", "a2", time.Minute); !errors.Is(err, ErrTeamBudget) {
		t.Fatalf("reassign over budget: %v", err)
	}
	noViolations(t, tm)
}

func TestReassignRules(t *testing.T) {
	c, tm := team(DefaultPolicy())
	three(t, tm)
	tm.Accept(logReport(1))
	if _, err := tm.Reassign("B1", "x", time.Minute); !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("completed brief: %v", err)
	}
	if _, err := tm.Reassign("B2", "x", time.Minute); !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("open brief: %v", err)
	}
	c.Advance(4 * time.Minute)
	b, err := tm.Reassign("B2", "x", time.Minute)
	if err != nil || b.Attempt != 2 || b.Status != Open {
		t.Fatalf("timed out brief: %+v %v", b, err)
	}
	if s := tm.Snapshot(); s.Reserved != 22 {
		t.Fatalf("reserved %d, want 22", s.Reserved)
	}
	c.Advance(2 * time.Minute)
	if _, err := tm.Reassign("B2", "y", time.Minute); !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("third attempt: %v", err)
	}
	noViolations(t, tm)
}

func TestFailedReportCanBeReassigned(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	r := logReport(1)
	r.Status = Failed
	r.Findings = nil
	tm.Accept(r)
	b, err := tm.Reassign("B1", "log-agent-2", time.Minute)
	if err != nil || b.Attempt != 2 {
		t.Fatal(b, err)
	}
	r2 := logReport(2)
	r2.Agent = "log-agent-2"
	if _, err := tm.Accept(r2); err != nil {
		t.Fatal(err)
	}
	s := tm.Snapshot()
	if strings.Join(s.Evidence[0].SeenBy, ",") != "B1#1,B1#2" {
		t.Fatalf("seen by %v", s.Evidence[0].SeenBy)
	}
	noViolations(t, tm)
}

// ---- closing and verdicts ------------------------------------------------------

func TestCloseWaitsUnlessForced(t *testing.T) {
	_, tm := team(DefaultPolicy())
	three(t, tm)
	if _, err := tm.Close(false); !errors.Is(err, ErrStillOpen) {
		t.Fatalf("close with open briefs: %v", err)
	}
	a, err := tm.Close(true)
	if err != nil || a.Verdict != "incomplete" || len(a.Missing) != 4 {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err := tm.Accept(logReport(1)); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := tm.Delegate("x", "o", nil, []string{"logs"}, 1, time.Minute); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := tm.Reassign("B1", "x", time.Minute); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	again, _ := tm.Close(false)
	if again.Verdict != a.Verdict {
		t.Fatal("close is not stable")
	}
	noViolations(t, tm)
}

func TestCloseAfterDeadlineExpiresOpenBriefs(t *testing.T) {
	c, tm := team(DefaultPolicy())
	three(t, tm)
	tm.Accept(logReport(1))
	c.Advance(3 * time.Minute)
	a, err := tm.Close(false)
	if err != nil {
		t.Fatalf("close after every deadline: %v", err)
	}
	if a.Briefs["B2"] != TimedOut || a.Briefs["B3"] != TimedOut {
		t.Fatalf("%v", a.Briefs)
	}
	noViolations(t, tm)
}

func assess(t *testing.T, reports ...Report) Assessment {
	t.Helper()
	_, tm := team(DefaultPolicy())
	three(t, tm)
	for _, r := range reports {
		if _, err := tm.Accept(r); err != nil {
			t.Fatal(err)
		}
	}
	a, err := tm.Close(true)
	if err != nil {
		t.Fatal(err)
	}
	noViolations(t, tm)
	return a
}

func TestVerdictRules(t *testing.T) {
	refute := Report{BriefID: "B3", Attempt: 1, Agent: "dep-agent", Status: Completed, Calls: 1,
		Observations: []Observation{ob("r1", obsDeps)},
		Findings:     []Finding{{Stance: Refutes, Text: "ledger degraded", Evidence: []string{"r1"}}}}
	// Exactly MinSources distinct sources, all facts: supported.
	twoSources := releaseReport(1, "release-agent")
	twoSources.Findings[0].Evidence = []string{"r1", "r2"}
	logsOnly := logReport(1)
	logsOnly.Findings = nil
	if a := assess(t, logsOnly, twoSources, depReport(1, "dep-agent")); a.Verdict != "supported" || len(a.SupportSources) != 2 {
		t.Fatalf("two sources: %+v", a)
	}
	// One source with all facts: insufficient.
	oneSource := releaseReport(1, "release-agent")
	oneSource.Findings[0].Evidence = []string{"r1"}
	if a := assess(t, logsOnly, oneSource, depReport(1, "dep-agent")); a.Verdict != "insufficient" {
		t.Fatalf("one source: %+v", a)
	}
	// Conflict wins over missing facts: a contested question goes to a person either way.
	if a := assess(t, releaseReport(1, "release-agent"), refute); a.Verdict != "contested" || len(a.Missing) != 2 {
		t.Fatalf("contested with missing: %+v", a)
	}
	// Only refutation: refuted.
	if a := assess(t, logsOnly, refute); a.Verdict != "refuted" {
		t.Fatalf("refuted: %+v", a)
	}
}

// ---- concurrency ---------------------------------------------------------------

func TestConcurrentDeliveries(t *testing.T) {
	for round := 0; round < 20; round++ {
		_, tm := team(DefaultPolicy())
		three(t, tm)
		reports := []Report{logReport(1), releaseReport(1, "release-agent"), depReport(1, "dep-agent")}
		var wg sync.WaitGroup
		var mu sync.Mutex
		count := map[string]int{}
		for i := 0; i < 30; i++ {
			for _, r := range reports {
				wg.Add(1)
				go func(r Report) {
					defer wg.Done()
					res, err := tm.Accept(r)
					if err != nil {
						t.Error(err)
						return
					}
					mu.Lock()
					count[res]++
					mu.Unlock()
					_ = tm.Snapshot()
				}(r)
			}
		}
		wg.Wait()
		if count["accepted"] != 3 || count["duplicate"] != 87 {
			t.Fatalf("round %d: %v", round, count)
		}
		a, _ := tm.Close(false)
		if a.Verdict != "supported" {
			t.Fatal(a.Verdict)
		}
		noViolations(t, tm)
	}
}

// ---- the checker itself ----------------------------------------------------------

func TestCheckerCatchesBrokenStates(t *testing.T) {
	base := func() Snapshot {
		_, tm := team(DefaultPolicy())
		three(t, tm)
		tm.Accept(logReport(1))
		tm.Accept(releaseReport(1, "release-agent"))
		tm.Accept(depReport(1, "dep-agent"))
		tm.Close(false)
		return tm.Snapshot()
	}
	breaks := map[string]func(*Snapshot){
		"I1":          func(s *Snapshot) { s.Evidence[1].Source = s.Evidence[0].Source },
		"I1 id":       func(s *Snapshot) { s.Evidence[1].ID = "E9" },
		"I1 seen":     func(s *Snapshot) { s.Evidence[0].SeenBy = []string{"B3#2"} },
		"I2":          func(s *Snapshot) { s.Claims[0].Evidence = []string{"E99"} },
		"I2 own":      func(s *Snapshot) { s.Claims[0].Evidence = []string{"E5"} },
		"I3":          func(s *Snapshot) { s.Briefs[0].Tools = append(s.Briefs[0].Tools, "rollback") },
		"I3 calls":    func(s *Snapshot) { s.Briefs[0].Calls = 7 },
		"I3 reserve":  func(s *Snapshot) { s.Reserved = 99 },
		"I3 mismatch": func(s *Snapshot) { s.Reserved-- },
		"I3 briefs":   func(s *Snapshot) { s.Briefs = append(s.Briefs, Brief{ID: "B4", Status: Open, Attempt: 1}) },
		"I4":          func(s *Snapshot) { s.Closed.Verdict = "contested" },
		"I4 open":     func(s *Snapshot) { s.Briefs[2].Status = Open },
		"I4 counts":   func(s *Snapshot) { s.Closed.SupportSources = s.Closed.SupportSources[:1] },
		"I5":          func(s *Snapshot) { s.Accepted = s.Accepted[:2] },
	}
	if v := Check(base()); len(v) > 0 {
		t.Fatal(v)
	}
	for name, brk := range breaks {
		s := base()
		brk(&s)
		v := Check(s)
		prefix := strings.Fields(name)[0]
		ok := false
		for _, m := range v {
			if strings.HasPrefix(m, prefix) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s not caught: %v", name, v)
		}
	}
}

// ---- experiment ------------------------------------------------------------------

func scope(e Experiment, name string) Scope {
	for _, s := range e.Scopes {
		if s.Name == name {
			return s
		}
	}
	return Scope{}
}

func arm(s Scope, v string) Arm {
	for _, a := range s.Arms {
		if a.Variant == v {
			return a
		}
	}
	return Arm{}
}

func TestExperimentChoices(t *testing.T) {
	e := Analyze(TeachingRuns, DefaultRule())
	if len(e.Errors) != 0 {
		t.Fatal(e.Errors)
	}
	want := map[string]string{"all": "fanout", "sequential": "fanout", "breadth": "subagents"}
	for name, choice := range want {
		if s := scope(e, name); s.Choice != choice {
			t.Errorf("%s: choice %s (%s), want %s", name, s.Choice, s.Reason, choice)
		}
	}
	seq := scope(e, "sequential")
	if a := arm(seq, "subagents"); a.Decision != "reject: loses quality" || a.Losses != 1 || a.Wins != 0 {
		t.Errorf("sequential subagents %+v", a)
	}
	all := scope(e, "all")
	if a := arm(all, "subagents"); a.Decision != "reject: token cost" || a.TokenRatio != 3.12 || a.Wins != 3 || a.Losses != 1 {
		t.Errorf("all subagents %+v", a)
	}
	br := scope(e, "breadth")
	if a := arm(br, "subagents"); a.Decision != "adopt: quality" || a.Correct != 4 || a.LatencyRatio != 0.46 {
		t.Errorf("breadth subagents %+v", a)
	}
	if a := arm(br, "fanout"); a.Decision != "adopt: latency" {
		t.Errorf("breadth fanout %+v", a)
	}
	if a := arm(seq, "single"); a.Decision != "baseline" || a.TokenRatio != 1 || a.Failures != 2 || a.Located != 2 {
		t.Errorf("baseline %+v", a)
	}
	if a := arm(seq, "subagents"); a.Failures != 3 || a.Located != 1 {
		t.Errorf("diagnosability %+v", a)
	}
	if seq.Arms[0].Variant != "single" {
		t.Errorf("baseline should come first: %+v", seq.Arms)
	}
}

func TestExperimentThresholdBoundaries(t *testing.T) {
	rule := DefaultRule()
	rule.MinNetWins = 3 // breadth subagents have exactly 3 net wins
	if a := arm(scope(Analyze(TeachingRuns, rule), "breadth"), "subagents"); a.Decision != "adopt: quality" {
		t.Errorf("net wins at threshold: %+v", a)
	}
	rule = DefaultRule()
	rule.MaxLatency = 0.58 // sequential fanout ratio is exactly 0.58
	if a := arm(scope(Analyze(TeachingRuns, rule), "sequential"), "fanout"); a.Decision != "adopt: latency" {
		t.Errorf("latency at threshold: %+v", a)
	}
	rule.MaxLatency = 0.57
	if s := scope(Analyze(TeachingRuns, rule), "sequential"); arm(s, "fanout").Decision != "reject: no clear gain" || s.Choice != "single" {
		t.Errorf("latency below threshold: %+v", s)
	}
	rule = DefaultRule()
	rule.MaxTokenRatio = 3.12 // all-scope subagents ratio is exactly 3.12
	if a := arm(scope(Analyze(TeachingRuns, rule), "all"), "subagents"); a.Decision != "adopt: quality" {
		t.Errorf("token ratio at threshold: %+v", a)
	}
	rule = DefaultRule()
	rule.MinTasks = 5
	if s := scope(Analyze(TeachingRuns, rule), "breadth"); s.Choice != "single" || !strings.HasPrefix(s.Reason, "too few tasks") {
		t.Errorf("min tasks: %+v", s)
	}
	rule.MinTasks = 4
	if s := scope(Analyze(TeachingRuns, rule), "breadth"); s.Choice != "subagents" {
		t.Errorf("min tasks at threshold: %+v", s)
	}
}

func TestExperimentRefusesUnmatchedRuns(t *testing.T) {
	mod := func(f func([]Run) []Run) Experiment {
		runs := append([]Run(nil), TeachingRuns...)
		return Analyze(f(runs), DefaultRule())
	}
	e := mod(func(r []Run) []Run { r[2].CallBudget = 30; return r }) // T01 subagents gets more calls
	if len(e.Errors) == 0 || !strings.Contains(scope(e, "sequential").Reason, "budgets differ") || scope(e, "sequential").Choice != "single" {
		t.Errorf("budget mismatch: %+v", scope(e, "sequential"))
	}
	if scope(e, "breadth").Choice != "subagents" {
		t.Error("an unmatched task should only block its own scopes")
	}
	e = mod(func(r []Run) []Run { return r[:len(r)-1] }) // T12 subagents missing
	if !strings.Contains(scope(e, "breadth").Reason, "has no subagents run") {
		t.Errorf("missing run: %+v", scope(e, "breadth"))
	}
	e = mod(func(r []Run) []Run { return append(r, r[0]) })
	if !strings.Contains(scope(e, "sequential").Reason, "two single runs") {
		t.Errorf("duplicate run: %+v", scope(e, "sequential"))
	}
	rule := DefaultRule()
	rule.Baseline = "none"
	if s := scope(Analyze(TeachingRuns, rule), "all"); !strings.Contains(s.Reason, "baseline none missing") {
		t.Errorf("missing baseline: %+v", s)
	}
}

func TestBestAdoptedVariantPrefersQualityThenTokens(t *testing.T) {
	// On breadth both variants are adopted; the one with more correct tasks wins.
	s := scope(Analyze(TeachingRuns, DefaultRule()), "breadth")
	if s.Choice != "subagents" {
		t.Fatal(s)
	}
	// Equal quality: the cheaper one wins.
	runs := append([]Run(nil), TeachingRuns...)
	for i := range runs {
		if runs[i].Kind == "breadth" && runs[i].Variant == "fanout" {
			runs[i].Correct = true
		}
	}
	if s := scope(Analyze(runs, DefaultRule()), "breadth"); s.Choice != "fanout" {
		t.Fatalf("tie on quality should pick fewer tokens: %+v", s)
	}
}
