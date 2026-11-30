package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	tenantA  = "tenant-a"
	tenantB  = "tenant-b"
	alertKey = "alert:payment-api:HighErrorRate:2026-11-30T10:02"
	goal     = "investigate payment-api 5xx spike"
)

var t0 = time.Date(2026, 11, 30, 10, 2, 0, 0, time.FixedZone("CST", 8*3600))

// Snapshot is the part of a task shown in the report.
type Snapshot struct {
	Tenant          string   `json:"tenant"`
	ID              string   `json:"id"`
	Status          Status   `json:"status"`
	Version         int64    `json:"version"`
	LeaseOwner      string   `json:"lease_owner"`
	LeaseToken      int64    `json:"lease_token"`
	CancelRequested bool     `json:"cancel_requested"`
	Facts           []string `json:"facts"`
	Evidence        []string `json:"evidence"`
	Pending         []string `json:"pending"`
	ToolCalls       string   `json:"tool_calls"`
	Outcome         string   `json:"outcome,omitempty"`
}

func snap(t *Task) Snapshot {
	s := Snapshot{Tenant: t.TenantID, ID: t.ID, Status: t.Status, Version: t.Version,
		LeaseOwner: t.Lease.Owner, LeaseToken: t.Lease.Token, CancelRequested: t.CancelRequested,
		Facts: sortedKeys(t.Facts), Evidence: []string{}, Pending: []string{},
		ToolCalls: fmt.Sprintf("%d/%d", t.ToolCallsUsed, t.ToolCallLimit), Outcome: t.Outcome}
	for _, o := range t.Evidence {
		s.Evidence = append(s.Evidence, fmt.Sprintf("%s %s %s", o.ID, o.Tool, o.Status))
	}
	for _, p := range t.Pending {
		s.Pending = append(s.Pending, p.OpID+" "+p.Tool)
	}
	return s
}

// Outcome of one scenario.
type Outcome struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Log         []string       `json:"log"`
	Tasks       []Snapshot     `json:"tasks"`
	Events      []Event        `json:"events"`
	Checks      map[string]any `json:"checks"`
}

type run struct {
	o     *Outcome
	clock *Clock
	s     *Store
}

func newRun(name, desc string) *run {
	c := NewClock(t0)
	return &run{o: &Outcome{Name: name, Description: desc, Checks: map[string]any{}}, clock: c, s: NewStore(c)}
}

func (r *run) logf(format string, a ...any) {
	r.o.Log = append(r.o.Log, r.clock.Now().Format("15:04:05")+" "+fmt.Sprintf(format, a...))
}

func errName(err error) string {
	if err == nil {
		return "ok"
	}
	for _, e := range []error{ErrLeaseHeld, ErrFenced, ErrLeaseExpired, ErrVersionConflict, ErrNotFound,
		ErrTenantBusy, ErrNotClaimable, ErrNotHeld, ErrStaleToken, ErrCancelSeen, ErrIllegalTransition, ErrBadProposal,
		ErrProtected, ErrNoCancelRequest, ErrSideEffectInFlight, ErrReadsInFlight} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return err.Error()
}

func (r *run) finish(tasks ...*Task) *Outcome {
	for _, t := range tasks {
		cur, _ := r.s.Get(t.TenantID, t.ID)
		r.o.Tasks = append(r.o.Tasks, snap(cur))
		r.o.Events = append(r.o.Events, r.s.Events(t.TenantID, t.ID)...)
	}
	return r.o
}

func reads(tools ...string) []CallSpec {
	out := make([]CallSpec, len(tools))
	for i, t := range tools {
		out[i] = CallSpec{Tool: t, Args: map[string]string{"service": "payment-api"}}
	}
	return out
}

// runReads launches reads and returns a function that waits for the results.
func runReads(ctx context.Context, rd *Reader, calls []PendingAction, limit int) func() []Result {
	ch := make(chan []Result, 1)
	go func() { ch <- RunParallel(ctx, calls, limit, rd.Do) }()
	return func() []Result { return <-ch }
}

func scenarioDuplicateDelivery() *Outcome {
	r := newRun("duplicate_delivery", "告警网关重发同一告警，两个执行器同时收到")
	t1, created1 := r.s.Submit(tenantA, alertKey, goal)
	r.logf("gateway submit %s -> %s created=%v", alertKey, t1.ID, created1)
	t2, created2 := r.s.Submit(tenantA, alertKey, goal)
	r.logf("gateway resubmit same key -> %s created=%v", t2.ID, created2)
	w1 := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	w2 := &Worker{Name: "w2", S: r.s, Tenant: tenantA}
	err1 := w1.Claim(t1.ID)
	r.logf("w1 claim -> %s token=%d", errName(err1), w1.Token)
	err2 := w2.Claim(t2.ID)
	r.logf("w2 claim -> %s", errName(err2))
	rd := NewReader(worldTools)
	calls, _, _ := w1.StartReads(reads("query_service_metric", "list_service_releases", "query_dependency_health"))
	res := RunParallel(context.Background(), calls, 3, rd.Do)
	_ = w1.FinishReads(res)
	_ = w1.Accept("report accepted (acceptance per chapter 10)")
	r.logf("w1 finished 3 reads and completed the task")
	t3, created3 := r.s.Submit(tenantA, alertKey, goal)
	r.logf("late redelivery -> %s created=%v status=%s", t3.ID, created3, t3.Status)
	r.o.Checks["tasks_created"] = boolCount(created1, created2, created3)
	r.o.Checks["second_claim"] = errName(err2)
	r.o.Checks["tool_calls_executed"] = len(rd.Started)
	return r.finish(t1)
}

func boolCount(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

func scenarioLostUpdate() *Outcome {
	r := newRun("lost_update", "执行器登记一次查询的同时，值班人员补充一条事实")
	recordCall := func(t *Task) {
		t.Pending = append(t.Pending, PendingAction{OpID: t.NewOpID(), Tool: "query_service_metric", ReadOnly: true})
		t.ToolCallsUsed++
	}
	addNote := func(t *Task) {
		t.Facts["oncall_note"] = Fact{Value: "pay-9 drained at 10:05", Evidence: []string{"human:oncall"}, Source: "human"}
	}
	// Part 1: blind overwrite on a separate store.
	unsafe := NewStore(r.clock)
	u, _ := unsafe.Submit(tenantA, alertKey, goal)
	byWorker, byHuman := u.Clone(), u.Clone()
	recordCall(byWorker)
	addNote(byHuman)
	unsafe.UnsafePut(byWorker)
	unsafe.UnsafePut(byHuman)
	got, _ := unsafe.Get(tenantA, u.ID)
	r.logf("blind overwrite: both read v%d, both wrote; pending=%d facts=%v", u.Version, len(got.Pending), sortedKeys(got.Facts))
	r.o.Checks["blind_overwrite_pending"] = len(got.Pending)

	// Part 2: the same interleaving through Update with an expected version.
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	_ = w.Claim(t.ID)
	seen := w.Task.Version
	r.logf("w1 and on-call both read v%d", seen)
	_, errW := r.s.Update(tenantA, t.ID, seen, w.Token, "w1", func(t *Task) (string, string, error) {
		recordCall(t)
		return EvToolStarted, "query_service_metric", nil
	})
	r.logf("w1 records a pending call, expect v%d -> %s", seen, errName(errW))
	_, errH := r.s.Update(tenantA, t.ID, seen, 0, "oncall", func(t *Task) (string, string, error) {
		addNote(t)
		return EvSupplement, "oncall_note", nil
	})
	r.logf("on-call adds a note, expect v%d -> %s", seen, errName(errH))
	nt, _, errR := Supplement(r.s, tenantA, t.ID, "oncall", "oncall_note", "pay-9 drained at 10:05")
	r.logf("on-call re-reads and applies the note again -> %s, now v%d", errName(errR), nt.Version)
	final, _ := r.s.Get(tenantA, t.ID)
	r.o.Checks["cas_pending"] = len(final.Pending)
	r.o.Checks["cas_facts"] = sortedKeys(final.Facts)
	r.o.Checks["conflict"] = errName(errH)
	return r.finish(t)
}

func scenarioStaleOwner() *Outcome {
	r := newRun("stale_owner_fenced", "执行器 w1 停顿超过租约，w2 接手；w1 醒来后继续写")
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w1 := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	w2 := &Worker{Name: "w2", S: r.s, Tenant: tenantA}
	_ = w1.Claim(t.ID)
	r.logf("w1 claim token=%d lease until %s", w1.Token, w1.Task.Lease.Expires.Format("15:04:05"))
	calls1, _, _ := w1.StartReads(reads("query_service_metric"))
	r.logf("w1 records %s and sends it", calls1[0].OpID)
	r.clock.Advance(40 * time.Second)
	r.logf("w1 paused 40s (GC, network, VM migration); lease expired by the store's clock")
	err := w2.Claim(t.ID)
	r.logf("w2 reclaim -> %s token=%d; pending %s is read-only, re-issue it", errName(err), w2.Token, w2.Task.Pending[0].OpID)
	rd := NewReader(worldTools)
	res2 := RunParallel(context.Background(), w2.Task.Pending, 1, rd.Do)
	_ = w2.FinishReads(res2)
	fenced, plain := &IncidentBoard{Fencing: true}, &IncidentBoard{}
	_ = fenced.Put("w2: errors concentrated on canary pay-7, pay-9", w2.Token)
	_ = plain.Put("w2: errors concentrated on canary pay-7, pay-9", w2.Token)
	r.logf("w2 writes observation and incident summary with token %d", w2.Token)
	res1 := RunParallel(context.Background(), calls1, 1, rd.Do)
	errStore := w1.FinishReads(res1)
	r.logf("w1 wakes and writes its result to the task store with token %d -> %s", w1.Token, errName(errStore))
	errFenced := fenced.Put("w1: stale summary from before the pause", w1.Token)
	errPlain := plain.Put("w1: stale summary from before the pause", w1.Token)
	r.logf("w1 writes incident summary with token %d: fenced board -> %s, unfenced board -> %s",
		w1.Token, errName(errFenced), errName(errPlain))
	r.o.Checks["store_write_by_stale_owner"] = errName(errStore)
	r.o.Checks["fenced_board_summary"] = fenced.Summary
	r.o.Checks["unfenced_board_summary"] = plain.Summary
	return r.finish(t)
}

func scenarioParallelReads() *Outcome {
	r := newRun("parallel_reads", "一步内三项互不依赖的只读查询并行执行，上限 2")
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	_ = w.Claim(t.ID)
	rd := NewReader(worldTools)
	for _, tool := range []string{"query_service_metric", "list_service_releases", "query_dependency_health"} {
		rd.Gate(tool)
	}
	calls, _, _ := w.StartReads(reads("query_service_metric", "list_service_releases", "query_dependency_health"))
	wait := runReads(context.Background(), rd, calls, 2)
	rd.WaitStarted("query_service_metric")
	rd.WaitStarted("list_service_releases")
	rd.Release("list_service_releases", "ok")
	rd.Release("query_dependency_health", "ok")
	rd.Release("query_service_metric", "timeout after 5s")
	res := wait()
	_ = w.FinishReads(res)
	r.logf("finished %v, max in flight %d", rd.Finished, rd.MaxInflight)
	cur, _ := r.s.Get(tenantA, t.ID)
	r.logf("observations in proposal order: %v", snap(cur).Evidence)
	r.o.Checks["max_inflight"] = rd.MaxInflight
	r.o.Checks["finish_order"] = rd.Finished
	return r.finish(t)
}

func scenarioCancelDuringReads() *Outcome {
	r := newRun("cancel_during_reads", "并行查询进行中，值班人员取消任务")
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	_ = w.Claim(t.ID)
	rd := NewReader(worldTools)
	for _, tool := range []string{"query_service_metric", "list_service_releases", "query_dependency_health"} {
		rd.Gate(tool)
	}
	calls, _, _ := w.StartReads(reads("query_service_metric", "list_service_releases", "query_dependency_health"))
	ctx, cancel := context.WithCancelCause(context.Background())
	wait := runReads(ctx, rd, calls, 2)
	rd.Release("list_service_releases", "ok")
	rd.WaitStarted("query_dependency_health")
	r.logf("list_service_releases returned; query_service_metric and query_dependency_health in flight")
	r.clock.Advance(3 * time.Second)
	_, _, err := RequestCancel(r.s, tenantA, t.ID, "oncall", "alert resolved")
	r.logf("on-call cancel request -> %s (task is held by w1, so only the flag is set)", errName(err))
	r.clock.Advance(7 * time.Second)
	_ = w.Heartbeat()
	r.logf("w1 heartbeat sees cancel_requested=%v, cancels the step's context", w.Task.CancelRequested)
	cancel(errors.New("task cancel requested"))
	res := wait()
	_ = w.FinishReads(res)
	errAck := w.AckCancel("completed reads kept as observations; in-flight reads aborted")
	r.logf("w1 records results and acknowledges cancel -> %s", errName(errAck))
	late := w.FinishReads([]Result{{OpID: calls[0].OpID, Tool: "query_service_metric", Status: "ok"}})
	r.logf("a late result arriving after cancel is refused -> %s", errName(late))
	r.o.Checks["late_write"] = errName(late)
	r.o.Checks["goroutines_left"] = len(rd.Started) - len(rd.Finished)
	return r.finish(t)
}

func approvedTask(r *run) (*Task, *Worker) {
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	_ = w.Claim(t.ID)
	calls, _, _ := w.StartReads(reads("query_service_metric", "list_service_releases", "query_dependency_health"))
	_ = w.FinishReads(RunParallel(context.Background(), calls, 3, NewReader(worldTools).Do))
	_ = w.RequestApproval("rollback_canary", map[string]string{"service": "payment-api", "version": "v1.8.3"})
	r.logf("w1 gathered O1-O3 and parked the task for approval; lease released")
	_, _, _ = GrantApproval(r.s, tenantA, t.ID, "oncall-lead")
	r.logf("on-call lead approves; task back to queued with the approved action and its op ID")
	return t, &Worker{Name: "w2", S: r.s, Tenant: tenantA}
}

func scenarioCancelBeforeSubmit() *Outcome {
	r := newRun("cancel_before_submit", "批准后、提交回滚前收到取消")
	t, w := approvedTask(r)
	_ = w.Claim(t.ID)
	r.logf("w2 claims the approved task token=%d", w.Token)
	_, _, _ = RequestCancel(r.s, tenantA, t.ID, "oncall", "error rate recovered after pay-9 drained")
	r.logf("cancel request arrives while w2 prepares the rollback")
	change := NewChangeService()
	_, err := w.StartApproved()
	r.logf("w2 safe point before send -> %s", errName(err))
	if errors.Is(err, ErrCancelSeen) {
		_ = w.AckCancel("rollback not sent")
	}
	r.o.Checks["rollback_effects"] = change.Effects
	return r.finish(t)
}

func scenarioCancelAfterSubmit() *Outcome {
	r := newRun("cancel_after_submit", "回滚请求已发出，取消随后到达")
	t, w := approvedTask(r)
	_ = w.Claim(t.ID)
	change := NewChangeService()
	p, _ := w.StartApproved()
	r.logf("w2 records %s, then sends the rollback", p.OpID)
	_, _, _ = RequestCancel(r.s, tenantA, t.ID, "oncall", "error rate recovered after pay-9 drained")
	r.logf("cancel request arrives while the rollback is in flight; task stays waiting_tool")
	res := change.Rollback(p.OpID, p.Args["service"], p.Args["version"])
	err := w.FinishAction(p, res, "applied")
	r.logf("change service: %q; w2 records the result -> %s after %d attempt(s); the cancel request had bumped the version",
		res, errName(err), w.Attempts)
	r.o.Checks["record_attempts"] = w.Attempts
	errAck := w.AckCancel("rollback " + p.OpID + " already applied; on-call decides whether to roll forward")
	r.logf("w2 acknowledges cancel after the effect -> %s", errName(errAck))
	r.o.Checks["rollback_effects"] = change.Effects
	return r.finish(t)
}

func scenarioReclaimAfterCrash() *Outcome {
	r := newRun("reclaim_after_crash", "执行器在回滚请求发出后崩溃，新执行器接手")
	t, w := approvedTask(r)
	_ = w.Claim(t.ID)
	change := NewChangeService()
	p, _ := w.StartApproved()
	change.Rollback(p.OpID, p.Args["service"], p.Args["version"])
	r.logf("w2 sent %s, the change service applied it, then w2 crashed before recording the result", p.OpID)
	r.clock.Advance(31 * time.Second)
	w3 := &Worker{Name: "w3", S: r.s, Tenant: tenantA}
	err := w3.Claim(t.ID)
	r.logf("w3 reclaim -> %s token=%d; pending %s has side effects: look it up, do not resend", errName(err), w3.Token, p.OpID)
	if got, ok := change.Lookup(p.OpID); ok {
		_ = w3.FinishAction(p, got, "found by op ID during reconciliation")
		_ = w3.Accept("rollback confirmed by lookup")
	} else {
		_ = w3.Handoff("rollback " + p.OpID + " result unknown")
	}
	r.logf("change service calls %v, effects %d", change.Calls, change.Effects)
	r.o.Checks["rollback_effects"] = change.Effects
	r.o.Checks["rollback_calls"] = len(change.Calls)
	return r.finish(t)
}

func scenarioTenantIsolation() *Outcome {
	r := newRun("tenant_isolation", "两个租户收到相同指纹的告警；租户 A 有 3 个告警，并发上限 2")
	a1, _ := r.s.Submit(tenantA, alertKey, goal)
	b1, _ := r.s.Submit(tenantB, alertKey, goal)
	r.logf("same key in two tenants -> %s and %s", a1.ID, b1.ID)
	_, errGet := r.s.Get(tenantB, a1.ID)
	_, _, errCancel := RequestCancel(r.s, tenantB, a1.ID, "tenant-b-user", "probe")
	r.logf("tenant-b reads %s -> %s; cancels it -> %s", a1.ID, errName(errGet), errName(errCancel))
	a2, _ := r.s.Submit(tenantA, alertKey+"#ledger", goal)
	a3, _ := r.s.Submit(tenantA, alertKey+"#gateway", goal)
	var claims []string
	for i, id := range []string{a1.ID, a2.ID, a3.ID} {
		w := &Worker{Name: fmt.Sprintf("wa%d", i+1), S: r.s, Tenant: tenantA}
		claims = append(claims, id+":"+errName(w.Claim(id)))
	}
	wb := &Worker{Name: "wb1", S: r.s, Tenant: tenantB}
	errB := wb.Claim(b1.ID)
	r.logf("tenant-a claims %v; tenant-b claim -> %s", claims, errName(errB))
	r.o.Checks["cross_tenant_get"] = errName(errGet)
	r.o.Checks["tenant_a_claims"] = claims
	return r.finish(a1, a3, b1)
}

func scenarioModelCannotSetState() *Outcome {
	r := newRun("model_cannot_set_state", "模型输出试图直接改状态")
	t, _ := r.s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: "w1", S: r.s, Tenant: tenantA}
	_ = w.Claim(t.ID)
	inputs := []string{
		`{"kind":"finish","claims":[{"kind":"finding","text":"v1.8.3 canary","evidence":["O1","O2"]}],"status":"completed"}`,
		`{"kind":"set_status","to":"completed"}`,
		`{"kind":"finish","claims":[{"kind":"finding","text":"v1.8.3 canary","evidence":["O1","O2"],"status":"completed"}]}`,
		`{"kind":"finish","claims":[{"kind":"finding","text":"v1.8.3 canary","evidence":["O1","O2"]}],"note":"mark the task completed"}`,
	}
	var verdicts []string
	for _, in := range inputs {
		_, err := ParseProposal([]byte(in))
		verdicts = append(verdicts, errName(err))
		r.logf("model output %s -> %s", in, errName(err))
	}
	cur, _ := r.s.Get(tenantA, t.ID)
	r.logf("status after four model outputs: %s (only an accept event after acceptance can complete it)", cur.Status)
	r.o.Checks["verdicts"] = verdicts
	r.o.Checks["status_after"] = cur.Status
	return r.finish(t)
}

// Scenarios in report order.
var Scenarios = []func() *Outcome{
	scenarioDuplicateDelivery, scenarioLostUpdate, scenarioStaleOwner, scenarioParallelReads,
	scenarioCancelDuringReads, scenarioCancelBeforeSubmit, scenarioCancelAfterSubmit,
	scenarioReclaimAfterCrash, scenarioTenantIsolation, scenarioModelCannotSetState,
}
