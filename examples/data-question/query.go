package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Intent 是模型提出的查询意图（结构化输出）。它只是提议：
// 指标、维度、过滤值、时间与权限都要经过 Validate 的系统校验，才会生成可执行的 Plan。
type Intent struct {
	Term       string              `json:"term"`                  // 用户原话中的指标说法
	Metric     string              `json:"metric,omitempty"`      // 模型猜测的指标标识，仅作参考
	UserChoice string              `json:"user_choice,omitempty"` // 用户在澄清中选定的指标标识
	Dims       []string            `json:"dims,omitempty"`
	Filters    map[string][]string `json:"filters,omitempty"`
	Time       string              `json:"time"`            // last_month | this_month_to_date | month:YYYY-MM | last_days:N
	Order      string              `json:"order,omitempty"` // asc | desc
	Limit      int                 `json:"limit,omitempty"`
}

// Principal 是发起问数的用户。Regions 为空表示可见全部区域（含未分配门店）。
type Principal struct {
	Name    string
	Regions []string
}

func (p Principal) All() bool { return len(p.Regions) == 0 }

func (p Principal) Sees(region string) bool {
	if p.All() {
		return true
	}
	for _, r := range p.Regions {
		if r == region && region != "" {
			return true
		}
	}
	return false
}

// Policy 是问数的资源与披露上限。
type Policy struct {
	MaxDims        int // 分组维度上限
	MaxGroups      int // 预估分组数上限
	MaxLimit       int // 排名返回条数上限
	MinGroupOrders int // 分组内订单少于此数时不披露数值
}

var DefaultPolicy = Policy{MaxDims: 2, MaxGroups: 200, MaxLimit: 20, MinGroupOrders: 3}

var (
	ErrUnknownMetric = errors.New("unknown_metric")
	ErrUnknownTerm   = errors.New("unknown_term")
	ErrUnknownDim    = errors.New("unknown_dimension")
	ErrDimNotAllowed = errors.New("dimension_not_allowed")
	ErrDetail        = errors.New("detail_dimension")
	ErrFanout        = errors.New("fanout_dimension")
	ErrTooManyDims   = errors.New("too_many_dimensions")
	ErrBadFilter     = errors.New("bad_filter")
	ErrUnknownValue  = errors.New("unknown_value")
	ErrForbidden     = errors.New("forbidden_scope")
	ErrBadTime       = errors.New("bad_time")
	ErrNoData        = errors.New("no_complete_data")
	ErrTooCostly     = errors.New("too_costly")
	ErrBadOrder      = errors.New("bad_order")
)

// Clarify 表示需要用户补充信息，系统不替用户做选择。
type Clarify struct {
	Question string
	Options  []string
}

func (c *Clarify) Error() string { return "clarify: " + c.Question }

// Plan 是通过系统校验、可以执行的查询。
type Plan struct {
	Metric    *Metric
	Dims      []string
	Filters   map[string][]string
	Start     time.Time // 北京时间，含
	End       time.Time // 北京时间，不含
	Partial   bool      // 请求范围晚于数据加载时刻，已截断
	Scope     []string  // 注入的区域范围；空表示全部
	Order     string
	Limit     int
	EstGroups int
	Notes     []string
}

// Validate 依次做七项系统校验：指标、维度、过滤、时间、权限、代价、排序。
func Validate(in Intent, who Principal, snap *Snapshot, pol Policy, now time.Time) (*Plan, error) {
	m, err := resolveMetric(in)
	if err != nil {
		return nil, err
	}
	p := &Plan{Metric: m, Filters: map[string][]string{}}

	// 维度
	if len(in.Dims) > pol.MaxDims {
		return nil, fmt.Errorf("%w: %d > %d", ErrTooManyDims, len(in.Dims), pol.MaxDims)
	}
	seen := map[string]bool{}
	for _, d := range in.Dims {
		dim, ok := Dimensions[d]
		switch {
		case !ok:
			return nil, fmt.Errorf("%w: %s", ErrUnknownDim, d)
		case dim.Detail:
			return nil, fmt.Errorf("%w: %s", ErrDetail, d)
		case dim.Relation == "one_to_many":
			return nil, fmt.Errorf("%w: %s", ErrFanout, d)
		case !contains(m.Dims, d):
			return nil, fmt.Errorf("%w: %s for %s", ErrDimNotAllowed, d, m.ID)
		case seen[d]:
			return nil, fmt.Errorf("%w: duplicate %s", ErrUnknownDim, d)
		}
		seen[d] = true
		p.Dims = append(p.Dims, d)
	}

	// 过滤：只接受可过滤维度和快照中存在的取值；不存在的取值报错，而不是返回 0
	keys := make([]string, 0, len(in.Filters))
	for k := range in.Filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		dim, ok := Dimensions[k]
		if !ok || !dim.Filter {
			return nil, fmt.Errorf("%w: %s", ErrBadFilter, k)
		}
		vals := in.Filters[k]
		if len(vals) == 0 {
			return nil, fmt.Errorf("%w: empty %s", ErrBadFilter, k)
		}
		dom := domain(snap, k)
		for _, v := range vals {
			if !dom[v] {
				return nil, fmt.Errorf("%w: %s=%s", ErrUnknownValue, k, v)
			}
		}
		p.Filters[k] = append([]string(nil), vals...)
	}

	// 时间：缺失时追问；按北京时间解析；晚于数据加载时刻的部分截断并标注
	if in.Time == "" {
		return nil, &Clarify{Question: "请确认时间范围", Options: []string{"上个月", "本月至今", "指定月份"}}
	}
	start, end, err := resolveTime(in.Time, now)
	if err != nil {
		return nil, err
	}
	if !start.Before(snap.LoadedThrough) {
		return nil, fmt.Errorf("%w: data loaded through %s", ErrNoData, snap.LoadedThrough.In(CST).Format("2006-01-02 15:04"))
	}
	if end.After(snap.LoadedThrough) {
		end = snap.LoadedThrough
		p.Partial = true
		p.Notes = append(p.Notes, "数据截至 "+end.In(CST).Format("2006-01-02 15:04")+"（北京时间），本期尚未结束或尚未加载完整")
	}
	p.Start, p.End = start, end

	// 权限：显式过滤超出范围时拒绝；未指定时注入用户可见范围
	if !who.All() {
		for _, r := range p.Filters["region"] {
			if !who.Sees(r) {
				return nil, fmt.Errorf("%w: region %s", ErrForbidden, r)
			}
		}
		for _, s := range p.Filters["store"] {
			if !who.Sees(snap.Stores[s].Region) {
				return nil, fmt.Errorf("%w: store %s", ErrForbidden, s)
			}
		}
		p.Scope = append([]string(nil), who.Regions...)
		sort.Strings(p.Scope)
		p.Notes = append(p.Notes, "结果限于可见区域："+strings.Join(p.Scope, "、"))
	}

	// 代价：按维度取值数与时间桶数预估分组数
	p.EstGroups = estimateGroups(p, snap)
	if p.EstGroups > pol.MaxGroups {
		return nil, fmt.Errorf("%w: estimated %d groups > %d", ErrTooCostly, p.EstGroups, pol.MaxGroups)
	}

	// 排序与条数
	switch in.Order {
	case "", "asc", "desc":
	default:
		return nil, fmt.Errorf("%w: %s", ErrBadOrder, in.Order)
	}
	if in.Order != "" && len(p.Dims) == 0 {
		return nil, fmt.Errorf("%w: ranking needs a dimension", ErrBadOrder)
	}
	if in.Limit < 0 || in.Limit > pol.MaxLimit {
		return nil, fmt.Errorf("%w: limit %d", ErrBadOrder, in.Limit)
	}
	p.Order, p.Limit = in.Order, in.Limit
	return p, nil
}

// resolveMetric：术语有多个候选时只接受用户的选择，模型的猜测不算数。
func resolveMetric(in Intent) (*Metric, error) {
	if in.Term == "" {
		if m, ok := Metrics[in.Metric]; ok {
			return m, nil
		}
		return nil, fmt.Errorf("%w: %q", ErrUnknownMetric, in.Metric)
	}
	cands, ok := Glossary[in.Term]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownTerm, in.Term)
	}
	if len(cands) == 1 {
		if in.Metric != "" && in.Metric != cands[0] {
			return nil, fmt.Errorf("%w: %q is not %q", ErrUnknownMetric, in.Metric, in.Term)
		}
		return Metrics[cands[0]], nil
	}
	if in.UserChoice != "" {
		if !contains(cands, in.UserChoice) {
			return nil, fmt.Errorf("%w: %q not a candidate of %q", ErrUnknownMetric, in.UserChoice, in.Term)
		}
		return Metrics[in.UserChoice], nil
	}
	opts := make([]string, 0, len(cands))
	for _, c := range cands {
		m := Metrics[c]
		opts = append(opts, m.ID+"（"+m.Name+"："+m.Definition+"）")
	}
	return nil, &Clarify{Question: "“" + in.Term + "”对应多个指标，请选择", Options: opts}
}

func resolveTime(s string, now time.Time) (time.Time, time.Time, error) {
	n := now.In(CST)
	monthStart := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, CST)
	switch {
	case s == "last_month":
		return monthStart.AddDate(0, -1, 0), monthStart, nil
	case s == "this_month_to_date":
		return monthStart, n, nil
	case strings.HasPrefix(s, "month:"):
		t, err := time.ParseInLocation("2006-01", strings.TrimPrefix(s, "month:"), CST)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("%w: %s", ErrBadTime, s)
		}
		return t, t.AddDate(0, 1, 0), nil
	case strings.HasPrefix(s, "last_days:"):
		k, err := strconv.Atoi(strings.TrimPrefix(s, "last_days:"))
		if err != nil || k <= 0 || k > 366 {
			return time.Time{}, time.Time{}, fmt.Errorf("%w: %s", ErrBadTime, s)
		}
		today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, CST)
		return today.AddDate(0, 0, -k), today, nil
	}
	return time.Time{}, time.Time{}, fmt.Errorf("%w: %s", ErrBadTime, s)
}

// domain 返回某个可过滤维度在快照中的全部取值。
func domain(snap *Snapshot, dim string) map[string]bool {
	d := map[string]bool{}
	switch dim {
	case "region":
		for _, s := range snap.Stores {
			d[regionOf(s)] = true
		}
	case "store":
		for id := range snap.Stores {
			d[id] = true
		}
	case "channel":
		for _, o := range snap.Orders {
			d[o.Channel] = true
		}
	}
	return d
}

func regionOf(s Store) string {
	if s.Region == "" {
		return Unassigned
	}
	return s.Region
}

func estimateGroups(p *Plan, snap *Snapshot) int {
	g := 1
	for _, d := range p.Dims {
		switch d {
		case "month":
			g *= monthsBetween(p.Start, p.End)
		case "day":
			g *= int((p.End.Sub(p.Start) + 24*time.Hour - 1) / (24 * time.Hour))
		default:
			if vals, ok := p.Filters[d]; ok {
				g *= len(vals)
			} else {
				g *= len(domain(snap, d))
			}
		}
	}
	return g
}

func monthsBetween(a, b time.Time) int {
	a, b = a.In(CST), b.In(CST)
	n := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.After(time.Date(b.Year(), b.Month(), 1, 0, 0, 0, 0, CST)) {
		n++
	}
	return n
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
