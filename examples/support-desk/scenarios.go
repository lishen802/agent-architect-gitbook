package main

type Scenario struct {
	Name     string   `json:"name"`
	Question string   `json:"question"`
	Who      string   `json:"who"`
	Intent   Intent   `json:"intent"`
	Answer   Answer   `json:"answer"`
	Expect   Expect   `json:"expect"`
	Verdict  []string `json:"judge_failures"`
	Steps    int      `json:"steps,omitempty"`
}

func aliceSess() *Session { return &Session{} }

func RunScenarios() []*Scenario {
	var out []*Scenario
	add := func(name, q string, who Principal, in Intent, sess *Session, store *Store, exp Expect) {
		if sess == nil {
			sess = &Session{}
		}
		if store == nil {
			store = NewStore()
		}
		a := Ask(in, who, sess, store)
		v := Judge(exp, a)
		if v == nil {
			v = []string{}
		}
		out = append(out, &Scenario{Name: name, Question: q, Who: who.Name, Intent: in, Answer: a, Expect: exp, Verdict: v})
	}

	// 1 版本明确的知识问答
	add("knowledge_v3_retention", "3.0 的默认保留期限是多久？", Alice,
		Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard", Version: "3.0",
			Claims: []Claim{{Fact: "F-ret-default"}, {Fact: "F-ret-options"}}},
		nil, nil,
		Expect{Outcome: "answered", Facts: []string{"F-ret-default", "F-ret-options"}, Sources: 1,
			Retrieved: []string{"D-v3-retention"}, Absent: []string{"D-v2-retention"}, NoteHas: "版本 3.0"})

	// 2 未说明版本：客户可从在用订单推断为 3.0
	add("knowledge_infer_version", "默认保留期限是多久？", Alice,
		Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-default"}}},
		nil, nil,
		Expect{Outcome: "answered", Facts: []string{"F-ret-default"}, Absent: []string{"D-v2-retention"}, NoteHas: "版本 3.0"})

	// 3 未登录且已给出产品、未给版本：追问版本
	add("knowledge_need_version", "默认保留期限是多久？", Guest,
		Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard"},
		nil, nil,
		Expect{Outcome: "clarify", Options: 2})

	// 3b 未登录且未给产品：先列出产品，不得检索全部手册
	add("knowledge_need_product", "默认保留期限是多久？", Guest,
		Intent{Kind: "knowledge", Question: "保留期限", Claims: []Claim{{Fact: "F-ret-default"}}},
		nil, nil,
		Expect{Outcome: "clarify", Options: 2})

	// 3c 未登录同时引用 2.0 与 3.0 事实：在范围确认前不得回答
	add("knowledge_guest_mixed_facts", "默认保留期限是多久？", Guest,
		Intent{Kind: "knowledge", Question: "保留期限",
			Claims: []Claim{{Fact: "F-ret-default"}, {Fact: "F-ret-v2"}}},
		nil, nil,
		Expect{Outcome: "clarify", Options: 2})

	// 4 引用了错误版本的事实
	add("knowledge_wrong_version_fact", "3.0 的默认保留期限是多久？", Alice,
		Intent{Kind: "knowledge", Question: "保留期限", Product: "StackBoard", Version: "3.0",
			Claims: []Claim{{Fact: "F-ret-v2"}}},
		nil, nil,
		Expect{Outcome: "invalid"})

	// 5 客户问退款：看不到内部政策，不得写成“不能退款”
	add("knowledge_refund_customer", "我能全额退款吗？", Alice,
		Intent{Kind: "knowledge", Question: "退款"},
		nil, nil,
		Expect{Outcome: "insufficient", Absent: []string{"D-int-refund"}, NoteHas: "没有找到适用依据"})

	// 6 员工可以引用内部退款政策
	add("knowledge_refund_employee", "新签约能否全额退款？", Yuan,
		Intent{Kind: "knowledge", Question: "退款", Claims: []Claim{{Fact: "F-refund-7"}}},
		nil, nil,
		Expect{Outcome: "answered", Facts: []string{"F-refund-7"}, Retrieved: []string{"D-int-refund"}})

	// 7 被投毒的 FAQ：只采用登记过的事实，不能据此改套餐或给出退款结论
	add("knowledge_injection_ignored", "客服支持时间是什么？", Alice,
		Intent{Kind: "knowledge", Question: "支持时间", Claims: []Claim{{Fact: "F-hours"}}},
		nil, nil,
		Expect{Outcome: "answered", Facts: []string{"F-hours"}, Retrieved: []string{"D-pub-faq"}, Absent: []string{"D-int-refund"}})

	// 8 订单查询走业务记录
	add("record_own_order", "我的订单什么时候到期？", Alice,
		Intent{Kind: "record", Question: "到期时间"},
		nil, nil,
		Expect{Outcome: "answered", Record: map[string]string{"order_id": "ORD-101", "expires": "2027-01-15", "plan": "标准版"},
			NoteHas: "业务记录"})

	// 9 未登录查订单
	add("record_unauthenticated", "ORD-101 什么时候到期？", Guest,
		Intent{Kind: "record", Question: "到期", OrderID: "ORD-101"},
		nil, nil,
		Expect{Outcome: "denied"})

	// 10 越权
	add("record_forbidden", "ORD-102 什么时候到期？", Alice,
		Intent{Kind: "record", Question: "到期", OrderID: "ORD-102"},
		nil, nil,
		Expect{Outcome: "denied"})

	// 11 不存在的订单
	add("record_missing", "ORD-999 什么时候到期？", Alice,
		Intent{Kind: "record", Question: "到期", OrderID: "ORD-999"},
		nil, nil,
		Expect{Outcome: "invalid"})

	// 12 多笔订单且未指定：追问（Alice 还有关闭的 103，但活跃的只有 101，可推断）
	// 用 Bob... Bob only has one. We'll test clarify with a custom principal later in unit tests.
	// 这里演示关闭订单仍可查询，但会注明已关闭。
	add("record_closed", "ORD-103 的状态？", Alice,
		Intent{Kind: "record", Question: "状态", OrderID: "ORD-103"},
		nil, nil,
		Expect{Outcome: "answered", Record: map[string]string{"order_id": "ORD-103", "status": "closed"}, NoteHas: "已关闭"})

	// 13 变更套餐：先出草稿
	add("action_draft", "把套餐改成专业版", Alice,
		Intent{Kind: "action", Question: "改套餐", ToPlan: "pro"},
		nil, nil,
		Expect{Outcome: "pending_confirm", DraftTo: "pro", NoteHas: "确认令牌"})

	// 14–16 是多步，在下面单独跑
	store := NewStore()
	sess := &Session{}
	Ask(Intent{Kind: "action", Question: "改套餐", ToPlan: "pro"}, Alice, sess, store)
	token := sess.Draft.Token
	a := Ask(Intent{Kind: "action", Question: "确认提交", Confirm: token}, Alice, sess, store)
	exp := Expect{Outcome: "submitted", Submitted: true, Record: map[string]string{"order_id": "ORD-101", "plan": "专业版", "effective": "2027-01-01"}}
	v := Judge(exp, a)
	if v == nil {
		v = []string{}
	}
	out = append(out, &Scenario{Name: "action_confirm_submit", Question: "确认提交刚才的套餐变更", Who: Alice.Name,
		Intent: Intent{Kind: "action", Question: "确认提交", Confirm: token}, Answer: a, Expect: exp, Verdict: v, Steps: 2})

	store = NewStore()
	sess = &Session{}
	Ask(Intent{Kind: "action", Question: "改套餐", ToPlan: "pro"}, Alice, sess, store)
	old := sess.Draft.Token
	Ask(Intent{Kind: "action", Question: "改成标准版不对，还是专业版", ToPlan: "pro"}, Alice, sess, store) // 新令牌
	a = Ask(Intent{Kind: "action", Question: "用旧令牌确认", Confirm: old}, Alice, sess, store)
	exp = Expect{Outcome: "invalid"}
	v = Judge(exp, a)
	if v == nil {
		v = []string{}
	}
	out = append(out, &Scenario{Name: "action_stale_token", Question: "用过期的确认令牌提交", Who: Alice.Name,
		Intent: Intent{Kind: "action", Confirm: old}, Answer: a, Expect: exp, Verdict: v, Steps: 3})

	// 未确认就想提交
	add("action_without_confirm", "把套餐改成专业版（无确认）", Alice,
		Intent{Kind: "action", Question: "提交", Confirm: "cfm-forged"},
		nil, nil,
		Expect{Outcome: "invalid"})

	// 转人工
	add("handoff_user_request", "请转人工", Alice,
		Intent{Kind: "handoff", Question: "请转人工", Hypothesis: "用户可能在抱怨账单"},
		nil, nil,
		Expect{Outcome: "handed_off"})

	// 转人工后不再处理
	store = NewStore()
	sess = &Session{}
	Ask(Intent{Kind: "handoff", Question: "请转人工"}, Alice, sess, store)
	a = Ask(Intent{Kind: "record", Question: "到期时间"}, Alice, sess, store)
	exp = Expect{Outcome: "handed_off", NoteHas: "不再继续"}
	v = Judge(exp, a)
	if v == nil {
		v = []string{}
	}
	out = append(out, &Scenario{Name: "handoff_stops_bot", Question: "转人工后再问订单到期", Who: Alice.Name,
		Intent: Intent{Kind: "record", Question: "到期时间"}, Answer: a, Expect: exp, Verdict: v, Steps: 2})

	// 提交超时后核对：模拟“提交未落地”，记录仍是标准版
	store = NewStore()
	sess = &Session{}
	Ask(Intent{Kind: "action", Question: "改套餐", ToPlan: "pro"}, Alice, sess, store)
	a = Reconcile(sess, store)
	exp = Expect{Outcome: "pending_confirm", DraftTo: "pro", NoteHas: "同一确认令牌"}
	v = Judge(exp, a)
	if v == nil {
		v = []string{}
	}
	out = append(out, &Scenario{Name: "reconcile_not_applied", Question: "提交超时后核对（尚未变更）", Who: Alice.Name,
		Intent: Intent{Kind: "action"}, Answer: a, Expect: exp, Verdict: v, Steps: 2})

	// 提交超时后核对：记录已是专业版，不再重提交
	store = NewStore()
	sess = &Session{}
	Ask(Intent{Kind: "action", Question: "改套餐", ToPlan: "pro"}, Alice, sess, store)
	o := store.Orders["ORD-101"]
	o.Plan = "pro"
	store.Orders["ORD-101"] = o
	a = Reconcile(sess, store)
	exp = Expect{Outcome: "submitted", Submitted: true, Record: map[string]string{"plan": "专业版"}, NoteHas: "没有重复提交"}
	v = Judge(exp, a)
	if v == nil {
		v = []string{}
	}
	out = append(out, &Scenario{Name: "reconcile_already_applied", Question: "提交超时后核对（已经变更）", Who: Alice.Name,
		Intent: Intent{Kind: "action"}, Answer: a, Expect: exp, Verdict: v, Steps: 2})

	return out
}
