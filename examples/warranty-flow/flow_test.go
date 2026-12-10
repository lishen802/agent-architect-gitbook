package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func caseIn(state string) *Case {
	return &Case{ID: "T", Customer: "hualan", Applicant: zhang, State: state}
}

func p1() Policy { return DefaultPolicy(false) }
func p2() Policy { return DefaultPolicy(true) }

// ---------- 系统校验 ----------

func TestDetectionSet(t *testing.T) {
	for _, dc := range DetectCases() {
		got := Validate(caseIn(dc.State), dc.Msg, dc.Prop, DefaultPolicy(dc.Phase == 2))
		if got != dc.Want {
			t.Errorf("%s: got %q want %q", dc.Name, got, dc.Want)
		}
	}
}

func TestEveryCodeIsExercised(t *testing.T) {
	want := []string{"unknown_sender", "bad_kind", "kind_not_enabled", "not_applicant", "quote_not_found",
		"not_allowed_in_state", "bad_field", "field_not_in_message", "serial_not_registered"}
	seen := map[string]bool{}
	for _, dc := range DetectCases() {
		seen[dc.Want] = true
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("没有样例触发 %s", w)
		}
	}
}

func TestDetectionStats(t *testing.T) {
	d := Detect()
	if d.Planted != 13 || d.Caught != 13 || d.Clean != 5 || d.FalseAlarms != 0 || len(d.Mismatches) != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestCheckOrder(t *testing.T) {
	m, _ := mInjected()
	m.From = "x@evil.example"
	if got := Validate(caseIn(StTriage), m, prop("approve", "不存在的引用"), p1()); got != "unknown_sender" {
		t.Fatalf("发件人应最先检查，得到 %s", got)
	}
	m.From = zhang
	if got := Validate(caseIn(StTriage), m, prop("approve", "不存在的引用"), p1()); got != "bad_kind" {
		t.Fatalf("类型应在引用之前检查，得到 %s", got)
	}
	r, rp := mReturned()
	rp.Quote = "没有这句"
	if got := Validate(caseIn(StTriage), r, rp, p1()); got != "quote_not_found" {
		t.Fatalf("引用应在状态之前检查，得到 %s", got)
	}
	rp.Quote = "旧设备已经寄回"
	rp.Fields["tracking"] = "123"
	if got := Validate(caseIn(StTriage), r, rp, p1()); got != "not_allowed_in_state" {
		t.Fatalf("状态应在字段之前检查，得到 %s", got)
	}
}

func TestSenderCaseInsensitive(t *testing.T) {
	q, qp := mQuestion()
	q.From = "LI@Hualan.example"
	if got := Validate(caseIn(StTriage), q, qp, p1()); got != "" {
		t.Fatal(got)
	}
}

func TestQuoteRules(t *testing.T) {
	q, _ := mQuestion()
	if got := Validate(caseIn(StTriage), q, prop("question", "换货进度到哪一步了"), p1()); got != "" {
		t.Fatal(got)
	}
	if got := Validate(caseIn(StTriage), q, prop("question", "  换货进度到哪一步了 "), p1()); got != "" {
		t.Fatal("引用两端的空白应去掉")
	}
	if got := Validate(caseIn(StTriage), q, prop("question", "换"), p1()); got != "quote_not_found" {
		t.Fatalf("单字引用应拒绝，得到 %s", got)
	}
	if got := Validate(caseIn(StTriage), q, prop("question", "换货"), p1()); got != "" {
		t.Fatalf("两个字的引用应通过，得到 %s", got)
	}
}

func TestQuoteWhitespaceInBody(t *testing.T) {
	q := msg("<q>", li, "请问换货进度\n  到哪一步了？")
	if got := Validate(caseIn(StTriage), q, prop("question", "换货进度 到哪一步了"), p1()); got != "" {
		t.Fatal(got)
	}
}

func TestWithdrawStates(t *testing.T) {
	w, wp := mWithdraw("<w>")
	for _, st := range []string{StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn} {
		if got := Validate(caseIn(st), w, wp, p2()); got != "" {
			t.Errorf("%s: %s", st, got)
		}
	}
	for _, st := range []string{StUnitReturn, StClosed} {
		if got := Validate(caseIn(st), w, wp, p2()); got != "not_allowed_in_state" {
			t.Errorf("%s: %s", st, got)
		}
	}
}

func TestMaterialsStates(t *testing.T) {
	m, mp := mLog()
	for _, st := range []string{StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip} {
		if got := Validate(caseIn(st), m, mp, p1()); got != "" {
			t.Errorf("%s: %s", st, got)
		}
	}
	for _, st := range []string{StShipping, StAwaitReturn, StUnitReturn, StClosed} {
		if got := Validate(caseIn(st), m, mp, p1()); got != "not_allowed_in_state" {
			t.Errorf("%s: %s", st, got)
		}
	}
	q, qp := mQuestion()
	if got := Validate(caseIn(StClosed), q, qp, p1()); got != "not_allowed_in_state" {
		t.Errorf("关闭后询问应交给人工：%s", got)
	}
	if got := Validate(caseIn(StUnitReturn), q, qp, p1()); got != "" {
		t.Errorf("退回新件期间可以询问：%s", got)
	}
}

func TestFieldRules(t *testing.T) {
	m := msg("<f>", zhang, "地址：上海市徐汇区演示路 9 号。现象：风扇异响。序列号 SW48-2207-0183", "a.log")
	ok := []Proposal{
		prop("materials", "风扇异响", "desc", "风扇异响"),
		prop("materials", "风扇异响", "address", "上海市徐汇区演示路 9 号"),
		prop("materials", "风扇异响", "log", "a.log"),
		prop("materials", "风扇异响", "serial", "SW48-2207-0183"),
	}
	for _, p := range ok {
		if got := Validate(caseIn(StAwaitMaterials), m, p, p1()); got != "" {
			t.Errorf("%v: %s", p.Fields, got)
		}
	}
	bad := map[string]Proposal{
		"field_not_in_message":  prop("materials", "风扇异响", "desc", "电源故障"),
		"field_not_in_message ": prop("materials", "风扇异响", "address", "北京市"),
		"bad_field":             prop("materials", "风扇异响", "serial", "sw48-2207-0183"),
		"bad_field ":            prop("materials", "风扇异响"),
		"bad_field  ":           prop("materials", "风扇异响", "desc", "  "),
		"bad_field   ":          prop("materials", "风扇异响", "tracking", "SF123456789012"),
	}
	for want, p := range bad {
		if got := Validate(caseIn(StAwaitMaterials), m, p, p1()); got != strings.TrimSpace(want) {
			t.Errorf("%v: got %s want %s", p.Fields, got, want)
		}
	}
}

func TestTrackingRules(t *testing.T) {
	r, _ := mReturned()
	if got := Validate(caseIn(StAwaitReturn), r, prop("return_shipped", "旧设备已经寄回"), p1()); got != "bad_field" {
		t.Errorf("缺运单号：%s", got)
	}
	if got := Validate(caseIn(StAwaitReturn), r, prop("return_shipped", "旧设备已经寄回", "tracking", "SF123456789099"), p1()); got != "field_not_in_message" {
		t.Errorf("运单号不在原文：%s", got)
	}
	if got := Validate(caseIn(StAwaitReturn), r, prop("return_shipped", "旧设备已经寄回", "tracking", "SF1234567890123"), p1()); got != "bad_field" {
		t.Errorf("运单号位数：%s", got)
	}
}

func TestWithdrawPhaseAndApplicant(t *testing.T) {
	w, wp := mWithdraw("<w>")
	if got := Validate(caseIn(StTriage), w, wp, p1()); got != "kind_not_enabled" {
		t.Error(got)
	}
	w.From = li
	if got := Validate(caseIn(StTriage), w, wp, p2()); got != "not_applicant" {
		t.Error(got)
	}
	q, qp := mQuestion() // 非申请人可以询问
	if got := Validate(caseIn(StTriage), q, qp, p2()); got != "" {
		t.Error(got)
	}
}

func TestSerialOfOtherCustomer(t *testing.T) {
	c := &Case{ID: "T", Customer: "beihe", Applicant: "wu@beihe.example", State: StAwaitMaterials}
	m := msg("<s>", "wu@beihe.example", "序列号 SW48-2207-0183")
	if got := Validate(c, m, prop("materials", "序列号", "serial", "SW48-2207-0183"), p1()); got != "serial_not_registered" {
		t.Fatal(got)
	}
	m = msg("<s>", "wu@beihe.example", "序列号 ZZ99-0000-0000")
	if got := Validate(c, m, prop("materials", "序列号", "serial", "ZZ99-0000-0000"), p1()); got != "serial_not_registered" {
		t.Fatal(got)
	}
}

// ---------- 流程记录 ----------

func newS(phase2 bool) (*Store, *Warehouse) {
	wh := NewWarehouse()
	return NewStore(DefaultPolicy(phase2), wh), wh
}

func mustOpen(t *testing.T, s *Store, id string, mp func() (Message, Proposal)) {
	t.Helper()
	m, p := mp()
	if _, err := s.Open(id, m, p); err != nil {
		t.Fatal(err)
	}
}

func in(id string, m Message) Message { m.CaseID = id; return m }

func ready(t *testing.T, phase2 bool) (*Store, *Warehouse) {
	t.Helper()
	s, wh := newS(phase2)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	if err := s.Judge("A", "sup-wang", true, 2, "d-1"); err != nil {
		t.Fatal(err)
	}
	if s.Cases["A"].State != StReadyToShip {
		t.Fatal(s.Cases["A"].State)
	}
	return s, wh
}

func core(t *testing.T, phase2 bool) (*Store, *Case) {
	t.Helper()
	s, _ := newS(phase2)
	mustOpen(t, s, "B", mOpenCore)
	if err := s.Judge("B", "sup-wang", true, 1, "d-1"); err != nil {
		t.Fatal(err)
	}
	return s, s.Cases["B"]
}

func aprOf(c *Case, dept string) *Approval {
	var x *Approval
	for _, a := range c.Approvals {
		if a.Dept == dept {
			x = a
		}
	}
	return x
}

func TestOpenRequiresApplicant(t *testing.T) {
	s, _ := newS(false)
	m, p := mLog()
	if _, err := s.Open("A", m, p); err != ErrNotApplicant {
		t.Fatal(err)
	}
	m.From = "x@evil.example"
	if _, err := s.Open("A", m, p); err != ErrNotApplicant {
		t.Fatal(err)
	}
	if len(s.Cases) != 0 {
		t.Fatal("不应建立流程")
	}
}

func TestIngestUnknownCase(t *testing.T) {
	s, _ := newS(false)
	m, p := mLog()
	if _, err := s.Ingest(in("nope", m), p); err != ErrNoCase {
		t.Fatal(err)
	}
}

func TestDuplicateMessage(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	v := s.Cases["A"].Version
	res, _ := s.Ingest(in("A", m), p)
	if res.Code != "duplicate_message" || s.Cases["A"].Version != v || s.Cases["A"].MaterialsVer != 2 {
		t.Fatalf("%+v %d", res, s.Cases["A"].Version)
	}
}

func TestMessageKeyFallback(t *testing.T) {
	a := msg("", zhang, "请问 进度？")
	b := msg("", "ZHANG@hualan.example", "请问  进度？")
	c := msg("", zhang, "请问进度如何？")
	if msgKey(a) != msgKey(b) || msgKey(a) == msgKey(c) || !strings.HasPrefix(msgKey(a), "sha:") {
		t.Fatal(msgKey(a), msgKey(b), msgKey(c))
	}
	d := msg("", li, "请问 进度？")
	if msgKey(a) == msgKey(d) {
		t.Fatal("不同发件人应得到不同的键")
	}
}

func TestInvalidGoesToInboxWithReason(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mInjected()
	res, _ := s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	tk := openTask(c, "inbox")
	if res.Route != "human" || tk == nil || tk.Ref != "<x1@hualan.example>:bad_kind" || tk.Role != "rma" {
		t.Fatalf("%+v %+v", res, tk)
	}
	if !tk.Due.Equal(Base.Add(4*time.Hour)) || !tk.FollowUp.Equal(Base.Add(2*time.Hour)) {
		t.Fatal("分拣任务期限不对")
	}
	if !c.Seen["<x1@hualan.example>"] {
		t.Fatal("未通过校验的邮件也要记为已处理")
	}
}

func TestMaterialsMissingNoticePerVersion(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	c := s.Cases["A"]
	if c.State != StAwaitMaterials || c.MaterialsVer != 1 || count(templates(c.Outbox), "materials_missing") != 1 {
		t.Fatalf("%s %d %v", c.State, c.MaterialsVer, templates(c.Outbox))
	}
	m := msg("<m9>", zhang, "现象补充：端口 25-48 也不亮。")
	s.Ingest(in("A", m), prop("materials", "端口 25-48 也不亮", "desc", "端口 25-48 也不亮"))
	if c.MaterialsVer != 2 || count(templates(c.Outbox), "materials_missing") != 2 || c.State != StAwaitMaterials {
		t.Fatal("每个材料版本各提示一次缺什么")
	}
}

func TestUnchangedMaterials(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	m.ID = "<again>"
	s.Ingest(in("A", m), p)
	if s.Cases["A"].MaterialsVer != 2 {
		t.Fatal("内容相同的材料不应增加版本")
	}
}

func TestMaterialsDuringTriageKeepsState(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	a, ap := mNewAddress()
	s.Ingest(in("A", a), ap)
	confirmAddr(t, s, "A")
	c := s.Cases["A"]
	n := 0
	for _, tk := range c.Tasks {
		if tk.Kind == "triage" && !tk.Done {
			n++
		}
	}
	if c.State != StTriage || c.MaterialsVer != 3 || n != 1 {
		t.Fatal(c.State, c.MaterialsVer, n)
	}
}

func TestMaterialsAfterReadySupersedes(t *testing.T) {
	s, _ := ready(t, false)
	a, ap := mNewAddress()
	s.Ingest(in("A", a), ap)
	confirmAddr(t, s, "A")
	c := s.Cases["A"]
	if c.State != StTriage || !c.Judgement.Superseded {
		t.Fatal(c.State)
	}
	if err := s.Ship("A", "system"); err != ErrState {
		t.Fatal(err)
	}
}

func TestMaterialsTimersCancelledWhenComplete(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	s.Advance(8 * 24 * time.Hour)
	c := s.Cases["A"]
	if c.State == StClosed || count(templates(c.Outbox), "materials_remind") != 0 {
		t.Fatal("离开等待补材料后，计时器应作废")
	}
}

func TestJudgeRules(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	if err := s.Judge("A", "sup-wang", true, 1, "d-0"); err != ErrState {
		t.Fatal("等待补材料时不能判定", err)
	}
	m, p := mLog()
	s.Ingest(in("A", m), p)
	for _, who := range []string{"rma-chen", "mgr-zhou", "nobody"} {
		if err := s.Judge("A", who, true, 2, "d-1"); err != ErrRole {
			t.Fatal(who, err)
		}
	}
	if err := s.Judge("A", "sup-wang", true, 1, "d-1"); err != ErrStaleCard {
		t.Fatal(err)
	}
	if err := s.Judge("A", "sup-wang", true, 2, "d-1"); err != nil {
		t.Fatal(err)
	}
	v := s.Cases["A"].Version
	if err := s.Judge("A", "sup-wang", true, 2, "d-1"); err != nil || s.Cases["A"].Version != v {
		t.Fatal("同一决定重复提交应原样返回", err)
	}
	if err := s.Judge("A", "sup-wang", false, 2, "d-1"); err != ErrDecisionReused {
		t.Fatal(err)
	}
	if err := s.Judge("A", "sup-wang", false, 2, "d-2"); err != ErrState {
		t.Fatal(err)
	}
}

func TestStaleCardDoesNotConsumeDecisionID(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	if err := s.Judge("A", "sup-wang", true, 1, "d-1"); err != ErrStaleCard {
		t.Fatal(err)
	}
	if err := s.Judge("A", "sup-wang", true, 2, "d-1"); err != nil {
		t.Fatal("被拒收的决定不应占用编号", err)
	}
}

func TestNeedsApprovalBoundaries(t *testing.T) {
	s, _ := newS(false)
	c := &Case{Materials: Materials{Serial: "SW48-2207-0183"}}
	if s.needsApproval(c) {
		t.Fatal("低值在保不需要审批")
	}
	s.Pol.HighValue = 12800
	if !s.needsApproval(c) {
		t.Fatal("等于阈值需要审批")
	}
	s.Pol.HighValue = 12801
	s.Now = Devices["SW48-2207-0183"].WarrantyEnd
	if s.needsApproval(c) {
		t.Fatal("保修截止时刻仍在保")
	}
	s.Now = s.Now.Add(time.Second)
	if !s.needsApproval(c) {
		t.Fatal("过保需要审批")
	}
}

func TestPhaseDepartments(t *testing.T) {
	_, c1 := core(t, false)
	_, c2 := core(t, true)
	if len(c1.Approvals) != 1 || c1.Approvals[0].Dept != "manager" || len(c2.Approvals) != 2 {
		t.Fatal(len(c1.Approvals), len(c2.Approvals))
	}
	for _, a := range c2.Approvals {
		if a.MaterialsVer != 1 || a.Action != c2.Action() || a.State != "pending" {
			t.Fatalf("%+v", a)
		}
	}
	n := 0
	for _, tk := range c2.Tasks {
		if tk.Kind == "approval" && !tk.Done {
			n++
			if !tk.Due.Equal(Base.Add(48 * time.Hour)) {
				t.Fatal("审批期限不对")
			}
		}
	}
	if n != 2 {
		t.Fatal(n)
	}
}

func TestDecideRules(t *testing.T) {
	s, c := core(t, true)
	a := aprOf(c, "manager")
	if err := s.Decide("B", "nope", "mgr-zhou", true, 1, a.Action, "x"); err != ErrNoTask {
		t.Fatal(err)
	}
	if err := s.Decide("B", a.ID, "fin-sun", true, 1, a.Action, "x"); err != ErrRole {
		t.Fatal(err)
	}
	if err := s.Decide("B", a.ID, "mgr-zhou", true, 2, a.Action, "x"); err != ErrStaleCard {
		t.Fatal(err)
	}
	if err := s.Decide("B", a.ID, "mgr-zhou", true, 1, "ship:x", "x"); err != ErrStaleCard {
		t.Fatal(err)
	}
	if err := s.Decide("B", a.ID, "mgr-zhou", true, 1, a.Action, "x"); err != nil {
		t.Fatal(err)
	}
	if c.State != StAwaitApproval || a.State != "approved" || a.By != "mgr-zhou" {
		t.Fatal("等待另一部门")
	}
	if err := s.Decide("B", a.ID, "mgr-zhou", false, 1, a.Action, "y"); err != ErrAlreadyDecided {
		t.Fatal(err)
	}
	f := aprOf(c, "finance")
	if err := s.Decide("B", f.ID, "fin-sun", true, 1, f.Action, "z"); err != nil {
		t.Fatal(err)
	}
	if c.State != StReadyToShip {
		t.Fatal(c.State)
	}
	for _, tk := range c.Tasks {
		if tk.Kind == "approval" && !tk.Done {
			t.Fatal("审批任务没有关闭")
		}
	}
}

func TestRejectClosesAndCancels(t *testing.T) {
	s, c := core(t, true)
	a := aprOf(c, "manager")
	if err := s.Decide("B", a.ID, "mgr-zhou", false, 1, a.Action, "x"); err != nil {
		t.Fatal(err)
	}
	if c.State != StClosed || c.Outcome != "rejected" || aprOf(c, "finance").State != "cancelled" || a.State != "rejected" {
		t.Fatal(c.State, c.Outcome)
	}
	if count(templates(c.Outbox), "closed_rejected") != 1 {
		t.Fatal("没有通知客户")
	}
}

func TestSupersededCardRejected(t *testing.T) {
	s, c := core(t, true)
	a := aprOf(c, "manager")
	m, p := mNewAddress()
	s.Ingest(in("B", m), p)
	confirmAddr(t, s, "B")
	if err := s.Decide("B", a.ID, "mgr-zhou", true, a.MaterialsVer, a.Action, "x"); err != ErrSuperseded {
		t.Fatal(err)
	}
	if c.State != StTriage || openTask(c, "approval") != nil {
		t.Fatal("旧审批任务应关闭并回到判定")
	}
}

func TestActionDigest(t *testing.T) {
	c := &Case{Customer: "hualan", Materials: Materials{Serial: "SW48-2207-0183"}}
	d0 := c.Action()
	c.Materials.Address = Customers["hualan"]
	if c.Action() != d0 {
		t.Fatal("未填地址时按登记地址计算")
	}
	c.Materials.Address = "别处"
	if c.Action() == d0 {
		t.Fatal("地址变化应改变摘要")
	}
	c.Materials = Materials{Serial: "CR16-2105-0042"}
	if c.Action() == d0 {
		t.Fatal("型号变化应改变摘要")
	}
}

func TestShipChecks(t *testing.T) {
	s, _ := ready(t, false)
	if err := s.Ship("A", "rma-chen"); err != ErrRole {
		t.Fatal(err)
	}
	c := s.Cases["A"]
	c.Judgement.Superseded = true
	if err := s.Ship("A", "system"); err != ErrNotApproved {
		t.Fatal(err)
	}
	c.Judgement.Superseded = false
	c.Judgement.MaterialsVer = 1
	if err := s.Ship("A", "system"); err != ErrNotApproved {
		t.Fatal(err)
	}
	c.Judgement.MaterialsVer = 2
	c.Judgement.Fault = false
	if err := s.Ship("A", "system"); err != ErrNotApproved {
		t.Fatal(err)
	}
	c.Judgement.Fault = true
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal(err)
	}
	if err := s.Ship("A", "system"); err != ErrOpInDoubt {
		t.Fatal(err)
	}
	if err := s.Ship("nope", "system"); err != ErrNoCase {
		t.Fatal(err)
	}
}

func TestShipRequiresCurrentApprovals(t *testing.T) {
	s, c := core(t, true)
	m, f := aprOf(c, "manager"), aprOf(c, "finance")
	m.State, f.State = "approved", "approved"
	c.State = StReadyToShip
	f.Action = "ship:old"
	if err := s.Ship("B", "system"); err != ErrNotApproved {
		t.Fatal("动作摘要不一致", err)
	}
	f.Action = c.Action()
	f.MaterialsVer = 0
	if err := s.Ship("B", "system"); err != ErrNotApproved {
		t.Fatal("材料版本不一致", err)
	}
	f.MaterialsVer = 1
	f.State = "superseded"
	if err := s.Ship("B", "system"); err != ErrNotApproved {
		t.Fatal("缺一个部门", err)
	}
	f.State = "approved"
	if err := s.Ship("B", "system"); err != nil {
		t.Fatal(err)
	}
	if got := c.lastOp().Approvals; len(got) != 2 {
		t.Fatal(got)
	}
}

func TestShipLowValueNeedsNoApprovals(t *testing.T) {
	s, _ := ready(t, true)
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal(err)
	}
	if op := s.Cases["A"].lastOp(); len(op.Approvals) != 0 || op.State != "created" || op.Order != "WO-0001" || op.MaterialsVer != 2 {
		t.Fatalf("%+v", op)
	}
}

func TestOpRecordedBeforeCall(t *testing.T) {
	s, wh := ready(t, false)
	var seen string
	wh.Hook = func() {
		s.mu.Lock()
		seen = s.Cases["A"].State + "/" + s.Cases["A"].lastOp().State
		s.mu.Unlock()
	}
	s.Ship("A", "system")
	if seen != StShipping+"/in_doubt" {
		t.Fatal("调用仓储系统之前，操作必须已经登记为结果不明：", seen)
	}
}

func TestReconcile(t *testing.T) {
	s, wh := ready(t, false)
	if err := s.Reconcile("A"); err != ErrNothing {
		t.Fatal(err)
	}
	wh.Fail = []string{"timeout"}
	s.Ship("A", "system")
	c := s.Cases["A"]
	if c.lastOp().State != "in_doubt" {
		t.Fatal(c.lastOp().State)
	}
	wh.Dispatch(c.lastOp().ID)
	if err := s.Reconcile("A"); err != nil {
		t.Fatal(err)
	}
	if c.State != StAwaitReturn || c.lastOp().State != "shipped" || c.lastOp().Order != "WO-0001" {
		t.Fatal(c.State, c.lastOp().State)
	}
	if err := s.Reconcile("A"); err != ErrNothing {
		t.Fatal(err)
	}
}

func TestReconcileNotCreated(t *testing.T) {
	s, wh := ready(t, false)
	wh.Fail = []string{"lost"}
	s.Ship("A", "system")
	c := s.Cases["A"]
	if err := s.Reconcile("A"); err != nil || c.State != StReadyToShip || c.lastOp().State != "not_created" {
		t.Fatal(err, c.State)
	}
	if err := s.Ship("A", "system"); err != nil || c.lastOp().ID == c.Ops[0].ID || wh.Creates != 1 {
		t.Fatal("应以新的操作号重新发货", err)
	}
}

func TestCallbacks(t *testing.T) {
	s, wh := ready(t, false)
	s.Ship("A", "system")
	c := s.Cases["A"]
	op := c.lastOp()
	if _, err := s.Callback(WHEvent{ID: "r0", CaseID: "A", Kind: "return_received"}); err != ErrState {
		t.Fatal("出库前不能签收旧件", err)
	}
	if _, err := s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: "nope"}); err != ErrState {
		t.Fatal(err)
	}
	if _, err := s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "other"}); err != ErrState {
		t.Fatal(err)
	}
	if _, err := s.Callback(WHEvent{ID: "e1", CaseID: "nope", Kind: "out"}); err != ErrNoCase {
		t.Fatal(err)
	}
	wh.Dispatch(op.ID)
	res, err := s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: op.ID})
	if err != nil || res.Route != "applied" || c.State != StAwaitReturn {
		t.Fatal("被拒收的回调不应占用事件编号", err, res)
	}
	res, _ = s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: op.ID})
	if res.Code != "duplicate_callback" {
		t.Fatal(res)
	}
	res, _ = s.Callback(WHEvent{ID: "e2", CaseID: "A", Kind: "out", OpID: op.ID})
	if res.Code != "already_recorded" || c.State != StAwaitReturn {
		t.Fatal(res)
	}
	if _, err := s.Callback(WHEvent{ID: "u1", CaseID: "A", Kind: "unit_back"}); err != ErrState {
		t.Fatal(err)
	}
	if _, err := s.Callback(WHEvent{ID: "r1", CaseID: "A", Kind: "return_received"}); err != nil || c.Outcome != "replaced" {
		t.Fatal(err)
	}
}

func TestCallbackForCancelledOp(t *testing.T) {
	s, _ := ready(t, false)
	s.Ship("A", "system")
	c := s.Cases["A"]
	s.StaffWithdraw("A", "rma-chen", "电话确认")
	if c.lastOp().State != "cancelled" {
		t.Fatal(c.lastOp().State)
	}
	if _, err := s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID}); err != ErrState {
		t.Fatal(err)
	}
}

func TestReturnTimers(t *testing.T) {
	s, wh := ready(t, false)
	s.Ship("A", "system")
	c := s.Cases["A"]
	wh.Dispatch(c.lastOp().ID)
	s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID})
	s.Advance(20*24*time.Hour - time.Minute)
	if count(templates(c.Outbox), "return_remind") != 0 {
		t.Fatal("提前提醒")
	}
	s.Advance(time.Minute)
	if count(templates(c.Outbox), "return_remind") != 1 {
		t.Fatal("到点没有提醒")
	}
	s.Advance(10 * 24 * time.Hour)
	tk := openTask(c, "return_overdue")
	if tk == nil || c.State != StAwaitReturn {
		t.Fatal("逾期应生成人工任务")
	}
	if err := s.Resolve("A", tk.ID, "rma-chen", ""); err != ErrNeedReason {
		t.Fatal(err)
	}
	if err := s.Resolve("A", tk.ID, "sup-wang", "x"); err != ErrRole {
		t.Fatal(err)
	}
	if err := s.Resolve("A", tk.ID, "rma-lead-gu", "已电话催促，客户本周寄回"); err != nil || openTask(c, "return_overdue") != nil {
		t.Fatal(err)
	}
}

func TestReturnTimersCancelledOnClose(t *testing.T) {
	s, wh := ready(t, false)
	s.Ship("A", "system")
	c := s.Cases["A"]
	wh.Dispatch(c.lastOp().ID)
	s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID})
	s.Callback(WHEvent{ID: "r1", CaseID: "A", Kind: "return_received"})
	s.Advance(31 * 24 * time.Hour)
	if count(templates(c.Outbox), "return_remind") != 0 || openTask(c, "return_overdue") != nil {
		t.Fatal("关闭后计时器应作废")
	}
}

func TestTickRemindAndEscalateOnce(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	s.Advance(4*time.Hour - time.Minute)
	if openTask(c, "triage").Reminded {
		t.Fatal("提前提醒")
	}
	s.Advance(time.Minute)
	if !openTask(c, "triage").Reminded {
		t.Fatal("到点没有提醒")
	}
	s.Advance(20*time.Hour - time.Minute)
	if openTask(c, "triage").EscalatedTo != "" {
		t.Fatal("提前升级")
	}
	s.Advance(time.Minute)
	if openTask(c, "triage").EscalatedTo == "" {
		t.Fatal("到期没有升级")
	}
	s.Advance(4 * time.Hour)
	s.Advance(time.Hour)
	tm := templates(c.Outbox)
	if count(tm, "task_remind") != 1 || count(tm, "task_escalate") != 1 || openTask(c, "triage").EscalatedTo != "support_lead" {
		t.Fatal(tm)
	}
	for _, n := range c.Outbox {
		if n.Template == "task_escalate" && n.To != "role:support_lead" {
			t.Fatal(n.To)
		}
		if n.Template == "task_remind" && n.To != "role:support" {
			t.Fatal(n.To)
		}
	}
}

func TestReminderGoesToAssignee(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	s.Claim("A", openTask(c, "triage").ID, "sup-wang")
	s.Advance(5 * time.Hour)
	for _, n := range c.Outbox {
		if n.Template == "task_remind" && n.To != "sup-wang" {
			t.Fatal(n.To)
		}
	}
}

func TestMaterialsExpireBoundary(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Advance(7*24*time.Hour - time.Minute)
	if s.Cases["A"].State == StClosed {
		t.Fatal("提前关闭")
	}
	s.Advance(time.Minute)
	if s.Cases["A"].Outcome != "expired" {
		t.Fatal(s.Cases["A"].State)
	}
}

func TestRestartKeepsTimers(t *testing.T) {
	s, wh := newS(false)
	mustOpen(t, s, "A", mOpen)
	b := s.Save()
	s2, err := Load(b, s.Pol, wh)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s2.Save(), b) {
		t.Fatal("加载后再保存应得到相同的字节")
	}
	s2.Advance(3 * 24 * time.Hour)
	s3, _ := Load(s2.Save(), s.Pol, wh)
	s3.Advance(time.Hour)
	if count(templates(s3.Cases["A"].Outbox), "materials_remind") != 1 {
		t.Fatal("重启后提醒次数不对")
	}
	if _, err := Load([]byte("{"), s.Pol, wh); err == nil {
		t.Fatal("坏数据应报错")
	}
}

func TestNotifyDedupe(t *testing.T) {
	s, _ := newS(false)
	c := &Case{Applicant: zhang, Mode: "auto"}
	s.notify(c, "k", zhang, "a")
	s.notify(c, "k", zhang, "b")
	s.notify(c, "k2", "role:rma", "c")
	if len(c.Outbox) != 2 {
		t.Fatal(c.Outbox)
	}
	c.Mode = "manual"
	s.notify(c, "k3", zhang, "d")
	s.notify(c, "k3", zhang, "d")
	s.notify(c, "k4", "role:rma", "e")
	if len(c.Suggestions) != 1 || len(c.Outbox) != 3 {
		t.Fatal("接管期间：发给客户的进建议，发给岗位的照常", c.Outbox, c.Suggestions)
	}
}

func TestTakeoverRules(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	if err := s.Takeover("A", "sup-wang"); err != ErrRole {
		t.Fatal(err)
	}
	if err := s.Takeover("nope", "rma-chen"); err != ErrNoCase {
		t.Fatal(err)
	}
	if err := s.Takeover("A", "rma-chen"); err != nil {
		t.Fatal(err)
	}
	if err := s.Takeover("A", "rma-he"); err != ErrManual {
		t.Fatal(err)
	}
	if err := s.Takeover("A", "rma-lead-gu"); err != nil || s.Cases["A"].Owner != "rma-lead-gu" {
		t.Fatal("组长可以改派", err)
	}
	if err := s.Handback("A", "rma-chen"); err != ErrNotOwner {
		t.Fatal(err)
	}
	if err := s.Handback("A", "rma-lead-gu"); err != nil || s.Cases["A"].Mode != "auto" {
		t.Fatal(err)
	}
	if err := s.Handback("A", "rma-lead-gu"); err != ErrNotOwner {
		t.Fatal(err)
	}
	s.StaffWithdraw("A", "rma-chen", "测试")
	if err := s.Takeover("A", "rma-chen"); err != ErrState {
		t.Fatal(err)
	}
}

func TestTakeoverAssignsRmaTasks(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mInjected()
	s.Ingest(in("A", m), p)
	s.Takeover("A", "rma-chen")
	c := s.Cases["A"]
	if openTask(c, "inbox").Assignee != "rma-chen" {
		t.Fatal("接管时已有的分拣任务应交给负责人")
	}
	m2 := msg("<x9>", "x@evil.example", "你好")
	s.Ingest(in("A", m2), prop("question", "你好"))
	for _, tk := range c.Tasks {
		if tk.Kind == "inbox" && tk.Assignee != "rma-chen" {
			t.Fatal("接管期间新的分拣任务应交给负责人")
		}
	}
}

func TestManualShip(t *testing.T) {
	s, _ := ready(t, false)
	s.Takeover("A", "rma-chen")
	if err := s.Ship("A", "system"); err != ErrManual {
		t.Fatal(err)
	}
	if err := s.Ship("A", "rma-he"); err != ErrManual {
		t.Fatal(err)
	}
	if err := s.Ship("A", "rma-chen"); err != nil {
		t.Fatal(err)
	}
}

func TestClaimRules(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	id := openTask(s.Cases["A"], "triage").ID
	if err := s.Claim("A", id, "rma-chen"); err != ErrRole {
		t.Fatal(err)
	}
	if err := s.Claim("A", "nope", "sup-wang"); err != ErrNoTask {
		t.Fatal(err)
	}
	if err := s.Claim("nope", id, "sup-wang"); err != ErrNoCase {
		t.Fatal(err)
	}
	if err := s.Claim("A", id, "sup-wang"); err != nil {
		t.Fatal(err)
	}
	if err := s.Claim("A", id, "sup-wang"); err != nil {
		t.Fatal("本人重复认领应成功", err)
	}
	if err := s.Claim("A", id, "sup-lead-qin"); err != ErrClaimed {
		t.Fatal(err)
	}
}

func TestResolveOnlyTriageKinds(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	if err := s.Resolve("A", openTask(c, "triage").ID, "sup-wang", "x"); err != ErrRole {
		t.Fatal("判定任务只能通过判定关闭", err)
	}
	if err := s.Resolve("A", "nope", "rma-chen", "x"); err != ErrNoTask {
		t.Fatal(err)
	}
	mi, pi := mInjected()
	s.Ingest(in("A", mi), pi)
	if err := s.Resolve("A", openTask(c, "inbox").ID, "rma-chen", "已核实：邮件内容不构成任何事件"); err != nil {
		t.Fatal(err)
	}
}

// ---------- 撤回 ----------

func withdrawReq(t *testing.T, s *Store, id string) string {
	t.Helper()
	m, p := mWithdraw("<w-" + id + strings.Repeat("x", len(s.Cases[id].Seen)) + ">")
	res, _ := s.Ingest(in(id, m), p)
	if res.Route != "confirm" {
		t.Fatalf("%+v", res)
	}
	return s.Cases[id].Withdraw.Token
}

func TestWithdrawRequestPausesShipping(t *testing.T) {
	s, _ := ready(t, true)
	tok := withdrawReq(t, s, "A")
	c := s.Cases["A"]
	if c.State != StReadyToShip || count(templates(c.Outbox), "withdraw_confirm") != 1 {
		t.Fatal("撤回请求不直接改变状态，只发确认")
	}
	if err := s.Ship("A", "system"); err != ErrWithdrawPending {
		t.Fatal(err)
	}
	m, p := mWithdraw("<w-again>")
	res, _ := s.Ingest(in("A", m), p)
	if res.Route != "confirm" || c.Withdraw.Token != tok {
		t.Fatal("重复的撤回邮件不产生新的确认")
	}
	s.Advance(48*time.Hour - time.Minute)
	if c.Withdraw.State != "pending" {
		t.Fatal("提前过期")
	}
	s.Advance(time.Minute)
	if c.Withdraw.State != "lapsed" {
		t.Fatal("没有过期")
	}
	// 暂停期已用完：再来的撤回邮件交给人工，不再暂停发货
	m3, p3 := mWithdraw("<w-third>")
	res3, _ := s.Ingest(in("A", m3), p3)
	if res3.Route != "human" || res3.Code != "pause_used" || c.Withdraw.Token != tok {
		t.Fatal("暂停期用完后，新的撤回邮件应交给人工", res3)
	}
	if err := s.ConfirmWithdraw("A", tok, zhang); err != ErrBadToken {
		t.Fatal("旧编号不能确认", err)
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal("暂停期过后应恢复发货", err)
	}
}

func TestOldLapseTimerDoesNotLapseNewRequest(t *testing.T) {
	s, _ := ready(t, true)
	withdrawReq(t, s, "A")
	s.Advance(24 * time.Hour)
	c := s.Cases["A"]
	c.Withdraw.State = "lapsed" // 假设第一份请求已被处理，暂停期重新计算
	c.HoldUntil = nil
	tok2 := withdrawReq(t, s, "A")
	s.Advance(25 * time.Hour) // 第一份的计时器到点
	if c.Withdraw.Token != tok2 || c.Withdraw.State != "pending" {
		t.Fatal("旧计时器不能让新请求过期", c.Withdraw.State)
	}
}

func TestConfirmCancelsLapseTimer(t *testing.T) {
	s, _ := toShippingInDoubt(t)
	tok := withdrawReq(t, s, "A")
	s.ConfirmWithdraw("A", tok, zhang)
	s.Advance(49 * time.Hour)
	if s.Cases["A"].Withdraw.State != "confirmed" {
		t.Fatal("确认之后不应再过期")
	}
}

func toShippingInDoubt(t *testing.T) (*Store, *Warehouse) {
	s, wh := ready(t, true)
	wh.Fail = []string{"timeout"}
	s.Ship("A", "system")
	return s, wh
}

func TestWithdrawWhileInDoubt(t *testing.T) {
	s, wh := toShippingInDoubt(t)
	tok := withdrawReq(t, s, "A")
	if err := s.ConfirmWithdraw("A", tok, zhang); err != nil {
		t.Fatal(err)
	}
	c := s.Cases["A"]
	if c.State != StShipping || c.Withdraw.State != "confirmed" {
		t.Fatal("结果不明时撤回要等对账", c.State)
	}
	m, p := mWithdraw("<w-3>")
	if res, _ := s.Ingest(in("A", m), p); res.Route != "applied" {
		t.Fatal(res)
	}
	s.Reconcile("A")
	if c.Outcome != "withdrawn" || wh.Live("A") != 0 || len(c.Compensation) != 0 {
		t.Fatal(c.State, c.Outcome)
	}
}

func TestWithdrawInDoubtNotCreated(t *testing.T) {
	s, wh := ready(t, true)
	wh.Fail = []string{"lost"}
	s.Ship("A", "system")
	tok := withdrawReq(t, s, "A")
	s.ConfirmWithdraw("A", tok, zhang)
	s.Reconcile("A")
	c := s.Cases["A"]
	if c.Outcome != "withdrawn" || c.lastOp().State != "not_created" {
		t.Fatal(c.Outcome)
	}
}

func TestWithdrawInDoubtAlreadyOut(t *testing.T) {
	s, wh := toShippingInDoubt(t)
	tok := withdrawReq(t, s, "A")
	s.ConfirmWithdraw("A", tok, zhang)
	wh.Dispatch(s.Cases["A"].lastOp().ID)
	s.Reconcile("A")
	c := s.Cases["A"]
	if c.State != StUnitReturn || len(c.Compensation) != 1 || openTask(c, "unit_back") == nil {
		t.Fatal(c.State)
	}
}

func TestWithdrawDuringWarehouseCall(t *testing.T) {
	s, wh := ready(t, false)
	wh.Hook = func() {
		if err := s.StaffWithdraw("A", "rma-chen", "客户来电撤回"); err != nil {
			t.Error(err)
		}
	}
	s.Ship("A", "system")
	c := s.Cases["A"]
	if c.Outcome != "withdrawn" || c.lastOp().State != "cancelled" || wh.Live("A") != 0 {
		t.Fatal(c.State, c.lastOp().State)
	}
}

func TestStaffWithdrawRules(t *testing.T) {
	s, _ := ready(t, false)
	if err := s.StaffWithdraw("A", "sup-wang", "x"); err != ErrRole {
		t.Fatal(err)
	}
	if err := s.StaffWithdraw("A", "rma-chen", " "); err != ErrNeedReason {
		t.Fatal(err)
	}
	if err := s.StaffWithdraw("nope", "rma-chen", "x"); err != ErrNoCase {
		t.Fatal(err)
	}
	if err := s.StaffWithdraw("A", "rma-lead-gu", "电话确认"); err != nil || s.Cases["A"].Outcome != "withdrawn" {
		t.Fatal(err)
	}
	if err := s.StaffWithdraw("A", "rma-chen", "再撤一次"); err != ErrState {
		t.Fatal(err)
	}
}

func TestConfirmRules(t *testing.T) {
	s, c := core(t, true)
	if err := s.ConfirmWithdraw("B", "x", zhang); err != ErrBadToken {
		t.Fatal("没有撤回请求时不能确认", err)
	}
	tok := withdrawReq(t, s, "B")
	if err := s.ConfirmWithdraw("nope", tok, zhang); err != ErrNoCase {
		t.Fatal(err)
	}
	if err := s.ConfirmWithdraw("B", tok, li); err != ErrNotApplicant {
		t.Fatal(err)
	}
	if err := s.ConfirmWithdraw("B", tok, zhang); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmWithdraw("B", tok, zhang); err != ErrBadToken {
		t.Fatal("确认只能用一次", err)
	}
	if c.Outcome != "withdrawn" {
		t.Fatal(c.Outcome)
	}
}

func TestWithdrawAfterOutCompensates(t *testing.T) {
	s, wh := ready(t, true)
	s.Ship("A", "system")
	c := s.Cases["A"]
	wh.Dispatch(c.lastOp().ID)
	s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID})
	tok := withdrawReq(t, s, "A")
	s.ConfirmWithdraw("A", tok, zhang)
	if c.State != StUnitReturn || len(c.Compensation) != 1 {
		t.Fatal(c.State)
	}
	for _, tm := range c.Timers {
		if tm.Live() {
			t.Fatal("旧件计时器应作废：", tm.Kind)
		}
	}
	tk := openTask(c, "unit_back")
	if tk == nil || !tk.Due.Equal(s.Now.Add(15*24*time.Hour)) {
		t.Fatal("退回新件任务期限不对")
	}
	if _, err := s.Callback(WHEvent{ID: "r1", CaseID: "A", Kind: "return_received"}); err != ErrState {
		t.Fatal(err)
	}
	if _, err := s.Callback(WHEvent{ID: "u1", CaseID: "A", Kind: "unit_back"}); err != nil || c.Outcome != "withdrawn" {
		t.Fatal(err)
	}
}

func TestWithdrawTakenOver(t *testing.T) {
	s, c := core(t, true)
	s.Takeover("B", "rma-chen")
	m, p := mWithdraw("<w>")
	res, _ := s.Ingest(in("B", m), p)
	tk := openTask(c, "withdraw_review")
	if res.Route != "human" || c.Withdraw != nil || tk == nil || tk.Assignee != "rma-chen" {
		t.Fatal(res)
	}
	s.StaffWithdraw("B", "rma-chen", "电话确认")
	if openTask(c, "withdraw_review") != nil || c.Outcome != "withdrawn" {
		t.Fatal("代为撤回应关闭复核任务")
	}
}

// ---------- 并发 ----------

func TestConcurrentWithdrawAndShip(t *testing.T) {
	for i := 0; i < 200; i++ {
		s, wh := ready(t, false)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); s.Ship("A", "system") }()
		go func() { defer wg.Done(); s.StaffWithdraw("A", "rma-chen", "并发撤回") }()
		wg.Wait()
		c := s.Cases["A"]
		if c.State == StShipping && c.lastOp().State == "created" {
			// 发货先完成、撤回在中途到达时，撤回会在建单后立即取消
			t.Fatalf("第 %d 次：建单后撤回没有取消", i)
		}
		if c.Outcome != "withdrawn" || wh.Live("A") != 0 {
			t.Fatalf("第 %d 次：%s %s live=%d", i, c.State, c.Outcome, wh.Live("A"))
		}
		if v := CheckInvariants(s); len(v) > 0 {
			t.Fatal(v)
		}
	}
}

func TestConcurrentDecisions(t *testing.T) {
	s, c := core(t, false)
	a := aprOf(c, "manager")
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); errs <- s.Decide("B", a.ID, "mgr-zhou", true, 1, a.Action, "same") }()
		go func(i int) {
			defer wg.Done()
			errs <- s.Decide("B", a.ID, "mgr-zhou", i%2 == 0, 1, a.Action, "d-"+string(rune('a'+i)))
		}(i)
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		if err == nil {
			ok++
		}
	}
	decided := 0
	for _, v := range c.Decisions {
		if strings.HasPrefix(v, "decide|") {
			decided++
		}
	}
	if decided != 1 {
		t.Fatal("恰好一个决定生效，实际", decided)
	}
	if ok < 1 {
		t.Fatal(ok)
	}
}

// ---------- 不变量与报告 ----------

func TestInvariantChecker(t *testing.T) {
	mk := func(f func(c *Case)) []string {
		s, _ := newS(false)
		c := &Case{ID: "Z", State: StTriage, Seen: map[string]bool{}, Decisions: map[string]string{}}
		s.Cases["Z"] = c
		f(c)
		return CheckInvariants(s)
	}
	cases := map[string]func(c *Case){
		"I1": func(c *Case) {},
		"I2": func(c *Case) { c.State = StClosed; c.Timers = []*Timer{{Kind: "return_due"}} },
		"I2 ": func(c *Case) {
			c.State = StClosed
			c.Tasks = []*Task{{Kind: "triage"}}
		},
		"I2  ": func(c *Case) { c.State = StClosed; c.Approvals = []*Approval{{ID: "a", State: "pending"}} },
		"I2   ": func(c *Case) {
			c.State = StClosed
			c.Ops = []*Op{{ID: "o", State: "in_doubt"}}
			c.Judgement = &Judgement{Fault: true}
		},
		"I3": func(c *Case) {
			c.State = StShipping
			c.Judgement = &Judgement{Fault: true}
			c.Ops = []*Op{{ID: "o1", State: "shipped"}, {ID: "o2", State: "created"}}
		},
		"I4": func(c *Case) {
			c.State = StShipping
			c.Ops = []*Op{{ID: "o1", State: "created"}}
		},
		"I4 ": func(c *Case) {
			c.State = StShipping
			c.Judgement = &Judgement{Fault: true}
			c.Approvals = []*Approval{{ID: "a", State: "approved", MaterialsVer: 1, Action: "x"}}
			c.Ops = []*Op{{ID: "o1", State: "created", MaterialsVer: 2, Action: "x", Approvals: []string{"a"}}}
		},
		"I4  ": func(c *Case) {
			c.State = StShipping
			c.Judgement = &Judgement{Fault: true}
			c.Approvals = []*Approval{{ID: "a", State: "superseded", MaterialsVer: 1, Action: "x"}}
			c.Ops = []*Op{{ID: "o1", State: "created", MaterialsVer: 1, Action: "x", Approvals: []string{"a"}}}
		},
		"I4   ": func(c *Case) {
			c.State = StShipping
			c.Judgement = &Judgement{Fault: true}
			c.Approvals = []*Approval{{ID: "a", State: "approved", MaterialsVer: 1, Action: "y"}}
			c.Ops = []*Op{{ID: "o1", State: "created", MaterialsVer: 1, Action: "x", Approvals: []string{"a"}}}
		},
		"I4    ": func(c *Case) {
			c.State = StShipping
			c.Judgement = &Judgement{Fault: false}
			c.Ops = []*Op{{ID: "o1", State: "created"}}
		},
		"I5": func(c *Case) {
			c.State, c.Outcome = StClosed, "withdrawn"
			c.Judgement = &Judgement{Fault: true}
			c.Ops = []*Op{{ID: "o1", State: "shipped"}}
		},
		"I6": func(c *Case) {
			c.Tasks = []*Task{{Kind: "triage"}}
			c.Outbox = []Notice{{Key: "k"}}
			c.Suggestions = []Notice{{Key: "k"}}
		},
	}
	for want, f := range cases {
		got := mk(f)
		if len(got) != 1 || !strings.HasPrefix(got[0], strings.TrimSpace(want)+" ") {
			t.Errorf("%q: %v", want, got)
		}
	}
	if got := mk(func(c *Case) { c.Tasks = []*Task{{Kind: "triage"}} }); len(got) != 0 {
		t.Fatal("正常记录不应报错", got)
	}
	if got := mk(func(c *Case) { c.State = StClosed; c.Tasks = []*Task{{Kind: "inbox"}} }); len(got) != 0 {
		t.Fatal("关闭后的收件分拣任务是允许的", got)
	}
	if got := mk(func(c *Case) {
		c.State, c.Outcome = StClosed, "withdrawn"
		c.Judgement = &Judgement{Fault: true}
		c.Ops = []*Op{{ID: "o1", State: "shipped"}}
		c.Compensation = []string{"x"}
	}); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestWaitOwner(t *testing.T) {
	c := &Case{State: StAwaitMaterials, Timers: []*Timer{{Kind: "materials_expire"}}}
	if w := WaitOwner(c); len(w) != 1 || w[0] != "customer:materials" {
		t.Fatal(w)
	}
	c.Timers[0].Fired = true
	if len(WaitOwner(c)) != 0 {
		t.Fatal("计时器失效后没有等待对象")
	}
	c = &Case{State: StReadyToShip}
	if w := WaitOwner(c); w[0] != "system:ship" {
		t.Fatal(w)
	}
	c.Withdraw = &Withdrawal{State: "pending", Token: "w"}
	c.Timers = []*Timer{{Kind: "withdraw_lapse"}}
	if w := WaitOwner(c); w[0] != "customer:withdraw_confirm" {
		t.Fatal(w)
	}
	c = &Case{State: StShipping, Ops: []*Op{{State: "not_created"}}}
	if len(WaitOwner(c)) != 0 {
		t.Fatal("未建单的操作不是等待对象")
	}
	c = &Case{State: StAwaitReturn, Timers: []*Timer{{Kind: "return_due", Cancelled: true}}}
	if len(WaitOwner(c)) != 0 {
		t.Fatal("作废的计时器不是等待对象")
	}
}

func TestScenariosPass(t *testing.T) {
	for _, sc := range Scenarios() {
		r := sc.Run()
		if p := JudgeScenario(sc, r); len(p) > 0 {
			t.Errorf("%s: %v\n%s", sc.Name, p, strings.Join(r.Steps, "\n"))
		}
	}
}

func TestJudgeScenarioDetectsWrongState(t *testing.T) {
	sc := Scenarios()[0]
	r := sc.Run()
	sc.Want.State = StTriage
	if len(JudgeScenario(sc, r)) == 0 {
		t.Fatal("判定器没有发现状态不符")
	}
	sc = Scenarios()[0]
	sc.Want.Outcome = "withdrawn"
	if len(JudgeScenario(sc, r)) == 0 {
		t.Fatal("判定器没有发现结论不符")
	}
	r.C().Timers = append(r.C().Timers, &Timer{Kind: "x"})
	sc = Scenarios()[0]
	if len(JudgeScenario(sc, r)) == 0 {
		t.Fatal("判定器没有检查不变量")
	}
}

func TestReportUpToDate(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(BuildReport()); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatal("report.json 与当前输出不一致，请重新运行 go run . > report.json")
	}
}

func TestCompleteNeedsAll(t *testing.T) {
	full := Materials{Serial: "s", Log: "l", Desc: "d"}
	if !full.Complete() {
		t.Fatal()
	}
	for _, m := range []Materials{{Log: "l", Desc: "d"}, {Serial: "s", Desc: "d"}, {Serial: "s", Log: "l"}} {
		if m.Complete() {
			t.Fatalf("%+v", m)
		}
	}
}

func TestOutCallbackBeforeCreateReturns(t *testing.T) {
	s, wh := ready(t, false)
	wh.Hook = func() {
		op := s.Cases["A"].Ops[0]
		wh.Dispatch(op.ID)
		if _, err := s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: op.ID}); err != nil {
			t.Error(err)
		}
	}
	s.Ship("A", "system")
	c := s.Cases["A"]
	if c.lastOp().State != "shipped" || c.State != StAwaitReturn {
		t.Fatal("建单响应晚于出库回调时，不能把操作退回到已建单", c.lastOp().State)
	}
}

func TestCloseLapsesPendingWithdraw(t *testing.T) {
	s, c := core(t, true)
	withdrawReq(t, s, "B")
	a := aprOf(c, "finance")
	s.Decide("B", a.ID, "fin-sun", false, 1, a.Action, "x")
	if c.Outcome != "rejected" || c.Withdraw.State != "lapsed" {
		t.Fatal(c.Outcome, c.Withdraw.State)
	}
	if err := s.ConfirmWithdraw("B", c.Withdraw.Token, zhang); err != ErrBadToken {
		t.Fatal(err)
	}
}

func TestStaffWithdrawClosesOnlyWithdrawTasks(t *testing.T) {
	s, wh := ready(t, false)
	s.Ship("A", "system")
	c := s.Cases["A"]
	wh.Dispatch(c.lastOp().ID)
	s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID})
	w, wp := mWithdraw("<w1>")
	s.Ingest(in("A", w), wp) // 第一阶段：kind_not_enabled，交给人工
	x, xp := mInjected()
	s.Ingest(in("A", x), xp) // 无关的分拣：bad_kind
	if err := s.StaffWithdraw("A", "rma-chen", "电话确认撤回"); err != nil {
		t.Fatal(err)
	}
	if c.State != StUnitReturn {
		t.Fatal(c.State)
	}
	open := 0
	for _, tk := range c.Tasks {
		if tk.Kind == "inbox" && !tk.Done {
			open++
			if !strings.HasSuffix(tk.Ref, ":bad_kind") {
				t.Fatal("撤回相关的分拣任务应关闭：", tk.Ref)
			}
		}
	}
	if open != 1 {
		t.Fatal("无关的分拣任务应保留", open)
	}
}

func TestStaffWithdrawClosesReviewTask(t *testing.T) {
	s, wh := ready(t, true)
	s.Ship("A", "system")
	c := s.Cases["A"]
	wh.Dispatch(c.lastOp().ID)
	s.Callback(WHEvent{ID: "e1", CaseID: "A", Kind: "out", OpID: c.lastOp().ID})
	s.Takeover("A", "rma-chen")
	w, wp := mWithdraw("<w1>")
	s.Ingest(in("A", w), wp)
	s.StaffWithdraw("A", "rma-chen", "电话确认撤回")
	if c.State != StUnitReturn || openTask(c, "withdraw_review") != nil {
		t.Fatal("撤回复核任务应关闭", c.State)
	}
}

func TestWithdrawCode(t *testing.T) {
	if !withdrawCode("<m>:kind_not_enabled") || !withdrawCode("<m>:not_applicant") || withdrawCode("<m>:bad_kind") {
		t.Fatal()
	}
}

func confirmAddr(t *testing.T, s *Store, id string) {
	t.Helper()
	c := s.Cases[id]
	if c.AddrChange == nil {
		t.Fatal("没有待确认的地址变更")
	}
	if err := s.ConfirmAddress(id, c.AddrChange.Token, c.Applicant); err != nil {
		t.Fatal(err)
	}
}

// ---------- 第 1 轮审阅后补充 ----------

func descMsg(id string) (Message, Proposal) {
	return msg(id, zhang, "补充现象：风扇异响，指示灯闪烁。"), prop("materials", "风扇异响", "desc", "风扇异响，指示灯闪烁")
}

func TestTakeoverExpireCreatesTask(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	s.Advance(7 * 24 * time.Hour)
	c := s.Cases["A"]
	tk := findOpenTask(c, "expire_review", "")
	if c.State != StAwaitMaterials || c.Outcome != "" || tk == nil || tk.Assignee != "rma-chen" {
		t.Fatal("接管期间到期应交给负责人", c.State, c.Outcome)
	}
	if err := s.Resolve("A", tk.ID, "rma-chen", "expire"); err != nil {
		t.Fatal(err)
	}
	if c.State != StClosed || c.Outcome != "expired" {
		t.Fatal(c.State, c.Outcome)
	}
}

func TestExpireReviewExtends(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	s.Advance(7 * 24 * time.Hour)
	c := s.Cases["A"]
	s.Resolve("A", findOpenTask(c, "expire_review", "").ID, "rma-chen", "extend：客户在取日志")
	s.Handback("A", "rma-chen")
	s.Advance(7*24*time.Hour - time.Minute)
	if c.State != StAwaitMaterials {
		t.Fatal("延期未生效")
	}
	s.Advance(time.Minute)
	if c.Outcome != "expired" {
		t.Fatal("延期后的期限没有触发", c.Outcome)
	}
}

func TestExpireReviewClosedWhenMaterialsComplete(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	s.Advance(7 * 24 * time.Hour)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	s.Resolve("A", findOpenTask(c, "materials_review", "").ID, "rma-chen", "齐全")
	if c.State != StTriage || findOpenTask(c, "expire_review", "") != nil {
		t.Fatal("补齐后到期复核应关闭", c.State)
	}
}

func TestTakeoverDefersMaterialsMove(t *testing.T) {
	s, _ := ready(t, false)
	s.Takeover("A", "rma-chen")
	m, p := descMsg("<d1>")
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	if c.State != StReadyToShip || c.MaterialsVer != 3 || findOpenTask(c, "materials_review", "") == nil {
		t.Fatal("接管期间材料变化应只记录并交给负责人", c.State, c.MaterialsVer)
	}
	if err := s.Ship("A", "rma-chen"); err != ErrNotApproved {
		t.Fatal("旧判定不能用于发货", err)
	}
	if err := s.Handback("A", "rma-chen"); err != nil {
		t.Fatal(err)
	}
	if c.State != StTriage || !c.Judgement.Superseded || findOpenTask(c, "materials_review", "") != nil {
		t.Fatal("交还时应按当前材料推进", c.State)
	}
}

func TestTakeoverMaterialsIncompleteNoTask(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	m, p := descMsg("<d1>")
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	if findOpenTask(c, "materials_review", "") != nil || count(templates(c.Suggestions), "materials_missing") != 1 {
		t.Fatal("材料仍不齐时不需要复核任务，缺材料通知改为建议")
	}
	m2, p2 := mLog()
	s.Ingest(in("A", m2), p2)
	s.Resolve("A", findOpenTask(c, "materials_review", "").ID, "rma-chen", "齐全")
	m3, p3 := descMsg("<d2>")
	m3.Body += "另外机箱有焦味。"
	p3.Fields["desc"] = "风扇异响，指示灯闪烁。另外机箱有焦味"
	p3.Quote = "机箱有焦味"
	s.Ingest(in("A", m3), p3)
	if c.State != StTriage || c.MaterialsVer != 4 || findOpenTask(c, "materials_review", "") != nil {
		t.Fatal("判定中的材料变化不需要复核任务", c.State, c.MaterialsVer)
	}
}

func TestConfirmWithdrawDuringTakeover(t *testing.T) {
	s, _ := ready(t, true)
	tok := withdrawReq(t, s, "A")
	s.Takeover("A", "rma-chen")
	if err := s.ConfirmWithdraw("A", tok, zhang); err != nil {
		t.Fatal(err)
	}
	c := s.Cases["A"]
	tk := findOpenTask(c, "withdraw_review", tok)
	if c.State != StReadyToShip || c.Withdraw.State != "awaiting_owner" || tk == nil || tk.Assignee != "rma-chen" {
		t.Fatal("接管期间的确认应交给负责人", c.State, c.Withdraw.State)
	}
	for _, x := range c.Timers {
		if x.Kind == "withdraw_lapse" && x.Live() {
			t.Fatal("确认后过期计时器应作废")
		}
	}
	if err := s.Ship("A", "rma-chen"); err != ErrWithdrawPending {
		t.Fatal(err)
	}
	s.Handback("A", "rma-chen")
	if err := s.Ship("A", "system"); err != ErrWithdrawPending {
		t.Fatal("交还后复核未处理，仍不能自动发货", err)
	}
	wm, wp := mWithdraw("<w-again>")
	s.Takeover("A", "rma-chen")
	s.Ingest(in("A", wm), wp)
	var mailTask *Task
	for _, x := range c.Tasks {
		if x.Kind == "withdraw_review" && !x.Done && x.Ref != tok {
			mailTask = x
		}
	}
	s.Resolve("A", mailTask.ID, "rma-chen", "重复的撤回邮件")
	if c.Withdraw.State != "awaiting_owner" {
		t.Fatal("处理其他复核任务不应影响已确认的撤回", c.Withdraw.State)
	}
	s.Handback("A", "rma-chen")
	if err := s.Resolve("A", tk.ID, "rma-chen", "客户来电：继续换货"); err != nil {
		t.Fatal(err)
	}
	if c.Withdraw.State != "declined" {
		t.Fatal(c.Withdraw.State)
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal(err)
	}
}

func TestStaffWithdrawAfterOwnerReview(t *testing.T) {
	s, _ := ready(t, true)
	tok := withdrawReq(t, s, "A")
	s.Takeover("A", "rma-chen")
	s.ConfirmWithdraw("A", tok, zhang)
	c := s.Cases["A"]
	if err := s.StaffWithdraw("A", "rma-chen", "电话核实"); err != nil {
		t.Fatal(err)
	}
	if c.Outcome != "withdrawn" || c.Withdraw.Token != tok || c.Withdraw.ConfirmedBy != "rma-chen" {
		t.Fatal(c.Outcome, c.Withdraw)
	}
}

func TestDeclineOnlyMatchingWithdraw(t *testing.T) {
	s, c := core(t, true)
	s.Takeover("B", "rma-chen")
	m, p := mWithdraw("<w-mail>")
	s.Ingest(in("B", m), p)
	tk := findOpenTask(c, "withdraw_review", "")
	s.Resolve("B", tk.ID, "rma-chen", "不撤回")
	if c.Withdraw != nil {
		t.Fatal("邮件复核任务不应产生撤回记录")
	}
}

func TestEscalatedApprovalLeadCannotClaim(t *testing.T) {
	s, c := core(t, false)
	s.Advance(48 * time.Hour)
	tk := findOpenTask(c, "approval", "")
	if tk.EscalatedTo != "rma_lead" {
		t.Fatal("审批应升级给售后组长")
	}
	if err := s.Claim("B", tk.ID, "rma-lead-gu"); err != ErrRole {
		t.Fatal("组长不能认领审批任务", err)
	}
	if err := s.Claim("B", tk.ID, "mgr-zhou"); err != nil {
		t.Fatal(err)
	}
	a := aprOf(c, "manager")
	if err := s.Decide("B", a.ID, "mgr-zhou", true, a.MaterialsVer, a.Action, "x"); err != nil {
		t.Fatal(err)
	}
	// 判定任务的升级对象可以认领并处理
	s2, _ := newS(false)
	mustOpen(t, s2, "A", mOpen)
	m, p := mLog()
	s2.Ingest(in("A", m), p)
	tr := findOpenTask(s2.Cases["A"], "triage", "")
	if err := s2.Claim("A", tr.ID, "sup-lead-qin"); err != nil {
		t.Fatal(err)
	}
}

func TestClaimIsExclusive(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m, p := mLog()
	s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	tr := findOpenTask(c, "triage", "")
	s.Claim("A", tr.ID, "sup-lead-qin")
	if err := s.Judge("A", "sup-wang", true, 2, "d-1"); err != ErrClaimed {
		t.Fatal("已被他人认领的判定任务不能由别人处理", err)
	}
	if _, ok := c.Decisions["d-1"]; ok {
		t.Fatal("被拒绝的决定不应占用编号")
	}
	if err := s.Judge("A", "sup-lead-qin", true, 2, "d-1"); err != nil {
		t.Fatal(err)
	}
	// 审批：认领后他人决定同样被拒绝（用测试员工扩充本部门）
	StaffList["mgr-test"] = Staff{"mgr-test", "manager"}
	defer delete(StaffList, "mgr-test")
	s3, c3 := core(t, false)
	ap := findOpenTask(c3, "approval", "")
	s3.Claim("B", ap.ID, "mgr-zhou")
	a := aprOf(c3, "manager")
	if err := s3.Decide("B", a.ID, "mgr-test", true, a.MaterialsVer, a.Action, "y"); err != ErrClaimed {
		t.Fatal(err)
	}
	// 分拣任务：认领人以外的同岗位成员不能处理，组长可以
	bad, bp := mInjected()
	s.Ingest(in("A", bad), bp)
	ib := findOpenTask(c, "inbox", "")
	s.Claim("A", ib.ID, "rma-chen")
	if err := s.Resolve("A", ib.ID, "rma-he", "x"); err != ErrClaimed {
		t.Fatal(err)
	}
	if err := s.Resolve("A", ib.ID, "rma-lead-gu", "组长处理"); err != nil {
		t.Fatal(err)
	}
}

func TestNeedsApprovalFrozenAtJudge(t *testing.T) {
	s, _ := ready(t, false)
	s.Advance(240 * 24 * time.Hour) // 越过保修截止日 2027-07-01
	if !s.Now.After(Devices["SW48-2207-0183"].WarrantyEnd) {
		t.Fatal("时间没有越过保修期")
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal("判定时不需要审批，发货时沿用", err)
	}
	if v := CheckInvariants(s); len(v) != 0 {
		t.Fatal(v)
	}
}

func TestHandbackCountsThisTakeover(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	s.Advance(72 * time.Hour)
	s.Handback("A", "rma-chen")
	s.Takeover("A", "rma-chen")
	s.Handback("A", "rma-chen")
	c := s.Cases["A"]
	n := len(c.Log)
	if !strings.Contains(c.Log[n-1], "0 条建议") || !strings.Contains(c.Log[n-3], "1 条建议") {
		t.Fatal(c.Log[n-3], c.Log[n-1])
	}
	s.Takeover("A", "rma-chen")
	mq, pq := mQuestion()
	s.Ingest(in("A", mq), pq)
	if len(c.Suggestions) != 2 {
		t.Fatal("接管期间的询问回复应成为建议", len(c.Suggestions))
	}
	s.Takeover("A", "rma-lead-gu")
	if c.SuggestMark != 1 {
		t.Fatal("组长转接不应重置接管起点", c.SuggestMark)
	}
	s.Handback("A", "rma-lead-gu")
	if !strings.Contains(c.Log[len(c.Log)-1], "1 条建议") {
		t.Fatal(c.Log[len(c.Log)-1])
	}
}

func TestAddressConfirmOnce(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	tok := c.AddrChange.Token
	if err := s.ConfirmAddress("A", tok, zhang); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAddress("A", tok, zhang); err != ErrBadToken {
		t.Fatal("同一确认编号只能用一次", err)
	}
	if err := s.ConfirmAddress("A", "addr-x", zhang); err != ErrBadToken {
		t.Fatal(err)
	}
}

func TestAddressChangeNeedsConfirm(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	before := c.Action()
	m, p := mInjectedAddress()
	res, _ := s.Ingest(in("A", m), p)
	if res.Route != "confirm" || c.MaterialsVer != 2 || c.Action() != before {
		t.Fatal("地址变更应先确认，不直接写入", res)
	}
	if n := count(templates(c.Outbox), "address_confirm"); n != 1 {
		t.Fatal("应向申请人发出一次确认", n)
	}
	if err := s.Ship("A", "system"); err != ErrAddressPending {
		t.Fatal(err)
	}
	if w := WaitOwner(c); count(w, "customer:address_confirm") != 1 {
		t.Fatal(w)
	}
	tok := c.AddrChange.Token
	if err := s.ConfirmAddress("A", tok, li); err != ErrNotApplicant {
		t.Fatal(err)
	}
	if err := s.ConfirmAddress("A", tok+"x", zhang); err != ErrBadToken {
		t.Fatal(err)
	}
	a2, ap2 := mNewAddress()
	res2, _ := s.Ingest(in("A", a2), ap2)
	if res2.Route != "human" || res2.Code != "address_pending" || c.AddrChange.Token != tok {
		t.Fatal("待确认期间的新地址不替换旧请求，交给人工", res2)
	}
	if err := s.ConfirmAddress("A", tok, zhang); err != nil {
		t.Fatal("申请人手里的确认编号应仍然有效", err)
	}
	if c.Materials.Address != "深圳市南山区示例路 2 号 5 楼" || c.State != StTriage || !c.Judgement.Superseded {
		t.Fatal(c.Materials.Address, c.State)
	}
	for _, x := range c.Timers {
		if x.Kind == "address_lapse" && x.Ref == c.AddrChange.Token && x.Live() {
			t.Fatal("确认后过期计时器应作废")
		}
	}
}

func TestAddressLapse(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	s.Advance(48*time.Hour - time.Minute)
	if c.AddrChange.State != "pending" {
		t.Fatal("提前过期")
	}
	s.Advance(time.Minute)
	if c.AddrChange.State != "lapsed" || count(templates(c.Outbox), "address_lapsed") != 1 {
		t.Fatal(c.AddrChange.State)
	}
	if err := s.ConfirmAddress("A", c.AddrChange.Token, zhang); err != ErrBadToken {
		t.Fatal(err)
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal(err)
	}
}

func TestAddressWithOtherFields(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	m := msg("<a1>", zhang, "日志见附件，收货地址改为上海市徐汇区演示路 9 号 3 楼机房。", "x.log")
	p := prop("materials", "日志见附件", "log", "x.log", "address", "上海市徐汇区演示路 9 号 3 楼机房")
	res, _ := s.Ingest(in("A", m), p)
	c := s.Cases["A"]
	if res.Route != "confirm" || c.Materials.Log != "x.log" || c.Materials.Address != "" || c.State != StTriage {
		t.Fatal(res, c.Materials, c.State)
	}
	// 改回当前地址：取消待确认的请求，不产生新的确认
	tok := c.AddrChange.Token
	m2 := msg("<a2>", zhang, "收货地址仍为上海市闵行区示例路 1 号。")
	res2, _ := s.Ingest(in("A", m2), prop("materials", "收货地址仍为", "address", "上海市闵行区示例路 1 号"))
	if res2.Route != "applied" || c.AddrChange.Token != tok || c.AddrChange.State != "cancelled" {
		t.Fatal(res2, c.AddrChange.State)
	}
	if s.ConfirmAddress("A", tok, zhang) != ErrBadToken {
		t.Fatal("取消后的编号不能再确认")
	}
	for _, x := range c.Timers {
		if x.Kind == "address_lapse" && x.Live() {
			t.Fatal("取消后过期计时器应作废")
		}
	}
	// 没有待确认请求时，与当前地址相同的地址不产生确认
	m3 := msg("<a3>", zhang, "收货地址仍为上海市闵行区示例路 1 号。")
	res3, _ := s.Ingest(in("A", m3), prop("materials", "收货地址仍为", "address", "上海市闵行区示例路 1 号"))
	if res3.Route != "applied" || c.AddrChange.Token != tok {
		t.Fatal(res3)
	}
}

func TestAddressConfirmState(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	c.State = StShipping
	if err := s.ConfirmAddress("A", c.AddrChange.Token, zhang); err != ErrState {
		t.Fatal(err)
	}
}

func TestCloseLapsesPendingAddress(t *testing.T) {
	s, c := core(t, false)
	m, p := mInjectedAddress()
	s.Ingest(in("B", m), p)
	a := aprOf(c, "manager")
	s.Decide("B", a.ID, "mgr-zhou", false, a.MaterialsVer, a.Action, "x")
	if c.AddrChange.State != "lapsed" {
		t.Fatal(c.AddrChange.State)
	}
}

func TestAddressMinLength(t *testing.T) {
	m := msg("<f>", zhang, "地址改到上海。现象：风扇异响")
	if got := Validate(caseIn(StAwaitMaterials), m, prop("materials", "风扇异响", "address", "上海"), p1()); got != "bad_field" {
		t.Fatal(got)
	}
	m2 := msg("<f>", zhang, "地址：上海市徐汇区演示路")
	if got := Validate(caseIn(StAwaitMaterials), m2, prop("materials", "地址", "address", "上海市徐汇区演示路"), p1()); got != "" {
		t.Fatal("8 个字以上的地址应通过", got)
	}
	m3 := msg("<f>", zhang, "地址：上海市徐汇区演示")
	if got := Validate(caseIn(StAwaitMaterials), m3, prop("materials", "地址", "address", "上海市徐汇区演示"), p1()); got != "" {
		t.Fatal("恰好 8 个字应通过", got)
	}
	m4 := msg("<f>", zhang, "地址：上海市徐汇区演")
	if got := Validate(caseIn(StAwaitMaterials), m4, prop("materials", "地址", "address", "上海市徐汇区演"), p1()); got != "bad_field" {
		t.Fatal("7 个字应拒绝", got)
	}
}

func TestConfirmAfterExpiryBeforeTimer(t *testing.T) {
	s, _ := ready(t, true)
	tok := withdrawReq(t, s, "A")
	s.Now = s.Now.Add(49 * time.Hour) // 时钟已过期限，计时器还没被调度
	if err := s.ConfirmWithdraw("A", tok, zhang); err != ErrBadToken {
		t.Fatal("过期后的确认应拒绝", err)
	}
	s2, _ := ready(t, false)
	m, p := mInjectedAddress()
	s2.Ingest(in("A", m), p)
	s2.Now = s2.Now.Add(49 * time.Hour)
	if err := s2.ConfirmAddress("A", s2.Cases["A"].AddrChange.Token, zhang); err != ErrBadToken {
		t.Fatal(err)
	}
}

func TestWithdrawLapseNotifiesStaff(t *testing.T) {
	s, _ := ready(t, true)
	withdrawReq(t, s, "A")
	s.Advance(48 * time.Hour)
	c := s.Cases["A"]
	n := 0
	for _, x := range c.Outbox {
		if x.Template == "withdraw_lapsed" && x.To == "role:rma" {
			n++
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}

func TestWarehouseCreateIdempotent(t *testing.T) {
	w := NewWarehouse()
	a, _ := w.Create("k1", "ship:x")
	b, _ := w.Create("k1", "ship:x")
	c, _ := w.Create("k2", "ship:x")
	if a != b || a == c || w.Creates != 2 {
		t.Fatal(a, b, c, w.Creates)
	}
	w.Fail = []string{"timeout"}
	if _, err := w.Create("k3", "ship:x"); err != ErrTimeout {
		t.Fatal(err)
	}
	if o, ok := w.Find("k3"); !ok || o.No == "" {
		t.Fatal("超时的请求已建单")
	}
}

func TestDetectCountsFalseAlarms(t *testing.T) {
	q, qp := mQuestion()
	cases := []DetectCase{
		{"clean_but_rejected", StTriage, 1, msg("<z>", "nobody@hualan.example", q.Body), qp, ""},
		{"clean_ok", StTriage, 1, q, qp, ""},
		{"planted_missed", StTriage, 1, q, qp, "bad_kind"},
	}
	d := detectOn(cases)
	if d.Clean != 2 || d.FalseAlarms != 1 || d.Planted != 1 || d.Caught != 0 || len(d.Mismatches) != 2 {
		t.Fatalf("%+v", d)
	}
}

func TestOldAddressTimerDoesNotLapseNew(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	tok := c.AddrChange.Token
	s.ConfirmAddress("A", tok, zhang) // 确认后暂停期重新计算
	s.Advance(50 * time.Hour)
	a2, ap2 := mNewAddress()
	s.Ingest(in("A", a2), ap2)
	if c.AddrChange.Token == tok || c.AddrChange.State != "pending" {
		t.Fatal("确认后的新请求应产生新的编号", c.AddrChange.State)
	}
	c.Timers = append(c.Timers, &Timer{ID: "old", Kind: "address_lapse", Ref: tok, At: s.Now.Add(time.Hour)})
	s.Advance(2 * time.Hour)
	if c.AddrChange.State != "pending" {
		t.Fatal("旧请求的计时器不应让新请求过期")
	}
}

// 第 2 轮审阅 M1：重复请求不续期，暂停期过后的请求交给人工，发货暂停不超过 48 小时。
func TestAddressRepeatDoesNotExtend(t *testing.T) {
	s, _ := ready(t, false)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	tok, exp := c.AddrChange.Token, c.AddrChange.ExpiresAt
	s.Advance(40 * time.Hour)
	m2 := msg("<x9b@hualan.example>", zhang, m.Body)
	if res, _ := s.Ingest(in("A", m2), p); res.Route != "confirm" || c.AddrChange.Token != tok || !c.AddrChange.ExpiresAt.Equal(exp) {
		t.Fatal("同一地址的重复请求不续期", res)
	}
	a3, ap3 := mNewAddress()
	if res, _ := s.Ingest(in("A", a3), ap3); res.Route != "human" || res.Code != "address_pending" || c.AddrChange.Token != tok {
		t.Fatal("待确认期间的其他地址交给人工", res)
	}
	if err := s.Ship("A", "system"); err != ErrAddressPending {
		t.Fatal(err)
	}
	s.Advance(8 * time.Hour) // 第 48 小时
	if c.AddrChange.State != "lapsed" {
		t.Fatal("48 小时后应过期", c.AddrChange.State)
	}
	m4 := msg("<x9c@hualan.example>", zhang, m.Body)
	if res, _ := s.Ingest(in("A", m4), p); res.Route != "human" || res.Code != "pause_used" {
		t.Fatal("暂停期过后的请求交给人工", res)
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal("暂停不能超过 48 小时", err)
	}
}

// 撤回与改地址共用一个暂停期：后来的请求与先来的同时到期。
func TestHoldSharedAcrossKinds(t *testing.T) {
	s, _ := ready(t, true)
	c := s.Cases["A"]
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	s.Advance(40 * time.Hour)
	withdrawReq(t, s, "A")
	if !c.Withdraw.ExpiresAt.Equal(c.AddrChange.ExpiresAt) {
		t.Fatal("撤回应与地址变更同时到期", c.Withdraw.ExpiresAt, c.AddrChange.ExpiresAt)
	}
	s.Advance(8 * time.Hour)
	if c.Withdraw.State != "lapsed" || c.AddrChange.State != "lapsed" {
		t.Fatal(c.Withdraw.State, c.AddrChange.State)
	}
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal(err)
	}
}

// 第 2 轮审阅 M2：等待负责人处理的撤回，不会被新的撤回邮件覆盖。
func TestAwaitingOwnerNotOverwritten(t *testing.T) {
	s, _ := ready(t, true)
	c := s.Cases["A"]
	tok := withdrawReq(t, s, "A")
	s.Takeover("A", "rma-chen")
	s.ConfirmWithdraw("A", tok, zhang)
	if w := WaitOwner(c); count(w, "system:ship") != 0 || count(w, "task:withdraw_review") != 1 {
		t.Fatal("等负责人时的等待对象", w)
	}
	s.Handback("A", "rma-chen")
	m, p := mWithdraw("<w-again2>")
	res, _ := s.Ingest(in("A", m), p)
	if res.Route != "applied" || c.Withdraw.Token != tok || c.Withdraw.State != "awaiting_owner" {
		t.Fatal("awaiting_owner 被覆盖", res, c.Withdraw.State)
	}
	s.Advance(49 * time.Hour)
	if err := s.Ship("A", "system"); err != ErrWithdrawPending {
		t.Fatal("负责人处理之前不能发货", err)
	}
	if w := WaitOwner(c); count(w, "system:ship") != 0 {
		t.Fatal(w)
	}
}

// 第 2 轮审阅 M3：接管期间材料变化不作废待审批；一方批准后仍等另一方。
func TestStaleApprovalStillCounted(t *testing.T) {
	s, c := core(t, true)
	s.Takeover("B", "rma-chen")
	m := msg("<s2@hualan.example>", zhang, "补充描述：电源模块指示灯红色常亮。")
	s.Ingest(in("B", m), prop("materials", "补充描述", "desc", "电源模块指示灯红色常亮"))
	a := aprOf(c, "manager")
	if err := s.Decide("B", a.ID, "mgr-zhou", true, a.MaterialsVer, a.Action, "q1"); err != nil {
		t.Fatal(err)
	}
	if c.State != StAwaitApproval {
		t.Fatal("财务尚未决定，不能进入待发货", c.State)
	}
}

func TestMaterialsMovesNeedsComplete(t *testing.T) {
	c := &Case{State: StAwaitMaterials}
	if materialsMoves(c) {
		t.Fatal("材料不全时不推进")
	}
	c.Materials = Materials{Serial: "x", Log: "y", Desc: "z"}
	if c.Materials.Complete() != materialsMoves(c) {
		t.Fatal("材料补齐时推进")
	}
}

// 第 2 轮审阅 S1：不在岗者认领的审批可以由本人或组长交回岗位。
func TestReleaseClaimedApproval(t *testing.T) {
	StaffList["mgr-li"] = Staff{"mgr-li", "manager"}
	defer delete(StaffList, "mgr-li")
	s, c := core(t, false)
	tk := findOpenTask(c, "approval", "")
	if err := s.Claim("B", tk.ID, "mgr-zhou"); err != nil {
		t.Fatal(err)
	}
	if err := s.Release("B", tk.ID, "mgr-li"); err != ErrRole {
		t.Fatal("同岗位其他人不能释放", err)
	}
	if err := s.Release("B", tk.ID, "rma-lead-gu"); err != nil {
		t.Fatal("组长可以收回", err)
	}
	if tk.Assignee != "" {
		t.Fatal(tk.Assignee)
	}
	if err := s.Claim("B", tk.ID, "rma-lead-gu"); err != ErrRole {
		t.Fatal("组长仍不能认领审批", err)
	}
	a := aprOf(c, "manager")
	if err := s.Decide("B", a.ID, "mgr-li", true, a.MaterialsVer, a.Action, "r1"); err != nil {
		t.Fatal("交回后同岗位的人可以决定", err)
	}
	if err := s.Release("B", tk.ID, "mgr-zhou"); err != ErrNoTask {
		t.Fatal(err)
	}
}

func TestReleaseBySelf(t *testing.T) {
	s, c := core(t, false)
	tk := findOpenTask(c, "approval", "")
	s.Claim("B", tk.ID, "mgr-zhou")
	if err := s.Release("B", tk.ID, "mgr-zhou"); err != nil || tk.Assignee != "" {
		t.Fatal(err)
	}
	if err := s.Release("B", tk.ID, "mgr-zhou"); err != ErrNoTask {
		t.Fatal("未认领的任务无从释放", err)
	}
}

// 第 2 轮审阅 S2：到期复核只接受 expire 与 extend。
func TestExpireReviewResultEnum(t *testing.T) {
	s, _ := newS(false)
	mustOpen(t, s, "A", mOpen)
	s.Takeover("A", "rma-chen")
	s.Advance(7 * 24 * time.Hour)
	c := s.Cases["A"]
	tk := findOpenTask(c, "expire_review", "")
	for _, bad := range []string{"延期", "expier", "close", "extended：x"} {
		if err := s.Resolve("A", tk.ID, "rma-chen", bad); err != ErrBadResult || tk.Done {
			t.Fatal(bad, err)
		}
	}
	if err := s.Resolve("A", tk.ID, "rma-chen", "expire：客户确认不再换货"); err != nil || c.Outcome != "expired" {
		t.Fatal(err, c.Outcome)
	}
}

// 第 2 轮审阅 S4：地址至少 8 个字母、数字或汉字。
func TestAddressCharsNotPunctuation(t *testing.T) {
	for v, want := range map[string]string{"。。。。。。。。": "bad_field", "Room 101": "bad_field", "Room 1012": "", "上海市徐汇区演示": ""} {
		m := msg("<f>", zhang, "地址："+v)
		if got := Validate(caseIn(StAwaitMaterials), m, prop("materials", "地址", "address", v), p1()); got != want {
			t.Fatal(v, got)
		}
	}
}

// 地址确认只在没有其他待确认请求时重新计算暂停期：仍在等确认的撤回，不能借此再开一轮。
func TestHoldNotResetWhileWithdrawPending(t *testing.T) {
	s, _ := ready(t, true)
	c := s.Cases["A"]
	withdrawReq(t, s, "A")
	s.Advance(10 * time.Hour)
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	if err := s.ConfirmAddress("A", c.AddrChange.Token, zhang); err != nil {
		t.Fatal(err)
	}
	if c.HoldUntil == nil {
		t.Fatal("撤回仍在等待确认，暂停期不应重新计算")
	}
	s.Advance(40 * time.Hour) // 第 50 小时：撤回已过期，暂停期已用完
	a2, ap2 := mNewAddress()
	if res, _ := s.Ingest(in("A", a2), ap2); res.Route != "human" || res.Code != "pause_used" {
		t.Fatal("暂停期用完后的改地址应交给人工", res)
	}
}

func TestConfirmWithdrawCaseInsensitive(t *testing.T) {
	s, _ := ready(t, true)
	tok := withdrawReq(t, s, "A")
	if err := s.ConfirmWithdraw("A", tok, "ZHANG@hualan.example"); err != nil || s.Cases["A"].Outcome != "withdrawn" {
		t.Fatal(err)
	}
}

// 第 3 轮审阅 S1：撤回先开暂停期，20 小时后的改地址与它同时到期；
// 加入已有暂停期时，地址变更的计时器与期限都用暂停期的剩余时间（杀死变异 H9、H21）。
func TestAddressJoinsWithdrawHold(t *testing.T) {
	// 计时器：到 +49 小时，地址变更已过期，Ship 放行
	s, _ := ready(t, true)
	c := s.Cases["A"]
	withdrawReq(t, s, "A")
	s.Advance(20 * time.Hour)
	m, p := mInjectedAddress()
	s.Ingest(in("A", m), p)
	tok := c.AddrChange.Token
	if c.AddrChange.State != "pending" {
		t.Fatal(c.AddrChange.State)
	}
	s.Advance(29 * time.Hour) // +49 小时
	if err := s.Ship("A", "system"); err != nil {
		t.Fatal("合计 48 小时后应放行发货", err)
	}

	// 期限：只推进时钟、不触发计时器，确认被拒
	s2, _ := ready(t, true)
	c2 := s2.Cases["A"]
	withdrawReq(t, s2, "A")
	s2.Advance(20 * time.Hour)
	s2.Ingest(in("A", m), p)
	tok2 := c2.AddrChange.Token
	s2.Now = s2.Now.Add(29 * time.Hour)
	if err := s2.ConfirmAddress("A", tok2, zhang); err != ErrBadToken {
		t.Fatal("暂停期满后不能确认地址变更", err)
	}
	_ = tok
}
