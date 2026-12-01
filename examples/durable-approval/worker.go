package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrTimeout  = errors.New("timeout")
	ErrCrashed  = errors.New("process_exited")
	ErrNoLookup = errors.New("lookup_unsupported")
)

// Env is the live state of the world that preconditions are checked against.
type Env struct {
	mu sync.Mutex
	kv map[string]string
}

func NewEnv() *Env {
	return &Env{kv: map[string]string{"canary:payment-api": "v1.8.3 on pay-7,pay-9"}}
}
func (e *Env) Read(k string) string { e.mu.Lock(); defer e.mu.Unlock(); return e.kv[k] }
func (e *Env) Set(k, v string)      { e.mu.Lock(); e.kv[k] = v; e.mu.Unlock() }

// Contract is what the change service promises; recovery depends on it.
type Contract struct {
	IdempotentKey bool          // a repeated op ID returns the first result, no new effect
	Lookup        bool          // results can be queried by op ID
	Retention     time.Duration // how long the service remembers an op ID
	// A zero Retention means the contract states no retention: even with
	// idempotency keys the executor never resends, it keeps checking and
	// finally hands over. That is the safe default for an unknown contract.
}

// ChangeService performs the rollback. Faults are injected per call.
type ChangeService struct {
	mu           sync.Mutex
	Contract     Contract
	env          *Env
	applied      map[string]string
	lag          map[string]int
	Effects      int
	Calls        []string
	LoseResponse bool // next call takes effect, the response is lost
	DropRequest  bool // next call never arrives
	LookupLag    int  // lookups miss an applied op this many times
	BeforeApply  func(opID string)
}

func NewChangeService(c Contract, env *Env) *ChangeService {
	return &ChangeService{Contract: c, env: env, applied: map[string]string{}, lag: map[string]int{}}
}

func (c *ChangeService) Apply(opID string, a Action) (string, error) {
	if c.BeforeApply != nil {
		c.BeforeApply(opID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Calls = append(c.Calls, opID)
	if c.DropRequest {
		c.DropRequest = false
		return "", ErrTimeout
	}
	if r, ok := c.applied[opID]; ok && c.Contract.IdempotentKey {
		return r, nil
	}
	c.Effects++
	r := fmt.Sprintf("rolled back %s %s on pay-7,pay-9", a.Args["service"], a.Args["version"])
	c.applied[opID] = r
	c.lag[opID] = c.LookupLag
	c.env.kv["canary:"+a.Args["service"]] = "none (v1.8.2 everywhere)"
	if c.LoseResponse {
		c.LoseResponse = false
		return "", ErrTimeout
	}
	return r, nil
}

// Lookup returns (result, found). A lagging index misses recent writes.
func (c *ChangeService) Lookup(opID string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.Contract.Lookup {
		return "", false, ErrNoLookup
	}
	r, ok := c.applied[opID]
	if ok && c.lag[opID] > 0 {
		c.lag[opID]--
		return "", false, nil
	}
	return r, ok, nil
}

func (c *ChangeService) CallCount(opID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, id := range c.Calls {
		if id == opID {
			n++
		}
	}
	return n
}

// Model stands for the investigation step of chapter 10. It is only asked
// for a proposal; recovery never calls it.
type Model struct {
	mu    sync.Mutex
	Calls int
	Seen  []int  // observations seen by each call, in order
	While func() // test hook: runs while the model is "thinking"
}

func (m *Model) Propose(evidence []Observation) Action {
	m.mu.Lock()
	m.Calls++
	m.Seen = append(m.Seen, len(evidence))
	hook := m.While
	m.mu.Unlock()
	if hook != nil {
		hook()
	}
	return Action{Tool: "rollback_canary", Args: map[string]string{"service": "payment-api", "version": "v1.8.3"}}
}

// Worker is one executor process. CrashAt simulates the process exiting at
// a named point; everything not on disk is lost with it.
type Worker struct {
	ID      string
	S       *Store
	Svc     *ChangeService
	Env     *Env
	Model   *Model
	Token   int64
	CrashAt string // "after_request", "after_record", "after_send", "after_writeback"
}

const requester = "agent:alert-assistant"

var rollbackPreconditions = []Precondition{{Key: "canary:payment-api", Want: "v1.8.3 on pay-7,pay-9"}}

func (w *Worker) claim(id string) (*Task, error) {
	t, err := w.S.Claim(id, w.ID)
	if err != nil {
		return nil, err
	}
	w.Token = t.Lease.Token
	return t, nil
}

// Investigate asks the model once and parks the task for approval.
func (w *Worker) Investigate(id string) (*Approval, error) {
	t, err := w.claim(id)
	if err != nil {
		return nil, err
	}
	ap, err := w.request(t.ID)
	if err != nil {
		return nil, err
	}
	if w.CrashAt == "after_request" {
		return ap, ErrCrashed
	}
	return ap, nil
}

// request asks the model for a proposal on the current evidence and parks
// the task for approval. It is called only when no request stands: new
// work, or a request superseded by new evidence. A standing request is read
// from the record, never proposed again.
func (w *Worker) request(id string) (*Approval, error) {
	for n := 1; ; n++ {
		t, err := w.S.Get(id)
		if err != nil {
			return nil, err
		}
		a := w.Model.Propose(t.Evidence)
		ap, err := w.S.RequestApproval(id, w.Token, requester, a, rollbackPreconditions, len(t.Evidence))
		if !errors.Is(err, ErrStaleEvidence) {
			return ap, err
		}
		// Evidence arrived while the model was thinking: judge again on all
		// of it. If it keeps arriving, a person judges instead.
		if n == maxProposals {
			return nil, w.S.Handoff(id, w.Token, fmt.Sprintf("evidence changed during each of %d proposals; judge by hand", n))
		}
	}
}

// maxProposals bounds how often one claim re-judges because evidence kept
// arriving during the model call.
const maxProposals = 3

func (w *Worker) propose(id string) error {
	_, err := w.request(id)
	return err
}

// Execute moves a queued task on: claim, then continue from the record. An
// approved action is re-checked, recorded, sent and written back without
// asking the model; a request superseded by new evidence is judged again.
func (w *Worker) Execute(id string) error {
	t, err := w.claim(id)
	if err != nil {
		return err
	}
	return w.continueTask(t)
}

func (w *Worker) continueTask(t *Task) error {
	if op := t.OpenOp(); op != nil {
		return w.reconcile(t.ID, op)
	}
	ap := t.Current()
	if t.Status == Running && ap != nil && ap.State == ApConsumed {
		// The process exited after writing back the result, before accepting.
		if op := t.Ops[len(t.Ops)-1]; op.State == OpApplied {
			return w.S.Accept(t.ID, w.Token, "completed: "+op.Result+" ("+op.ID+")")
		}
	}
	if ap == nil || ap.State == ApSuperseded {
		// No standing request, or the evidence changed after it: the old
		// proposal no longer stands. Judge again and park the task for a new
		// approval, which also releases the lease.
		return w.propose(t.ID)
	}
	if ap.State != ApApproved {
		// Holding a task with nothing to execute helps nobody: hand it over.
		msg := ap.ID + " is " + ap.State + ", nothing approved to execute"
		if n := len(t.Ops); n > 0 && t.Ops[n-1].ApprovalID == ap.ID {
			op := t.Ops[n-1]
			msg += "; " + op.ID + " (" + op.Signature + ") is " + op.State
		}
		return w.S.Handoff(t.ID, w.Token, msg)
	}
	for _, p := range ap.Preconditions {
		if got := w.Env.Read(p.Key); got != p.Want {
			return w.S.Handoff(t.ID, w.Token, fmt.Sprintf("conditions changed since %s: %s is %q, approved for %q; approval voided",
				ap.ID, p.Key, got, p.Want))
		}
	}
	keys := make([]string, 0, len(ap.Preconditions))
	for _, p := range ap.Preconditions {
		keys = append(keys, p.Key)
	}
	op, err := w.S.StartOp(t.ID, w.Token, ap.ID, ap.Action, "precheck ok: "+strings.Join(keys, ","))
	if errors.Is(err, ErrNotApproved) || errors.Is(err, ErrStaleEvidence) {
		// New evidence arrived after the precheck: judge again, ask again.
		return w.propose(t.ID)
	}
	if errors.Is(err, ErrWindowPassed) {
		return w.S.Handoff(t.ID, w.Token, ap.ID+" was approved but not executed within its window; request again")
	}
	if err != nil {
		return err
	}
	if w.CrashAt == "after_record" {
		return ErrCrashed
	}
	res, err := w.Svc.Apply(op.ID, op.Action)
	if w.CrashAt == "after_send" {
		return ErrCrashed
	}
	if err != nil {
		return w.reconcile(t.ID, op)
	}
	return w.finish(t.ID, op.ID, res, "response")
}

func (w *Worker) finish(id, opID, res, how string) error {
	if err := w.S.FinishOp(id, w.Token, opID, OpApplied, res, how); err != nil {
		return err
	}
	if w.CrashAt == "after_writeback" {
		return ErrCrashed
	}
	return w.S.Accept(id, w.Token, "completed: "+res+" ("+opID+")")
}

// reconcile decides what to do with an operation in doubt. The rule is the
// contract: look up by op ID; resend only with the same op ID and only if
// the service deduplicates; otherwise keep checking, then hand off.
func (w *Worker) reconcile(id string, op *Op) error {
	if res, found, err := w.Svc.Lookup(op.ID); err == nil && found {
		return w.finish(id, op.ID, res, "lookup")
	}
	// A resend is safe only while the service still remembers the op ID;
	// after that the same ID would be treated as a new request.
	c := w.Svc.Contract
	if c.IdempotentKey && w.S.clock.Now().Sub(op.RecordedAt) < c.Retention {
		res, err := w.Svc.Apply(op.ID, op.Action)
		if err == nil {
			return w.finish(id, op.ID, res, "resend with same op ID")
		}
	}
	n, err := w.S.NoteUnknown(id, w.Token, op.ID, "not visible by op ID")
	if err != nil {
		return err
	}
	if n.Checks >= w.S.Policy().MaxChecks {
		return w.S.Handoff(id, w.Token, fmt.Sprintf("result of %s unknown after %d checks; do not resend, check the change log by op ID", op.ID, n.Checks))
	}
	return nil
}

// CheckDue re-runs reconciliation for an operation whose next check is due.
func (w *Worker) CheckDue(id string) error {
	if err := w.S.Heartbeat(id, w.Token); err != nil {
		return err
	}
	t, err := w.S.Get(id)
	if err != nil {
		return err
	}
	op := t.OpenOp()
	if op == nil {
		return ErrNoOpenOp
	}
	if w.S.clock.Now().Before(op.NextCheck) {
		return nil
	}
	return w.reconcile(id, op)
}

// Recover is what a restarted process does for every task: it reads the
// record, never the old process's memory, and continues from the record.
func Recover(w *Worker) []string {
	var notes []string
	for _, id := range w.S.TaskIDs() {
		t, _ := w.S.Get(id)
		var err error
		switch {
		case t.Status.Held():
			var nt *Task
			if nt, err = w.claim(id); err == nil {
				notes = append(notes, fmt.Sprintf("%s: reclaimed with token %d", id, nt.Lease.Token))
				if op := nt.OpenOp(); op != nil {
					notes = append(notes, id+": "+op.ID+" in doubt, reconcile by op ID")
				}
				err = w.continueTask(nt)
			}
		case t.Status == Queued && t.Current() != nil && t.Current().State == ApApproved:
			notes = append(notes, id+": "+t.Current().ID+" approved, re-check conditions and execute")
			err = w.Execute(id)
		case t.Status == Queued && t.Current() != nil && t.Current().State == ApSuperseded:
			notes = append(notes, id+": "+t.Current().ID+" superseded by new evidence, judge again")
			err = w.Execute(id)
		case t.Status == AwaitingApproval:
			notes = append(notes, id+": waiting for "+t.Current().ID+", nothing held, nothing to do")
			continue
		default:
			continue
		}
		if err != nil {
			notes = append(notes, id+": "+errName(err))
		}
		if nt, gerr := w.S.Get(id); gerr == nil {
			notes = append(notes, id+": now "+string(nt.Status))
		}
	}
	return notes
}
