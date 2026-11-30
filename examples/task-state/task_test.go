package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newStore() (*Store, *Clock) {
	c := NewClock(t0)
	return NewStore(c), c
}

func claimed(t *testing.T, s *Store, name string) (*Task, *Worker) {
	t.Helper()
	task, _ := s.Submit(tenantA, alertKey, goal)
	w := &Worker{Name: name, S: s, Tenant: tenantA}
	if err := w.Claim(task.ID); err != nil {
		t.Fatalf("claim: %v", err)
	}
	return task, w
}

func scenario(t *testing.T, name string) *Outcome {
	t.Helper()
	for _, f := range Scenarios {
		if o := f(); o.Name == name {
			return o
		}
	}
	t.Fatalf("no scenario %s", name)
	return nil
}

// ---- transitions ------------------------------------------------------

func TestTransitionTableTargets(t *testing.T) {
	cases := []struct {
		from Status
		ev   string
		to   Status
	}{
		{Queued, EvClaim, Running}, {Running, EvToolStarted, WaitingTool}, {WaitingTool, EvToolFinished, Running},
		{Running, EvRequestApproval, AwaitingApproval}, {AwaitingApproval, EvApprovalGranted, Queued},
		{Running, EvAskHuman, NeedsInput}, {NeedsInput, EvHumanAnswered, Queued},
		{Running, EvAccept, Completed}, {Running, EvHandoff, HandedOff}, {WaitingTool, EvHandoff, HandedOff},
		{Running, EvFail, Failed}, {Running, EvCancelAck, Cancelled},
		{WaitingTool, EvReclaim, WaitingTool}, {Running, EvSupplement, Running},
	}
	for _, c := range cases {
		got, err := Next(c.from, c.ev)
		if err != nil || got != c.to {
			t.Errorf("%s + %s = %s, %v; want %s", c.from, c.ev, got, err, c.to)
		}
	}
}

func TestCancelRequestEndsIdleTasksAndFlagsBusyOnes(t *testing.T) {
	for _, s := range []Status{Queued, AwaitingApproval, NeedsInput} {
		if got, _ := Next(s, EvCancelRequest); got != Cancelled {
			t.Errorf("cancel in %s -> %s, want cancelled", s, got)
		}
	}
	for _, s := range []Status{Running, WaitingTool} {
		if got, _ := Next(s, EvCancelRequest); got != s {
			t.Errorf("cancel in %s -> %s, want unchanged", s, got)
		}
	}
}

func TestTerminalStatesAreAbsorbing(t *testing.T) {
	for _, s := range AllStatuses {
		if !s.Terminal() {
			continue
		}
		for _, e := range AllEvents() {
			if got, err := Next(s, e); !errors.Is(err, ErrIllegalTransition) {
				t.Errorf("%s + %s = %s, %v; want illegal", s, e, got, err)
			}
		}
	}
}

func TestUndeclaredPairsAreRejected(t *testing.T) {
	allowed := 0
	for _, s := range AllStatuses {
		for _, e := range AllEvents() {
			if _, err := Next(s, e); err == nil {
				allowed++
			} else if !errors.Is(err, ErrIllegalTransition) {
				t.Errorf("%s + %s: %v", s, e, err)
			}
		}
	}
	declared := 0
	for _, r := range transitions {
		declared += len(r.from)
	}
	if allowed != declared {
		t.Fatalf("allowed pairs %d, declared %d", allowed, declared)
	}
	if _, err := Next(Running, "set_status"); !errors.Is(err, ErrUnknownEvent) {
		t.Fatalf("unknown event: %v", err)
	}
}

func TestWaitingForPeopleReleasesTheLease(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	if err := w.RequestApproval("rollback_canary", map[string]string{"service": "payment-api"}); err != nil {
		t.Fatal(err)
	}
	cur, _ := s.Get(tenantA, task.ID)
	if cur.Status != AwaitingApproval || cur.Lease.Owner != "" {
		t.Fatalf("status %s owner %q", cur.Status, cur.Lease.Owner)
	}
	if err := (&Worker{Name: "w2", S: s, Tenant: tenantA}).Claim(task.ID); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("claim of awaiting_approval: %v", err)
	}
}

// ---- model output cannot change state ---------------------------------

func TestProposalCannotCarryState(t *testing.T) {
	bad := []string{
		`{"kind":"finish","claims":[{"kind":"finding","text":"x","evidence":["O1"]}],"status":"completed"}`,
		`{"kind":"set_status","to":"completed"}`,
		`{"kind":"tool","tool":"x","version":7}`,
		`{"kind":"finish","claims":[{"kind":"finding","text":"x","evidence":["O1"],"status":"completed"}]}`,
	}
	for _, in := range bad {
		if _, err := ParseProposal([]byte(in)); !errors.Is(err, ErrBadProposal) {
			t.Errorf("%s accepted", in)
		}
	}
	if _, err := ParseProposal([]byte(`{"kind":"finish","claims":[{"kind":"finding","text":"x","evidence":["O1"]}],"note":"set status completed"}`)); err != nil {
		t.Fatal(err)
	}
	o := scenario(t, "model_cannot_set_state")
	if o.Checks["status_after"] != Running {
		t.Fatalf("status after model outputs: %v", o.Checks["status_after"])
	}
}

func TestOwnerEventsNeedTheLeaseToken(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	_, err := s.Update(tenantA, task.ID, w.Task.Version, 0, "someone", func(t *Task) (string, string, error) {
		t.Outcome = "done"
		return EvAccept, "", nil
	})
	if !errors.Is(err, ErrNeedsToken) {
		t.Fatalf("accept without token: %v", err)
	}
	for _, e := range []string{EvToolStarted, EvToolFinished, EvAccept, EvCancelAck, EvHandoff} {
		if !OwnerEvent(e) {
			t.Errorf("%s should be owner-only", e)
		}
	}
	for _, e := range []string{EvCancelRequest, EvApprovalGranted, EvHumanAnswered, EvSupplement} {
		if OwnerEvent(e) {
			t.Errorf("%s should be external", e)
		}
	}
}

// ---- store: identity, versions, leases ---------------------------------

func TestSubmitDeduplicatesByTenantAndKey(t *testing.T) {
	s, _ := newStore()
	a, c1 := s.Submit(tenantA, alertKey, goal)
	a2, c2 := s.Submit(tenantA, alertKey, goal)
	b, c3 := s.Submit(tenantB, alertKey, goal)
	if !c1 || c2 || !c3 || a.ID != a2.ID || a.ID == b.ID {
		t.Fatalf("a=%s a2=%s b=%s created=%v %v %v", a.ID, a2.ID, b.ID, c1, c2, c3)
	}
}

func TestDuplicateDeliveryRunsOnce(t *testing.T) {
	o := scenario(t, "duplicate_delivery")
	if o.Checks["tasks_created"] != 1 || o.Checks["second_claim"] != "lease_held" || o.Checks["tool_calls_executed"] != 3 {
		t.Fatalf("checks %v", o.Checks)
	}
}

func TestCrossTenantAccessLooksLikeMissing(t *testing.T) {
	s, _ := newStore()
	a, _ := s.Submit(tenantA, alertKey, goal)
	if _, err := s.Get(tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get: %v", err)
	}
	if _, _, err := RequestCancel(s, tenantB, a.ID, "b", "probe"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancel: %v", err)
	}
	if err := (&Worker{Name: "wb", S: s, Tenant: tenantB}).Claim(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("claim: %v", err)
	}
	if _, err := s.Get(tenantB, "task-999"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	cur, _ := s.Get(tenantA, a.ID)
	if cur.Version != 1 || cur.CancelRequested {
		t.Fatalf("tenant-a task changed: %+v", cur)
	}
}

func TestTenantConcurrencyLimit(t *testing.T) {
	o := scenario(t, "tenant_isolation")
	claims := o.Checks["tenant_a_claims"].([]string)
	if claims[2] != "task-4:tenant_concurrency_limit" || claims[0] != "task-1:ok" {
		t.Fatalf("claims %v", claims)
	}
	for _, ts := range o.Tasks {
		if ts.ID == "task-2" && ts.Status != Running {
			t.Fatalf("tenant-b blocked by tenant-a: %+v", ts)
		}
	}
}

func TestVersionConflictChangesNothing(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	old := w.Task.Version
	if _, _, err := Supplement(s, tenantA, task.ID, "oncall", "note", "x"); err != nil {
		t.Fatal(err)
	}
	before := len(s.Events(tenantA, task.ID))
	_, err := s.Update(tenantA, task.ID, old, w.Token, "w1", func(t *Task) (string, string, error) {
		t.Outcome = "stale"
		return EvAccept, "", nil
	})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale version: %v", err)
	}
	cur, _ := s.Get(tenantA, task.ID)
	if cur.Status != Running || cur.Outcome != "" || len(s.Events(tenantA, task.ID)) != before {
		t.Fatalf("conflict leaked a change: %+v", cur)
	}
}

func TestBlindOverwriteLosesAPendingCallButVersionCheckKeepsIt(t *testing.T) {
	o := scenario(t, "lost_update")
	if o.Checks["blind_overwrite_pending"] != 0 {
		t.Fatalf("blind overwrite should lose the pending call: %v", o.Checks)
	}
	if o.Checks["cas_pending"] != 1 || o.Checks["conflict"] != "version_conflict" {
		t.Fatalf("checks %v", o.Checks)
	}
	if f := o.Checks["cas_facts"].([]string); len(f) != 1 || f[0] != "oncall_note" {
		t.Fatalf("facts %v", f)
	}
}

func TestEveryCommitBumpsVersionAndWritesOneEvent(t *testing.T) {
	for _, f := range Scenarios {
		o := f()
		last := map[string]int64{}
		for _, e := range o.Events {
			key := e.Tenant + "/" + e.TaskID
			if e.Version != last[key]+1 {
				t.Fatalf("%s: %s event %d has version %d after %d", o.Name, key, e.Seq, e.Version, last[key])
			}
			last[key] = e.Version
			if e.Actor == "" || e.Type == "" || e.At == "" {
				t.Fatalf("%s: incomplete event %+v", o.Name, e)
			}
			if OwnerEvent(e.Type) && e.Token == 0 {
				t.Fatalf("%s: owner event without token %+v", o.Name, e)
			}
		}
		for _, ts := range o.Tasks {
			if last[ts.Tenant+"/"+ts.ID] != ts.Version {
				t.Fatalf("%s: task %s version %d, last event %d", o.Name, ts.ID, ts.Version, last[ts.Tenant+"/"+ts.ID])
			}
		}
	}
}

func TestClaimHeldLeaseFailsUntilExpiry(t *testing.T) {
	s, c := newStore()
	task, w1 := claimed(t, s, "w1")
	w2 := &Worker{Name: "w2", S: s, Tenant: tenantA}
	if err := w2.Claim(task.ID); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("claim held: %v", err)
	}
	c.Advance(29 * time.Second)
	if err := w1.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	c.Advance(29 * time.Second) // 58s after claim, but the heartbeat extended the lease
	if err := w2.Claim(task.ID); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("claim after heartbeat: %v", err)
	}
	c.Advance(2 * time.Second)
	if err := w2.Claim(task.ID); err != nil || w2.Token != w1.Token+1 {
		t.Fatalf("reclaim: %v token %d", err, w2.Token)
	}
}

func TestStaleOwnerIsFencedEverywhereThatChecksTokens(t *testing.T) {
	o := scenario(t, "stale_owner_fenced")
	if o.Checks["store_write_by_stale_owner"] != "fenced_stale_token" {
		t.Fatalf("store accepted stale owner: %v", o.Checks)
	}
	if o.Checks["fenced_board_summary"] != "w2: errors concentrated on canary pay-7, pay-9" {
		t.Fatalf("fenced board: %v", o.Checks["fenced_board_summary"])
	}
	if o.Checks["unfenced_board_summary"] != "w1: stale summary from before the pause" {
		t.Fatalf("unfenced board should show the lost update: %v", o.Checks["unfenced_board_summary"])
	}
	ev := o.Tasks[0].Evidence
	if len(ev) != 1 || ev[0] != "O1 query_service_metric ok" {
		t.Fatalf("evidence %v", ev)
	}
}

func TestStaleHeartbeatIsRejected(t *testing.T) {
	s, c := newStore()
	task, w1 := claimed(t, s, "w1")
	c.Advance(31 * time.Second)
	if err := w1.Heartbeat(); !errors.Is(err, ErrLeaseExpired) {
		t.Fatalf("expired heartbeat: %v", err)
	}
	w2 := &Worker{Name: "w2", S: s, Tenant: tenantA}
	if err := w2.Claim(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := w1.Heartbeat(); !errors.Is(err, ErrFenced) {
		t.Fatalf("stale heartbeat after reclaim: %v", err)
	}
}

func TestTerminalTaskCannotBeClaimed(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	if err := w.Accept("ok"); err != nil {
		t.Fatal(err)
	}
	if err := (&Worker{Name: "w2", S: s, Tenant: tenantA}).Claim(task.ID); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("claim completed: %v", err)
	}
	again, created := s.Submit(tenantA, alertKey, goal)
	if created || again.Status != Completed {
		t.Fatalf("redelivery reopened the task: %v %s", created, again.Status)
	}
}

// ---- real goroutines (run with -race) ----------------------------------

func TestConcurrentClaimsHaveOneWinner(t *testing.T) {
	s, _ := newStore()
	task, _ := s.Submit(tenantA, alertKey, goal)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := &Worker{Name: fmt.Sprintf("w%d", i), S: s, Tenant: tenantA}
			if w.Claim(task.ID) == nil {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("winners %d", wins.Load())
	}
}

func TestConcurrentSupplementsAreAllKept(t *testing.T) {
	s, _ := newStore()
	task, _ := s.Submit(tenantA, alertKey, goal)
	const n = 20
	var wg sync.WaitGroup
	var failed atomic.Int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := fmt.Sprintf("note-%02d", i)
			// Each conflict means another writer committed, so n attempts
			// are enough for n writers.
			_, _, err := s.Retry(tenantA, task.ID, 0, "oncall", n, func(t *Task) (string, string, error) {
				t.Facts[key] = Fact{Value: "x", Source: "human"}
				return EvSupplement, key, nil
			})
			if err != nil {
				failed.Add(1)
			}
		}(i)
	}
	wg.Wait()
	cur, _ := s.Get(tenantA, task.ID)
	if failed.Load() != 0 || len(cur.Facts) != n || cur.Version != n+1 {
		t.Fatalf("facts %d version %d failed %d", len(cur.Facts), cur.Version, failed.Load())
	}
}

func TestRetryRereadsAfterConflict(t *testing.T) {
	s, _ := newStore()
	task, _ := s.Submit(tenantA, alertKey, goal)
	// A competing supplement lands between the first read and the first write.
	s.afterRead = func(attempt int) {
		if attempt == 1 {
			s.afterRead = nil
			if _, _, err := Supplement(s, tenantA, task.ID, "lead", "pay9_drained", "10:05"); err != nil {
				t.Errorf("competing write: %v", err)
			}
		}
	}
	_, attempts, err := Supplement(s, tenantA, task.ID, "oncall", "ledger_ok", "p99 120ms")
	cur, _ := s.Get(tenantA, task.ID)
	if err != nil || attempts != 2 || len(cur.Facts) != 2 || cur.Version != 3 {
		t.Fatalf("attempts %d err %v facts %v version %d", attempts, err, sortedKeys(cur.Facts), cur.Version)
	}
}

// ---- parallel reads -------------------------------------------------------

func TestParallelReadsKeepProposalOrderAndLimit(t *testing.T) {
	o := scenario(t, "parallel_reads")
	if o.Checks["max_inflight"] != 2 {
		t.Fatalf("max in flight %v", o.Checks["max_inflight"])
	}
	fo := o.Checks["finish_order"].([]string)
	if fo[0] != "list_service_releases" || fo[2] != "query_service_metric" {
		t.Fatalf("finish order %v", fo)
	}
	want := []string{"O1 query_service_metric error", "O2 list_service_releases ok", "O3 query_dependency_health ok"}
	got := o.Tasks[0].Evidence
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("evidence %v", got)
		}
	}
	for _, f := range o.Tasks[0].Facts {
		if f == "error_by_instance" {
			t.Fatal("a failed read must not become a fact")
		}
	}
}

func TestBudgetIsReservedBeforeLaunch(t *testing.T) {
	s, _ := newStore()
	s.ToolLimit = 2
	task, w := claimed(t, s, "w1")
	calls, rejected, err := w.StartReads(reads("query_service_metric", "list_service_releases", "query_dependency_health"))
	if err != nil || len(calls) != 2 || len(rejected) != 1 || rejected[0] != "query_dependency_health" {
		t.Fatalf("calls %d rejected %v err %v", len(calls), rejected, err)
	}
	cur, _ := s.Get(tenantA, task.ID)
	if cur.ToolCallsUsed != 2 || len(cur.Pending) != 2 {
		t.Fatalf("reservation not persisted: %+v", cur)
	}
	_ = w.FinishReads(RunParallel(context.Background(), calls, 2, NewReader(worldTools).Do))
	if _, _, err := w.StartReads(reads("query_dependency_health")); err == nil {
		t.Fatal("budget exhausted but call started")
	}
}

func TestCancelDuringReads(t *testing.T) {
	o := scenario(t, "cancel_during_reads")
	ts := o.Tasks[0]
	if ts.Status != Cancelled || ts.LeaseOwner != "" {
		t.Fatalf("task %+v", ts)
	}
	want := []string{"O1 query_service_metric aborted", "O2 list_service_releases ok", "O3 query_dependency_health aborted"}
	for i := range want {
		if ts.Evidence[i] != want[i] {
			t.Fatalf("evidence %v", ts.Evidence)
		}
	}
	if o.Checks["goroutines_left"] != 0 || o.Checks["late_write"] != "not_held" {
		t.Fatalf("checks %v", o.Checks)
	}
}

func TestRunParallelLeavesNoGoroutines(t *testing.T) {
	rd := NewReader(worldTools)
	for _, tool := range []string{"query_service_metric", "list_service_releases"} {
		rd.Gate(tool)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	calls := []PendingAction{{OpID: "a", Tool: "query_service_metric"}, {OpID: "b", Tool: "list_service_releases"},
		{OpID: "c", Tool: "query_dependency_health"}}
	done := make(chan []Result)
	go func() { done <- RunParallel(ctx, calls, 2, rd.Do) }()
	rd.WaitStarted("query_service_metric")
	rd.WaitStarted("list_service_releases")
	cancel(errors.New("stop"))
	res := <-done
	rd.mu.Lock()
	inflight := rd.inflight
	rd.mu.Unlock()
	if inflight != 0 || res[0].Status != "aborted" || res[1].Status != "aborted" || res[2].Status != "aborted" {
		t.Fatalf("inflight %d results %+v", inflight, res)
	}
	if res[2].Text != "cancelled before start" {
		t.Fatalf("third call should never start: %+v", res[2])
	}
}

// ---- cancel versus side effects ------------------------------------------

func TestCancelInIdleStatesEndsImmediately(t *testing.T) {
	s, _ := newStore()
	q, _ := s.Submit(tenantA, alertKey, goal)
	if cur, _, err := RequestCancel(s, tenantA, q.ID, "oncall", "duplicate"); err != nil || cur.Status != Cancelled {
		t.Fatalf("queued cancel: %v %+v", err, cur)
	}
	s2, _ := newStore()
	task, w := claimed(t, s2, "w1")
	_ = w.RequestApproval("rollback_canary", map[string]string{"service": "payment-api"})
	cur, _, err := RequestCancel(s2, tenantA, task.ID, "oncall", "recovered")
	if err != nil || cur.Status != Cancelled || cur.PendingApproval != nil || cur.Lease.Owner != "" {
		t.Fatalf("awaiting_approval cancel: %v %+v", err, cur)
	}
	if _, _, err := GrantApproval(s2, tenantA, task.ID, "lead"); err == nil {
		t.Fatal("approval after cancel was accepted")
	}
	s3, _ := newStore()
	task3, w3 := claimed(t, s3, "w1")
	_, err = w3.write(func(t *Task) (string, string, error) { return EvAskHuman, "which region?", nil })
	if err != nil {
		t.Fatal(err)
	}
	if cur, _, err := RequestCancel(s3, tenantA, task3.ID, "oncall", "no longer needed"); err != nil || cur.Status != Cancelled {
		t.Fatalf("needs_input cancel: %v %+v", err, cur)
	}
}

func TestCancelBeforeSubmitWins(t *testing.T) {
	o := scenario(t, "cancel_before_submit")
	if o.Checks["rollback_effects"] != 0 || o.Tasks[0].Status != Cancelled {
		t.Fatalf("checks %v task %+v", o.Checks, o.Tasks[0])
	}
}

func TestCancelAfterSubmitWaitsForTheResult(t *testing.T) {
	o := scenario(t, "cancel_after_submit")
	ts := o.Tasks[0]
	if o.Checks["rollback_effects"] != 1 || ts.Status != Cancelled || o.Checks["record_attempts"] != 2 {
		t.Fatalf("checks %v task %+v", o.Checks, ts)
	}
	var sawFlagInWaiting, sawFinishBeforeAck bool
	for i, e := range o.Events {
		if e.Type == EvCancelRequest && e.From == WaitingTool && e.To == WaitingTool {
			sawFlagInWaiting = true
		}
		if e.Type == EvCancelAck && i > 0 && o.Events[i-1].Type == EvToolFinished {
			sawFinishBeforeAck = true
		}
	}
	if !sawFlagInWaiting || !sawFinishBeforeAck {
		t.Fatalf("events %+v", o.Events)
	}
	if ts.Evidence[len(ts.Evidence)-1] != "O4 rollback_canary ok" {
		t.Fatalf("applied rollback not recorded: %v", ts.Evidence)
	}
}

func TestReclaimLooksUpSideEffectsInsteadOfResending(t *testing.T) {
	o := scenario(t, "reclaim_after_crash")
	if o.Checks["rollback_calls"] != 1 || o.Checks["rollback_effects"] != 1 || o.Tasks[0].Status != Completed {
		t.Fatalf("checks %v task %+v", o.Checks, o.Tasks[0])
	}
}

func TestUnknownSideEffectIsHandedOff(t *testing.T) {
	r := newRun("x", "")
	task, w := approvedTask(r)
	_ = w.Claim(task.ID)
	p, err := w.StartApproved()
	if err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(31 * time.Second) // crashed before sending; nothing reached the change service
	w3 := &Worker{Name: "w3", S: r.s, Tenant: tenantA}
	if err := w3.Claim(task.ID); err != nil {
		t.Fatal(err)
	}
	change := NewChangeService()
	if _, ok := change.Lookup(p.OpID); ok {
		t.Fatal("unexpected record")
	}
	if err := w3.Handoff("rollback " + p.OpID + " result unknown"); err != nil {
		t.Fatal(err)
	}
	cur, _ := r.s.Get(tenantA, task.ID)
	if cur.Status != HandedOff || len(change.Calls) != 0 || len(cur.Pending) != 1 {
		t.Fatalf("status %s calls %d pending %d", cur.Status, len(change.Calls), len(cur.Pending))
	}
}

func TestChangeServiceDeduplicatesByOperation(t *testing.T) {
	c := NewChangeService()
	a := c.Rollback("task-1/op-4", "payment-api", "v1.8.3")
	b := c.Rollback("task-1/op-4", "payment-api", "v1.8.3")
	if a != b || c.Effects != 1 || len(c.Calls) != 2 {
		t.Fatalf("effects %d calls %d", c.Effects, len(c.Calls))
	}
}

// ---- report ------------------------------------------------------------------

func TestReportMatchesCode(t *testing.T) {
	want, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := RenderReport()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("report.json is stale; run: go run . > report.json")
	}
}

// ---- write-entry guards (review round 1) ----------------------------------

func TestSideEffectInFlightBlocksCancelAckAndFail(t *testing.T) {
	r := newRun("t", "t")
	task, w := approvedTask(r)
	if err := w.Claim(task.ID); err != nil {
		t.Fatal(err)
	}
	p, err := w.StartApproved()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := RequestCancel(r.s, tenantA, task.ID, "oncall", "recovered"); err != nil {
		t.Fatal(err)
	}
	if err := w.AckCancel("too early"); !errors.Is(err, ErrSideEffectInFlight) {
		t.Fatalf("ack with rollback in flight: %v", err)
	}
	if _, err := w.write(func(t *Task) (string, string, error) { return EvFail, "", nil }); !errors.Is(err, ErrSideEffectInFlight) {
		t.Fatalf("fail with rollback in flight: %v", err)
	}
	cur, _ := r.s.Get(tenantA, task.ID)
	if cur.Status != WaitingTool || len(cur.Pending) != 1 {
		t.Fatalf("task changed: %+v", cur)
	}
	// The result is written back first, then the cancel can be acknowledged.
	if err := w.FinishAction(p, "rolled back", "applied"); err != nil {
		t.Fatal(err)
	}
	if err := w.AckCancel("rollback applied"); err != nil {
		t.Fatal(err)
	}
	// Handing off stays possible while a side effect is unresolved.
	r2 := newRun("t2", "t2")
	task2, w2 := approvedTask(r2)
	_ = w2.Claim(task2.ID)
	_, _ = w2.StartApproved()
	if err := w2.Handoff("result unknown"); err != nil {
		t.Fatalf("handoff with unknown result: %v", err)
	}
}

func TestReadsInFlightMustBeRecordedBeforeEnding(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	calls, _, err := w.StartReads(reads("query_service_metric"))
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = RequestCancel(s, tenantA, task.ID, "oncall", "resolved")
	if err := w.AckCancel(""); !errors.Is(err, ErrReadsInFlight) {
		t.Fatalf("ack with reads pending: %v", err)
	}
	if err := w.FinishReads([]Result{{OpID: calls[0].OpID, Tool: calls[0].Tool, Status: "aborted"}}); err != nil {
		t.Fatal(err)
	}
	if err := w.AckCancel("read aborted"); err != nil {
		t.Fatal(err)
	}
}

func TestRunParallelPreCancelledStartsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := []PendingAction{{OpID: "a", Tool: "query_service_metric"}, {OpID: "b", Tool: "list_service_releases"},
		{OpID: "c", Tool: "query_dependency_health"}}
	for i := 0; i < 200; i++ {
		rd := NewReader(worldTools)
		res := RunParallel(ctx, calls, 2, rd.Do)
		if len(rd.Started) != 0 {
			t.Fatalf("run %d started %v after cancel", i, rd.Started)
		}
		for _, r := range res {
			if r.Status != "aborted" {
				t.Fatalf("run %d result %+v", i, r)
			}
		}
	}
}

func TestWritersCannotChangeIdentityOrControlFields(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	_, _, _ = RequestCancel(s, tenantA, task.ID, "oncall", "resolved")
	before, _ := s.Get(tenantA, task.ID)
	external := map[string]func(*Task){
		"lease":        func(t *Task) { t.Lease = Lease{Owner: "mallory", Token: 99} },
		"key":          func(t *Task) { t.Key = "other" },
		"tenant":       func(t *Task) { t.TenantID = tenantB },
		"budget_limit": func(t *Task) { t.ToolCallLimit = 1000 },
		"budget_used":  func(t *Task) { t.ToolCallsUsed = 5 },
		"cancel_clear": func(t *Task) { t.CancelRequested = false },
		"pending":      func(t *Task) { t.Pending = append(t.Pending, PendingAction{OpID: "x", Tool: "rollback_canary"}) },
		"evidence":     func(t *Task) { t.Evidence = append(t.Evidence, Observation{ID: "O9", Status: "ok"}) },
	}
	for name, change := range external {
		_, err := s.Update(tenantA, task.ID, before.Version, 0, "mallory", func(t *Task) (string, string, error) {
			change(t)
			return EvSupplement, name, nil
		})
		if !errors.Is(err, ErrProtected) {
			t.Errorf("external %s: %v", name, err)
		}
	}
	// Not even a second cancel request can clear the flag.
	if _, err := s.Update(tenantA, task.ID, before.Version, 0, "mallory", func(t *Task) (string, string, error) {
		t.CancelRequested = false
		return EvCancelRequest, "undo", nil
	}); !errors.Is(err, ErrProtected) {
		t.Errorf("cancel_request clearing the flag: %v", err)
	}
	// The lease holder cannot clear the flag or lower the budget either.
	for name, change := range map[string]func(*Task){
		"cancel_clear": func(t *Task) { t.CancelRequested = false },
		"budget_down":  func(t *Task) { t.ToolCallsUsed = -1 },
		"version":      func(t *Task) { t.Version = 100 },
	} {
		_, err := s.Update(tenantA, task.ID, before.Version, w.Token, "w1", func(t *Task) (string, string, error) {
			change(t)
			return EvHandoff, name, nil
		})
		if !errors.Is(err, ErrProtected) {
			t.Errorf("owner %s: %v", name, err)
		}
	}
	after, _ := s.Get(tenantA, task.ID)
	if after.Version != before.Version || after.Lease != before.Lease || !after.CancelRequested {
		t.Fatalf("protected fields changed: %+v", after)
	}
	if err := w.Heartbeat(); err != nil {
		t.Fatalf("real holder lost its lease: %v", err)
	}
}

func TestCancelBeforeAcceptBlocksCompletion(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	_, _, _ = RequestCancel(s, tenantA, task.ID, "oncall", "resolved")
	if err := w.Accept("done"); !errors.Is(err, ErrCancelSeen) {
		t.Fatalf("accept after cancel: %v", err)
	}
	if cur, _ := s.Get(tenantA, task.ID); cur.Status != Running || !cur.CancelRequested {
		t.Fatalf("task %+v", cur)
	}
}

func TestCancelBeforeStartReadsLaunchesNothing(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	_, _, _ = RequestCancel(s, tenantA, task.ID, "oncall", "resolved")
	rd := NewReader(worldTools)
	calls, _, err := w.StartReads(reads("query_service_metric", "list_service_releases"))
	if !errors.Is(err, ErrCancelSeen) || len(calls) != 0 {
		t.Fatalf("start reads after cancel: %d calls, %v", len(calls), err)
	}
	RunParallel(context.Background(), calls, 2, rd.Do)
	cur, _ := s.Get(tenantA, task.ID)
	if len(rd.Started) != 0 || cur.ToolCallsUsed != 0 || len(cur.Pending) != 0 {
		t.Fatalf("started %v used %d pending %d", rd.Started, cur.ToolCallsUsed, len(cur.Pending))
	}
}

func TestAckCancelNeedsACancelRequest(t *testing.T) {
	s, _ := newStore()
	task, w := claimed(t, s, "w1")
	if err := w.AckCancel(""); !errors.Is(err, ErrNoCancelRequest) {
		t.Fatalf("ack without request: %v", err)
	}
	if cur, _ := s.Get(tenantA, task.ID); cur.Status != Running {
		t.Fatalf("task %+v", cur)
	}
}

func TestCancelAndAcceptRaceHasOneWinner(t *testing.T) {
	for i := 0; i < 200; i++ {
		s, _ := newStore()
		task, w := claimed(t, s, "w1")
		var wg sync.WaitGroup
		var accErr, cancErr error
		var cancelled *Task
		wg.Add(2)
		go func() { defer wg.Done(); accErr = w.Accept("done") }()
		go func() {
			defer wg.Done()
			cancelled, _, cancErr = RequestCancel(s, tenantA, task.ID, "oncall", "resolved")
		}()
		wg.Wait()
		cur, _ := s.Get(tenantA, task.ID)
		switch {
		case accErr == nil: // accept first: the task is done, the cancel finds a terminal task
			if cur.Status != Completed || cur.CancelRequested || !errors.Is(cancErr, ErrIllegalTransition) {
				t.Fatalf("run %d: accept won but %+v, cancel %v", i, cur, cancErr)
			}
		case cancErr == nil: // cancel first: the flag is set on a held task and accept is refused
			if cancelled.Status != Running || cur.Status != Running || !errors.Is(accErr, ErrCancelSeen) {
				t.Fatalf("run %d: cancel won but %+v, accept %v", i, cur, accErr)
			}
		default:
			t.Fatalf("run %d: both failed: %v / %v", i, accErr, cancErr)
		}
	}
}

func TestTenantLimitCountsExpiredButUnreclaimedTasks(t *testing.T) {
	s, c := newStore()
	var ids []string
	for i := 0; i < 3; i++ {
		task, _ := s.Submit(tenantA, fmt.Sprintf("%s#%d", alertKey, i), goal)
		ids = append(ids, task.ID)
	}
	for i, name := range []string{"w1", "w2"} {
		if _, err := s.Claim(tenantA, ids[i], name); err != nil {
			t.Fatal(err)
		}
	}
	c.Advance(31 * time.Second)
	if _, err := s.Claim(tenantA, ids[2], "w3"); !errors.Is(err, ErrTenantBusy) {
		t.Fatalf("third task claimed while two are held: %v", err)
	}
	for i, name := range []string{"w4", "w5"} {
		if _, err := s.Claim(tenantA, ids[i], name); err != nil {
			t.Fatalf("reclaim %s: %v", ids[i], err)
		}
	}
	live := 0
	for _, id := range ids {
		cur, _ := s.Get(tenantA, id)
		if cur.Status.Held() && c.Now().Before(cur.Lease.Expires) {
			live++
		}
	}
	if live != 2 {
		t.Fatalf("live leases %d, limit 2", live)
	}
}
