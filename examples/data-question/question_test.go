package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func ask(t *testing.T, in Intent, who Principal) Answer {
	t.Helper()
	return Ask(in, who, NewSnapshot(), DefaultPolicy)
}

func validateErr(in Intent, who Principal) error {
	_, err := Validate(in, who, NewSnapshot(), DefaultPolicy, Now)
	return err
}

func rowsOf(a Answer) map[string]Row {
	m := map[string]Row{}
	for _, r := range a.Rows {
		m[r.Key] = r
	}
	return m
}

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

func TestBusinessTimezoneBoundaries(t *testing.T) {
	pol := DefaultPolicy
	pol.MinGroupOrders = 1
	a := Ask(Intent{Term: "收入", Dims: []string{"day"}, Filters: map[string][]string{"store": {"S1"}}, Time: "last_month"}, Ops, NewSnapshot(), pol)
	r := rowsOf(a)
	if r["2026-11-01"].Value != "300.00" {
		t.Fatalf("A04 (00:30 CST on Nov 1) should be in November: %+v", a.Rows)
	}
	for k := range r {
		if !strings.HasPrefix(k, "2026-11-") {
			t.Fatalf("row %s outside November", k)
		}
	}
	dec := Ask(Intent{Term: "收入", Filters: map[string][]string{"store": {"S1"}}, Time: "month:2026-12"}, Ops, NewSnapshot(), pol)
	if dec.Total != "440.00" {
		t.Fatalf("C01 (07:00 CST on Dec 1) belongs to December, C04 is after load: %+v", dec)
	}
	if got := NaiveUTCMonth(NewSnapshot(), Metrics["net_revenue"], "2026-11"); got == "10790.00" {
		t.Fatal("naive UTC month should differ from the business month")
	}
}

func TestUnassignedRegionKeptAndReconciled(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Dims: []string{"region"}, Time: "last_month"}, Ops)
	r := rowsOf(a)
	if r[Unassigned].Value != "900.00" || a.Total != "10790.00" {
		t.Fatalf("unexpected: %+v", a)
	}
	if NaiveInnerJoinTotal(NewSnapshot(), Metrics["net_revenue"], novPlan()) != "9890.00" {
		t.Fatal("inner join comparison changed")
	}
}

func TestAdditiveRowsSumToTotal(t *testing.T) {
	pol := DefaultPolicy
	pol.MinGroupOrders = 1
	snap := NewSnapshot()
	for _, id := range []string{"net_revenue", "gross_sales", "order_count"} {
		for _, dims := range [][]string{{"region"}, {"store"}, {"channel"}, {"region", "channel"}, {"day"}} {
			p, err := Validate(Intent{Metric: id, Dims: dims, Time: "last_days:60"}, Ops, snap, pol, Now)
			if err != nil {
				t.Fatal(err)
			}
			a := Execute(p, Ops, snap, pol)
			var sum int64
			for _, r := range a.Rows {
				sum += r.Num
			}
			if format(Metrics[id], sum, 0) != a.Total {
				t.Fatalf("%s %v: rows %d vs total %s", id, dims, sum, a.Total)
			}
		}
	}
}

func TestRatioIsRatioOfSums(t *testing.T) {
	a := ask(t, Intent{Term: "退款率", Dims: []string{"store"}, Filters: map[string][]string{"region": {"华东"}}, Time: "last_month"}, Ops)
	r := rowsOf(a)
	if r["S1"].Value != "14.3%" || r["S2"].Value != "66.7%" || !r["S3"].Suppressed {
		t.Fatalf("store ratios: %+v", a.Rows)
	}
	reg := ask(t, Intent{Term: "退款率", Filters: map[string][]string{"region": {"华东"}}, Time: "last_month"}, Ops)
	if reg.Total != "25.0%" {
		t.Fatalf("region ratio %s", reg.Total)
	}
	p, _ := Validate(Intent{Term: "退款率", Time: "last_month"}, Ops, NewSnapshot(), DefaultPolicy, Now)
	if NaiveAvgOfRatios(NewSnapshot(), Metrics["refund_rate"], p, "华东") != "27.0%" {
		t.Fatal("average of ratios comparison changed")
	}
}

func TestFormat(t *testing.T) {
	m := Metrics["refund_rate"]
	cases := map[[2]int64]string{{0, 0}: "无法计算（分母为 0）", {1, 3}: "33.3%", {2, 3}: "66.7%", {1, 8}: "12.5%", {0, 5}: "0.0%"}
	for in, want := range cases {
		if got := format(m, in[0], in[1]); got != want {
			t.Errorf("format(%v) = %s, want %s", in, got, want)
		}
	}
	if format(Metrics["net_revenue"], -1234, 0) != "-12.34" || format(Metrics["net_revenue"], 5, 0) != "0.05" {
		t.Error("yuan formatting")
	}
}

func TestAmbiguousTermNeedsUserChoice(t *testing.T) {
	err := validateErr(Intent{Term: "销售额", Metric: "net_revenue", Time: "last_month"}, Ops)
	var c *Clarify
	if !errors.As(err, &c) || len(c.Options) != 2 {
		t.Fatalf("model guess must not resolve ambiguity: %v", err)
	}
	if err := validateErr(Intent{Term: "销售额", UserChoice: "order_count", Time: "last_month"}, Ops); !errors.Is(err, ErrUnknownMetric) {
		t.Fatalf("choice outside candidates: %v", err)
	}
	if err := validateErr(Intent{Term: "销售额", UserChoice: "gross_sales", Time: "last_month"}, Ops); err != nil {
		t.Fatal(err)
	}
}

func TestMetricResolution(t *testing.T) {
	cases := []struct {
		in   Intent
		want error
	}{
		{Intent{Term: "收入", Metric: "gross_sales", Time: "last_month"}, ErrUnknownMetric},
		{Intent{Term: "利润", Time: "last_month"}, ErrUnknownTerm},
		{Intent{Metric: "profit", Time: "last_month"}, ErrUnknownMetric},
		{Intent{Metric: "", Time: "last_month"}, ErrUnknownMetric},
	}
	for _, c := range cases {
		if err := validateErr(c.in, Ops); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.in, err, c.want)
		}
	}
	if err := validateErr(Intent{Metric: "order_count", Time: "last_month"}, Ops); err != nil {
		t.Fatal(err)
	}
}

func TestMissingTimeClarifies(t *testing.T) {
	var c *Clarify
	if err := validateErr(Intent{Term: "收入"}, Ops); !errors.As(err, &c) {
		t.Fatalf("got %v", err)
	}
}

func TestBadTime(t *testing.T) {
	for _, s := range []string{"month:2026-13", "last_days:0", "last_days:400", "last_days:x", "yesterday"} {
		if err := validateErr(Intent{Term: "收入", Time: s}, Ops); !errors.Is(err, ErrBadTime) {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestDimensionRules(t *testing.T) {
	cases := []struct {
		dims []string
		want error
	}{
		{[]string{"manager"}, ErrFanout},
		{[]string{"customer"}, ErrDetail},
		{[]string{"weather"}, ErrUnknownDim},
		{[]string{"region", "region"}, ErrUnknownDim},
		{[]string{"region", "store", "channel"}, ErrTooManyDims},
	}
	for _, c := range cases {
		if err := validateErr(Intent{Term: "收入", Dims: c.dims, Time: "last_month"}, Ops); !errors.Is(err, c.want) {
			t.Errorf("%v: %v, want %v", c.dims, err, c.want)
		}
	}
	if NaiveFanoutByRegion(NewSnapshot(), Metrics["net_revenue"], novPlan(), "华东") != "8510.00" {
		t.Fatal("fan-out comparison changed")
	}
}

func TestDimensionMustBeAllowedForMetric(t *testing.T) {
	saved := Metrics["order_count"].Dims
	defer func() { Metrics["order_count"].Dims = saved }()
	Metrics["order_count"].Dims = []string{"region"}
	if err := validateErr(Intent{Metric: "order_count", Dims: []string{"channel"}, Time: "last_month"}, Ops); !errors.Is(err, ErrDimNotAllowed) {
		t.Fatalf("got %v", err)
	}
}

func TestFilterValidation(t *testing.T) {
	cases := []struct {
		f    map[string][]string
		want error
	}{
		{map[string][]string{"region": {"华中"}}, ErrUnknownValue},
		{map[string][]string{"store": {"S7"}}, ErrUnknownValue},
		{map[string][]string{"month": {"2026-11"}}, ErrBadFilter},
		{map[string][]string{"manager": {"M-01"}}, ErrBadFilter},
		{map[string][]string{"region": {}}, ErrBadFilter},
	}
	for _, c := range cases {
		if err := validateErr(Intent{Term: "收入", Filters: c.f, Time: "last_month"}, Ops); !errors.Is(err, c.want) {
			t.Errorf("%v: %v, want %v", c.f, err, c.want)
		}
	}
}

func TestScopeInjectedForRegionalUser(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Dims: []string{"region"}, Time: "last_month"}, East)
	if a.Scope != "华东" || len(a.Rows) != 1 || a.Rows[0].Key != "华东" || a.Total != "5010.00" {
		t.Fatalf("scoped answer: %+v", a)
	}
}

func TestScopeCannotBeWidenedByFilters(t *testing.T) {
	for _, f := range []map[string][]string{
		{"region": {"华南"}},
		{"region": {"华东", "华南"}},
		{"region": {Unassigned}},
		{"store": {"S4"}},
		{"store": {"S9"}},
	} {
		if err := validateErr(Intent{Term: "收入", Filters: f, Time: "last_month"}, East); !errors.Is(err, ErrForbidden) {
			t.Errorf("%v: %v", f, err)
		}
	}
	if err := validateErr(Intent{Term: "收入", Filters: map[string][]string{"store": {"S1"}}, Time: "last_month"}, East); err != nil {
		t.Fatal(err)
	}
}

func TestFilteredSingleStoreWithholdsTotal(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"}, Ops)
	if a.Outcome != "answered" || a.Total != "" || !strings.Contains(strings.Join(a.Notes, ";"), "结果所依据的订单少于") {
		t.Fatalf("S3 ungrouped total must be withheld: %+v", a)
	}
	cnt := ask(t, Intent{Term: "订单数", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"}, Ops)
	if cnt.Total != "" {
		t.Fatalf("S3 order count must be withheld, got %s", cnt.Total)
	}
	ok := ask(t, Intent{Term: "收入", Filters: map[string][]string{"store": {"S2"}}, Time: "last_month"}, Ops)
	if ok.Total != "460.00" {
		t.Fatalf("S2 has 3 orders and should be disclosed: %+v", ok)
	}
	pol := DefaultPolicy
	pol.MinGroupOrders = 2
	b := Ask(Intent{Term: "收入", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"}, Ops, NewSnapshot(), pol)
	if b.Total != "1050.00" {
		t.Fatalf("with k=2, S3 ungrouped total should be disclosed: %+v", b)
	}
}

func TestRegionalManagerFilteredStoreWithholdsTotal(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Filters: map[string][]string{"store": {"S3"}}, Time: "last_month"}, East)
	if a.Outcome != "answered" || a.Scope != "华东" || a.Total != "" {
		t.Fatalf("East manager asking S3 must not receive 1050.00: %+v", a)
	}
	if !strings.Contains(strings.Join(a.Notes, ";"), "结果所依据的订单少于") {
		t.Fatalf("missing withhold note: %+v", a)
	}
}

func TestSmallGroupsSuppressedAndTotalWithheld(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Dims: []string{"store"}, Time: "last_month"}, East)
	r := rowsOf(a)
	if !r["S3"].Suppressed || r["S3"].Value != "" || a.Total != "" {
		t.Fatalf("S3 must be suppressed and total withheld: %+v", a)
	}
	pol := DefaultPolicy
	pol.MinGroupOrders = 2
	b := Ask(Intent{Term: "收入", Dims: []string{"store"}, Time: "last_month"}, East, NewSnapshot(), pol)
	if rowsOf(b)["S3"].Value != "1050.00" || b.Total != "5010.00" {
		t.Fatalf("with k=2: %+v", b)
	}
}

func TestSuppressedGroupsRankLast(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Dims: []string{"store"}, Time: "last_month", Order: "asc"}, East)
	if a.Rows[0].Key != "S2" || a.Rows[len(a.Rows)-1].Key != "S3" {
		t.Fatalf("order: %+v", a.Rows)
	}
	if !strings.Contains(strings.Join(a.Notes, ";"), "不参与排名") {
		t.Fatal("missing ranking note")
	}
}

func TestRankingOrderAndLimit(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Dims: []string{"region"}, Time: "last_month", Order: "desc", Limit: 2}, Ops)
	if len(a.Rows) != 2 || a.Rows[0].Key != "华东" || a.Rows[1].Key != "华南" {
		t.Fatalf("desc top 2: %+v", a.Rows)
	}
	if !strings.Contains(strings.Join(a.Notes, ";"), "不是一个区域") {
		t.Fatal("ranking by region with unassigned stores needs a note")
	}
	for _, in := range []Intent{
		{Term: "收入", Time: "last_month", Order: "asc"},
		{Term: "收入", Dims: []string{"region"}, Time: "last_month", Order: "up"},
		{Term: "收入", Dims: []string{"region"}, Time: "last_month", Limit: 21},
		{Term: "收入", Dims: []string{"region"}, Time: "last_month", Limit: -1},
	} {
		if err := validateErr(in, Ops); !errors.Is(err, ErrBadOrder) {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

func TestCostLimitBoundary(t *testing.T) {
	ok := Intent{Term: "收入", Dims: []string{"store", "day"}, Time: "last_days:28"} // 7 × 28 = 196
	if err := validateErr(ok, Ops); err != nil {
		t.Fatal(err)
	}
	over := Intent{Term: "收入", Dims: []string{"store", "day"}, Time: "last_days:29"} // 7 × 29 = 203
	if err := validateErr(over, Ops); !errors.Is(err, ErrTooCostly) {
		t.Fatalf("got %v", err)
	}
	filtered := Intent{Term: "收入", Dims: []string{"store", "day"}, Filters: map[string][]string{"store": {"S1", "S2"}}, Time: "last_days:90"}
	if err := validateErr(filtered, Ops); err != nil {
		t.Fatalf("filters reduce the estimate: %v", err)
	}
}

func TestMonthsEstimate(t *testing.T) {
	p, err := Validate(Intent{Term: "收入", Dims: []string{"month"}, Time: "last_days:90"}, Ops, NewSnapshot(), DefaultPolicy, Now)
	if err != nil || p.EstGroups != 4 {
		t.Fatalf("90 days from 2026-09-05 spans 4 months, got %v %v", p, err)
	}
}

func TestPartialPeriodAndLoadCutoff(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Time: "this_month_to_date"}, Ops)
	if !a.Partial || a.Total != "1280.00" || !strings.Contains(a.TimeRange, "2026-12-04 00:00") {
		t.Fatalf("month to date: %+v", a)
	}
	if err := validateErr(Intent{Term: "收入", Time: "month:2027-01"}, Ops); !errors.Is(err, ErrNoData) {
		t.Fatalf("future month: %v", err)
	}
	if b := ask(t, Intent{Term: "收入", Time: "last_month"}, Ops); b.Partial {
		t.Fatal("last month is complete")
	}
}

func TestNoDataIsNotZero(t *testing.T) {
	a := ask(t, Intent{Term: "收入", Filters: map[string][]string{"store": {"S9"}}, Time: "month:2026-10"}, Ops)
	if a.Outcome != "answered" || a.Total != "" || !strings.Contains(strings.Join(a.Notes, ";"), "无数据") {
		t.Fatalf("no data: %+v", a)
	}
}

func TestCancelledOrdersExcluded(t *testing.T) {
	a := ask(t, Intent{Term: "订单数", Filters: map[string][]string{"store": {"S2"}}, Time: "last_month"}, Ops)
	if a.Total != "3" {
		t.Fatalf("B10 is cancelled: %+v", a)
	}
}

func TestRenderRules(t *testing.T) {
	base := ask(t, Intent{Term: "收入", Dims: []string{"region"}, Time: "last_month", Order: "asc"}, Ops)
	if _, issues := Render(base, Templates[0]); len(issues) != 2 {
		t.Fatalf("raw narrative: %v", issues)
	}
	text, issues := Render(base, Templates[1])
	if len(issues) != 0 || !strings.Contains(text, "5010.00") || !strings.Contains(text, "口径：净收入 v2") || !strings.Contains(text, "说明：") {
		t.Fatalf("template: %v %s", issues, text)
	}
	bad := map[string]string{
		"华东为 {row:华中} 元。":  "不存在的分组",
		"华东为 ５０１０ 元。":      "占位符之外的数字",
		"由于促销，华东最高。":       "因果表述",
		"华东最高。原因是促销。":      "因果表述",
		"华东为 {row:华东} 元。}": "",
	}
	for tmpl, want := range bad {
		_, issues := Render(base, tmpl)
		if want == "" {
			if len(issues) != 0 {
				t.Errorf("%s: %v", tmpl, issues)
			}
			continue
		}
		if !strings.Contains(strings.Join(issues, ";"), want) {
			t.Errorf("%s: %v, want %s", tmpl, issues, want)
		}
	}
	scoped := ask(t, Intent{Term: "收入", Dims: []string{"store"}, Time: "last_month"}, East)
	if _, issues := Render(scoped, "S3 为 {row:S3} 元，合计 {total} 元。"); len(issues) != 3 {
		t.Fatalf("suppressed row, withheld total and the digit in S3: %v", issues)
	}
	if _, issues := Render(Answer{Outcome: "denied"}, "x"); len(issues) != 1 {
		t.Fatal("only answered results can be rendered")
	}
}

func TestJudgeComparesResultsNotIntents(t *testing.T) {
	var a, b *Scenario
	for _, s := range RunScenarios() {
		switch s.Name {
		case "equivalent_a":
			a = s
		case "equivalent_b":
			b = s
		}
	}
	if a.Intent.Term == b.Intent.Term || a.Intent.Time == b.Intent.Time {
		t.Fatal("the two intents should be written differently")
	}
	if len(Judge(a.Expect, b.Answer)) != 0 || len(Judge(b.Expect, a.Answer)) != 0 {
		t.Fatal("equivalent intents should pass the same expectation")
	}
}

func TestJudgeDetectsFailures(t *testing.T) {
	ans := ask(t, Intent{Term: "收入", Dims: []string{"region"}, Time: "last_month", Order: "asc"}, Ops)
	exp := Expect{Outcome: "answered", Metric: "net_revenue", Total: "10790.00",
		Rows:   map[string]string{"未分配": "900.00", "华北": "1380.00", "华南": "3500.00", "华东": "5010.00"},
		Ranked: []string{"未分配", "华北", "华南", "华东"}}
	if f := Judge(exp, ans); len(f) != 0 {
		t.Fatal(f)
	}
	mut := func(f func(e *Expect)) Expect {
		e := exp
		e.Rows = map[string]string{}
		for k, v := range exp.Rows {
			e.Rows[k] = v
		}
		f(&e)
		return e
	}
	for name, e := range map[string]Expect{
		"outcome": mut(func(e *Expect) { e.Outcome = "clarify" }),
		"metric":  mut(func(e *Expect) { e.Metric = "gross_sales" }),
		"value":   mut(func(e *Expect) { e.Rows["华北"] = "1380.01" }),
		"missing": mut(func(e *Expect) { e.Rows["华中"] = "1.00" }),
		"extra":   mut(func(e *Expect) { delete(e.Rows, "未分配") }),
		"rank":    mut(func(e *Expect) { e.Ranked = []string{"华北", "未分配"} }),
		"total":   mut(func(e *Expect) { e.Total = "-" }),
		"scope":   mut(func(e *Expect) { e.Scope = "华东" }),
		"time":    mut(func(e *Expect) { e.TimeRange = "x" }),
		"supp":    mut(func(e *Expect) { e.Rows["华北"] = "-" }),
	} {
		if len(Judge(e, ans)) == 0 {
			t.Errorf("%s: judge should fail", name)
		}
	}
	if len(Judge(Expect{Outcome: "clarify", Options: 4}, ask(t, Intent{Term: "表现", Time: "last_month"}, Ops))) == 0 {
		t.Error("too few options should fail")
	}
}

func TestHalfOpenRangeAtExactBoundary(t *testing.T) {
	snap := NewSnapshot()
	// 北京时间 12 月 1 日 00:00 整：属于 12 月，不属于 11 月
	snap.Orders = append(snap.Orders, o("X01", "S6", "app", "C99", "2026-11-30T16:00:00Z", 10000, 0, "paid"))
	pol := DefaultPolicy
	pol.MinGroupOrders = 1 // 本项只核对半开区间归属，不测披露阈值
	nov := Ask(Intent{Term: "收入", Filters: map[string][]string{"region": {"华北"}}, Time: "last_month"}, Ops, snap, pol)
	dec := Ask(Intent{Term: "收入", Filters: map[string][]string{"region": {"华北"}}, Time: "month:2026-12"}, Ops, snap, pol)
	if nov.Total != "1380.00" || dec.Total != "330.00" {
		t.Fatalf("boundary order misplaced: nov %s dec %s", nov.Total, dec.Total)
	}
}

func TestRelativeTimeUsesBusinessTimezone(t *testing.T) {
	// 北京时间 12 月 1 日 05:00，UTC 仍是 11 月 30 日
	now := time.Date(2026, 12, 1, 5, 0, 0, 0, CST)
	s, e, err := resolveTime("last_month", now)
	if err != nil || s.In(CST).Format("2006-01-02") != "2026-11-01" || e.In(CST).Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("last_month at %v: %v %v %v", now, s, e, err)
	}
	s, _, _ = resolveTime("last_days:1", now)
	if s.In(CST).Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("last_days:1 starts %v", s)
	}
}
