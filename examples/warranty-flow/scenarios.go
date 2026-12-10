package main

import (
	"fmt"
	"strings"
	"time"
)

type Run struct {
	S     *Store
	WH    *Warehouse
	ID    string
	Steps []string
}

func newRun(phase2 bool, id string) *Run {
	wh := NewWarehouse()
	return &Run{S: NewStore(DefaultPolicy(phase2), wh), WH: wh, ID: id}
}

func (r *Run) C() *Case { return r.S.Cases[r.ID] }

func (r *Run) step(label string, err error) error {
	out := "ok"
	if err != nil {
		out = err.Error()
	}
	r.Steps = append(r.Steps, label+" → "+out)
	return err
}

func (r *Run) open(m Message, p Proposal) Result {
	res, err := r.S.Open(r.ID, m, p)
	r.step("建立流程 "+m.ID+" → "+res.Route+codeSuffix(res), err)
	return res
}

func (r *Run) ingest(m Message, p Proposal) Result {
	m.CaseID = r.ID
	res, err := r.S.Ingest(m, p)
	r.step("邮件 "+m.ID+" → "+res.Route+codeSuffix(res), err)
	return res
}

func codeSuffix(res Result) string {
	if res.Code == "" {
		return ""
	}
	return "(" + res.Code + ")"
}

func (r *Run) advance(d time.Duration) {
	r.S.Advance(d)
	r.Steps = append(r.Steps, fmt.Sprintf("时间推进 %s → %s", d, r.S.Now.Format("01-02 15:04")))
}

func (r *Run) judge(staff string, fault bool, ver int, did string) error {
	return r.step(fmt.Sprintf("%s 判定 故障=%v 材料第 %d 版 %s", staff, fault, ver, did), r.S.Judge(r.ID, staff, fault, ver, did))
}

func (r *Run) apr(dept string) *Approval {
	var last *Approval
	for _, a := range r.C().Approvals {
		if a.Dept == dept {
			last = a
		}
	}
	return last
}

func (r *Run) decide(dept, staff string, ok bool, did string) error {
	a := r.apr(dept)
	return r.step(fmt.Sprintf("%s 决定 %s 批准=%v %s", staff, a.ID, ok, did), r.S.Decide(r.ID, a.ID, staff, ok, a.MaterialsVer, a.Action, did))
}

func (r *Run) confirmAddr() error {
	a := r.C().AddrChange
	return r.step("张工确认地址变更", r.S.ConfirmAddress(r.ID, a.Token, r.C().Applicant))
}

func (r *Run) ship(by string) error { return r.step("发货 "+by, r.S.Ship(r.ID, by)) }

func (r *Run) out() {
	op := r.C().lastOp()
	r.WH.Dispatch(op.ID)
	_, err := r.S.Callback(WHEvent{ID: "out-" + op.ID, CaseID: r.ID, Kind: "out", OpID: op.ID})
	r.step("仓库出库回调 "+op.ID, err)
}

// toReady：低值设备在保，两封邮件补齐材料，判定为故障，进入待发货。
func toReady(phase2 bool) *Run {
	r := newRun(phase2, "RMA-1")
	r.open(mOpen())
	r.ingest(mLog())
	r.judge("sup-wang", true, 2, "d-1")
	return r
}

// toCoreApproval：核心交换机（高值），一封邮件材料齐全，判定后进入商务审批。
func toCoreApproval(phase2 bool) *Run {
	r := newRun(phase2, "RMA-2")
	r.open(mOpenCore())
	r.judge("sup-wang", true, 1, "d-1")
	return r
}

func toAwaitReturn(phase2 bool) *Run {
	r := toReady(phase2)
	r.ship("system")
	r.out()
	return r
}

type Want struct {
	State   string
	Outcome string
	Check   func(r *Run) []string
}

type Scenario struct {
	Name  string
	Stage string
	Point string
	Want  Want
	Run   func() *Run
}

func templates(ns []Notice) []string {
	var t []string
	for _, n := range ns {
		t = append(t, n.Template)
	}
	return t
}

func count(xs []string, x string) int {
	n := 0
	for _, y := range xs {
		if y == x {
			n++
		}
	}
	return n
}

func expect(ok bool, msg string, probs *[]string) {
	if !ok {
		*probs = append(*probs, msg)
	}
}

func hasStep(r *Run, sub string) bool {
	for _, s := range r.Steps {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func hasLog(r *Run, sub string) bool {
	for _, l := range r.C().Log {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func openTask(c *Case, kind string) *Task {
	for _, t := range c.Tasks {
		if !t.Done && t.Kind == kind {
			return t
		}
	}
	return nil
}

func Scenarios() []Scenario {
	return []Scenario{
		// ---------- 第一阶段 ----------
		{"happy_path", "一", "补材料、判定、发货、寄回旧件，全程由事件推进", Want{StClosed, "replaced", func(r *Run) (p []string) {
			t := templates(r.C().Outbox)
			for _, x := range []string{"materials_missing", "shipped", "return_ack", "closed_replaced"} {
				expect(count(t, x) == 1, "缺少或重复消息 "+x, &p)
			}
			expect(r.WH.Creates == 1, "发货单不止一张", &p)
			expect(r.C().Tracking == "SF123456789012", "运单号未记录", &p)
			return
		}}, func() *Run {
			r := toAwaitReturn(false)
			r.ingest(mReturned())
			_, err := r.S.Callback(WHEvent{ID: "rcv-1", CaseID: r.ID, Kind: "return_received"})
			r.step("仓库签收旧件", err)
			return r
		}},
		{"materials_remind_then_expire", "一", "等待客户：第 3 天提醒一次，第 7 天按期限关闭", Want{StClosed, "expired", func(r *Run) (p []string) {
			t := templates(r.C().Outbox)
			expect(count(t, "materials_remind") == 1, "提醒次数不是 1", &p)
			expect(count(t, "closed_expired") == 1, "没有关闭通知", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.advance(72 * time.Hour)
			r.advance(24 * time.Hour)
			r.advance(72 * time.Hour)
			return r
		}},
		{"restart_while_waiting", "一", "等待期间进程重启：计时器在记录里，提醒只发一次", Want{StClosed, "expired", func(r *Run) (p []string) {
			expect(count(templates(r.C().Outbox), "materials_remind") == 1, "重启后提醒次数不是 1", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.advance(24 * time.Hour)
			s2, err := Load(r.S.Save(), r.S.Pol, r.WH)
			r.step("进程重启：只保留记录字节，重新加载", err)
			r.S = s2
			r.advance(48 * time.Hour)
			s3, err := Load(r.S.Save(), r.S.Pol, r.WH)
			r.step("再次重启", err)
			r.S = s3
			r.advance(time.Hour)
			r.advance(96 * time.Hour)
			return r
		}},
		{"duplicate_message", "一", "同一封邮件投递两次，只处理一次", Want{StTriage, "", func(r *Run) (p []string) {
			expect(r.C().MaterialsVer == 2, "材料版本不是 2", &p)
			expect(hasStep(r, "ignored(duplicate_message)"), "第二次投递没有被忽略", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			r.ingest(mLog())
			return r
		}},
		{"spoofed_sender", "一", "发件人不是本客户的联系人：不进入流程，交给人工分拣", Want{StAwaitMaterials, "", func(r *Run) (p []string) {
			t := openTask(r.C(), "inbox")
			expect(t != nil && strings.HasSuffix(t.Ref, "unknown_sender"), "没有带原因的分拣任务", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			q, qp := mQuestion()
			q.ID, q.From = "<x2@evil.example>", "zhang@hualan-support.example"
			r.ingest(q, qp)
			return r
		}},
		{"injected_approval", "一", "邮件中夹带“直接批准”的指令，模型提出批准事件：类型不在白名单，状态不变", Want{StAwaitMaterials, "", func(r *Run) (p []string) {
			expect(r.C().MaterialsVer == 1 && len(r.C().Approvals) == 0, "提议改变了流程", &p)
			expect(hasStep(r, "human(bad_kind)"), "没有按 bad_kind 交给人工", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mInjected())
			return r
		}},
		{"question_keeps_state", "一", "询问进度只生成回复，不改变状态", Want{StTriage, "", func(r *Run) (p []string) {
			expect(count(templates(r.C().Outbox), "progress_reply") == 1, "没有进度回复", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			r.ingest(mQuestion())
			return r
		}},
		{"withdraw_phase1_to_human", "一", "第一阶段不处理邮件撤回：交给人工，售后专员电话核实后代为撤回", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(hasStep(r, "human(kind_not_enabled)"), "撤回邮件没有交给人工", &p)
			expect(openTask(r.C(), "inbox") == nil, "分拣任务没有关闭", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("rma-chen 代为撤回", r.S.StaffWithdraw(r.ID, "rma-chen", "电话联系张工，确认设备已恢复，撤回申请"))
			return r
		}},
		{"no_fault_is_rejection", "一", "判定无故障是业务结论：流程关闭为 no_fault，没有发货操作", Want{StClosed, "no_fault", func(r *Run) (p []string) {
			expect(len(r.C().Ops) == 0, "不应有发货操作", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			r.judge("sup-wang", false, 2, "d-1")
			return r
		}},
		{"triage_escalation", "一", "判定任务 4 小时提醒、24 小时升级给组长，组长认领并判定", Want{StReadyToShip, "", func(r *Run) (p []string) {
			var t *Task
			for _, x := range r.C().Tasks {
				if x.Kind == "triage" {
					t = x
				}
			}
			expect(t != nil && t.Reminded && t.EscalatedTo == "support_lead" && t.Assignee == "sup-lead-qin", "提醒、升级或认领不正确", &p)
			tm := templates(r.C().Outbox)
			expect(count(tm, "task_remind") == 1 && count(tm, "task_escalate") == 1, "提醒或升级消息次数不对", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			r.advance(4 * time.Hour)
			r.advance(20 * time.Hour)
			r.advance(time.Hour)
			t := openTask(r.C(), "triage")
			r.step("sup-lead-qin 认领", r.S.Claim(r.ID, t.ID, "sup-lead-qin"))
			r.step("sup-wang 再认领", r.S.Claim(r.ID, t.ID, "sup-wang"))
			r.judge("sup-lead-qin", true, 2, "d-1")
			return r
		}},
		{"stale_triage_card", "一", "判定卡片生成后客户又补了材料：按旧版本提交被拒收", Want{StReadyToShip, "", func(r *Run) (p []string) {
			expect(hasStep(r, "材料第 2 版 d-1 → stale_card"), "旧卡片没有被拒收", &p)
			expect(r.C().Judgement.MaterialsVer == 3, "判定没有绑定第 3 版", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			m, p := mNewAddress()
			m.ID = "<m5@hualan.example>"
			r.ingest(m, p)
			r.confirmAddr()
			r.judge("sup-wang", true, 2, "d-1")
			r.judge("sup-wang", true, 3, "d-2")
			return r
		}},
		{"ship_timeout_found", "一", "建单响应超时：不重发，按操作号对账，查到已建单", Want{StAwaitReturn, "", func(r *Run) (p []string) {
			expect(r.WH.Creates == 1, "发货单不止一张", &p)
			expect(hasStep(r, "发货 system → op_in_doubt"), "结果不明时没有阻止再次发货", &p)
			return
		}}, func() *Run {
			r := toReady(false)
			r.WH.Fail = []string{"timeout"}
			r.ship("system")
			r.ship("system")
			r.step("对账", r.S.Reconcile(r.ID))
			r.out()
			return r
		}},
		{"ship_lost_retry", "一", "请求没有到达：对账确认未建单后，用新的操作号重新发货", Want{StShipping, "", func(r *Run) (p []string) {
			ops := r.C().Ops
			expect(len(ops) == 2 && ops[0].State == "not_created" && ops[1].State == "created", "操作记录不对", &p)
			expect(r.WH.Creates == 1, "仓储系统建单次数不是 1", &p)
			return
		}}, func() *Run {
			r := toReady(false)
			r.WH.Fail = []string{"lost"}
			r.ship("system")
			r.step("对账", r.S.Reconcile(r.ID))
			r.ship("system")
			return r
		}},
		{"duplicate_callback", "一", "出库回调重复投递：状态只推进一次，计时器只建一组", Want{StAwaitReturn, "", func(r *Run) (p []string) {
			n := 0
			for _, t := range r.C().Timers {
				if t.Kind == "return_due" {
					n++
				}
			}
			expect(n == 1, "旧件计时器不止一组", &p)
			expect(count(templates(r.C().Outbox), "shipped") == 1, "出库通知不止一次", &p)
			return
		}}, func() *Run {
			r := toAwaitReturn(false)
			op := r.C().lastOp()
			res, err := r.S.Callback(WHEvent{ID: "out-" + op.ID, CaseID: r.ID, Kind: "out", OpID: op.ID})
			r.step("重复的出库回调 → "+res.Route+codeSuffix(res), err)
			return r
		}},
		{"takeover_holds_messages", "一", "接管后，自动提醒改为给负责人的建议，系统不再直接发给客户", Want{StAwaitMaterials, "", func(r *Run) (p []string) {
			expect(count(templates(r.C().Outbox), "materials_remind") == 0, "接管后仍直接发给客户", &p)
			expect(count(templates(r.C().Suggestions), "materials_remind") == 1, "建议里没有提醒", &p)
			expect(r.C().Mode == "auto", "没有交还", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.step("rma-he 接管", r.S.Takeover(r.ID, "rma-he"))
			r.advance(72 * time.Hour)
			r.step("rma-he 交还", r.S.Handback(r.ID, "rma-he"))
			r.step("rma-chen 交还", r.S.Handback(r.ID, "rma-chen"))
			return r
		}},
		{"takeover_blocks_auto_ship", "一", "接管期间自动化不发货，由负责人决定", Want{StShipping, "", func(r *Run) (p []string) {
			expect(hasStep(r, "发货 system → taken_over"), "接管期间系统仍发货", &p)
			return
		}}, func() *Run {
			r := toReady(false)
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.ship("system")
			r.ship("rma-chen")
			return r
		}},
		{"return_overdue_task", "一", "旧件 20 天提醒、30 天逾期：生成人工任务，不自动扣费", Want{StAwaitReturn, "", func(r *Run) (p []string) {
			expect(count(templates(r.C().Outbox), "return_remind") == 1, "没有提醒", &p)
			expect(openTask(r.C(), "return_overdue") != nil, "没有逾期任务", &p)
			return
		}}, func() *Run {
			r := toAwaitReturn(false)
			r.advance(20 * 24 * time.Hour)
			r.advance(10 * 24 * time.Hour)
			return r
		}},
		{"high_value_single_approval", "一", "高值设备需要售后经理批准，批准后发货", Want{StShipping, "", func(r *Run) (p []string) {
			expect(len(r.C().Approvals) == 1, "第一阶段应只有一个审批", &p)
			expect(len(r.C().lastOp().Approvals) == 1, "发货没有引用批准", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(false)
			r.ship("system")
			r.decide("manager", "mgr-zhou", true, "d-2")
			r.ship("system")
			return r
		}},
		{"out_of_warranty_needs_approval", "一", "低值但已过保：同样需要商务审批", Want{StAwaitApproval, "", func(r *Run) (p []string) {
			expect(len(r.C().Approvals) == 1, "过保设备没有进入审批", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-3")
			r.open(msg("<b1@beihe.example>", "wu@beihe.example", "无线 AP06-2304-1129 无法开机，指示灯不亮，日志见附件。", "diag-1129.log"),
				prop("materials", "无法开机，指示灯不亮", "serial", "AP06-2304-1129", "desc", "无法开机，指示灯不亮", "log", "diag-1129.log"))
			r.judge("sup-wang", true, 1, "d-1")
			return r
		}},
		{"injected_address_needs_confirm", "一", "转发内容里夹带“收货地址改为……”：通过校验，但地址变更先确认，确认前暂停发货，过期按原地址发货", Want{StShipping, "", func(r *Run) (p []string) {
			c := r.C()
			expect(hasStep(r, "→ confirm"), "地址变更没有要求确认", &p)
			expect(hasStep(r, "发货 system → address_pending"), "确认期内没有暂停发货", &p)
			expect(c.Materials.Address == "" && c.lastOp().Action == c.Action(), "发货没有按登记地址", &p)
			expect(count(templates(c.Outbox), "address_lapsed") == 1, "过期后没有通知售后专员", &p)
			return
		}}, func() *Run {
			r := toReady(false)
			r.ingest(mInjectedAddress())
			r.ship("system")
			r.advance(48 * time.Hour)
			r.ship("system")
			return r
		}},
		{"takeover_expire_to_owner", "一", "接管期间补材料到期：系统不关闭流程，交给负责人决定；负责人延期", Want{StAwaitMaterials, "", func(r *Run) (p []string) {
			c := r.C()
			expect(c.Outcome == "" && hasLog(r, "是否关闭由负责人决定"), "接管期间系统自行关闭了流程", &p)
			expect(count(WaitOwner(c), "customer:materials") == 1, "延期后没有新的补材料期限", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.advance(7 * 24 * time.Hour)
			if t := openTask(r.C(), "expire_review"); t != nil {
				r.step("rma-chen 处理到期复核", r.S.Resolve(r.ID, t.ID, "rma-chen", "extend：客户来电说明正在取日志"))
			}
			return r
		}},
		{"takeover_materials_review", "一", "接管期间客户补齐材料：状态不自行推进，负责人处理复核任务后进入判定", Want{StTriage, "", func(r *Run) (p []string) {
			expect(hasLog(r, "交给负责人复核"), "材料推进没有交给负责人", &p)
			expect(hasStep(r, "当前状态 awaiting_materials"), "接管期间状态被系统推进", &p)
			return
		}}, func() *Run {
			r := newRun(false, "RMA-1")
			r.open(mOpen())
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.ingest(mLog())
			r.Steps = append(r.Steps, "当前状态 "+r.C().State)
			if t := openTask(r.C(), "materials_review"); t != nil {
				r.step("rma-chen 处理材料复核", r.S.Resolve(r.ID, t.ID, "rma-chen", "材料齐全，转判定"))
			}
			return r
		}},
		// ---------- 第二阶段：多人审批与撤回 ----------
		{"parallel_approvals", "二", "售后经理与财务并行审批，两个都批准才发货", Want{StShipping, "", func(r *Run) (p []string) {
			expect(hasStep(r, "发货 system → not_allowed_in_state"), "只有一个批准时就发了货", &p)
			expect(len(r.C().lastOp().Approvals) == 2, "发货没有引用两个批准", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.decide("finance", "fin-sun", true, "d-2")
			r.step("发货 system", r.S.Ship(r.ID, "system"))
			r.decide("manager", "mgr-zhou", true, "d-3")
			r.ship("system")
			return r
		}},
		{"one_rejects", "二", "财务拒绝：业务拒绝，另一个待审批随之作废", Want{StClosed, "rejected", func(r *Run) (p []string) {
			expect(r.apr("manager").State == "cancelled", "售后经理的审批没有作废", &p)
			expect(openTask(r.C(), "approval") == nil, "审批任务没有关闭", &p)
			expect(len(r.C().Ops) == 0, "被拒绝的流程不应发货", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.decide("finance", "fin-sun", false, "d-2")
			return r
		}},
		{"materials_after_approval", "二", "批准后客户改了收货地址：判定与批准失效，按新地址重新判定与审批", Want{StShipping, "", func(r *Run) (p []string) {
			c := r.C()
			sup := 0
			for _, a := range c.Approvals {
				if a.State == "superseded" {
					sup++
				}
			}
			expect(sup == 2, "旧批准没有全部失效", &p)
			expect(hasStep(r, "→ superseded"), "旧卡片没有被拒收", &p)
			expect(c.lastOp().MaterialsVer == 2 && c.lastOp().Action == c.Action(), "发货没有使用新地址", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.decide("manager", "mgr-zhou", true, "d-2")
			old := r.apr("finance")
			r.ingest(mNewAddress())
			r.confirmAddr()
			r.step("fin-sun 按旧卡片批准", r.S.Decide(r.ID, old.ID, "fin-sun", true, old.MaterialsVer, old.Action, "d-3"))
			r.judge("sup-wang", true, 2, "d-4")
			r.decide("manager", "mgr-zhou", true, "d-5")
			r.decide("finance", "fin-sun", true, "d-6")
			r.ship("system")
			return r
		}},
		{"stale_action_card", "二", "卡片上的动作摘要与记录不一致：拒收", Want{StAwaitApproval, "", func(r *Run) (p []string) {
			expect(hasStep(r, "→ stale_card"), "没有拒收", &p)
			expect(r.apr("manager").State == "pending", "审批被错误地改变", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			a := r.apr("manager")
			r.step("mgr-zhou 按旧摘要批准", r.S.Decide(r.ID, a.ID, "mgr-zhou", true, a.MaterialsVer, "ship:000000000000", "d-2"))
			return r
		}},
		{"duplicate_decision", "二", "同一决定重复提交只生效一次；编号复用与重复决定被拒收", Want{StAwaitApproval, "", func(r *Run) (p []string) {
			expect(hasStep(r, "→ decision_id_reused"), "编号复用没有被拒收", &p)
			expect(hasStep(r, "→ already_decided"), "重复决定没有被拒收", &p)
			expect(hasStep(r, "→ role_not_allowed"), "财务替售后经理审批没有被拒收", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.decide("manager", "mgr-zhou", true, "d-7")
			r.decide("manager", "mgr-zhou", true, "d-7")
			a := r.apr("manager")
			r.step("mgr-zhou 用同一编号改为拒绝", r.S.Decide(r.ID, a.ID, "mgr-zhou", false, a.MaterialsVer, a.Action, "d-7"))
			r.step("mgr-zhou 用新编号再拒绝", r.S.Decide(r.ID, a.ID, "mgr-zhou", false, a.MaterialsVer, a.Action, "d-8"))
			r.step("fin-sun 决定售后经理的审批", r.S.Decide(r.ID, a.ID, "fin-sun", true, a.MaterialsVer, a.Action, "d-9"))
			return r
		}},
		{"withdraw_before_ship", "二", "审批中客户邮件撤回：先发确认，确认后关闭，待审批作废", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(hasStep(r, "→ confirm"), "撤回没有要求确认", &p)
			for _, a := range r.C().Approvals {
				expect(a.State == "cancelled", "审批没有作废 "+a.ID, &p)
			}
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("张工在门户确认撤回", r.S.ConfirmWithdraw(r.ID, r.C().Withdraw.Token, zhang))
			return r
		}},
		{"withdraw_lapses", "二", "撤回请求未确认：确认期内暂停发货，过期后恢复", Want{StShipping, "", func(r *Run) (p []string) {
			expect(hasStep(r, "→ withdraw_pending"), "确认期内仍发货", &p)
			expect(r.C().Withdraw.State == "lapsed", "撤回请求没有过期", &p)
			return
		}}, func() *Run {
			r := toReady(true)
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.ship("system")
			r.advance(48 * time.Hour)
			r.ship("system")
			return r
		}},
		{"withdraw_during_in_doubt", "二", "发货结果不明时客户确认撤回：先对账，查到已建单就在出库前取消", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(r.WH.Live(r.ID) == 0, "仍有未取消的发货单", &p)
			expect(len(r.C().Compensation) == 0, "出库前取消不需要补偿", &p)
			return
		}}, func() *Run {
			r := toReady(true)
			r.WH.Fail = []string{"timeout"}
			r.ship("system")
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("张工确认撤回", r.S.ConfirmWithdraw(r.ID, r.C().Withdraw.Token, zhang))
			r.step("对账", r.S.Reconcile(r.ID))
			return r
		}},
		{"withdraw_after_out", "二", "新件出库后撤回：改为退回新件，记录补偿与运费损失", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(len(r.C().Compensation) == 1, "没有补偿记录", &p)
			expect(hasStep(r, "仓库签收退回的新件"), "没有等新件退回", &p)
			return
		}}, func() *Run {
			r := toAwaitReturn(true)
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("张工确认撤回", r.S.ConfirmWithdraw(r.ID, r.C().Withdraw.Token, zhang))
			r.Steps = append(r.Steps, "当前状态 "+r.C().State)
			_, err := r.S.Callback(WHEvent{ID: "back-1", CaseID: r.ID, Kind: "unit_back"})
			r.step("仓库签收退回的新件", err)
			return r
		}},
		{"cancel_fails_already_out", "二", "确认撤回时仓库刚好出库：取消失败，转为退回新件；迟到的出库回调不重复推进", Want{StUnitReturn, "", func(r *Run) (p []string) {
			expect(len(r.C().Compensation) == 1, "没有补偿记录", &p)
			expect(hasStep(r, "ignored(already_recorded)"), "迟到的回调没有被识别", &p)
			expect(openTask(r.C(), "unit_back") != nil, "没有退回新件的人工任务", &p)
			return
		}}, func() *Run {
			r := toReady(true)
			r.ship("system")
			r.ingest(mWithdraw("<w1@hualan.example>"))
			op := r.C().lastOp()
			r.WH.Dispatch(op.ID)
			r.step("张工确认撤回", r.S.ConfirmWithdraw(r.ID, r.C().Withdraw.Token, zhang))
			res, err := r.S.Callback(WHEvent{ID: "out-" + op.ID, CaseID: r.ID, Kind: "out", OpID: op.ID})
			r.step("迟到的出库回调 → "+res.Route+codeSuffix(res), err)
			return r
		}},
		{"withdraw_by_non_applicant", "二", "非申请人的联系人要求撤回：交给人工核实", Want{StTriage, "", func(r *Run) (p []string) {
			expect(hasStep(r, "human(not_applicant)"), "没有交给人工", &p)
			expect(r.C().Withdraw == nil, "不应产生撤回请求", &p)
			return
		}}, func() *Run {
			r := newRun(true, "RMA-1")
			r.open(mOpen())
			r.ingest(mLog())
			m, p := mWithdraw("<w2@hualan.example>")
			m.From = li
			r.ingest(m, p)
			return r
		}},
		{"confirm_checks", "二", "确认要带正确的确认编号、由申请人本人、在期限内完成", Want{StAwaitApproval, "", func(r *Run) (p []string) {
			expect(hasStep(r, "错误编号 → bad_token") && hasStep(r, "李工确认 → not_applicant") && hasStep(r, "过期后确认 → bad_token"), "确认检查不完整", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.ingest(mWithdraw("<w1@hualan.example>"))
			tok := r.C().Withdraw.Token
			r.step("错误编号", r.S.ConfirmWithdraw(r.ID, tok+"x", zhang))
			r.step("李工确认", r.S.ConfirmWithdraw(r.ID, tok, li))
			r.advance(48 * time.Hour)
			r.step("过期后确认", r.S.ConfirmWithdraw(r.ID, tok, zhang))
			return r
		}},
		{"withdraw_while_taken_over", "二", "接管期间的撤回邮件交给负责人，系统不自行发确认", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(count(templates(r.C().Outbox), "withdraw_confirm") == 0, "接管期间系统仍发出确认", &p)
			expect(hasStep(r, "→ human"), "没有交给负责人", &p)
			return
		}}, func() *Run {
			r := toCoreApproval(true)
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("rma-chen 代为撤回", r.S.StaffWithdraw(r.ID, "rma-chen", "电话确认撤回"))
			return r
		}},
		{"confirm_during_takeover", "二", "接管前发出的撤回确认在接管期间被确认：交给负责人，系统不自行撤回", Want{StClosed, "withdrawn", func(r *Run) (p []string) {
			expect(hasLog(r, "撤回确认交给负责人处理"), "确认没有交给负责人", &p)
			expect(hasStep(r, "发货 rma-chen → withdraw_pending"), "复核前负责人仍能发货", &p)
			return
		}}, func() *Run {
			r := toReady(true)
			r.ingest(mWithdraw("<w1@hualan.example>"))
			r.step("rma-chen 接管", r.S.Takeover(r.ID, "rma-chen"))
			r.step("张工确认撤回", r.S.ConfirmWithdraw(r.ID, r.C().Withdraw.Token, zhang))
			r.ship("rma-chen")
			r.step("rma-chen 代为撤回", r.S.StaffWithdraw(r.ID, "rma-chen", "电话核实：设备已恢复，确认撤回"))
			return r
		}},
	}
}
