package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ---- read-only tools ---------------------------------------------------

// ReadTool returns a teaching fixture. Gated tools block until the scenario
// releases them, which makes completion order and cancellation deterministic.
type ReadTool struct {
	Fact, Value, Text string
}

type Result struct {
	OpID   string `json:"op_id"`
	Tool   string `json:"tool"`
	Status string `json:"status"` // ok | error | aborted
	Text   string `json:"text"`
}

// Reader executes read-only tools and records how many ran at once.
type Reader struct {
	Tools                 map[string]ReadTool
	mu                    sync.Mutex
	gates                 map[string]chan string   // value sent: "ok" or an error text
	started               map[string]chan struct{} // closed when a gated call has started
	inflight, MaxInflight int
	Started, Finished     []string
	Done                  chan string
}

func NewReader(tools map[string]ReadTool) *Reader {
	return &Reader{Tools: tools, gates: map[string]chan string{}, started: map[string]chan struct{}{},
		Done: make(chan string, 16)}
}

// Gate makes the (single) call to tool block until Release.
func (r *Reader) Gate(tool string) {
	r.mu.Lock()
	r.gates[tool] = make(chan string, 1)
	r.started[tool] = make(chan struct{})
	r.mu.Unlock()
}

// WaitStarted blocks until the gated call to tool is in flight.
func (r *Reader) WaitStarted(tool string) {
	r.mu.Lock()
	st := r.started[tool]
	r.mu.Unlock()
	<-st
}

// Release waits until the gated call has started, lets it finish with "ok"
// or an error text, and waits until it has finished.
func (r *Reader) Release(tool, outcome string) {
	r.WaitStarted(tool)
	r.mu.Lock()
	g := r.gates[tool]
	r.mu.Unlock()
	g <- outcome
	<-r.Done
}

func (r *Reader) Do(ctx context.Context, p PendingAction) Result {
	r.mu.Lock()
	r.inflight++
	if r.inflight > r.MaxInflight {
		r.MaxInflight = r.inflight
	}
	r.Started = append(r.Started, p.Tool)
	g := r.gates[p.Tool]
	if st := r.started[p.Tool]; st != nil {
		close(st)
	}
	r.mu.Unlock()
	res := Result{OpID: p.OpID, Tool: p.Tool}
	outcome := "ok"
	if g != nil {
		select {
		case outcome = <-g:
		case <-ctx.Done():
			outcome = "aborted"
		}
	}
	t, known := r.Tools[p.Tool]
	switch {
	case outcome == "aborted":
		res.Status, res.Text = "aborted", "cancelled while in flight: "+context.Cause(ctx).Error()
	case !known:
		res.Status, res.Text = "error", "unknown tool"
	case outcome != "ok":
		res.Status, res.Text = "error", outcome
	default:
		res.Status, res.Text = "ok", t.Text
	}
	r.mu.Lock()
	r.inflight--
	r.Finished = append(r.Finished, p.Tool)
	r.mu.Unlock()
	if g != nil && outcome != "aborted" {
		r.Done <- p.Tool
	}
	return res
}

// RunParallel runs independent read-only calls with at most limit in flight.
// Slots are acquired in proposal order, but which goroutine actually starts
// first is up to the scheduler; results are returned in proposal order no
// matter which finishes first. A call whose step was cancelled before it got
// a slot is never started. RunParallel returns only after every goroutine has
// exited, so no call outlives the step that started it.
func RunParallel(ctx context.Context, calls []PendingAction, limit int,
	do func(context.Context, PendingAction) Result) []Result {
	results := make([]Result, len(calls))
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	notStarted := func(c PendingAction) Result {
		return Result{OpID: c.OpID, Tool: c.Tool, Status: "aborted", Text: "cancelled before start"}
	}
	for i, c := range calls {
		// select picks at random when both cases are ready, so check the
		// context before waiting and again after getting a slot.
		if ctx.Err() != nil {
			results[i] = notStarted(c)
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			results[i] = notStarted(c)
			continue
		}
		if ctx.Err() != nil {
			<-sem
			results[i] = notStarted(c)
			continue
		}
		wg.Add(1)
		go func(i int, c PendingAction) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = do(ctx, c)
		}(i, c)
	}
	wg.Wait()
	return results
}

// ---- downstream systems ------------------------------------------------

var ErrStaleToken = errors.New("stale_fencing_token")

// IncidentBoard is a shared external record (the incident summary). With
// Fencing on, it remembers the largest token it has accepted and rejects
// writes with smaller ones, as in Kleppmann's fencing-token scheme.
type IncidentBoard struct {
	mu      sync.Mutex
	Fencing bool
	highest int64
	Summary string
	Writes  []string
}

func (b *IncidentBoard) Put(summary string, token int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Fencing && token < b.highest {
		b.Writes = append(b.Writes, fmt.Sprintf("rejected token %d (highest %d)", token, b.highest))
		return fmt.Errorf("%w: %d < %d", ErrStaleToken, token, b.highest)
	}
	if token > b.highest {
		b.highest = token
	}
	b.Summary = summary
	b.Writes = append(b.Writes, fmt.Sprintf("accepted token %d", token))
	return nil
}

// ChangeService performs the rollback. It deduplicates by operation ID and
// can be queried by it, which is what makes reconciliation possible.
type ChangeService struct {
	mu      sync.Mutex
	applied map[string]string
	Effects int
	Calls   []string
}

func NewChangeService() *ChangeService { return &ChangeService{applied: map[string]string{}} }

func (c *ChangeService) Rollback(opID, service, version string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Calls = append(c.Calls, opID)
	if r, ok := c.applied[opID]; ok {
		return r
	}
	c.Effects++
	r := fmt.Sprintf("rolled back %s %s", service, version)
	c.applied[opID] = r
	return r
}

func (c *ChangeService) Lookup(opID string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.applied[opID]
	return r, ok
}

// ---- worker -------------------------------------------------------------

// Worker is one executor process. It keeps only a cached copy of the task;
// the store is the source of truth, and every write goes through Update.
type Worker struct {
	Name   string
	S      *Store
	Tenant string
	TaskID string
	Token  int64
	Task   *Task
	// Attempts of the last write; more than 1 means another writer changed
	// the task in between and the mutation was re-evaluated on fresh state.
	Attempts int
}

func (w *Worker) Claim(id string) error {
	t, err := w.S.Claim(w.Tenant, id, w.Name)
	if err != nil {
		return err
	}
	w.TaskID, w.Token, w.Task = id, t.Lease.Token, t
	return nil
}

// Heartbeat extends the lease and refreshes the cached task.
func (w *Worker) Heartbeat() error {
	t, err := w.S.Heartbeat(w.Tenant, w.TaskID, w.Token)
	if err != nil {
		return err
	}
	w.Task = t
	return nil
}

// write performs an owner update, re-reading on version conflict so that the
// mutation's guards (for example the cancel flag) see the latest state.
// The first attempt uses the worker's cached version; only a conflict makes
// it re-read the task.
func (w *Worker) write(m Mutation) (int, error) {
	t, err := w.S.Update(w.Tenant, w.TaskID, w.Task.Version, w.Token, w.Name, m)
	n := 1
	if errors.Is(err, ErrVersionConflict) {
		var k int
		t, k, err = w.S.Retry(w.Tenant, w.TaskID, w.Token, w.Name, 2, m)
		n += k
	}
	w.Attempts = n
	if err == nil {
		w.Task = t
	}
	return n, err
}

// CallSpec is a validated read-only call (validation itself is chapter 10).
type CallSpec struct {
	Tool string
	Args map[string]string
}

// StartReads is a safe point: the write entry refuses tool_started once
// cancel was requested; otherwise it reserves tool budget for the calls it
// launches and records each call with an operation ID before anything runs.
func (w *Worker) StartReads(specs []CallSpec) ([]PendingAction, []string, error) {
	var launched []PendingAction
	var rejected []string
	_, err := w.write(func(t *Task) (string, string, error) {
		launched, rejected = nil, nil
		avail := t.ToolCallLimit - t.ToolCallsUsed
		for i, s := range specs {
			if i >= avail {
				rejected = append(rejected, s.Tool)
				continue
			}
			p := PendingAction{OpID: t.NewOpID(), Tool: s.Tool, Args: copyArgs(s.Args), ReadOnly: true, Token: w.Token}
			t.Pending = append(t.Pending, p)
			launched = append(launched, p)
		}
		if len(launched) == 0 {
			return "", "", fmt.Errorf("tool budget exhausted: %d/%d", t.ToolCallsUsed, t.ToolCallLimit)
		}
		t.ToolCallsUsed += len(launched)
		d := fmt.Sprintf("reserved %d call(s), budget %d/%d", len(launched), t.ToolCallsUsed, t.ToolCallLimit)
		if len(rejected) > 0 {
			d += "; over budget: " + strings.Join(rejected, ",")
		}
		return EvToolStarted, d, nil
	})
	if err != nil {
		return nil, nil, err // nothing was recorded, so nothing may be launched
	}
	return launched, rejected, nil
}

// FinishReads writes results as observations in proposal order. Only "ok"
// results become facts; error and aborted results stay as observations.
func (w *Worker) FinishReads(results []Result) error {
	_, err := w.write(func(t *Task) (string, string, error) {
		var ids []string
		for _, r := range results {
			idx := -1
			for i, p := range t.Pending {
				if p.OpID == r.OpID {
					idx = i
				}
			}
			if idx < 0 {
				return "", "", fmt.Errorf("no pending call %s", r.OpID)
			}
			t.Pending = append(t.Pending[:idx], t.Pending[idx+1:]...)
			o := Observation{ID: t.NewObsID(), OpID: r.OpID, Tool: r.Tool, Status: r.Status, Text: r.Text, Token: w.Token}
			if spec, ok := worldTools[r.Tool]; ok && r.Status == "ok" {
				o.Fact = spec.Fact
				t.Facts[spec.Fact] = Fact{Value: spec.Value, Evidence: []string{o.ID}, Source: "tool"}
			}
			t.Evidence = append(t.Evidence, o)
			ids = append(ids, o.ID+"="+r.Status)
		}
		if len(t.Pending) > 0 {
			return "", "", fmt.Errorf("calls still pending")
		}
		return EvToolFinished, strings.Join(ids, " "), nil
	})
	return err
}

// AckCancel ends the task at a safe point. The write entry refuses it when no
// cancel was requested or a call is still in flight.
func (w *Worker) AckCancel(detail string) error {
	_, err := w.write(func(t *Task) (string, string, error) {
		t.Outcome = "cancelled: " + t.CancelReason
		if detail != "" {
			t.Outcome += "; " + detail
		}
		return EvCancelAck, detail, nil
	})
	return err
}

// Accept completes the task; acceptance itself is chapter 10's job. The write
// entry refuses it once cancel was requested: completion and cancellation
// race, and whichever commits first decides.
func (w *Worker) Accept(outcome string) error {
	_, err := w.write(func(t *Task) (string, string, error) {
		t.Outcome = outcome
		return EvAccept, outcome, nil
	})
	return err
}

// RequestApproval parks the task for a human and releases the lease. The
// signature is derived from the tool and its arguments, so what is approved
// is exactly what will be sent.
func (w *Worker) RequestApproval(tool string, args map[string]string) error {
	sig := signature(tool, args)
	_, err := w.write(func(t *Task) (string, string, error) {
		var ev []string
		for _, o := range t.Evidence {
			if o.Status == "ok" {
				ev = append(ev, o.ID)
			}
		}
		t.PendingApproval = &PendingApproval{Tool: tool, Args: copyArgs(args), Signature: sig, Evidence: ev}
		return EvRequestApproval, sig, nil
	})
	return err
}

// StartApproved records the approved action as pending before sending it.
// This is the last safe point at which a cancel request can still win: the
// write entry refuses tool_started once the flag is set.
func (w *Worker) StartApproved() (PendingAction, error) {
	var p PendingAction
	_, err := w.write(func(t *Task) (string, string, error) {
		if t.ApprovedAction == nil {
			return "", "", errors.New("no approved action")
		}
		p = *t.ApprovedAction
		p.Args = copyArgs(p.Args)
		p.Token = w.Token
		t.Pending = append(t.Pending, p)
		t.ApprovedAction = nil
		return EvToolStarted, "side effect " + p.OpID + " recorded before send", nil
	})
	if err != nil {
		return PendingAction{}, err
	}
	return p, nil
}

// FinishAction records the result of a side-effecting call.
func (w *Worker) FinishAction(p PendingAction, result, how string) error {
	_, err := w.write(func(t *Task) (string, string, error) {
		idx := -1
		for i, q := range t.Pending {
			if q.OpID == p.OpID {
				idx = i
			}
		}
		if idx < 0 {
			return "", "", fmt.Errorf("no pending call %s", p.OpID)
		}
		t.Pending = append(t.Pending[:idx], t.Pending[idx+1:]...)
		o := Observation{ID: t.NewObsID(), OpID: p.OpID, Tool: p.Tool, Status: "ok", Text: result, Token: w.Token}
		t.Evidence = append(t.Evidence, o)
		return EvToolFinished, o.ID + " " + how, nil
	})
	return err
}

// Handoff stops the task and gives it to a person.
func (w *Worker) Handoff(reason string) error {
	_, err := w.write(func(t *Task) (string, string, error) {
		t.Outcome = "handed off: " + reason
		return EvHandoff, reason, nil
	})
	return err
}

// External actors (people, other systems) write without a token.

func ExternalUpdate(s *Store, tenant, id, actor string, m Mutation) (*Task, int, error) {
	return s.Retry(tenant, id, 0, actor, 3, m)
}

func RequestCancel(s *Store, tenant, id, actor, reason string) (*Task, int, error) {
	return ExternalUpdate(s, tenant, id, actor, func(t *Task) (string, string, error) {
		t.CancelRequested, t.CancelReason = true, reason
		if t.PendingApproval != nil {
			t.PendingApproval = nil // an approval can no longer be granted
		}
		if !t.Status.Held() {
			t.Outcome = "cancelled: " + reason
		}
		return EvCancelRequest, reason, nil
	})
}

func GrantApproval(s *Store, tenant, id, actor string) (*Task, int, error) {
	return ExternalUpdate(s, tenant, id, actor, func(t *Task) (string, string, error) {
		if t.PendingApproval == nil {
			return "", "", errors.New("nothing to approve")
		}
		// The approved action is copied from the request, so the arguments
		// sent are the ones the human saw. Binding and expiry: chapter 12.
		a := PendingAction{OpID: t.NewOpID(), Tool: t.PendingApproval.Tool,
			Args: copyArgs(t.PendingApproval.Args)}
		t.ApprovedAction = &a
		t.PendingApproval = nil
		return EvApprovalGranted, "approved " + a.OpID, nil
	})
}

func Supplement(s *Store, tenant, id, actor, key, value string) (*Task, int, error) {
	return ExternalUpdate(s, tenant, id, actor, func(t *Task) (string, string, error) {
		t.Facts[key] = Fact{Value: value, Evidence: []string{"human:" + actor}, Source: "human"}
		return EvSupplement, key, nil
	})
}

func signature(tool string, args map[string]string) string {
	parts := make([]string, 0, len(args))
	for _, k := range sortedKeys(args) {
		parts = append(parts, k+"="+args[k])
	}
	return tool + "(" + strings.Join(parts, ",") + ")"
}

// worldTools are the teaching fixtures; tool names and facts follow chapter 10.
var worldTools = map[string]ReadTool{
	"query_service_metric": {Fact: "error_by_instance", Value: "pay-7 23.0%, pay-9 22.6%, others <= 0.3%",
		Text: "error rate by instance: pay-7 23.0%, pay-9 22.6%, other 7 <= 0.3%"},
	"list_service_releases": {Fact: "deploy_scope", Value: "v1.8.3 canary on pay-7, pay-9 at 09:58",
		Text: "09:58 v1.8.3 canary to pay-7, pay-9"},
	"query_dependency_health": {Fact: "dependency_health", Value: "ledger p99 120ms, errors 0.1%",
		Text: "ledger server p99 120ms, error rate 0.1%"},
}

func sortedKeys[M ~map[string]V, V any](m M) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
