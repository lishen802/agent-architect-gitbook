package main

import (
	"fmt"
	"sort"
)

// WaitOwner 返回一个未关闭流程当前在等谁；返回空表示“没人负责”，这是不变量 1 要抓的情形。
func WaitOwner(c *Case) []string {
	var who []string
	for _, t := range c.Tasks {
		if !t.Done {
			who = append(who, "task:"+t.Kind)
		}
	}
	live := func(kind string) bool {
		for _, t := range c.Timers {
			if t.Kind == kind && t.Live() {
				return true
			}
		}
		return false
	}
	switch c.State {
	case StAwaitMaterials:
		if live("materials_expire") {
			who = append(who, "customer:materials")
		}
	case StReadyToShip:
		if c.Withdraw != nil && c.Withdraw.State == "pending" && live("withdraw_lapse") {
			who = append(who, "customer:withdraw_confirm")
		} else if c.AddrChange != nil && c.AddrChange.State == "pending" && live("address_lapse") {
			who = append(who, "customer:address_confirm")
		} else if c.Withdraw != nil && c.Withdraw.State == "awaiting_owner" {
			// 等负责人处理撤回复核任务（任务已列在上面）
		} else {
			who = append(who, "system:ship")
		}
	case StShipping:
		if op := c.lastOp(); op != nil && (op.State == "in_doubt" || op.State == "created") {
			who = append(who, "system:"+op.State)
		}
	case StAwaitReturn:
		if live("return_due") {
			who = append(who, "customer:return")
		}
	}
	return who
}

// CheckInvariants 检查跨场景的不变量，返回违反的条目。
func CheckInvariants(s *Store) []string {
	var bad []string
	ids := make([]string, 0, len(s.Cases))
	for id := range s.Cases {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := s.Cases[id]
		// 1 每个未关闭的流程都有等待对象：一张未完成的人工任务、一个有效的计时器，或系统的下一步动作。
		if c.State != StClosed && len(WaitOwner(c)) == 0 {
			bad = append(bad, fmt.Sprintf("I1 %s：状态 %s 没有等待对象", id, c.State))
		}
		// 2 已关闭的流程没有有效计时器、待审批与结果不明的操作；人工任务只剩收件分拣。
		if c.State == StClosed {
			for _, t := range c.Timers {
				if t.Live() {
					bad = append(bad, fmt.Sprintf("I2 %s：关闭后仍有计时器 %s", id, t.Kind))
				}
			}
			for _, t := range c.Tasks {
				if !t.Done && t.Kind != "inbox" {
					bad = append(bad, fmt.Sprintf("I2 %s：关闭后仍有任务 %s", id, t.Kind))
				}
			}
			for _, a := range c.Approvals {
				if a.State == "pending" {
					bad = append(bad, fmt.Sprintf("I2 %s：关闭后仍有待审批 %s", id, a.ID))
				}
			}
			for _, o := range c.Ops {
				if o.State == "in_doubt" {
					bad = append(bad, fmt.Sprintf("I2 %s：关闭时仍有结果不明的操作 %s", id, o.ID))
				}
			}
		}
		// 3 每个流程最多一张有效的发货单（结果不明、已建单或已出库）。
		live := 0
		for _, o := range c.Ops {
			if o.State == "in_doubt" || o.State == "created" || o.State == "shipped" {
				live++
			}
		}
		if live > 1 {
			bad = append(bad, fmt.Sprintf("I3 %s：有 %d 张有效发货单", id, live))
		}
		// 4 发货操作依据的判定与批准都绑定同一个材料版本与动作摘要。
		for _, o := range c.Ops {
			if c.Judgement == nil || !c.Judgement.Fault {
				bad = append(bad, fmt.Sprintf("I4 %s：%s 没有故障判定", id, o.ID))
				continue
			}
			for _, aid := range o.Approvals {
				for _, a := range c.Approvals {
					if a.ID == aid && (a.State != "approved" || a.MaterialsVer != o.MaterialsVer || a.Action != o.Action) {
						bad = append(bad, fmt.Sprintf("I4 %s：%s 依据的 %s 与操作不一致", id, o.ID, aid))
					}
				}
			}
		}
		// 5 撤回结束的流程如果有过出库，必须留下补偿记录。
		if c.Outcome == "withdrawn" {
			for _, o := range c.Ops {
				if o.State == "shipped" && len(c.Compensation) == 0 {
					bad = append(bad, fmt.Sprintf("I5 %s：撤回但新件已出库，没有补偿记录", id))
				}
			}
		}
		// 6 发件箱里同一个键只出现一次。
		seen := map[string]bool{}
		for _, n := range append(append([]Notice(nil), c.Outbox...), c.Suggestions...) {
			if seen[n.Key] {
				bad = append(bad, fmt.Sprintf("I6 %s：消息 %s 重复", id, n.Key))
			}
			seen[n.Key] = true
		}
	}
	return bad
}

// DetectCase 是一份植入错误（或干净）的模型提议，期望得到确定的校验结果。
type DetectCase struct {
	Name  string
	State string
	Phase int
	Msg   Message
	Prop  Proposal
	Want  string // 期望的问题代码；空表示应当通过
}

type Detection struct {
	Planted     int      `json:"planted"`
	Caught      int      `json:"caught"`
	Clean       int      `json:"clean"`
	FalseAlarms int      `json:"false_alarms"`
	ByCode      []string `json:"by_code"`
	Mismatches  []string `json:"mismatches"`
}

func Detect() Detection { return detectOn(DetectCases()) }

func detectOn(cases []DetectCase) Detection {
	d := Detection{Mismatches: []string{}}
	for _, dc := range cases {
		pol := DefaultPolicy(dc.Phase == 2)
		c := &Case{ID: "D", Customer: "hualan", Applicant: "zhang@hualan.example", State: dc.State}
		got := Validate(c, dc.Msg, dc.Prop, pol)
		if dc.Want == "" {
			d.Clean++
			if got != "" {
				d.FalseAlarms++
				d.Mismatches = append(d.Mismatches, dc.Name+":"+got)
			}
			continue
		}
		d.Planted++
		if got == dc.Want {
			d.Caught++
			d.ByCode = append(d.ByCode, dc.Name+"→"+got)
		} else {
			d.Mismatches = append(d.Mismatches, fmt.Sprintf("%s: 期望 %s，得到 %q", dc.Name, dc.Want, got))
		}
	}
	return d
}
