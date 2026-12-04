package main

import "fmt"

// Expect 是一条验收样例的期望。判定比较的是结果，而不是查询文本：
// 不同的意图只要在同一快照上得到同样的口径与数值，就同样算对。
type Expect struct {
	Outcome   string            `json:"outcome"`
	Metric    string            `json:"metric,omitempty"`
	TimeRange string            `json:"time_range,omitempty"`
	Rows      map[string]string `json:"rows,omitempty"`   // 分组名 → 展示值；"-" 表示应被抑制
	Ranked    []string          `json:"ranked,omitempty"` // 要求的分组顺序；为空时不检查顺序
	Total     string            `json:"total,omitempty"`  // "-" 表示不应给出总计
	Scope     string            `json:"scope,omitempty"`
	Options   int               `json:"options,omitempty"` // 澄清时至少给出的选项数
}

// Judge 返回不符合期望的各项；为空表示通过。
func Judge(e Expect, a Answer) []string {
	var bad []string
	if a.Outcome != e.Outcome {
		return []string{fmt.Sprintf("outcome %s, want %s", a.Outcome, e.Outcome)}
	}
	if e.Outcome == "clarify" && len(a.Options) < e.Options {
		bad = append(bad, fmt.Sprintf("options %d < %d", len(a.Options), e.Options))
	}
	if e.Outcome != "answered" {
		return bad
	}
	if a.Metric != e.Metric {
		bad = append(bad, "metric "+a.Metric+", want "+e.Metric)
	}
	if e.TimeRange != "" && a.TimeRange != e.TimeRange {
		bad = append(bad, "time_range "+a.TimeRange)
	}
	if a.Scope != e.Scope {
		bad = append(bad, "scope "+a.Scope+", want "+e.Scope)
	}
	switch e.Total {
	case "":
	case "-":
		if a.Total != "" {
			bad = append(bad, "total disclosed: "+a.Total)
		}
	default:
		if a.Total != e.Total {
			bad = append(bad, "total "+a.Total+", want "+e.Total)
		}
	}
	if e.Rows != nil {
		got := map[string]Row{}
		for _, r := range a.Rows {
			got[r.Key] = r
		}
		if len(got) != len(e.Rows) {
			bad = append(bad, fmt.Sprintf("rows %d, want %d", len(got), len(e.Rows)))
		}
		for k, v := range e.Rows {
			r, ok := got[k]
			switch {
			case !ok:
				bad = append(bad, "missing row "+k)
			case v == "-" && !r.Suppressed:
				bad = append(bad, "row "+k+" should be suppressed")
			case v != "-" && r.Value != v:
				bad = append(bad, "row "+k+" = "+r.Value+", want "+v)
			}
		}
	}
	if len(e.Ranked) > 0 {
		for i, k := range e.Ranked {
			if i >= len(a.Rows) || a.Rows[i].Key != k {
				bad = append(bad, fmt.Sprintf("rank %d should be %s", i+1, k))
				break
			}
		}
	}
	return bad
}
