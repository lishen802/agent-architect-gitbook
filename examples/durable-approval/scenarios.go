package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// t0: the investigation of chapter 10 has finished and proposes a rollback.
var t0 = time.Date(2026, 11, 30, 10, 12, 0, 0, time.FixedZone("CST", 8*3600))

var investigation = []Observation{
	{ID: "O1", Text: "error rate by instance: pay-7 23.0%, pay-9 22.6%, other 7 <= 0.3%"},
	{ID: "O2", Text: "09:58 v1.8.3 canary to pay-7, pay-9"},
	{ID: "O3", Text: "37 of 200 sampled errors are ledger timeouts, all from pay-7, pay-9"},
	{ID: "O4", Text: "ledger server p99 120ms, error rate 0.1%"},
	{ID: "O5", Text: "ledger client pool limit 50 -> 10 in v1.8.3"},
}

// world is one scenario: a durable disk, a store opened from it, the
// outside world (environment, change service) and the model stub.
type world struct {
	c       *Clock
	d       *Disk
	s       *Store
	env     *Env
	svc     *ChangeService
	m       *Model
	task    string
	viol    []string
	refused []string
	notes   []string
}

func newWorld(c Contract) *world {
	w := &world{c: NewClock(t0), d: &Disk{}, env: NewEnv(), m: &Model{}}
	w.s = NewStore(w.c, DefaultPolicy(), w.d)
	w.svc = NewChangeService(c, w.env)
	w.svc.BeforeApply = func(opID string) {
		if !diskHasOp(w.d, opID) {
			w.viol = append(w.viol, "sent before recorded: "+opID)
		}
	}
	w.task = w.s.Submit("investigate payment-api 5xx alert", "oncall-li", investigation).ID
	return w
}

func (w *world) worker(id string) *Worker {
	return &Worker{ID: id, S: w.s, Svc: w.svc, Env: w.env, Model: w.m}
}

// crash drops the process: the store is reopened from disk, workers are gone.
func (w *world) crash(note string) {
	s, err := Open(w.c, DefaultPolicy(), w.d)
	if err != nil {
		panic(err)
	}
	w.s = s
	w.notes = append(w.notes, w.c.Now().Format("15:04:05")+" process exited "+note+"; store reopened from disk")
}

func (w *world) refuse(what string, err error) {
	if err == nil {
		w.viol = append(w.viol, "expected refusal: "+what)
		return
	}
	w.refused = append(w.refused, what+" -> "+errName(err))
}

func (w *world) must(err error) {
	if err != nil && !errors.Is(err, ErrCrashed) {
		panic(err)
	}
}

func (w *world) card(ap *Approval) Card {
	return Card{ApprovalID: ap.ID, Signature: ap.Signature, EvidenceVersion: ap.EvidenceVersion}
}

func (w *world) current() *Approval {
	t, err := w.s.Get(w.task)
	w.must(err)
	return t.Current()
}

func (w *world) approve(by, decisionID string) {
	_, err := w.s.Decide(w.task, w.card(w.current()), by, decisionID, true, "")
	w.must(err)
}

func diskHasOp(d *Disk, opID string) bool {
	var p persisted
	if json.Unmarshal(d.Bytes(), &p) != nil {
		return false
	}
	for _, t := range p.Tasks {
		for _, o := range t.Ops {
			if o.ID == opID {
				return true
			}
		}
	}
	return false
}

// ---- report -------------------------------------------------------------

type ApprovalView struct {
	ID        string `json:"id"`
	Signature string `json:"signature"`
	Evidence  string `json:"evidence"`
	State     string `json:"state"`
	DecidedBy string `json:"decided_by,omitempty"`
	OpID      string `json:"op_id,omitempty"`
}

type OpView struct {
	ID         string `json:"id"`
	ApprovalID string `json:"approval_id"`
	State      string `json:"state"`
	ResolvedBy string `json:"resolved_by,omitempty"`
	Checks     int    `json:"checks,omitempty"`
}

type Outcome struct {
	Name         string         `json:"name"`
	Status       Status         `json:"status"`
	Outcome      string         `json:"outcome"`
	ModelCalls   int            `json:"model_calls"`
	ServiceCalls int            `json:"service_calls"`
	Effects      int            `json:"effects"`
	Approvals    []ApprovalView `json:"approvals"`
	Ops          []OpView       `json:"ops,omitempty"`
	Refused      []string       `json:"refused,omitempty"`
	Recovery     []string       `json:"recovery,omitempty"`
	Journal      []string       `json:"journal"`
	Invariants   []string       `json:"invariants"`
}

func (w *world) outcome(name string) *Outcome {
	t, err := w.s.Get(w.task)
	w.must(err)
	o := &Outcome{Name: name, Status: t.Status, Outcome: t.Outcome, ModelCalls: w.m.Calls,
		ServiceCalls: len(w.svc.Calls), Effects: w.svc.Effects, Refused: w.refused, Recovery: w.notes}
	for _, a := range t.Approvals {
		o.Approvals = append(o.Approvals, ApprovalView{ID: a.ID, Signature: a.Signature,
			Evidence: fmt.Sprintf("%d observations", a.EvidenceVersion), State: a.State, DecidedBy: a.DecidedBy, OpID: a.OpID})
	}
	for _, op := range t.Ops {
		o.Ops = append(o.Ops, OpView{ID: op.ID, ApprovalID: op.ApprovalID, State: op.State, ResolvedBy: op.ResolvedBy, Checks: op.Checks})
	}
	for _, e := range w.s.Journal() {
		o.Journal = append(o.Journal, fmt.Sprintf("%s v%d %s %s: %s", e.At, e.Version, e.Actor, e.Event, e.Detail))
	}
	o.Invariants = append(append(append([]string(nil), w.viol...), CheckInvariants(w.s, w.svc)...), CheckAtRest(w.s)...)
	if len(o.Invariants) == 0 {
		o.Invariants = []string{"ok"}
	}
	return o
}

// CheckInvariants holds across every scenario:
//  1. every call to the change service names an op that is in the record,
//     under an approval decided in time by an eligible approver, with the
//     same signature, recorded inside the execution window;
//  2. an approval is consumed by at most one op, and an op takes effect at
//     most once;
//  3. a service without idempotency keys never sees the same op twice;
//  4. each decision ID appears in at most one journal entry;
//  5. a completed task has no op in doubt; a task handed off with an op in
//     doubt says which op to check;
//  6. a held task has something to do: an op in doubt, an approved action
//     to execute or a consumed one to accept; or it is being judged, with
//     no request or a superseded one, under a lease that has not expired.
//
// The checker holds at any moment, also while executors are working.
// CheckAtRest adds what must hold once no executor is working.
func CheckInvariants(s *Store, svc *ChangeService) []string {
	var v []string
	pol := s.Policy()
	ops := map[string]*Op{}
	aps := map[string]*Approval{}
	for _, id := range s.TaskIDs() {
		t, _ := s.Get(id)
		used := map[string]int{}
		for _, op := range t.Ops {
			ops[op.ID] = op
			used[op.ApprovalID]++
		}
		for _, a := range t.Approvals {
			aps[a.ID] = a
			if used[a.ID] > 1 {
				v = append(v, a.ID+" consumed more than once")
			}
		}
		// A held task must have something to do, or be in the middle of a
		// judgment by a live executor. Anything else is a task stuck with its
		// lease: nobody moves it, and it cannot be cancelled while held.
		if t.Status.Held() && t.OpenOp() == nil {
			a := t.Current()
			working := a != nil && (a.State == ApApproved || a.State == ApConsumed)
			judging := (a == nil || a.State == ApSuperseded) && s.clock.Now().Before(t.Lease.Expires)
			if !working && !judging {
				v = append(v, id+" held with nothing to execute")
			}
		}
		if t.Status == Completed && t.OpenOp() != nil {
			v = append(v, id+" completed with an op in doubt")
		}
		if op := t.OpenOp(); op != nil && t.Status == HandedOff && !containsStr(t.Outcome, op.ID) {
			v = append(v, id+" handed off without naming "+op.ID)
		}
		initiator := s.st.Initiator[id]
		for _, op := range t.Ops {
			a := aps[op.ApprovalID]
			switch {
			case a == nil:
				v = append(v, op.ID+" has no approval")
			case !contains(pol.Approvers, a.DecidedBy) || a.DecidedBy == a.Requester || a.DecidedBy == initiator:
				v = append(v, op.ID+" approved by an ineligible person")
			case !a.DecidedAt.Before(a.DecideBy):
				v = append(v, op.ID+" approved after the request expired")
			case op.Signature != a.Signature || op.Action.Signature() != a.Signature:
				v = append(v, op.ID+" differs from what was approved")
			case !op.RecordedAt.Before(a.ExecuteBy):
				v = append(v, op.ID+" recorded after the execution window")
			}
		}
	}
	svc.mu.Lock()
	calls := append([]string(nil), svc.Calls...)
	effects := map[string]bool{}
	for id := range svc.applied {
		effects[id] = true
	}
	n := svc.Effects
	idem := svc.Contract.IdempotentKey
	svc.mu.Unlock()
	if n != len(effects) {
		v = append(v, fmt.Sprintf("%d effects for %d ops", n, len(effects)))
	}
	seen := map[string]int{}
	for _, id := range calls {
		if ops[id] == nil {
			v = append(v, "service call for unknown op "+id)
		}
		seen[id]++
		if !idem && seen[id] > 1 {
			v = append(v, id+" resent to a service without idempotency keys")
		}
	}
	dec := map[string]int{}
	for _, e := range s.Journal() {
		if e.Event == EvApprove || e.Event == EvReject {
			dec[decisionIDOf(e.Detail)]++
		}
	}
	for d, c := range dec {
		if c > 1 {
			v = append(v, "decision recorded twice: "+d)
		}
	}
	return v
}

// CheckAtRest holds when no executor is working, as at the end of every
// scenario: every executor call has returned, so no task is still held.
// An executor that returns while holding a task leaves it to lease expiry.
func CheckAtRest(s *Store) []string {
	var v []string
	for _, id := range s.TaskIDs() {
		if t, _ := s.Get(id); t.Status.Held() {
			v = append(v, id+" still held at rest ("+string(t.Status)+")")
		}
	}
	return v
}

// decisionIDOf reads the decision ID that Decide writes at the end of the
// journal detail, in parentheses.
func decisionIDOf(detail string) string {
	i, j := strings.LastIndex(detail, "("), strings.LastIndex(detail, ")")
	if i < 0 || j < i {
		return detail
	}
	return detail[i+1 : j]
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func errName(err error) string {
	for _, e := range []error{ErrNotFound, ErrStaleToken, ErrNotClaimable, ErrIllegalTransition,
		ErrNoEvidence, ErrNotApprover, ErrSelfApproval, ErrStaleCard, ErrSuperseded, ErrAlreadyDecided,
		ErrDecisionReuse, ErrExpired, ErrNotApproved, ErrApprovalUsed, ErrWindowPassed, ErrSignatureMismatch,
		ErrOpOpen, ErrNoOpenOp, ErrTimeout, ErrCrashed, ErrNoLookup,
		ErrNoPreconditions, ErrNotCurrent, ErrStaleEvidence, ErrLeaseExpired, ErrNotApplied} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return err.Error()
}

// ---- scenarios ----------------------------------------------------------

var idemLookup = Contract{IdempotentKey: true, Lookup: true, Retention: 24 * time.Hour}
var lookupOnly = Contract{Lookup: true}

var Scenarios = []func() *Outcome{
	approvedAndExecuted, crashWhileWaiting, crashAfterRecord, crashAfterSend,
	lostResponseLaggingLookup, unknownGoesToHuman, duplicateApproval, approverRules,
	approvalExpired, evidenceChangedWhileWaiting, evidenceAfterApproval, conditionsChangedBeforeExecute, approvalWindowPassed,
}

func approvedAndExecuted() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(4 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.must(w.worker("w1").Execute(w.task))
	return w.outcome("approved_and_executed")
}

func crashWhileWaiting() *Outcome {
	w := newWorld(idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_request"
	_, err := w1.Investigate(w.task)
	w.must(err)
	w.crash("right after requesting approval")
	w.notes = append(w.notes, Recover(w.worker("w2"))...)
	w.c.Advance(8 * time.Minute)
	w.approve("lead-zhao", "d-1")
	w.notes = append(w.notes, Recover(w.worker("w2"))...)
	return w.outcome("crash_while_waiting")
}

func crashAfterRecord() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	w.must(w1.Execute(w.task))
	w.crash("after recording the op, before sending")
	w.c.Advance(3 * time.Minute)
	w.notes = append(w.notes, Recover(w.worker("w2"))...)
	return w.outcome("crash_after_record")
}

func crashAfterSend() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	w.must(w1.Execute(w.task))
	w.crash("after the rollback took effect, before writing back")
	w.c.Advance(3 * time.Minute)
	w.notes = append(w.notes, Recover(w.worker("w2"))...)
	return w.outcome("crash_after_send")
}

func lostResponseLaggingLookup() *Outcome {
	w := newWorld(lookupOnly)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.svc.LoseResponse, w.svc.LookupLag = true, 2
	w1 := w.worker("w1")
	w.must(w1.Execute(w.task))
	for i := 0; i < 2; i++ {
		w.c.Advance(time.Minute)
		w.must(w1.CheckDue(w.task))
	}
	return w.outcome("lost_response_lagging_lookup")
}

func unknownGoesToHuman() *Outcome {
	w := newWorld(lookupOnly)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.svc.DropRequest = true
	w1 := w.worker("w1")
	w.must(w1.Execute(w.task))
	for i := 0; i < 2; i++ {
		w.c.Advance(time.Minute)
		w.must(w1.CheckDue(w.task))
	}
	return w.outcome("unknown_goes_to_human")
}

func duplicateApproval() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(2 * time.Minute)
	ap := w.current()
	_, err = w.s.Decide(w.task, w.card(ap), "lead-wang", "d-7", true, "")
	w.must(err)
	r, err := w.s.Decide(w.task, w.card(ap), "lead-wang", "d-7", true, "")
	w.must(err)
	if r.Duplicate {
		w.refused = append(w.refused, "lead-wang d-7 delivered again -> duplicate, no change")
	}
	_, err = w.s.Decide(w.task, w.card(ap), "lead-zhao", "d-8", true, "")
	w.refuse("lead-zhao d-8 approve", err)
	_, err = w.s.Decide(w.task, w.card(ap), "lead-zhao", "d-7", true, "")
	w.refuse("lead-zhao reuses d-7", err)
	w.must(w.worker("w1").Execute(w.task))
	return w.outcome("duplicate_approval")
}

func approverRules() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(2 * time.Minute)
	ap := w.current()
	_, err = w.s.Decide(w.task, w.card(ap), requester, "d-1", true, "")
	w.refuse("agent approves its own request", err)
	_, err = w.s.Decide(w.task, w.card(ap), "oncall-li", "d-2", true, "")
	w.refuse("initiator oncall-li approves", err)
	_, err = w.s.Decide(w.task, w.card(ap), "oncall-chen", "d-3", true, "")
	w.refuse("oncall-chen (not an approver) approves", err)
	forged := w.card(ap)
	forged.Signature = "rollback_canary(service=payment-api,version=v1.8.2)"
	_, err = w.s.Decide(w.task, forged, "lead-wang", "d-4", true, "")
	w.refuse("lead-wang approves a card with other arguments", err)
	old := w.card(ap)
	old.EvidenceVersion = 4
	_, err = w.s.Decide(w.task, old, "lead-wang", "d-5", true, "")
	w.refuse("lead-wang approves a card built on 4 observations", err)
	w.approve("lead-wang", "d-6")
	w1 := w.worker("w1")
	t, err := w1.claim(w.task)
	w.must(err)
	other := t.Current().Action.Clone()
	other.Args["version"] = "v1.8.2"
	_, err = w.s.StartOp(w.task, w1.Token, t.Current().ID, other, "precheck ok")
	w.refuse("executor records rollback to v1.8.2 under the approval", err)
	w.must(w1.continueTask(t))
	return w.outcome("approver_rules")
}

func approvalExpired() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(10 * time.Minute)
	w.notes = append(w.notes, w.s.Tick()...)
	w.c.Advance(20 * time.Minute)
	w.notes = append(w.notes, w.s.Tick()...)
	_, err = w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, "")
	w.refuse("lead-wang approves at 10:42", err)
	return w.outcome("approval_expired")
}

func evidenceChangedWhileWaiting() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	first := w.current()
	w.c.Advance(5 * time.Minute)
	_, err = w.s.Supplement(w.task, "oncall-li", "pay-3 also shows ledger pool exhaustion, it runs v1.8.2")
	w.must(err)
	_, err = w.s.Decide(w.task, w.card(first), "lead-wang", "d-1", true, "")
	w.refuse("lead-wang approves the card of "+first.ID, err)
	// The executor finds the request superseded and judges again on six
	// observations: a new proposal is legitimate because the input changed.
	w.must(w.worker("w1").Execute(w.task))
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-2")
	w.must(w.worker("w1").Execute(w.task))
	return w.outcome("evidence_changed_while_waiting")
}

func evidenceAfterApproval() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	first := w.current()
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.c.Advance(time.Minute)
	_, err = w.s.Supplement(w.task, "oncall-li", "pay-3 also shows ledger pool exhaustion, it runs v1.8.2")
	w.must(err)
	_, err = w.s.Decide(w.task, w.card(first), "lead-zhao", "d-2", true, "")
	w.refuse("lead-zhao approves the card of "+first.ID+" again", err)
	// The executor finds apr-1 superseded and asks again on six observations.
	w.must(w.worker("w1").Execute(w.task))
	w.c.Advance(2 * time.Minute)
	w.approve("lead-zhao", "d-3")
	w.must(w.worker("w2").Execute(w.task))
	return w.outcome("evidence_after_approval")
}

func conditionsChangedBeforeExecute() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.env.Set("canary:payment-api", "none (v1.8.2 everywhere)") // on-call rolled back by hand
	w.c.Advance(time.Minute)
	w.must(w.worker("w1").Execute(w.task))
	return w.outcome("conditions_changed_before_execute")
}

func approvalWindowPassed() *Outcome {
	w := newWorld(idemLookup)
	_, err := w.worker("w1").Investigate(w.task)
	w.must(err)
	w.c.Advance(3 * time.Minute)
	w.approve("lead-wang", "d-1")
	w.crash("before picking up the approved task")
	w.c.Advance(16 * time.Minute)
	w.notes = append(w.notes, Recover(w.worker("w2"))...)
	return w.outcome("approval_window_passed")
}
