package main

import (
	"regexp"
	"strings"
)

// 结果说明由模型起草成模板，数字由系统按结果填入。Render 对模板做三项检查：
// 1. 占位符之外不得出现数字（数字只能来自执行结果）；
// 2. 占位符必须指向存在且已披露的分组；
// 3. 含因果措辞的句子必须以“假设：”开头，表示尚待验证。
// 通过后，系统在末尾追加口径、快照与时间范围。

var (
	placeholder = regexp.MustCompile(`\{(total|time|metric|row:[^{}]+)\}`)
	digit       = regexp.MustCompile(`[0-9０-９]`)
	causal      = []string{"导致", "因为", "由于", "原因是", "造成", "归因于"}
)

func Render(a Answer, tmpl string) (string, []string) {
	var issues []string
	if a.Outcome != "answered" {
		return "", []string{"只有已执行的结果才能生成说明"}
	}
	if digit.MatchString(placeholder.ReplaceAllString(tmpl, "")) {
		issues = append(issues, "模板中出现了占位符之外的数字")
	}
	rows := map[string]Row{}
	for _, r := range a.Rows {
		rows[r.Key] = r
	}
	out := placeholder.ReplaceAllStringFunc(tmpl, func(ph string) string {
		name := ph[1 : len(ph)-1]
		switch {
		case name == "total":
			if a.Total == "" {
				issues = append(issues, "结果没有可披露的总计")
			}
			return a.Total
		case name == "time":
			return a.TimeRange
		case name == "metric":
			m := Metrics[a.Metric]
			return m.Name
		default:
			key := strings.TrimPrefix(name, "row:")
			r, ok := rows[key]
			if !ok {
				issues = append(issues, "引用了不存在的分组："+key)
				return ph
			}
			if r.Suppressed {
				issues = append(issues, "引用了不披露数值的分组："+key)
				return ph
			}
			return r.Value
		}
	})
	for _, s := range sentences(tmpl) {
		if strings.HasPrefix(s, "假设：") {
			continue
		}
		for _, w := range causal {
			if strings.Contains(s, w) {
				issues = append(issues, "因果表述未标为假设："+s)
				break
			}
		}
	}
	if len(issues) > 0 {
		return "", issues
	}
	m := Metrics[a.Metric]
	out += "\n口径：" + m.Name + " " + a.Version + "，" + a.Definition + "；快照 " + a.Snapshot + "；" + a.TimeRange
	if a.Scope != "" {
		out += "；范围 " + a.Scope
	}
	for _, n := range a.Notes {
		out += "\n说明：" + n
	}
	return out, nil
}

func sentences(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("。；！？\n", r) }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
