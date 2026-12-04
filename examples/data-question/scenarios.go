package main

// 教学场景：用户问题与模型提出的意图都是构造的，用来覆盖正常、歧义、缺信息、
// 权限边界、代价上限、口径陷阱和结果说明等样例类型。

var (
	Ops  = Principal{Name: "销售运营（全部区域）"}
	East = Principal{Name: "华东区域经理", Regions: []string{"华东"}}
)

const Nov = "2026-11-01 00:00 至 2026-12-01 00:00（北京时间，含起点不含终点）"

type Scenario struct {
	Name     string            `json:"name"`
	Question string            `json:"question"`
	Who      string            `json:"who"`
	Intent   Intent            `json:"intent"`
	Answer   Answer            `json:"answer"`
	Expect   Expect            `json:"expect"`
	Verdict  []string          `json:"judge_failures"`
	Compare  map[string]string `json:"compare,omitempty"` // 错误做法的对照值
	Render   *RenderResult     `json:"render,omitempty"`
}

type RenderResult struct {
	Template string   `json:"template"`
	Text     string   `json:"text,omitempty"`
	Issues   []string `json:"issues,omitempty"`
}

type spec struct {
	name, question string
	who            Principal
	in             Intent
	exp            Expect
	extra          func(s *Scenario, snap *Snapshot)
}

func novPlan() *Plan {
	p, err := Validate(Intent{Term: "收入", Time: "last_month"}, Ops, NewSnapshot(), DefaultPolicy, Now)
	if err != nil {
		panic(err)
	}
	return p
}

var specs = []spec{
	{name: "ambiguous_performance", question: "上个月表现最差的区域是哪个？", who: Ops,
		in:  Intent{Term: "表现", Metric: "net_revenue", Dims: []string{"region"}, Time: "last_month", Order: "asc", Limit: 1},
		exp: Expect{Outcome: "clarify", Options: 3}},
	{name: "rank_after_choice", question: "（用户选择净收入）上个月各区域净收入从低到高", who: Ops,
		in: Intent{Term: "表现", UserChoice: "net_revenue", Dims: []string{"region"}, Time: "last_month", Order: "asc"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Total: "10790.00",
			Rows:   map[string]string{"未分配": "900.00", "华北": "1380.00", "华南": "3500.00", "华东": "5010.00"},
			Ranked: []string{"未分配", "华北", "华南", "华东"}},
		extra: func(s *Scenario, snap *Snapshot) {
			s.Compare = map[string]string{
				"inner_join_total":       NaiveInnerJoinTotal(snap, Metrics["net_revenue"], novPlan()),
				"utc_month_total":        NaiveUTCMonth(snap, Metrics["net_revenue"], "2026-11"),
				"fanout_east_by_manager": NaiveFanoutByRegion(snap, Metrics["net_revenue"], novPlan(), "华东"),
			}
		}},
	{name: "ambiguous_sales", question: "上个月各区域销售额是多少？", who: Ops,
		in:  Intent{Term: "销售额", Metric: "net_revenue", Dims: []string{"region"}, Time: "last_month"},
		exp: Expect{Outcome: "clarify", Options: 2}},
	{name: "sales_after_choice", question: "（用户选择销售总额）上个月各区域销售额", who: Ops,
		in: Intent{Term: "销售额", UserChoice: "gross_sales", Dims: []string{"region"}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "gross_sales", TimeRange: Nov, Total: "12440.00",
			Rows: map[string]string{"未分配": "900.00", "华北": "1960.00", "华南": "3620.00", "华东": "5960.00"}}},
	{name: "missing_time", question: "华东的收入是多少？", who: Ops,
		in:  Intent{Term: "收入", Filters: map[string][]string{"region": {"华东"}}},
		exp: Expect{Outcome: "clarify", Options: 3}},
	{name: "ratio_metric", question: "上个月华东的退款率是多少？", who: Ops,
		in: Intent{Term: "退款率", Dims: []string{"region"}, Filters: map[string][]string{"region": {"华东"}}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "refund_rate", TimeRange: Nov, Total: "25.0%",
			Rows: map[string]string{"华东": "25.0%"}},
		extra: func(s *Scenario, snap *Snapshot) {
			p, _ := Validate(Intent{Term: "退款率", Time: "last_month"}, Ops, snap, DefaultPolicy, Now)
			s.Compare = map[string]string{"avg_of_store_ratios": NaiveAvgOfRatios(snap, Metrics["refund_rate"], p, "华东")}
		}},
	{name: "fanout_dimension", question: "上个月每位店长负责的收入是多少？", who: Ops,
		in:  Intent{Term: "收入", Dims: []string{"manager"}, Time: "last_month"},
		exp: Expect{Outcome: "invalid"}},
	{name: "scoped_by_store", question: "（华东区域经理）上个月各门店收入", who: East,
		in: Intent{Term: "收入", Dims: []string{"store"}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Scope: "华东", Total: "-",
			Rows: map[string]string{"S1": "3500.00", "S2": "460.00", "S3": "-"}}},
	{name: "out_of_scope", question: "（华东区域经理）上个月华南的收入", who: East,
		in:  Intent{Term: "收入", Filters: map[string][]string{"region": {"华南"}}, Time: "last_month"},
		exp: Expect{Outcome: "denied"}},
	{name: "detail_denied", question: "上个月消费最多的顾客名单", who: Ops,
		in:  Intent{Term: "收入", Dims: []string{"customer"}, Time: "last_month", Order: "desc", Limit: 10},
		exp: Expect{Outcome: "denied"}},
	{name: "unknown_value", question: "上个月华中区的收入", who: Ops,
		in:  Intent{Term: "收入", Filters: map[string][]string{"region": {"华中"}}, Time: "last_month"},
		exp: Expect{Outcome: "invalid"}},
	{name: "too_costly", question: "最近 90 天每个门店每天的收入", who: Ops,
		in:  Intent{Term: "收入", Dims: []string{"store", "day"}, Time: "last_days:90"},
		exp: Expect{Outcome: "over_limit"}},
	{name: "month_to_date", question: "本月到现在的收入", who: Ops,
		in: Intent{Term: "收入", Time: "this_month_to_date"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", Total: "1280.00",
			TimeRange: "2026-12-01 00:00 至 2026-12-04 00:00（北京时间，含起点不含终点）"},
		extra: func(s *Scenario, snap *Snapshot) {
			s.Compare = map[string]string{"utc_month_no_cutoff": NaiveUTCMonth(snap, Metrics["net_revenue"], "2026-12")}
		}},
	{name: "filtered_small_store", question: "上个月 S3 的收入", who: Ops,
		in:  Intent{Term: "收入", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Total: "-"}},
	{name: "scoped_filter_s3", question: "（华东区域经理）上个月 S3 的收入", who: East,
		in:  Intent{Term: "收入", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Scope: "华东", Total: "-"}},
	{name: "equivalent_a", question: "上个月华东收入（写法一：按区域过滤）", who: Ops,
		in:  Intent{Term: "收入", Filters: map[string][]string{"region": {"华东"}}, Time: "last_month"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Total: "5010.00"}},
	{name: "equivalent_b", question: "上个月华东收入（写法二：列出华东门店、写明月份）", who: Ops,
		in:  Intent{Term: "净收入", Filters: map[string][]string{"store": {"S1", "S2", "S3"}}, Time: "month:2026-11"},
		exp: Expect{Outcome: "answered", Metric: "net_revenue", TimeRange: Nov, Total: "5010.00"}},
}

// Templates：同一份结果的两份说明模板，第一份由模型直接写数字并给出原因，第二份按规则改写。
var Templates = []string{
	"11 月华东净收入最高，达到 5010 元，因为双十一促销带动了线上订单。",
	"{time}，{metric}最高的是华东，为 {row:华东} 元；最低的“未分配”是尚未划入区域的新门店，为 {row:未分配} 元。假设：华东领先与促销安排有关，需要按渠道与活动数据核对。",
}

func RunScenarios() []*Scenario {
	snap := NewSnapshot()
	var out []*Scenario
	for _, sp := range specs {
		s := &Scenario{Name: sp.name, Question: sp.question, Who: sp.who.Name, Intent: sp.in, Expect: sp.exp}
		s.Answer = Ask(sp.in, sp.who, snap, DefaultPolicy)
		s.Verdict = Judge(sp.exp, s.Answer)
		if s.Verdict == nil {
			s.Verdict = []string{}
		}
		if sp.extra != nil {
			sp.extra(s, snap)
		}
		out = append(out, s)
	}
	// 结果说明：基于 rank_after_choice 的结果
	base := out[1].Answer
	for i, t := range Templates {
		text, issues := Render(base, t)
		s := &Scenario{Name: []string{"narrative_raw", "narrative_template"}[i], Question: "为上个月各区域净收入写一段说明",
			Who: Ops.Name, Intent: specs[1].in, Answer: base, Expect: specs[1].exp, Verdict: []string{},
			Render: &RenderResult{Template: t, Text: text, Issues: issues}}
		out = append(out, s)
	}
	return out
}
