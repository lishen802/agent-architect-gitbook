package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Row 是一个分组的结果。Value 是展示值（元、笔数或百分比）；被抑制的分组不给出数值。
type Row struct {
	Key        string `json:"key"`
	Value      string `json:"value,omitempty"`
	Orders     int    `json:"-"`
	Num        int64  `json:"-"`
	Den        int64  `json:"-"`
	Suppressed bool   `json:"suppressed,omitempty"`
}

// Answer 是返回给用户的结果信封：数值之外还带口径、快照、时间范围、范围与说明。
type Answer struct {
	Outcome    string              `json:"outcome"` // answered | clarify | denied | invalid | over_limit
	Reason     string              `json:"reason,omitempty"`
	Question   string              `json:"question,omitempty"`
	Options    []string            `json:"options,omitempty"`
	Metric     string              `json:"metric,omitempty"`
	Version    string              `json:"version,omitempty"`
	Definition string              `json:"definition,omitempty"`
	Snapshot   string              `json:"snapshot,omitempty"`
	TimeRange  string              `json:"time_range,omitempty"`
	Partial    bool                `json:"partial,omitempty"`
	Scope      string              `json:"scope,omitempty"`
	Dims       []string            `json:"dims,omitempty"`
	Filters    map[string][]string `json:"filters,omitempty"`
	Rows       []Row               `json:"rows,omitempty"`
	Total      string              `json:"total,omitempty"`
	Notes      []string            `json:"notes,omitempty"`
}

// Ask 是完整的一次问数：系统校验，通过后执行。
func Ask(in Intent, who Principal, snap *Snapshot, pol Policy) Answer {
	p, err := Validate(in, who, snap, pol, Now)
	if err != nil {
		return refusal(err)
	}
	return Execute(p, who, snap, pol)
}

func refusal(err error) Answer {
	if c, ok := err.(*Clarify); ok {
		return Answer{Outcome: "clarify", Question: c.Question, Options: c.Options}
	}
	a := Answer{Reason: err.Error()}
	switch {
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrDetail):
		a.Outcome = "denied"
	case errors.Is(err, ErrTooCostly):
		a.Outcome = "over_limit"
	default:
		a.Outcome = "invalid"
	}
	return a
}

// visible 是权限过滤：在聚合之前按用户范围去掉不可见的行。
func visible(o Order, who Principal, snap *Snapshot) bool {
	if who.All() {
		return true
	}
	return who.Sees(snap.Stores[o.Store].Region)
}

func dimValue(o Order, d string, snap *Snapshot) string {
	switch d {
	case "region":
		return regionOf(snap.Stores[o.Store])
	case "store":
		return o.Store
	case "channel":
		return o.Channel
	case "month":
		return o.At.In(CST).Format("2006-01")
	case "day":
		return o.At.In(CST).Format("2006-01-02")
	}
	panic("dimension not executable: " + d)
}

// Execute 在固定快照上计算结果。金额与计数用整数累计，比率在分组内先累计分子分母再相除。
func Execute(p *Plan, who Principal, snap *Snapshot, pol Policy) Answer {
	m := p.Metric
	groups := map[string]*Row{}
	total := &Row{}
	for _, o := range snap.Orders {
		at := o.At.In(CST)
		if at.Before(p.Start) || !at.Before(p.End) {
			continue
		}
		if !m.Include(o) || !visible(o, who, snap) || !matches(o, p.Filters, snap) {
			continue
		}
		parts := make([]string, len(p.Dims))
		for i, d := range p.Dims {
			parts[i] = dimValue(o, d, snap)
		}
		key := strings.Join(parts, " / ")
		r := groups[key]
		if r == nil {
			r = &Row{Key: key}
			groups[key] = r
		}
		for _, x := range []*Row{r, total} {
			x.Orders++
			x.Num += m.Num(o)
			if m.Ratio {
				x.Den += m.Den(o)
			}
		}
	}

	a := Answer{
		Outcome: "answered", Metric: m.ID, Version: m.Version, Definition: m.Definition,
		Snapshot: snap.ID, Partial: p.Partial, Dims: p.Dims, Notes: append([]string(nil), p.Notes...),
		TimeRange: p.Start.In(CST).Format("2006-01-02 15:04") + " 至 " + p.End.In(CST).Format("2006-01-02 15:04") + "（北京时间，含起点不含终点）",
	}
	if len(p.Filters) > 0 {
		a.Filters = p.Filters
	}
	if len(p.Scope) > 0 {
		a.Scope = strings.Join(p.Scope, "、")
	}
	if total.Orders == 0 {
		a.Notes = append(a.Notes, "所选范围内没有订单；这表示无数据，不等同于数值为 0")
		return a
	}

	rows := make([]Row, 0, len(groups))
	suppressed := 0
	for _, r := range groups {
		if len(p.Dims) > 0 && r.Orders < pol.MinGroupOrders {
			r.Suppressed = true
			suppressed++
		} else {
			r.Value = format(m, r.Num, r.Den)
		}
		rows = append(rows, *r)
	}
	sortRows(rows, p.Order)
	if p.Limit > 0 && len(rows) > p.Limit {
		rows = rows[:p.Limit]
	}
	if len(p.Dims) > 0 {
		a.Rows = rows
	}
	if suppressed > 0 {
		a.Notes = append(a.Notes, fmt.Sprintf("%d 个分组订单少于 %d 笔，不披露数值；总计同时不单独给出，避免相减推出", suppressed, pol.MinGroupOrders))
	} else if total.Orders < pol.MinGroupOrders {
		a.Notes = append(a.Notes, fmt.Sprintf("结果所依据的订单少于 %d 笔，不披露数值", pol.MinGroupOrders))
	} else {
		a.Total = format(m, total.Num, total.Den)
	}
	if p.Order != "" && contains(p.Dims, "region") && groups[Unassigned] != nil {
		a.Notes = append(a.Notes, "“"+Unassigned+"”是区域为空的门店，不是一个区域；比较区域时请单独看待")
	}
	if p.Order != "" && suppressed > 0 {
		a.Notes = append(a.Notes, "被抑制的分组不参与排名")
	}
	return a
}

func matches(o Order, filters map[string][]string, snap *Snapshot) bool {
	for k, vals := range filters {
		if !contains(vals, dimValue(o, k, snap)) {
			return false
		}
	}
	return true
}

// sortRows：排名时被抑制的分组排在最后；其余按数值，数值相同按分组名。
func sortRows(rows []Row, order string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if order == "" {
			return a.Key < b.Key
		}
		if a.Suppressed != b.Suppressed {
			return !a.Suppressed
		}
		// 比较 a.Num/a.Den 与 b.Num/b.Den 时交叉相乘，避免浮点误差
		an, ad, bn, bd := a.Num, a.Den, b.Num, b.Den
		if ad == 0 {
			ad = 1
		}
		if bd == 0 {
			bd = 1
		}
		l, r := an*bd, bn*ad
		if l == r {
			return a.Key < b.Key
		}
		if order == "asc" {
			return l < r
		}
		return l > r
	})
}

func format(m *Metric, num, den int64) string {
	switch m.Unit {
	case "yuan":
		sign := ""
		if num < 0 {
			sign, num = "-", -num
		}
		return fmt.Sprintf("%s%d.%02d", sign, num/100, num%100)
	case "count":
		return fmt.Sprintf("%d", num)
	case "ratio":
		if den == 0 {
			return "无法计算（分母为 0）"
		}
		// 四舍五入到 0.1 个百分点，用整数运算
		t := (num*2000 + den) / (2 * den)
		return fmt.Sprintf("%d.%d%%", t/10, t%10)
	}
	panic("unknown unit " + m.Unit)
}
