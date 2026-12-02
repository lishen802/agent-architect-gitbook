package main

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Clock is a manual clock so that scenarios are reproducible.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock(t time.Time) *Clock { return &Clock{now: t} }
func (c *Clock) Now() time.Time   { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// Policy holds the teaching numbers. They are not recommendations.
type Policy struct {
	MaxBriefs   int // distinct briefs per task
	MaxAttempts int // attempts per brief, the first one included
	TeamCalls   int // tool calls reserved by all attempts together
	MinSources  int // distinct sources needed before "supported"
}

func DefaultPolicy() Policy {
	return Policy{MaxBriefs: 3, MaxAttempts: 2, TeamCalls: 24, MinSources: 2}
}

var (
	ErrClosed        = errors.New("team is closed")
	ErrTooManyBriefs = errors.New("brief limit reached")
	ErrWriteTool     = errors.New("only read-only tools can be delegated")
	ErrTeamBudget    = errors.New("team call budget exhausted")
	ErrUnknownBrief  = errors.New("unknown brief")
	ErrStaleAttempt  = errors.New("report belongs to an earlier attempt")
	ErrNotOpen       = errors.New("brief is no longer open")
	ErrLate          = errors.New("report arrived after the deadline")
	ErrBadStatus     = errors.New("report status must be completed, partial or failed")
	ErrWriteProposal = errors.New("sub-agents are read-only; proposals go to the task owner")
	ErrOutOfScope    = errors.New("observation from a tool outside the brief")
	ErrOverBudget    = errors.New("report exceeds the brief's call budget")
	ErrMalformed     = errors.New("malformed report")
	ErrBadFact       = errors.New("observation fact is not allowed for the tool")
	ErrWrongAgent    = errors.New("report agent does not match the brief")
	ErrNotRetryable  = errors.New("brief cannot be reassigned")
	ErrStillOpen     = errors.New("briefs still open before their deadline")
)

// Evidence is one ledger entry. Its identity is the source, so the same
// query run by two agents is one entry seen by two briefs.
type Evidence struct {
	ID     string   `json:"id"`
	Source string   `json:"source"`
	Fact   string   `json:"fact"`
	Text   string   `json:"text"`
	SeenBy []string `json:"seen_by"` // brief#attempt
}

// Claim is a merged finding whose evidence points into the ledger.
type Claim struct {
	Brief    string   `json:"brief"`
	Attempt  int      `json:"attempt"`
	Agent    string   `json:"agent"`
	Stance   Stance   `json:"stance"`
	Text     string   `json:"text"`
	Evidence []string `json:"evidence"`
}

// Assessment is the coordinator's conclusion, computed by code from the ledger.
type Assessment struct {
	Hypothesis     string                 `json:"hypothesis"`
	Verdict        string                 `json:"verdict"`
	SupportSources []string               `json:"support_sources"`
	RefuteSources  []string               `json:"refute_sources"`
	AgreeingAgents []string               `json:"agreeing_agents"`
	NaiveVerdict   string                 `json:"naive_verdict"` // counting agents instead of sources
	Missing        []string               `json:"missing_facts"`
	Briefs         map[string]BriefStatus `json:"briefs"`
}

// Team is the coordinator's state: briefs, the evidence ledger and claims.
// Every change goes through its methods, under one lock.
type Team struct {
	mu         sync.Mutex
	clock      *Clock
	pol        Policy
	hypothesis string
	briefs     map[string]*Brief
	order      []string
	evidence   []*Evidence
	bySource   map[string]*Evidence
	claims     []Claim
	reserved   int
	accepted   map[string]bool // brief#attempt
	closed     *Assessment
	journal    []string
}

func NewTeam(c *Clock, p Policy, hypothesis string) *Team {
	return &Team{clock: c, pol: p, hypothesis: hypothesis, briefs: map[string]*Brief{},
		bySource: map[string]*Evidence{}, accepted: map[string]bool{}}
}

func key(id string, attempt int) string { return fmt.Sprintf("%s#%d", id, attempt) }

func (t *Team) logf(format string, a ...any) {
	t.journal = append(t.journal, t.clock.Now().Format("15:04:05")+" "+fmt.Sprintf(format, a...))
}

// Delegate creates a brief. Tools are checked against the catalog and the
// call budget is reserved before any sub-agent starts.
func (t *Team) Delegate(agent, objective string, facts, tools []string, maxCalls int, ttl time.Duration) (Brief, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed != nil {
		return Brief{}, ErrClosed
	}
	if len(t.order) >= t.pol.MaxBriefs {
		t.logf("delegate %s refused: %v", agent, ErrTooManyBriefs)
		return Brief{}, ErrTooManyBriefs
	}
	for _, name := range tools {
		if tool, ok := Catalog[name]; !ok || !tool.ReadOnly {
			t.logf("delegate %s refused: tool %s: %v", agent, name, ErrWriteTool)
			return Brief{}, fmt.Errorf("%w: %s", ErrWriteTool, name)
		}
	}
	if maxCalls <= 0 || t.reserved+maxCalls > t.pol.TeamCalls {
		t.logf("delegate %s refused: %v", agent, ErrTeamBudget)
		return Brief{}, ErrTeamBudget
	}
	b := &Brief{ID: fmt.Sprintf("B%d", len(t.order)+1), Agent: agent, Objective: objective,
		Facts: append([]string(nil), facts...), Tools: append([]string(nil), tools...),
		MaxCalls: maxCalls, Deadline: t.clock.Now().Add(ttl), Attempt: 1, Status: Open}
	t.briefs[b.ID] = b
	t.order = append(t.order, b.ID)
	t.reserved += maxCalls
	t.logf("delegate %s to %s, calls %d, deadline %s", b.ID, agent, maxCalls, b.Deadline.Format("15:04:05"))
	return *b, nil
}

// Reassign opens a new attempt of a brief that timed out, failed or was
// rejected. The new attempt reserves its budget again.
func (t *Team) Reassign(id, agent string, ttl time.Duration) (Brief, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed != nil {
		return Brief{}, ErrClosed
	}
	b, ok := t.briefs[id]
	if !ok {
		return Brief{}, ErrUnknownBrief
	}
	t.expireLocked()
	if b.Status != TimedOut && b.Status != Failed && b.Status != Rejected {
		return Brief{}, fmt.Errorf("%w: %s is %s", ErrNotRetryable, id, b.Status)
	}
	if b.Attempt >= t.pol.MaxAttempts {
		t.logf("reassign %s refused: attempt limit", id)
		return Brief{}, fmt.Errorf("%w: attempt limit", ErrNotRetryable)
	}
	if t.reserved+b.MaxCalls > t.pol.TeamCalls {
		t.logf("reassign %s refused: %v", id, ErrTeamBudget)
		return Brief{}, ErrTeamBudget
	}
	t.reserved += b.MaxCalls
	b.Attempt++
	b.Agent = agent
	b.Status = Open
	b.Calls = 0
	b.Note = ""
	b.Deadline = t.clock.Now().Add(ttl)
	t.logf("reassign %s attempt %d to %s", id, b.Attempt, agent)
	return *b, nil
}

func (t *Team) reject(b *Brief, err error) error {
	b.Status = Rejected
	b.Note = err.Error()
	t.logf("report %s#%d rejected: %v", b.ID, b.Attempt, err)
	return err
}

// Accept applies the system checks to a report and merges it into the
// ledger. A repeated delivery of an accepted report changes nothing.
func (t *Team) Accept(r Report) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed != nil {
		return "", ErrClosed
	}
	b, ok := t.briefs[r.BriefID]
	if !ok {
		return "", ErrUnknownBrief
	}
	if r.Attempt != b.Attempt {
		t.logf("report %s#%d ignored: current attempt is %d", r.BriefID, r.Attempt, b.Attempt)
		return "", ErrStaleAttempt
	}
	if t.accepted[key(b.ID, b.Attempt)] {
		t.logf("report %s#%d duplicate, ignored", b.ID, b.Attempt)
		return "duplicate", nil
	}
	if b.Status != Open {
		return "", fmt.Errorf("%w: %s", ErrNotOpen, b.Status)
	}
	if !t.clock.Now().Before(b.Deadline) {
		b.Status = TimedOut
		t.logf("report %s#%d late, brief timed out", b.ID, b.Attempt)
		return "", ErrLate
	}
	if r.Agent != b.Agent {
		return "", t.reject(b, fmt.Errorf("%w: %s", ErrWrongAgent, r.Agent))
	}
	switch r.Status {
	case Completed, Partial, Failed:
	default:
		return "", t.reject(b, ErrBadStatus)
	}
	if len(r.Proposals) > 0 {
		return "", t.reject(b, fmt.Errorf("%w: %s", ErrWriteProposal, r.Proposals[0].Tool))
	}
	refs := map[string]Observation{}
	for _, o := range r.Observations {
		if !b.allows(o.Tool) {
			return "", t.reject(b, fmt.Errorf("%w: %s", ErrOutOfScope, o.Tool))
		}
		if tool, ok := Catalog[o.Tool]; !ok || !tool.allowsFact(o.Fact) {
			return "", t.reject(b, fmt.Errorf("%w: %s reports %s", ErrBadFact, o.Tool, o.Fact))
		}
		if o.Ref == "" || refs[o.Ref].Ref != "" {
			return "", t.reject(b, fmt.Errorf("%w: duplicate or empty ref %q", ErrMalformed, o.Ref))
		}
		refs[o.Ref] = o
	}
	if r.Calls > b.MaxCalls || len(r.Observations) > r.Calls {
		return "", t.reject(b, fmt.Errorf("%w: %d calls, %d observations, limit %d", ErrOverBudget, r.Calls, len(r.Observations), b.MaxCalls))
	}
	// Merge observations by source.
	k := key(b.ID, b.Attempt)
	ids := map[string]string{}
	for _, o := range r.Observations {
		src := o.Source()
		e := t.bySource[src]
		if e == nil {
			e = &Evidence{ID: fmt.Sprintf("E%d", len(t.evidence)+1), Source: src, Fact: o.Fact, Text: o.Text}
			t.evidence = append(t.evidence, e)
			t.bySource[src] = e
		} else if e.Fact != o.Fact || e.Text != o.Text {
			t.logf("source %s: keeping first fact and text, later from %s ignored", src, k)
		}
		if !contains(e.SeenBy, k) {
			e.SeenBy = append(e.SeenBy, k)
		}
		ids[o.Ref] = e.ID
	}
	// Claims must cite observations of the same report.
	for i, f := range r.Findings {
		var ev []string
		bad := len(f.Evidence) == 0 || (f.Stance != Supports && f.Stance != Refutes)
		for _, ref := range f.Evidence {
			id, ok := ids[ref]
			if !ok {
				bad = true
				break
			}
			if !contains(ev, id) {
				ev = append(ev, id)
			}
		}
		if bad {
			t.logf("report %s finding %d dropped: evidence %v not in report", k, i+1, f.Evidence)
			continue
		}
		t.claims = append(t.claims, Claim{Brief: b.ID, Attempt: b.Attempt, Agent: r.Agent, Stance: f.Stance, Text: f.Text, Evidence: ev})
	}
	t.accepted[k] = true
	b.Status = r.Status
	b.Calls = r.Calls
	t.logf("report %s accepted: %s, %d observations, %d calls", k, r.Status, len(r.Observations), r.Calls)
	return "accepted", nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func (t *Team) expireLocked() {
	now := t.clock.Now()
	for _, id := range t.order {
		b := t.briefs[id]
		if b.Status == Open && !now.Before(b.Deadline) {
			b.Status = TimedOut
			b.Note = "no report before deadline"
			t.logf("brief %s#%d timed out", id, b.Attempt)
		}
	}
}

// Tick marks open briefs whose deadline has passed as timed out.
func (t *Team) Tick() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed == nil {
		t.expireLocked()
	}
}

// Close ends the collaboration and computes the assessment. Without force
// it waits for every brief to be terminal; with force the coordinator
// stops waiting and the open briefs become timed out.
func (t *Team) Close(force bool) (Assessment, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed != nil {
		return *t.closed, nil
	}
	t.expireLocked()
	for _, id := range t.order {
		b := t.briefs[id]
		if b.Status == Open {
			if !force {
				return Assessment{}, fmt.Errorf("%w: %s", ErrStillOpen, id)
			}
			b.Status = TimedOut
			b.Note = "closed by coordinator"
			t.logf("brief %s#%d closed by coordinator", id, b.Attempt)
		}
	}
	a := t.assessLocked()
	t.closed = &a
	t.logf("closed: %s", a.Verdict)
	return a, nil
}

func (t *Team) assessLocked() Assessment {
	byID := map[string]*Evidence{}
	for _, e := range t.evidence {
		byID[e.ID] = e
	}
	sup, ref, agents := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range t.claims {
		for _, id := range c.Evidence {
			if c.Stance == Supports {
				sup[byID[id].Source] = true
			} else {
				ref[byID[id].Source] = true
			}
		}
		if c.Stance == Supports {
			agents[c.Agent] = true
		}
	}
	covered := map[string]bool{}
	for _, e := range t.evidence {
		covered[e.Fact] = true
	}
	var missing []string
	for _, f := range RequiredFacts {
		if !covered[f] {
			missing = append(missing, f)
		}
	}
	a := Assessment{Hypothesis: t.hypothesis, SupportSources: sorted(sup), RefuteSources: sorted(ref),
		AgreeingAgents: sorted(agents), Missing: missing, Briefs: map[string]BriefStatus{}}
	for _, id := range t.order {
		a.Briefs[id] = t.briefs[id].Status
	}
	switch {
	case len(sup) > 0 && len(ref) > 0:
		a.Verdict = "contested"
	case len(ref) > 0:
		a.Verdict = "refuted"
	case len(missing) > 0:
		a.Verdict = "incomplete"
	case len(sup) >= t.pol.MinSources:
		a.Verdict = "supported"
	default:
		a.Verdict = "insufficient"
	}
	a.NaiveVerdict = "insufficient"
	if len(agents) >= t.pol.MinSources {
		a.NaiveVerdict = "supported"
	}
	return a
}

// Snapshot is a consistent copy of the team state for reports and checks.
type Snapshot struct {
	Briefs   []Brief     `json:"briefs"`
	Evidence []Evidence  `json:"evidence"`
	Claims   []Claim     `json:"claims"`
	Reserved int         `json:"reserved_calls"`
	Accepted []string    `json:"accepted_reports"`
	Closed   *Assessment `json:"-"`
	Journal  []string    `json:"journal"`
	Policy   Policy      `json:"-"`
}

func (t *Team) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := Snapshot{Reserved: t.reserved, Policy: t.pol, Journal: append([]string(nil), t.journal...)}
	for _, id := range t.order {
		b := *t.briefs[id]
		b.Facts = append([]string(nil), b.Facts...)
		b.Tools = append([]string(nil), b.Tools...)
		s.Briefs = append(s.Briefs, b)
	}
	for _, e := range t.evidence {
		c := *e
		c.SeenBy = append([]string(nil), e.SeenBy...)
		s.Evidence = append(s.Evidence, c)
	}
	for _, c := range t.claims {
		c.Evidence = append([]string(nil), c.Evidence...)
		s.Claims = append(s.Claims, c)
	}
	s.Accepted = sorted(t.accepted)
	if t.closed != nil {
		a := *t.closed
		s.Closed = &a
	}
	return s
}
