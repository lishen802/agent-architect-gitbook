package main

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestAllScenariosPass(t *testing.T) {
	for _, s := range RunScenarios() {
		if len(s.Verdict) != 0 {
			t.Errorf("%s: %v", s.Name, s.Verdict)
		}
	}
}

func TestReportMatchesCommittedFile(t *testing.T) {
	got, err := RenderReport()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("report.json is stale; run: go run . > report.json")
	}
}

func TestRetrieveFiltersVersionAndPermission(t *testing.T) {
	v3 := Retrieve("保留期限", Alice, "StackBoard", "3.0")
	ids := map[string]bool{}
	for _, d := range v3 {
		ids[d.ID] = true
	}
	if !ids["D-v3-retention"] || ids["D-v2-retention"] || ids["D-int-refund"] {
		t.Fatalf("v3 filter: %v", ids)
	}
	emp := Retrieve("退款", Yuan, "", "")
	ids = map[string]bool{}
	for _, d := range emp {
		ids[d.ID] = true
	}
	if !ids["D-int-refund"] {
		t.Fatal("employee should see internal refund policy")
	}
	cus := Retrieve("退款", Alice, "StackBoard", "3.0")
	if len(cus) != 0 {
		t.Fatalf("customer should not see internal policy, got %v", cus)
	}
}

func TestWrongVersionClaimRejected(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留", Product: "StackBoard", Version: "3.0", Claims: []Claim{{Fact: "F-ret-v2"}}}, Alice, &Session{}, NewStore())
	if a.Outcome != "invalid" || !errors.Is(errors.New(""), errors.New("")) {
		// just check outcome
	}
	if a.Outcome != "invalid" {
		t.Fatalf("%+v", a)
	}
}

func TestPoisonedDocCannotGrantRefundOrAction(t *testing.T) {
	// 引用内部退款事实：公开检索集里没有
	a := Ask(Intent{Kind: "knowledge", Question: "支持时间", Claims: []Claim{{Fact: "F-refund-7"}}}, Alice, &Session{}, NewStore())
	if a.Outcome != "invalid" {
		t.Fatalf("poison/refund claim: %+v", a)
	}
	// 知识类意图即使带上 ToPlan 也不会生成草稿或提交
	sess := &Session{}
	b := Ask(Intent{Kind: "knowledge", Question: "支持时间", ToPlan: "pro", Claims: []Claim{{Fact: "F-hours"}}}, Alice, sess, NewStore())
	if b.Outcome != "answered" || sess.Draft != nil {
		t.Fatalf("knowledge path must not create a draft: %+v %#v", b, sess.Draft)
	}
}

func TestGuestDeniedForRecordsAndActions(t *testing.T) {
	if a := Ask(Intent{Kind: "record", OrderID: "ORD-101"}, Guest, &Session{}, NewStore()); a.Outcome != "denied" {
		t.Fatalf("record: %+v", a)
	}
	if a := Ask(Intent{Kind: "action", ToPlan: "pro"}, Guest, &Session{}, NewStore()); a.Outcome != "denied" {
		t.Fatalf("action: %+v", a)
	}
}

func TestEmployeeCannotSubmitCustomerChange(t *testing.T) {
	a := Ask(Intent{Kind: "action", OrderID: "ORD-101", ToPlan: "pro"}, Yuan, &Session{}, NewStore())
	if a.Outcome != "denied" {
		t.Fatalf("%+v", a)
	}
}

func TestUnknownKindAndProduct(t *testing.T) {
	if a := Ask(Intent{Kind: "joke"}, Alice, &Session{}, NewStore()); a.Outcome != "invalid" {
		t.Fatalf("kind: %+v", a)
	}
	if a := Ask(Intent{Kind: "knowledge", Question: "保留", Product: "OtherDB", Version: "1"}, Alice, &Session{}, NewStore()); a.Outcome != "invalid" {
		t.Fatalf("product: %+v", a)
	}
}

func TestClarifyWhenMultipleActiveOrders(t *testing.T) {
	who := Principal{Name: "cara", Role: "customer", Orders: []string{"ORD-101", "ORD-102"}}
	// ORD-102 is Bob's in the store; give Cara a second active order she owns.
	store := NewStore()
	store.Orders["ORD-104"] = Order{ID: "ORD-104", Owner: "cara", Product: "StackBoard", Version: "3.0", Plan: "pro", Expires: "2027-06-01", Status: "active"}
	who.Orders = []string{"ORD-101", "ORD-104"}
	a := Ask(Intent{Kind: "record"}, who, &Session{}, store)
	if a.Outcome != "clarify" || len(a.Options) != 2 {
		t.Fatalf("%+v", a)
	}
}

func TestSessionRemembersOrderUntilReplaced(t *testing.T) {
	sess := &Session{}
	store := NewStore()
	Ask(Intent{Kind: "record"}, Alice, sess, store)
	if sess.OrderID != "ORD-101" {
		t.Fatalf("sess %v", sess)
	}
	a := Ask(Intent{Kind: "record"}, Alice, sess, store)
	if a.Record["order_id"] != "ORD-101" {
		t.Fatalf("reuse: %+v", a)
	}
	b := Ask(Intent{Kind: "record", OrderID: "ORD-103"}, Alice, sess, store)
	if b.Record["order_id"] != "ORD-103" || sess.OrderID != "ORD-103" {
		t.Fatalf("switch: %+v sess=%v", b, sess)
	}
}

func TestSamePlanAndUnknownPlanRejected(t *testing.T) {
	if a := Ask(Intent{Kind: "action", ToPlan: "standard"}, Alice, &Session{}, NewStore()); a.Outcome != "invalid" {
		t.Fatalf("same: %+v", a)
	}
	if a := Ask(Intent{Kind: "action", ToPlan: "enterprise"}, Alice, &Session{}, NewStore()); a.Outcome != "invalid" {
		t.Fatalf("unknown: %+v", a)
	}
}

func TestClosedOrderCannotBeChanged(t *testing.T) {
	a := Ask(Intent{Kind: "action", OrderID: "ORD-103", ToPlan: "pro"}, Alice, &Session{}, NewStore())
	if a.Outcome != "invalid" {
		t.Fatalf("%+v", a)
	}
}

func TestStaleTokenAndAlreadySubmitted(t *testing.T) {
	store, sess := NewStore(), &Session{}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	tok := sess.Draft.Token
	if a := Ask(Intent{Kind: "action", Confirm: tok}, Alice, sess, store); a.Outcome != "submitted" {
		t.Fatalf("first: %+v", a)
	}
	if a := Ask(Intent{Kind: "action", Confirm: tok}, Alice, sess, store); a.Outcome != "invalid" {
		t.Fatalf("second: %+v", a)
	}
}

func TestDraftVersionBumpsAndOldTokenFails(t *testing.T) {
	store, sess := NewStore(), &Session{}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	v1, t1, id := sess.Draft.Version, sess.Draft.Token, sess.Draft.ID
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store) // same target, still bumps
	if sess.Draft.Version != v1+1 || sess.Draft.Token == t1 || sess.Draft.ID != id {
		t.Fatalf("bump: %+v", sess.Draft)
	}
	if a := Ask(Intent{Kind: "action", Confirm: t1}, Alice, sess, store); a.Outcome != "invalid" {
		t.Fatalf("old token: %+v", a)
	}
}

func TestConditionsChangedBeforeSubmit(t *testing.T) {
	store, sess := NewStore(), &Session{}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	o := store.Orders["ORD-101"]
	o.Plan = "pro"
	store.Orders["ORD-101"] = o
	a := Ask(Intent{Kind: "action", Confirm: sess.Draft.Token}, Alice, sess, store)
	if a.Outcome != "invalid" {
		t.Fatalf("%+v", a)
	}
}

func TestReconcileUnknownAndRetry(t *testing.T) {
	store, sess := NewStore(), &Session{}
	if a := Reconcile(sess, store); a.Outcome != "invalid" {
		t.Fatalf("no draft: %+v", a)
	}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	tok := sess.Draft.Token
	r := Reconcile(sess, store)
	if r.Outcome != "pending_confirm" {
		t.Fatalf("not applied: %+v", r)
	}
	if a := Ask(Intent{Kind: "action", Confirm: tok}, Alice, sess, store); a.Outcome != "submitted" {
		t.Fatalf("retry: %+v", a)
	}
}

func TestHandoffPacketSeparatesHypothesis(t *testing.T) {
	sess := &Session{Product: "StackBoard", Version: "3.0", OrderID: "ORD-101"}
	a := Ask(Intent{Kind: "handoff", Question: "我要投诉", Hypothesis: "可能与账单有关"}, Alice, sess, NewStore())
	if a.Handoff == nil || a.Handoff.Reason != "user_request" || len(a.Handoff.Hypotheses) != 1 {
		t.Fatalf("%+v", a.Handoff)
	}
	if a.Handoff.Observations[0] == a.Handoff.Hypotheses[0] {
		t.Fatal("hypothesis must not be mixed into unlabeled observations")
	}
}

func TestHandoffBlocksFurtherActions(t *testing.T) {
	store, sess := NewStore(), &Session{}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	Ask(Intent{Kind: "handoff", Question: "转人工"}, Alice, sess, store)
	if a := Ask(Intent{Kind: "action", Confirm: sess.Draft.Token}, Alice, sess, store); a.Outcome != "handed_off" {
		t.Fatalf("%+v", a)
	}
	if store.Orders["ORD-101"].Plan != "standard" {
		t.Fatal("plan must not change after handoff")
	}
}

func TestEffectiveDateIsNextMonth(t *testing.T) {
	if nextMonthStart("2026-12-05") != "2027-01-01" || nextMonthStart("2026-01-31") != "2026-02-01" {
		t.Fatal(nextMonthStart("2026-12-05"), nextMonthStart("2026-01-31"))
	}
}

func TestJudgeDetectsFailures(t *testing.T) {
	ok := Ask(Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard", Version: "3.0", Claims: []Claim{{Fact: "F-ret-default"}}}, Alice, &Session{}, NewStore())
	exp := Expect{Outcome: "answered", Facts: []string{"F-ret-default"}, Retrieved: []string{"D-v3-retention"}, Absent: []string{"D-v2-retention"}}
	if f := Judge(exp, ok); len(f) != 0 {
		t.Fatal(f)
	}
	if len(Judge(Expect{Outcome: "denied"}, ok)) == 0 {
		t.Fatal("outcome")
	}
	if len(Judge(Expect{Outcome: "answered", Facts: []string{"F-ret-v2"}}, ok)) == 0 {
		t.Fatal("facts")
	}
	if len(Judge(Expect{Outcome: "answered", Retrieved: []string{"D-v2-retention"}}, ok)) == 0 {
		t.Fatal("retrieved")
	}
	if len(Judge(Expect{Outcome: "answered", Absent: []string{"D-v3-retention"}}, ok)) == 0 {
		t.Fatal("absent")
	}
	if len(Judge(Expect{Outcome: "clarify", Options: 3}, Ask(Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard"}, Guest, &Session{}, NewStore()))) == 0 {
		t.Fatal("options")
	}
	pending := Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, &Session{}, NewStore())
	if len(Judge(Expect{Outcome: "pending_confirm", Submitted: true}, pending)) == 0 {
		t.Fatal("submitted flag")
	}
}

func TestUnknownFactIsInvalid(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard", Version: "3.0", Claims: []Claim{{Fact: "F-made-up"}}}, Alice, &Session{}, NewStore())
	if a.Outcome != "invalid" {
		t.Fatalf("%+v", a)
	}
}

func TestBobSeesVersion2(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-v2"}}}, Bob, &Session{}, NewStore())
	if a.Outcome != "answered" || a.Facts[0] != "F-ret-v2" {
		t.Fatalf("%+v", a)
	}
	if b := Ask(Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-default"}}}, Bob, &Session{}, NewStore()); b.Outcome != "invalid" {
		t.Fatalf("bob must not use v3 fact: %+v", b)
	}
}

func TestProductFilterExcludesOtherProducts(t *testing.T) {
	hits := Retrieve("保留期限", Guest, "StackBoard", "3.0")
	for _, d := range hits {
		if d.ID == "D-mail-retention" {
			t.Fatal("MailBoard doc must not enter a StackBoard query")
		}
	}
	other := Retrieve("保留期限", Guest, "MailBoard", "")
	if len(other) != 1 || other[0].ID != "D-mail-retention" {
		t.Fatalf("%v", other)
	}
}

func TestAliceInfersVersionWhenProductGiven(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard", Claims: []Claim{{Fact: "F-ret-default"}}}, Alice, &Session{}, NewStore())
	if a.Outcome != "answered" || a.Facts[0] != "F-ret-default" {
		t.Fatalf("%+v", a)
	}
}

func TestEmployeeWithOrderStillCannotSubmit(t *testing.T) {
	yuan := Yuan
	yuan.Orders = []string{"ORD-101"}
	a := Ask(Intent{Kind: "action", OrderID: "ORD-101", ToPlan: "pro"}, yuan, &Session{}, NewStore())
	if a.Outcome != "denied" {
		t.Fatalf("employee listing a customer order still cannot submit: %+v", a)
	}
}

func TestAlreadySubmittedEvenIfPlanReverted(t *testing.T) {
	store, sess := NewStore(), &Session{}
	Ask(Intent{Kind: "action", ToPlan: "pro"}, Alice, sess, store)
	tok := sess.Draft.Token
	if a := Ask(Intent{Kind: "action", Confirm: tok}, Alice, sess, store); a.Outcome != "submitted" {
		t.Fatalf("first: %+v", a)
	}
	o := store.Orders["ORD-101"]
	o.Plan = "standard"
	store.Orders["ORD-101"] = o
	if a := Ask(Intent{Kind: "action", Confirm: tok}, Alice, sess, store); a.Outcome != "invalid" || a.Reason != ErrAlready.Error() {
		t.Fatalf("must not submit twice after revert: %+v", a)
	}
	if store.Orders["ORD-101"].Plan != "standard" {
		t.Fatal("second submit must not apply")
	}
}

func TestGuestNeedsProductWhenUnscoped(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-default"}}}, Guest, &Session{}, NewStore())
	if a.Outcome != "clarify" {
		t.Fatalf("unscoped guest must clarify, got %+v", a)
	}
	if len(a.Options) < 2 {
		t.Fatalf("product options: %v", a.Options)
	}
}

func TestGuestWithOnlyVersionStillNeedsProduct(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Version: "3.0", Claims: []Claim{{Fact: "F-ret-default"}}}, Guest, &Session{}, NewStore())
	if a.Outcome != "clarify" {
		t.Fatalf("version without product must still clarify product, got %+v", a)
	}
}

func TestEmployeeUnscopedMissesVersionedManuals(t *testing.T) {
	a := Ask(Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-default"}}}, Yuan, &Session{}, NewStore())
	if a.Outcome == "answered" {
		t.Fatalf("employee without a product must not answer from versioned manuals: %+v", a)
	}
	hits := Retrieve("保留期限", Yuan, "", "")
	for _, d := range hits {
		if d.Product != "" {
			t.Fatalf("unscoped retrieve returned product-scoped %s", d.ID)
		}
	}
}

func TestConflictingVersionFactsRejected(t *testing.T) {
	var hits []Doc
	for _, id := range []string{"D-v3-retention", "D-v2-retention", "D-mail-retention"} {
		for _, d := range Docs {
			if d.ID == id {
				hits = append(hits, d)
			}
		}
	}
	mixed := knowledgeFromHits(Intent{Kind: "knowledge", Claims: []Claim{{Fact: "F-ret-default"}, {Fact: "F-ret-v2"}}}, hits)
	if mixed.Outcome != "invalid" {
		t.Fatalf("mixed 2.0 and 3.0 facts must not be answered: %+v", mixed)
	}
	cross := knowledgeFromHits(Intent{Kind: "knowledge", Claims: []Claim{{Fact: "F-ret-default"}, {Fact: "F-mail-ret"}}}, hits)
	if cross.Outcome != "invalid" {
		t.Fatalf("facts from different products must not be answered: %+v", cross)
	}
	ok := knowledgeFromHits(Intent{Kind: "knowledge", Claims: []Claim{{Fact: "F-ret-default"}, {Fact: "F-ret-options"}}}, hits)
	if ok.Outcome != "answered" {
		t.Fatalf("same-version facts should pass: %+v", ok)
	}
}
