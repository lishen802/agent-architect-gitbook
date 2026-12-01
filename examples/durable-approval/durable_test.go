package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// ---- helpers --------------------------------------------------------------

// requested returns a world whose task waits for approval of the rollback.
func requested(t *testing.T, c Contract) *world {
	t.Helper()
	w := newWorld(c)
	if _, err := w.worker("w1").Investigate(w.task); err != nil {
		t.Fatal(err)
	}
	return w
}

// approved returns a world whose task has an approved, unexecuted rollback.
func approved(t *testing.T, c Contract) *world {
	t.Helper()
	w := requested(t, c)
	w.c.Advance(3 * time.Minute)
	if _, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, ""); err != nil {
		t.Fatal(err)
	}
	return w
}

func task(t *testing.T, w *world) *Task {
	t.Helper()
	tk, err := w.s.Get(w.task)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

// ---- state machine ----------------------------------------------------------

func TestTransitionTable(t *testing.T) {
	all := []Status{Queued, Running, WaitingTool, AwaitingApproval, Completed, HandedOff, Cancelled}
	for ev, m := range transitions {
		for _, from := range all {
			to, err := Next(from, ev)
			if want, ok := m[from]; ok {
				if err != nil || to != want {
					t.Errorf("%s from %s: got %s %v, want %s", ev, from, to, err, want)
				}
			} else if !errors.Is(err, ErrIllegalTransition) {
				t.Errorf("%s from %s should be illegal", ev, from)
			}
		}
	}
	for ev, m := range transitions {
		for from := range m {
			if from.Terminal() {
				t.Errorf("%s leaves terminal %s", ev, from)
			}
		}
	}
}

func TestSignatureIsDeterministic(t *testing.T) {
	a := Action{Tool: "rollback_canary", Args: map[string]string{"version": "v1.8.3", "service": "payment-api"}}
	for i := 0; i < 50; i++ {
		if got := a.Signature(); got != "rollback_canary(service=payment-api,version=v1.8.3)" {
			t.Fatal(got)
		}
	}
}

// ---- approval request -------------------------------------------------------

func TestRequestBindsActionEvidenceAndDeadlines(t *testing.T) {
	w := requested(t, idemLookup)
	tk := task(t, w)
	ap := tk.Current()
	if tk.Status != AwaitingApproval || ap.State != ApPending {
		t.Fatalf("%s %s", tk.Status, ap.State)
	}
	if ap.Signature != "rollback_canary(service=payment-api,version=v1.8.3)" || ap.EvidenceVersion != 5 ||
		fmt.Sprint(ap.Evidence) != "[O1 O2 O3 O4 O5]" || ap.Requester != requester {
		t.Fatalf("%+v", ap)
	}
	if !ap.RemindAt.Equal(t0.Add(10*time.Minute)) || !ap.DecideBy.Equal(t0.Add(30*time.Minute)) {
		t.Fatalf("deadlines %v %v", ap.RemindAt, ap.DecideBy)
	}
	if len(ap.Preconditions) != 1 || ap.Preconditions[0].Want != "v1.8.3 on pay-7,pay-9" {
		t.Fatalf("preconditions %+v", ap.Preconditions)
	}
}

func TestWaitingTaskHoldsNoLease(t *testing.T) {
	w := requested(t, idemLookup)
	if tk := task(t, w); tk.Lease.Owner != "" {
		t.Fatalf("lease held while waiting: %+v", tk.Lease)
	}
	_, err := w.s.Claim(w.task, "w2")
	wantErr(t, err, ErrNotClaimable)
}

func TestRequestNeedsEvidence(t *testing.T) {
	w := newWorld(idemLookup)
	id := w.s.Submit("no evidence yet", "oncall-li", nil).ID
	tk, err := w.s.Claim(id, "w1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.s.RequestApproval(id, tk.Lease.Token, requester, Action{Tool: "rollback_canary"}, nil, 0)
	wantErr(t, err, ErrNoEvidence)
}

// ---- decisions --------------------------------------------------------------

func TestOnlyListedApproversDecide(t *testing.T) {
	w := requested(t, idemLookup)
	_, err := w.s.Decide(w.task, w.card(w.current()), "oncall-chen", "d-1", true, "")
	wantErr(t, err, ErrNotApprover)
}

func TestRequesterAndInitiatorCannotApprove(t *testing.T) {
	w := newWorld(idemLookup)
	p := DefaultPolicy()
	p.Approvers = append(p.Approvers, requester) // even if misconfigured as an approver
	w.s = NewStore(w.c, p, w.d)
	w.task = w.s.Submit("goal", "oncall-li", investigation).ID
	if _, err := w.worker("w1").Investigate(w.task); err != nil {
		t.Fatal(err)
	}
	for i, who := range []string{requester, "oncall-li"} {
		_, err := w.s.Decide(w.task, w.card(w.current()), who, fmt.Sprint("d-", i), true, "")
		wantErr(t, err, ErrSelfApproval)
	}
}

func TestCardMustMatchRequest(t *testing.T) {
	w := requested(t, idemLookup)
	ap := w.current()
	before := task(t, w).Version
	bad := []Card{
		{ApprovalID: ap.ID, Signature: "rollback_canary(service=payment-api,version=v1.8.2)", EvidenceVersion: 5},
		{ApprovalID: ap.ID, Signature: "rollback_canary(service=order-api,version=v1.8.3)", EvidenceVersion: 5},
		{ApprovalID: ap.ID, Signature: ap.Signature, EvidenceVersion: 4},
	}
	for i, c := range bad {
		_, err := w.s.Decide(w.task, c, "lead-wang", fmt.Sprint("d-", i), true, "")
		wantErr(t, err, ErrStaleCard)
	}
	_, err := w.s.Decide(w.task, Card{ApprovalID: "task-1/apr-9", Signature: ap.Signature, EvidenceVersion: 5}, "lead-wang", "d-9", true, "")
	wantErr(t, err, ErrNotFound)
	if task(t, w).Version != before {
		t.Fatal("a refused decision changed the record")
	}
}

func TestRefusedDecisionLeavesDiskUnchanged(t *testing.T) {
	w := requested(t, idemLookup)
	before := w.d.Bytes()
	_, _ = w.s.Decide(w.task, w.card(w.current()), "oncall-chen", "d-1", true, "")
	_, _ = w.s.Decide(w.task, w.card(w.current()), "oncall-li", "d-2", true, "")
	if !bytes.Equal(before, w.d.Bytes()) {
		t.Fatal("refused decisions were written to disk")
	}
	// The refused decision IDs are not burnt: a valid decision may use them.
	if _, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, ""); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateDecisionIsIdempotent(t *testing.T) {
	w := approved(t, idemLookup)
	v, n := task(t, w).Version, len(w.s.Journal())
	ap := w.current()
	r, err := w.s.Decide(w.task, w.card(ap), "lead-wang", "d-1", true, "")
	if err != nil || !r.Duplicate {
		t.Fatalf("duplicate: %v %+v", err, r)
	}
	if task(t, w).Version != v || len(w.s.Journal()) != n {
		t.Fatal("a duplicate delivery wrote again")
	}
}

func TestDecisionIDCannotBeReused(t *testing.T) {
	w := approved(t, idemLookup)
	ap := w.current()
	_, err := w.s.Decide(w.task, w.card(ap), "lead-zhao", "d-1", true, "")
	wantErr(t, err, ErrDecisionReuse)
	_, err = w.s.Decide(w.task, w.card(ap), "lead-wang", "d-1", false, "changed my mind")
	wantErr(t, err, ErrDecisionReuse)
}

func TestSecondApproverFindsItDecided(t *testing.T) {
	w := approved(t, idemLookup)
	_, err := w.s.Decide(w.task, w.card(w.current()), "lead-zhao", "d-2", false, "too risky")
	wantErr(t, err, ErrAlreadyDecided)
}

func TestConcurrentApproversOneWins(t *testing.T) {
	w := newWorld(idemLookup)
	p := DefaultPolicy()
	for i := 0; i < 20; i++ {
		p.Approvers = append(p.Approvers, fmt.Sprint("lead-", i))
	}
	w.s = NewStore(w.c, p, w.d)
	w.task = w.s.Submit("goal", "oncall-li", investigation).ID
	if _, err := w.worker("w1").Investigate(w.task); err != nil {
		t.Fatal(err)
	}
	card := w.card(w.current())
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, other := 0, 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := w.s.Decide(w.task, card, fmt.Sprint("lead-", i), fmt.Sprint("d-", i), i%2 == 0, "no")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, ErrAlreadyDecided), errors.Is(err, ErrIllegalTransition):
				other++
			default:
				t.Errorf("unexpected %v", err)
			}
		}(i)
	}
	wg.Wait()
	decisions := 0
	for _, e := range w.s.Journal() {
		if e.Event == EvApprove || e.Event == EvReject {
			decisions++
		}
	}
	if wins != 1 || other != 19 || decisions != 1 {
		t.Fatalf("wins %d others %d journal %d", wins, other, decisions)
	}
}

func TestConcurrentDuplicateDeliveriesWriteOnce(t *testing.T) {
	w := requested(t, idemLookup)
	card := w.card(w.current())
	var wg sync.WaitGroup
	var mu sync.Mutex
	dups := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := w.s.Decide(w.task, card, "lead-wang", "d-1", true, "")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			if r.Duplicate {
				dups++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if dups != 19 {
		t.Fatalf("duplicates %d, want 19", dups)
	}
}

func TestRejectHandsOffAndBlocksExecution(t *testing.T) {
	w := requested(t, idemLookup)
	_, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", false, "roll forward instead")
	if err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || tk.Current().State != ApRejected || tk.Current().Reason != "roll forward instead" {
		t.Fatalf("%s %+v", tk.Status, tk.Current())
	}
	_, err = w.s.Decide(w.task, w.card(w.current()), "lead-zhao", "d-2", true, "")
	wantErr(t, err, ErrAlreadyDecided)
	wantErr(t, w.worker("w1").Execute(w.task), ErrNotClaimable)
}

func TestCancelWithdrawsRequest(t *testing.T) {
	w := requested(t, idemLookup)
	if _, err := w.s.Cancel(w.task, "oncall-li", "fixed by config push"); err != nil {
		t.Fatal(err)
	}
	if tk := task(t, w); tk.Status != Cancelled || tk.Current().State != ApCancelled {
		t.Fatalf("%s %s", tk.Status, tk.Current().State)
	}
	_, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, "")
	wantErr(t, err, ErrAlreadyDecided)
}

// ---- timers -----------------------------------------------------------------

func TestReminderOnceThenExpiry(t *testing.T) {
	w := requested(t, idemLookup)
	w.c.Advance(9 * time.Minute)
	if f := w.s.Tick(); len(f) != 0 {
		t.Fatalf("early: %v", f)
	}
	w.c.Advance(time.Minute)
	if f := w.s.Tick(); fmt.Sprint(f) != "[task-1 remind]" {
		t.Fatalf("remind: %v", f)
	}
	if f := w.s.Tick(); len(f) != 0 {
		t.Fatalf("reminded twice: %v", f)
	}
	w.c.Advance(20 * time.Minute)
	if f := w.s.Tick(); fmt.Sprint(f) != "[task-1 expire]" {
		t.Fatalf("expire: %v", f)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || tk.Current().State != ApExpired {
		t.Fatalf("%s %s", tk.Status, tk.Current().State)
	}
	_, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, "")
	wantErr(t, err, ErrExpired)
}

func TestDecisionAtTheDeadlineIsLate(t *testing.T) {
	w := requested(t, idemLookup)
	w.c.Advance(30 * time.Minute) // the sweeper has not run yet
	_, err := w.s.Decide(w.task, w.card(w.current()), "lead-wang", "d-1", true, "")
	wantErr(t, err, ErrExpired)
}

func TestDeadlinesSurviveRestart(t *testing.T) {
	w := requested(t, idemLookup)
	w.crash("while waiting")
	w.c.Advance(31 * time.Minute)
	if f := w.s.Tick(); fmt.Sprint(f) != "[task-1 expire]" {
		t.Fatalf("a reopened store lost the deadline: %v", f)
	}
}

// ---- new evidence -----------------------------------------------------------

func TestNewEvidenceSupersedesPendingRequest(t *testing.T) {
	w := requested(t, idemLookup)
	first := w.current()
	tk, err := w.s.Supplement(w.task, "oncall-li", "pay-3 shows the same pool errors")
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != Queued || tk.Approval(first.ID).State != ApSuperseded {
		t.Fatalf("%s %s", tk.Status, tk.Approval(first.ID).State)
	}
	_, err = w.s.Decide(w.task, w.card(first), "lead-wang", "d-1", true, "")
	wantErr(t, err, ErrSuperseded)
	if _, err := w.worker("w1").Investigate(w.task); err != nil {
		t.Fatal(err)
	}
	if second := w.current(); second.ID == first.ID || second.EvidenceVersion != 6 {
		t.Fatalf("%+v", second)
	}
	if w.m.Calls != 2 {
		t.Fatalf("model calls %d: new evidence warrants exactly one new proposal", w.m.Calls)
	}
}

// ---- execution ----------------------------------------------------------------

func TestOpIsOnDiskBeforeItIsSent(t *testing.T) {
	w := approved(t, idemLookup)
	sent := 0
	w.svc.BeforeApply = func(opID string) {
		sent++
		if !diskHasOp(w.d, opID) {
			t.Errorf("%s sent before it was recorded", opID)
		}
	}
	if err := w.worker("w1").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	if sent != 1 || task(t, w).Status != Completed {
		t.Fatalf("sent %d status %s", sent, task(t, w).Status)
	}
}

func TestExecuteRechecksConditions(t *testing.T) {
	w := approved(t, idemLookup)
	w.env.Set("canary:payment-api", "none (v1.8.2 everywhere)")
	if err := w.worker("w1").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || tk.Current().State != ApVoid || len(w.svc.Calls) != 0 || len(tk.Ops) != 0 {
		t.Fatalf("%s %s calls %d ops %d", tk.Status, tk.Current().State, len(w.svc.Calls), len(tk.Ops))
	}
}

func TestSignatureBindsArguments(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, err := w1.claim(w.task)
	if err != nil {
		t.Fatal(err)
	}
	ap := tk.Current()
	for _, mutate := range []func(a *Action){
		func(a *Action) { a.Args["version"] = "v1.8.2" },
		func(a *Action) { a.Args["force"] = "true" },
		func(a *Action) { a.Tool = "restart_instances" },
	} {
		a := ap.Action.Clone()
		mutate(&a)
		_, err := w.s.StartOp(w.task, w1.Token, ap.ID, a, "precheck ok")
		wantErr(t, err, ErrSignatureMismatch)
	}
	if len(task(t, w).Ops) != 0 {
		t.Fatal("a mismatched op was recorded")
	}
}

func TestApprovalIsConsumedOnce(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	ap := tk.Current()
	op, err := w.s.StartOp(w.task, w1.Token, ap.ID, ap.Action, "precheck ok")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.s.StartOp(w.task, w1.Token, ap.ID, ap.Action, "precheck ok")
	wantErr(t, err, ErrOpOpen)
	if err := w.s.FinishOp(w.task, w1.Token, op.ID, OpApplied, "ok", "response"); err != nil {
		t.Fatal(err)
	}
	_, err = w.s.StartOp(w.task, w1.Token, ap.ID, ap.Action, "precheck ok")
	wantErr(t, err, ErrApprovalUsed)
}

func TestStartOpNeedsAnApprovedRequest(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	_, err := w.s.StartOp(w.task, w1.Token, "task-1/apr-7", tk.Current().Action, "")
	wantErr(t, err, ErrNotFound)
	// Hand off voids the approval; nothing can be recorded under it afterwards.
	if err := w.s.Handoff(w.task, w1.Token, "on-call takes over"); err != nil {
		t.Fatal(err)
	}
	if task(t, w).Current().State != ApVoid {
		t.Fatal("unused approval not voided on handoff")
	}
}

func TestExecuteWindow(t *testing.T) {
	w := approved(t, idemLookup)
	w.c.Advance(15 * time.Minute)
	if err := w.worker("w1").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || tk.Current().State != ApVoid || len(w.svc.Calls) != 0 {
		t.Fatalf("%s %s %d", tk.Status, tk.Current().State, len(w.svc.Calls))
	}
}

func TestStaleTokenCannotWriteBack(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	_ = w1.Execute(w.task)
	op := task(t, w).OpenOp()
	w.c.Advance(3 * time.Minute)
	w2 := w.worker("w2")
	if _, err := w2.claim(w.task); err != nil {
		t.Fatal(err)
	}
	wantErr(t, w.s.FinishOp(w.task, w1.Token, op.ID, OpApplied, "late", "response"), ErrStaleToken)
}

func TestAcceptRefusedWhileOpInDoubt(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	wantErr(t, w.s.Accept(w.task, w1.Token, "done"), ErrOpOpen)
	_, err := w.s.RequestApproval(w.task, w1.Token, requester, Action{Tool: "x"}, nil, len(task(t, w).Evidence))
	wantErr(t, err, ErrOpOpen)
}

// ---- recovery -----------------------------------------------------------------

func TestReopenedStoreEqualsDisk(t *testing.T) {
	w := approved(t, idemLookup)
	before, _ := w.s.Get(w.task)
	w.crash("test")
	after, _ := w.s.Get(w.task)
	if fmt.Sprintf("%+v", before.Current()) != fmt.Sprintf("%+v", after.Current()) || before.Version != after.Version {
		t.Fatal("reopened record differs")
	}
}

func TestCrashAfterRecordResendsWithSameOpID(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	w.crash("after record")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	tk := task(t, w)
	if tk.Status != Completed || fmt.Sprint(w.svc.Calls) != "[task-1/op-1]" || w.svc.Effects != 1 ||
		tk.Ops[0].ResolvedBy != "resend with same op ID" {
		t.Fatalf("%s calls %v effects %d %+v", tk.Status, w.svc.Calls, w.svc.Effects, tk.Ops[0])
	}
}

func TestCrashAfterRecordWithoutIdempotencyNeverResends(t *testing.T) {
	w := approved(t, lookupOnly)
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	w.crash("after record")
	w.c.Advance(3 * time.Minute)
	w2 := w.worker("w2")
	Recover(w2)
	for i := 0; i < 2; i++ {
		w.c.Advance(time.Minute)
		if err := w2.CheckDue(w.task); err != nil {
			t.Fatal(err)
		}
	}
	tk := task(t, w)
	if tk.Status != HandedOff || len(w.svc.Calls) != 0 || tk.Ops[0].State != OpUnknown || tk.Ops[0].Checks != 3 {
		t.Fatalf("%s calls %v %+v", tk.Status, w.svc.Calls, tk.Ops[0])
	}
}

func TestCrashAfterSendFindsResultByLookup(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	_ = w1.Execute(w.task)
	w.crash("after send")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	tk := task(t, w)
	if tk.Status != Completed || len(w.svc.Calls) != 1 || tk.Ops[0].ResolvedBy != "lookup" {
		t.Fatalf("%s %v %+v", tk.Status, w.svc.Calls, tk.Ops[0])
	}
}

func TestNoContractMeansHandOffNotResend(t *testing.T) {
	w := approved(t, Contract{})
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	_ = w1.Execute(w.task)
	w.crash("after send")
	w.c.Advance(3 * time.Minute)
	w2 := w.worker("w2")
	Recover(w2)
	for i := 0; i < 2; i++ {
		w.c.Advance(time.Minute)
		_ = w2.CheckDue(w.task)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || len(w.svc.Calls) != 1 || w.svc.Effects != 1 {
		t.Fatalf("%s calls %v effects %d", tk.Status, w.svc.Calls, w.svc.Effects)
	}
}

func TestIdempotencyKeyWithoutLookupResendsSameOpID(t *testing.T) {
	w := approved(t, Contract{IdempotentKey: true, Retention: 24 * time.Hour})
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	_ = w1.Execute(w.task)
	w.crash("after send")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	tk := task(t, w)
	if tk.Status != Completed || fmt.Sprint(w.svc.Calls) != "[task-1/op-1 task-1/op-1]" || w.svc.Effects != 1 ||
		tk.Ops[0].ResolvedBy != "resend with same op ID" {
		t.Fatalf("%s calls %v effects %d %+v", tk.Status, w.svc.Calls, w.svc.Effects, tk.Ops[0])
	}
}

func TestCrashBetweenWriteBackAndAccept(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_writeback"
	_ = w1.Execute(w.task)
	w.crash("after write-back")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	if tk := task(t, w); tk.Status != Completed || len(w.svc.Calls) != 1 {
		t.Fatalf("%s %v", tk.Status, w.svc.Calls)
	}
}

func TestLaggingLookupWaitsForItsSchedule(t *testing.T) {
	w := approved(t, lookupOnly)
	w.svc.LoseResponse, w.svc.LookupLag = true, 2
	w1 := w.worker("w1")
	if err := w1.Execute(w.task); err != nil {
		t.Fatal(err)
	}
	if op := task(t, w).OpenOp(); op == nil || op.Checks != 1 {
		t.Fatalf("%+v", op)
	}
	w.c.Advance(30 * time.Second)
	if err := w1.CheckDue(w.task); err != nil {
		t.Fatal(err)
	}
	if op := task(t, w).OpenOp(); op.Checks != 1 {
		t.Fatalf("checked before it was due: %d", op.Checks)
	}
	w.c.Advance(30 * time.Second)
	_ = w1.CheckDue(w.task)
	w.c.Advance(time.Minute)
	_ = w1.CheckDue(w.task)
	tk := task(t, w)
	if tk.Status != Completed || len(w.svc.Calls) != 1 || tk.Ops[0].ResolvedBy != "lookup" {
		t.Fatalf("%s %v %+v", tk.Status, w.svc.Calls, tk.Ops[0])
	}
}

func TestUnknownHandOffNamesTheOp(t *testing.T) {
	o := unknownGoesToHuman()
	if o.Status != HandedOff || !containsStr(o.Outcome, "task-1/op-1") || o.ServiceCalls != 1 || o.Effects != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestRecoveryIsRepeatable(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	w1.CrashAt = "after_send"
	_ = w1.Execute(w.task)
	w.crash("after send")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	n := len(w.s.Journal())
	w.crash("again")
	Recover(w.worker("w3"))
	if len(w.s.Journal()) != n || len(w.svc.Calls) != 1 {
		t.Fatal("a second recovery changed a completed task")
	}
}

func TestRecoveryNeverCallsTheModel(t *testing.T) {
	for _, f := range Scenarios {
		o := f()
		want := 1
		if o.Name == "evidence_changed_while_waiting" || o.Name == "evidence_after_approval" {
			want = 2 // new evidence, not recovery
		}
		if o.ModelCalls != want {
			t.Errorf("%s: model calls %d, want %d", o.Name, o.ModelCalls, want)
		}
	}
}

// ---- invariants and report -------------------------------------------------------

func TestAllScenarios(t *testing.T) {
	want := map[string]string{
		"approved_and_executed":             "completed 1 1",
		"crash_while_waiting":               "completed 1 1",
		"crash_after_record":                "completed 1 1",
		"crash_after_send":                  "completed 1 1",
		"lost_response_lagging_lookup":      "completed 1 1",
		"unknown_goes_to_human":             "handed_off 1 0",
		"duplicate_approval":                "completed 1 1",
		"approver_rules":                    "completed 1 1",
		"approval_expired":                  "handed_off 0 0",
		"evidence_changed_while_waiting":    "completed 1 1",
		"evidence_after_approval":           "completed 1 1",
		"conditions_changed_before_execute": "handed_off 0 0",
		"approval_window_passed":            "handed_off 0 0",
	}
	if len(Scenarios) != len(want) {
		t.Fatalf("%d scenarios", len(Scenarios))
	}
	for _, f := range Scenarios {
		o := f()
		if got := fmt.Sprintf("%s %d %d", o.Status, o.ServiceCalls, o.Effects); got != want[o.Name] {
			t.Errorf("%s: %s, want %s", o.Name, got, want[o.Name])
		}
		if fmt.Sprint(o.Invariants) != "[ok]" {
			t.Errorf("%s: %v", o.Name, o.Invariants)
		}
	}
}

// TestInvariantCheckerCatchesEachViolation breaks each invariant once on a
// finished scenario and expects the checker to report it.
func TestInvariantCheckerCatchesEachViolation(t *testing.T) {
	cases := []struct {
		name, want string
		breakIt    func(w *world, tk *Task)
	}{
		{"1 unrecorded call", "service call for unknown op", func(w *world, tk *Task) {
			_, _ = w.svc.Apply("task-1/op-9", tk.Current().Action)
		}},
		{"1 ineligible approver", "ineligible person", func(w *world, tk *Task) { tk.Approvals[0].DecidedBy = "oncall-chen" }},
		{"1 late decision", "after the request expired", func(w *world, tk *Task) { tk.Approvals[0].DecidedAt = tk.Approvals[0].DecideBy }},
		{"1 other action", "differs from what was approved", func(w *world, tk *Task) { tk.Ops[0].Signature = "rollback_canary()" }},
		{"1 outside window", "after the execution window", func(w *world, tk *Task) { tk.Ops[0].RecordedAt = tk.Approvals[0].ExecuteBy }},
		{"2 approval used twice", "consumed more than once", func(w *world, tk *Task) {
			op := *tk.Ops[0]
			op.ID = "task-1/op-2"
			tk.Ops = append(tk.Ops, &op)
		}},
		{"2 op effective twice", "effects for", func(w *world, tk *Task) { w.svc.Effects++ }},
		{"3 resend without keys", "resent to a service without idempotency keys", func(w *world, tk *Task) {
			w.svc.Contract.IdempotentKey = false
			_, _ = w.svc.Apply("task-1/op-1", tk.Current().Action)
		}},
		{"4 decision twice", "decision recorded twice: d-1", func(w *world, tk *Task) {
			w.s.st.Journal = append(w.s.st.Journal, Entry{Task: "task-1", Event: EvApprove, Detail: "task-1/apr-9 approved x (d-1)"})
		}},
		{"5 completed in doubt", "completed with an op in doubt", func(w *world, tk *Task) { tk.Ops[0].State = OpUnknown }},
		// Invariant 6: a judgment needs a live lease; other states need work.
		{"6 superseded, lease expired", "held with nothing to execute", func(w *world, tk *Task) {
			tk.Status, tk.Approvals[0].State, tk.Lease.Owner, tk.Lease.Expires = Running, ApSuperseded, "w9", w.c.Now()
		}},
		{"6 no request, lease expired", "held with nothing to execute", func(w *world, tk *Task) {
			w.svc = NewChangeService(idemLookup, w.env) // no calls, so only invariant 6 can fire
			tk.Status, tk.Approvals, tk.Ops, tk.Lease.Owner, tk.Lease.Expires = Running, nil, nil, "w9", w.c.Now()
		}},
		{"6 voided approval, live lease", "held with nothing to execute", func(w *world, tk *Task) {
			tk.Status, tk.Approvals[0].State, tk.Lease.Owner, tk.Lease.Expires = Running, ApVoid, "w9", w.c.Now().Add(time.Minute)
		}},
		{"5 handoff without op", "handed off without naming", func(w *world, tk *Task) {
			tk.Ops[0].State, tk.Status, tk.Outcome = OpUnknown, HandedOff, "handed off: check later"
		}},
	}
	for _, c := range cases {
		w := approved(t, idemLookup)
		if err := w.worker("w1").Execute(w.task); err != nil {
			t.Fatal(err)
		}
		if v := CheckInvariants(w.s, w.svc); len(v) != 0 {
			t.Fatalf("clean run reported %v", v)
		}
		c.breakIt(w, w.s.st.Tasks[w.task])
		if v := CheckInvariants(w.s, w.svc); !containsStr(fmt.Sprint(v), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, v, c.want)
		}
	}
}

// ---- first review: approval binding on every path ---------------------------------

func TestEvidenceAfterApprovalSupersedesIt(t *testing.T) {
	w := approved(t, idemLookup)
	tk, err := w.s.Supplement(w.task, "oncall-li", "pay-3 shows the same pool errors")
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != Queued || tk.Current().State != ApSuperseded {
		t.Fatalf("%s %s", tk.Status, tk.Current().State)
	}
	if err := w.worker("w2").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	if len(w.svc.Calls) != 0 || len(task(t, w).Ops) != 0 {
		t.Fatal("an approval decided on 5 observations was executed after O6")
	}
	askedAgain(t, w)
}

// askedAgain checks that the executor judged again on six observations and
// parked the task for a new approval, releasing its lease.
func askedAgain(t *testing.T, w *world) {
	t.Helper()
	tk := task(t, w)
	cur := tk.Current()
	if tk.Status != AwaitingApproval || tk.Lease.Owner != "" || cur.ID != "task-1/apr-2" || cur.State != ApPending ||
		cur.EvidenceVersion != 6 || tk.Approval("task-1/apr-1").State != ApSuperseded || w.m.Calls != 2 {
		t.Fatalf("not asked again: %s owner %q %+v model %d", tk.Status, tk.Lease.Owner, cur, w.m.Calls)
	}
	if v := CheckInvariants(w.s, w.svc); len(v) != 0 {
		t.Fatal(v)
	}
}

// Codex round 2, N1: the task must not stay held after its approval was
// superseded; recovery runs leave it waiting, and it can be cancelled.
func TestSupersededApprovalNeverLeavesTaskStuck(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-chen", "pay-3 shows pool errors"); err != nil {
		t.Fatal(err)
	}
	if err := w.worker("w2").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		w.c.Advance(time.Hour)
		Recover(w.worker(fmt.Sprintf("r%d", i)))
		if tk := task(t, w); tk.Status != AwaitingApproval || len(tk.Approvals) != 2 || w.m.Calls != 2 {
			t.Fatalf("recovery %d: %s, %d approvals, model %d", i, tk.Status, len(tk.Approvals), w.m.Calls)
		}
	}
	tk, err := w.s.Cancel(w.task, "oncall-li", "handled by hand")
	if err != nil || tk.Status != Cancelled || tk.Current().State != ApCancelled {
		t.Fatalf("cancel: %v %+v", err, tk)
	}
	if len(w.svc.Calls) != 0 {
		t.Fatal("rollback sent")
	}
}

func TestRecoverJudgesAgainWhenApprovalSuperseded(t *testing.T) {
	// Nobody holds the task: recovery itself picks it up.
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err)
	}
	Recover(w.worker("w2"))
	askedAgain(t, w)
	// The executor held the task and exited after O6 arrived.
	w = approved(t, idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err)
	}
	w.crash("held when O6 arrived")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	askedAgain(t, w)
}

// Invariant 6 must not flag a held task that is still working.
func TestHeldTaskInvariantAllowsWorkInProgress(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task) // approved, about to execute
	clean := func(stage string) {
		if v := CheckInvariants(w.s, w.svc); len(v) != 0 {
			t.Fatalf("%s: %v", stage, v)
		}
	}
	clean("claimed")
	op, err := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok")
	if err != nil {
		t.Fatal(err)
	}
	clean("op in doubt")
	if err := w.s.FinishOp(w.task, w1.Token, op.ID, OpApplied, "ok", "response"); err != nil {
		t.Fatal(err)
	}
	clean("written back, not accepted")

	// Judging: no request yet, or a superseded one, under a live lease.
	w = newWorld(idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	clean("investigating")
	if v := CheckAtRest(w.s); len(v) != 1 {
		t.Fatalf("at rest a held task is reported: %v", v)
	}
	w = approved(t, idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err)
	}
	clean("judging again after O6")
	w.c.Advance(3 * time.Minute)
	if v := CheckInvariants(w.s, w.svc); !containsStr(fmt.Sprint(v), "held with nothing to execute") {
		t.Fatalf("expired lease with nothing to do not reported: %v", v)
	}
}

// A process that exits while investigating leaves a held task with no
// request yet: recovery runs the investigation, the one model call the task
// never completed.
func TestRecoverFinishesAnInterruptedInvestigation(t *testing.T) {
	w := newWorld(idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	w.crash("investigating")
	w.c.Advance(3 * time.Minute)
	Recover(w.worker("w2"))
	tk := task(t, w)
	if tk.Status != AwaitingApproval || tk.Lease.Owner != "" || len(tk.Approvals) != 1 || w.m.Calls != 1 {
		t.Fatalf("%s %q %d approvals, model %d", tk.Status, tk.Lease.Owner, len(tk.Approvals), w.m.Calls)
	}
}

func TestHeldTaskWithNothingApprovedIsHandedOver(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, err := w1.claim(w.task)
	if err != nil {
		t.Fatal(err)
	}
	tk.Current().State = ApVoid // a state no path leaves on a held task
	if err := w1.continueTask(tk); err != nil {
		t.Fatal(err)
	}
	if now := task(t, w); now.Status != HandedOff || now.Lease.Owner != "" || w.m.Calls != 1 {
		t.Fatalf("%s %q model %d", now.Status, now.Lease.Owner, w.m.Calls)
	}
}

func TestSupplementAndExecuteRaceNeverStrandsTheTask(t *testing.T) {
	counts := map[Status]int{}
	for i := 0; i < 200; i++ {
		w := approved(t, idemLookup)
		var wg sync.WaitGroup
		var eerr error
		start := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-start; eerr = w.worker("w2").Execute(w.task) }()
		go func() { defer wg.Done(); <-start; _, _ = w.s.Supplement(w.task, "oncall-li", "pay-3 too") }()
		close(start)
		wg.Wait()
		if eerr != nil {
			t.Fatalf("round %d: %v", i, eerr)
		}
		tk := task(t, w)
		counts[tk.Status]++
		switch tk.Status {
		case Completed: // recorded before O6 arrived, under the approval of 5
			started, added := 0, 0
			for _, e := range w.s.Journal() {
				switch e.Event {
				case EvOpStarted:
					started = e.Seq
				case EvSupplement:
					added = e.Seq
				}
			}
			ap := tk.Approval(tk.Ops[0].ApprovalID)
			if w.svc.Effects != 1 || started == 0 || (added != 0 && added < started) || ap.EvidenceVersion != 5 {
				t.Fatalf("round %d: effects %d, op_started #%d, supplement #%d, approval on %d", i, w.svc.Effects, started, added, ap.EvidenceVersion)
			}
		case AwaitingApproval:
			if len(w.svc.Calls) != 0 || tk.Current().EvidenceVersion != 6 {
				t.Fatalf("round %d: calls %v %+v", i, w.svc.Calls, tk.Current())
			}
		default:
			t.Fatalf("round %d: task left %s", i, tk.Status)
		}
		if v := CheckInvariants(w.s, w.svc); len(v) != 0 {
			t.Fatalf("round %d: %v", i, v)
		}
	}
	t.Logf("outcomes over 200 rounds: %v", counts)
}

func TestEvidenceWhileHeldMakesTheExecutorAskAgain(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, err := w1.claim(w.task)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err) // evidence can arrive while an executor holds the task
	}
	if err := w1.continueTask(tk); err != nil { // its precheck passed on the old copy
		t.Fatal(err)
	}
	now := task(t, w)
	if now.Status != AwaitingApproval || now.Current().ID != "task-1/apr-2" || now.Current().EvidenceVersion != 6 ||
		now.Approval("task-1/apr-1").State != ApSuperseded || len(w.svc.Calls) != 0 || w.m.Calls != 2 {
		t.Fatalf("%s %+v calls %v model %d", now.Status, now.Current(), w.svc.Calls, w.m.Calls)
	}
}

func TestStartOpRefusesEvidenceAddedByAnyPath(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	// A writer that forgets to supersede: the store still sees more evidence.
	w.s.st.Tasks[w.task].Evidence = append(w.s.st.Tasks[w.task].Evidence, Observation{ID: "O6", Text: "x"})
	_, err := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok")
	wantErr(t, err, ErrStaleEvidence)
	// The executor meets the same refusal and asks again on six observations.
	if err := w1.continueTask(tk); err != nil {
		t.Fatal(err)
	}
	askedAgain(t, w)
}

// Codex round 3, P1: evidence that arrives while the model is thinking must
// not be bound to a request the model never saw it in.
func TestRequestBindsTheEvidenceTheModelSaw(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-li", "O6"); err != nil {
		t.Fatal(err)
	}
	// Codex's interleaving, step by step.
	wk := w.worker("w9")
	if _, err := wk.claim(w.task); err != nil {
		t.Fatal(err)
	}
	snap, _ := w.s.Get(w.task)
	a := w.m.Propose(snap.Evidence)
	if _, err := w.s.Supplement(w.task, "oncall-chen", "O7 arrives while the model is thinking"); err != nil {
		t.Fatal(err)
	}
	_, err := w.s.RequestApproval(w.task, wk.Token, requester, a, rollbackPreconditions, len(snap.Evidence))
	wantErr(t, err, ErrStaleEvidence)
	// The executor's own path: it judges again on all seven.
	if err := wk.continueTask(task(t, w)); err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	if tk.Status != AwaitingApproval || tk.Current().EvidenceVersion != 7 || w.m.Seen[len(w.m.Seen)-1] != 7 {
		t.Fatalf("%s %+v seen %v", tk.Status, tk.Current(), w.m.Seen)
	}
}

func TestEvidenceDuringProposalMakesTheExecutorJudgeAgain(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-li", "O6"); err != nil {
		t.Fatal(err)
	}
	once := false
	w.m.While = func() {
		if !once {
			once = true
			if _, err := w.s.Supplement(w.task, "oncall-chen", "O7"); err != nil {
				t.Error(err)
			}
		}
	}
	if err := w.worker("w2").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	for _, ap := range tk.Approvals[1:] {
		if ap.State == ApPending && ap.EvidenceVersion != w.m.Seen[len(w.m.Seen)-1] {
			t.Fatalf("request on %d observations, model saw %v", ap.EvidenceVersion, w.m.Seen)
		}
	}
	if tk.Status != AwaitingApproval || len(tk.Approvals) != 2 || tk.Current().EvidenceVersion != 7 ||
		fmt.Sprint(w.m.Seen) != "[5 6 7]" || len(w.svc.Calls) != 0 {
		t.Fatalf("%s %d approvals %+v seen %v", tk.Status, len(tk.Approvals), tk.Current(), w.m.Seen)
	}
}

func TestEvidenceThatKeepsArrivingGoesToAPerson(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-li", "O6"); err != nil {
		t.Fatal(err)
	}
	w.m.While = func() {
		if w.m.Calls > 10 {
			t.Fatal("the executor re-judges without a bound")
		}
		_, _ = w.s.Supplement(w.task, "oncall-chen", "more")
	}
	if err := w.worker("w2").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	tk := task(t, w)
	if tk.Status != HandedOff || tk.Lease.Owner != "" || w.m.Calls != 1+maxProposals || len(tk.Approvals) != 1 ||
		!containsStr(tk.Outcome, "judge by hand") {
		t.Fatalf("%s %q model %d approvals %d %q", tk.Status, tk.Lease.Owner, w.m.Calls, len(tk.Approvals), tk.Outcome)
	}
}

// Each scenario's report runs the at-rest check, so a scenario that ends
// with a held task cannot report ok.
func TestScenarioReportIncludesAtRestCheck(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	if o := w.outcome("left_held"); !containsStr(fmt.Sprint(o.Invariants), "still held at rest") {
		t.Fatalf("%v", o.Invariants)
	}
}

func TestHandoffNamesTheOpThatDidNotApply(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	op, err := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.s.FinishOp(w.task, w1.Token, op.ID, OpNotApplied, "rejected by change service", "response"); err != nil {
		t.Fatal(err)
	}
	if err := w1.continueTask(task(t, w)); err != nil {
		t.Fatal(err)
	}
	now := task(t, w)
	if now.Status != HandedOff || !containsStr(now.Outcome, "task-1/op-1") || !containsStr(now.Outcome, "not_applied") ||
		!containsStr(now.Outcome, "rollback_canary") {
		t.Fatalf("%s %q", now.Status, now.Outcome)
	}
}

// A contract without a stated retention never resends, even with keys.
func TestZeroRetentionNeverResends(t *testing.T) {
	w := approved(t, Contract{IdempotentKey: true})
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	w.crash("after record")
	w.c.Advance(3 * time.Minute)
	w2 := w.worker("w2")
	Recover(w2)
	for i := 0; i < 2; i++ {
		w.c.Advance(time.Minute)
		if err := w2.CheckDue(w.task); err != nil {
			t.Fatal(err)
		}
	}
	tk := task(t, w)
	if tk.Status != HandedOff || len(w.svc.Calls) != 0 || tk.Ops[0].State != OpUnknown || !containsStr(tk.Outcome, "task-1/op-1") {
		t.Fatalf("%s calls %v %+v %q", tk.Status, w.svc.Calls, tk.Ops[0], tk.Outcome)
	}
}

func TestDecideAndSupplementRaceLeavesNoUsableApproval(t *testing.T) {
	both := 0
	for i := 0; i < 200; i++ {
		w := requested(t, idemLookup)
		card := w.card(w.current())
		var wg sync.WaitGroup
		var derr, serr error
		start := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-start; _, derr = w.s.Decide(w.task, card, "lead-wang", "d-1", true, "") }()
		go func() { defer wg.Done(); <-start; _, serr = w.s.Supplement(w.task, "oncall-li", "pay-3 too") }()
		close(start)
		wg.Wait()
		if serr != nil {
			t.Fatal(serr)
		}
		if derr == nil {
			both++
		} else if !errors.Is(derr, ErrSuperseded) {
			t.Fatalf("decide: %v", derr)
		}
		if st := task(t, w).Approval("task-1/apr-1").State; st != ApSuperseded {
			t.Fatalf("round %d: apr-1 is %s after O6", i, st)
		}
		if err := w.worker("w2").Execute(w.task); err != nil {
			t.Fatal(err)
		}
		if len(w.svc.Calls) != 0 {
			t.Fatal("rollback sent on old evidence")
		}
		askedAgain(t, w)
	}
	t.Logf("both writes succeeded in %d of 200 rounds; apr-1 was superseded every time", both)
}

func TestNewRequestSupersedesUnusedApproval(t *testing.T) {
	w := approved(t, idemLookup)
	apr1 := w.current()
	w2 := w.worker("w2")
	if _, err := w2.claim(w.task); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.RequestApproval(w.task, w2.Token, requester, apr1.Action, rollbackPreconditions, len(task(t, w).Evidence)); err != nil {
		t.Fatal(err)
	}
	if st := task(t, w).Approval(apr1.ID).State; st != ApSuperseded {
		t.Fatalf("apr-1 is %s after a new request", st)
	}
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err)
	}
	w3 := w.worker("w3")
	if _, err := w3.claim(w.task); err != nil {
		t.Fatal(err)
	}
	_, err := w.s.StartOp(w.task, w3.Token, apr1.ID, apr1.Action, "precheck ok")
	wantErr(t, err, ErrNotCurrent)
}

func TestTwoApprovalsCannotBothExecute(t *testing.T) {
	w := approved(t, idemLookup)
	apr1 := w.current()
	w2 := w.worker("w2")
	_, _ = w2.claim(w.task)
	if _, err := w.s.RequestApproval(w.task, w2.Token, requester, apr1.Action, rollbackPreconditions, len(task(t, w).Evidence)); err != nil {
		t.Fatal(err)
	}
	w.approve("lead-zhao", "d-9")
	w3 := w.worker("w3")
	tk, _ := w3.claim(w.task)
	apr2 := tk.Current()
	_, err := w.s.StartOp(w.task, w3.Token, apr1.ID, apr1.Action, "precheck ok")
	wantErr(t, err, ErrNotCurrent)
	op, err := w.s.StartOp(w.task, w3.Token, apr2.ID, apr2.Action, "precheck ok")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.s.FinishOp(w.task, w3.Token, op.ID, OpApplied, "ok", "response"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{apr1.ID, apr2.ID} {
		_, err := w.s.StartOp(w.task, w3.Token, id, apr1.Action, "precheck ok")
		if err == nil {
			t.Fatalf("a second op was recorded under %s", id)
		}
	}
	if n := len(task(t, w).Ops); n != 1 {
		t.Fatalf("%d ops recorded", n)
	}
}

func TestRequestNeedsPreconditionsAndChecksThemAll(t *testing.T) {
	w := newWorld(idemLookup)
	w1 := w.worker("w1")
	if _, err := w1.claim(w.task); err != nil {
		t.Fatal(err)
	}
	_, err := w.s.RequestApproval(w.task, w1.Token, requester, Action{Tool: "rollback_canary"}, nil, len(task(t, w).Evidence))
	wantErr(t, err, ErrNoPreconditions)
	two := append(append([]Precondition(nil), rollbackPreconditions...), Precondition{Key: "freeze:payment-api", Want: "off"})
	a := Action{Tool: "rollback_canary", Args: map[string]string{"service": "payment-api", "version": "v1.8.3"}}
	if _, err := w.s.RequestApproval(w.task, w1.Token, requester, a, two, len(task(t, w).Evidence)); err != nil {
		t.Fatal(err)
	}
	w.c.Advance(time.Minute)
	w.approve("lead-wang", "d-1")
	if err := w.worker("w2").Execute(w.task); err != nil { // the second condition fails
		t.Fatal(err)
	}
	if tk := task(t, w); tk.Status != HandedOff || !containsStr(tk.Outcome, "freeze:payment-api") || len(w.svc.Calls) != 0 {
		t.Fatalf("%s %q %v", tk.Status, tk.Outcome, w.svc.Calls)
	}
	// With both conditions true, the record names every condition checked.
	w = newWorld(idemLookup)
	w.env.Set("freeze:payment-api", "off")
	w1 = w.worker("w1")
	if _, err := w1.claim(w.task); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.RequestApproval(w.task, w1.Token, requester, a, two, len(task(t, w).Evidence)); err != nil {
		t.Fatal(err)
	}
	w.c.Advance(time.Minute)
	w.approve("lead-wang", "d-1")
	if err := w.worker("w2").Execute(w.task); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range w.s.Journal() {
		if e.Event == EvOpStarted && containsStr(e.Detail, "canary:payment-api,freeze:payment-api") {
			found = true
		}
	}
	if !found || task(t, w).Status != Completed {
		t.Fatalf("precheck record does not name both conditions: %v", w.s.Journal())
	}
}

func TestClaimRefusedWhileLeaseValid(t *testing.T) {
	w := approved(t, idemLookup)
	t1, err := w.s.Claim(w.task, "w1")
	if err != nil {
		t.Fatal(err)
	}
	w.c.Advance(time.Minute)
	_, err = w.s.Claim(w.task, "w2")
	wantErr(t, err, ErrNotClaimable)
	w.c.Advance(time.Minute)
	t2, err := w.s.Claim(w.task, "w2")
	if err != nil || t2.Lease.Token != t1.Lease.Token+1 {
		t.Fatalf("after expiry: %v %+v", err, t2)
	}
}

func TestHeartbeatRefusesExpiredLease(t *testing.T) {
	w := approved(t, idemLookup)
	tk, _ := w.s.Claim(w.task, "w1")
	w.c.Advance(time.Minute)
	if err := w.s.Heartbeat(w.task, tk.Lease.Token); err != nil {
		t.Fatal(err)
	}
	w.c.Advance(2 * time.Minute)
	wantErr(t, w.s.Heartbeat(w.task, tk.Lease.Token), ErrLeaseExpired)
}

func TestCancelRefusedWhileHeld(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Claim(w.task, "w1"); err != nil {
		t.Fatal(err)
	}
	_, err := w.s.Cancel(w.task, "oncall-li", "stop")
	wantErr(t, err, ErrIllegalTransition)
	if tk := task(t, w); tk.Status != Running || tk.Current().State != ApApproved {
		t.Fatalf("%s %s", tk.Status, tk.Current().State)
	}
}

func TestCancelWithdrawsApprovedAction(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Cancel(w.task, "oncall-li", "fixed by hand"); err != nil {
		t.Fatal(err)
	}
	if tk := task(t, w); tk.Status != Cancelled || tk.Current().State != ApCancelled {
		t.Fatalf("%s %s", tk.Status, tk.Current().State)
	}
	wantErr(t, w.worker("w1").Execute(w.task), ErrNotClaimable)
}

func TestFinishOpChecksTheOpID(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	if _, err := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, w.s.FinishOp(w.task, w1.Token, "task-1/op-9", OpApplied, "ok", "response"), ErrNoOpenOp)
}

func TestStartOpRefusesACurrentRequestThatIsNotApproved(t *testing.T) {
	w := approved(t, idemLookup)
	if _, err := w.s.Supplement(w.task, "oncall-li", "pay-3 too"); err != nil {
		t.Fatal(err)
	}
	w1 := w.worker("w1")
	tk, _ := w1.claim(w.task)
	tk.Current().ExecuteBy = t0.Add(time.Hour) // the window alone would let it pass
	_, err := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok")
	wantErr(t, err, ErrNotApproved)
}

func TestSignatureEscapesSeparators(t *testing.T) {
	a := Action{Tool: "rollback_canary", Args: map[string]string{"service": "payment-api,version=v1.8.3"}}
	b := Action{Tool: "rollback_canary", Args: map[string]string{"service": "payment-api", "version": "v1.8.3"}}
	if a.Signature() == b.Signature() {
		t.Fatalf("collision: %s", a.Signature())
	}
	// Each separator guards its own collision; drop any one escape and a
	// pair below shares a signature.
	for _, p := range [][2]Action{
		{{Tool: "t", Args: map[string]string{"a": "1,b", "c": "2"}}, {Tool: "t", Args: map[string]string{"a": "1", "b,c": "2"}}}, // ','
		{{Tool: "t", Args: map[string]string{"a": "%2C"}}, {Tool: "t", Args: map[string]string{"a": ","}}},                       // '%'
		{{Tool: "a(b", Args: map[string]string{"x": "y"}}, {Tool: "a", Args: map[string]string{"b(x": "y"}}},                     // '('
	} {
		if p[0].Signature() == p[1].Signature() {
			t.Errorf("collision: %s", p[0].Signature())
		}
	}
	c := Action{Tool: "t", Args: map[string]string{"a=b": "c"}}
	d := Action{Tool: "t", Args: map[string]string{"a": "b=c"}}
	if c.Signature() == d.Signature() {
		t.Fatalf("collision: %s", c.Signature())
	}
	if b.Signature() != "rollback_canary(service=payment-api,version=v1.8.3)" {
		t.Fatalf("plain arguments changed format: %s", b.Signature())
	}
}

func TestAcceptVoidsUnusedApprovalAndNeedsAnAppliedResult(t *testing.T) {
	w := approved(t, idemLookup)
	w1 := w.worker("w1")
	if _, err := w1.claim(w.task); err != nil {
		t.Fatal(err)
	}
	if err := w.s.Accept(w.task, w1.Token, "completed: nothing to do"); err != nil {
		t.Fatal(err)
	}
	if st := task(t, w).Current().State; st != ApVoid {
		t.Fatalf("unused approval left as %s", st)
	}
	w = approved(t, idemLookup)
	w1 = w.worker("w1")
	tk, _ := w1.claim(w.task)
	op, _ := w.s.StartOp(w.task, w1.Token, tk.Current().ID, tk.Current().Action, "precheck ok")
	if err := w.s.FinishOp(w.task, w1.Token, op.ID, OpNotApplied, "rejected by change service", "response"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, w.s.Accept(w.task, w1.Token, "completed: rolled back"), ErrNotApplied)
}

func TestResendOnlyWithinRetention(t *testing.T) {
	w := approved(t, Contract{IdempotentKey: true, Lookup: true, Retention: 10 * time.Minute})
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	w.crash("after record")
	w.c.Advance(10 * time.Minute) // the key is forgotten at exactly Retention
	Recover(w.worker("w2"))
	tk := task(t, w)
	if len(w.svc.Calls) != 0 || tk.Ops[0].State != OpUnknown {
		t.Fatalf("resent after the key expired: calls %v %+v", w.svc.Calls, tk.Ops[0])
	}
}

// Retention only matters for a service that has idempotency keys at all.
func TestRetentionWithoutIdempotencyKeysNeverResends(t *testing.T) {
	w := approved(t, Contract{Retention: 24 * time.Hour})
	w1 := w.worker("w1")
	w1.CrashAt = "after_record"
	_ = w1.Execute(w.task)
	w.crash("after record")
	w.c.Advance(3 * time.Minute) // the dead worker's lease runs out
	Recover(w.worker("w2"))
	if tk := task(t, w); len(w.svc.Calls) != 0 || tk.Ops[0].State != OpUnknown {
		t.Fatalf("resent without idempotency keys: %v %s %+v", w.svc.Calls, tk.Status, tk.Ops[0])
	}
}

func TestReportMatchesFile(t *testing.T) {
	got, err := RenderReport()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("report.json is stale: run go run . > report.json")
	}
}
