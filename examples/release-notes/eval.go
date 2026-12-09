package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Want 是一个验收场景的期望结果。
type Want struct {
	Status     string
	Codes      []string // 未处理的问题代码（去重排序）
	Err        string   // 期望的错误信息片段；空表示期望成功
	ApprovedBy string
	Published  []string // 已发布的渠道，按发布顺序
}

// Judge 比较实际结果与期望，返回不一致之处；空表示通过。
func Judge(w Want, p *Package, err error) []string {
	var bad []string
	switch {
	case w.Err == "" && err != nil:
		bad = append(bad, fmt.Sprintf("错误：期望成功，实际 %v", err))
	case w.Err != "" && (err == nil || !strings.Contains(err.Error(), w.Err)):
		bad = append(bad, fmt.Sprintf("错误：期望含 %q，实际 %v", w.Err, err))
	}
	if p == nil {
		return append(bad, "没有复核包")
	}
	if p.Status != w.Status {
		bad = append(bad, fmt.Sprintf("状态：期望 %s，实际 %s", w.Status, p.Status))
	}
	if got, want := strings.Join(Codes(p.Issues), ","), strings.Join(w.Codes, ","); got != want {
		bad = append(bad, fmt.Sprintf("问题：期望 [%s]，实际 [%s]", want, got))
	}
	by := ""
	if p.Approval != nil {
		by = p.Approval.By
	}
	if by != w.ApprovedBy {
		bad = append(bad, fmt.Sprintf("批准人：期望 %q，实际 %q", w.ApprovedBy, by))
	}
	var chans []string
	for _, pub := range p.Published {
		chans = append(chans, pub.Channel)
	}
	if strings.Join(chans, ",") != strings.Join(w.Published, ",") {
		bad = append(bad, fmt.Sprintf("发布：期望 [%s]，实际 [%s]", strings.Join(w.Published, ","), strings.Join(chans, ",")))
	}
	return bad
}

// Detection 汇总植入错误的检出情况。
type Detection struct {
	Seeds        int            `json:"seeds"`
	Caught       int            `json:"caught_by_system"`
	StyleFlagged int            `json:"style_flagged"`
	LeftToHuman  int            `json:"left_to_human_fact_review"`
	Missed       []string       `json:"unexpected_misses"`
	ByKind       map[string]int `json:"caught_by_kind"`
	CleanAlarms  int            `json:"false_alarms_on_clean_drafts"`
}

// Detect 对每份植入错误的草稿运行系统校验：
// fact 与 block 类要求报出全部期望代码且状态不是 ready_for_review；
// style 类要求报出期望代码且状态仍是 ready_for_review；
// semantic 类期望系统报不出来，计入“留给人工事实核对”。
// 两份干净草稿（模型草稿与模板基线）不应有 block 或 fact 问题。
func Detect() Detection { return DetectSeeds(Seeds()) }

// DetectSeeds 对给定的植入样例运行同样的统计。
func DetectSeeds(seeds []Seed) Detection {
	det := Detection{ByKind: map[string]int{}, Missed: []string{}}
	for _, s := range seeds {
		det.Seeds++
		is := Check(s.Draft)
		got := strings.Join(Codes(is), ",")
		want := strings.Join(s.Want, ",")
		w := Worst(is)
		switch s.Kind {
		case "semantic":
			if got == "" {
				det.LeftToHuman++
			} else {
				det.Missed = append(det.Missed, s.Name)
			}
		case "style":
			if got == want && w == "style" {
				det.StyleFlagged++
			} else {
				det.Missed = append(det.Missed, s.Name)
			}
		default:
			if got == want && w == s.Kind {
				det.Caught++
				det.ByKind[s.Kind]++
			} else {
				det.Missed = append(det.Missed, s.Name)
			}
		}
	}
	for _, d := range []Draft{ModelDraft(), Template("2.4.0")} {
		if w := Worst(Check(d)); w == "fact" || w == "block" {
			det.CleanAlarms++
		}
	}
	return det
}

// Baseline 对比模型草稿与模板基线。两者都能通过系统校验；
// 差别在于读者能否直接使用，这一项由编辑按评审表打分，示例只给出可计算的部分。
type Baseline struct {
	Source      string `json:"source"`
	Items       int    `json:"items"`
	Runes       int    `json:"runes"`
	FactIssues  int    `json:"fact_or_block_issues"`
	StyleIssues int    `json:"style_issues"`
	RawPRTitles int    `json:"items_copied_from_pr_titles"`
}

func Compare() []Baseline {
	var out []Baseline
	for _, d := range []Draft{Template("2.4.0"), ModelDraft()} {
		b := Baseline{Source: d.Source, Items: len(d.Items)}
		for _, it := range d.Items {
			b.Runes += utf8.RuneCountInString(it.Text)
			for _, r := range it.Refs {
				if it.Text == PRs[r].Title || strings.HasPrefix(it.Text, PRs[r].Title) {
					b.RawPRTitles++
					break
				}
			}
		}
		for _, i := range Check(d) {
			if i.Level == "style" {
				b.StyleIssues++
			} else {
				b.FactIssues++
			}
		}
		out = append(out, b)
	}
	return out
}
