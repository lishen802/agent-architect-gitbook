package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Item 是发布说明中的一条：所属栏目、文字、依据的变更编号。
// 模型只能提出 Item；栏目、编号与文字都要经过系统校验。
type Item struct {
	Section string
	Text    string
	Refs    []int
	By      string // 为空表示生成；人工改写后记为改写人
}

// Draft 是一份发布说明草稿。Source 记录来源：model、template。
type Draft struct {
	Version string
	Source  string
	Items   []Item
}

// Issue 是一条校验结果。Level 取三种：
//   - block：内容不得发布（内部信息、未公开的安全问题），必须删改；
//   - fact：事实依据不成立或遗漏，必须改正后才能进入批准；
//   - style：风格提示，由编辑判断，不阻止批准。
type Issue struct {
	Code   string
	Level  string
	Item   int // 条目下标，从 0 开始；-1 表示整份草稿
	Detail string
}

func (i Issue) String() string {
	if i.Item < 0 {
		return fmt.Sprintf("%s(%s)", i.Code, i.Detail)
	}
	return fmt.Sprintf("%s@%d(%s)", i.Code, i.Item+1, i.Detail) // 显示时从 1 开始计数，摘要是第 1 条
}

var numRe = regexp.MustCompile(`v?\d+(?:\.\d+)*%?`)

// numbers 取出文字中的数字记号：版本号、整数、小数、百分比。前缀 v 去掉。
func numbers(s string) []string {
	var out []string
	for _, m := range numRe.FindAllString(s, -1) {
		out = append(out, strings.TrimPrefix(m, "v"))
	}
	return out
}

// facts 是一条变更记录里可以被引用的全部文字。
func facts(pr PR) string {
	return pr.Title + " " + pr.Detail + " " + pr.Advisory
}

// Check 对草稿做系统校验，只检查能用确定规则判断的内容：
// 依据编号、栏目、覆盖、数字、内部信息、承诺用语、用词与长度。
// 文字的意思是否与变更记录一致、是否好读、是否有用，留给人工。
func Check(d Draft) []Issue {
	var out []Issue
	add := func(code, level string, item int, detail string) {
		out = append(out, Issue{Code: code, Level: level, Item: item, Detail: detail})
	}
	rel, ok := Releases[d.Version]
	if !ok {
		add("unknown_release", "fact", -1, d.Version)
		return out
	}
	inRel := map[int]bool{}
	for _, id := range rel.PRs {
		inRel[id] = true
	}
	coveredIn := map[string]map[int]bool{}
	mark := func(sec string, id int) {
		if coveredIn[sec] == nil {
			coveredIn[sec] = map[int]bool{}
		}
		coveredIn[sec][id] = true
	}
	known := map[string]bool{}
	for _, s := range SectionOrder {
		known[s] = true
	}
	for i, it := range d.Items {
		if !known[it.Section] {
			add("bad_section", "fact", i, it.Section)
			continue
		}
		if len(it.Refs) == 0 {
			add("no_ref", "fact", i, "")
		}
		allowed := map[string]bool{}
		for _, n := range numbers(rel.Version + " " + rel.Previous) {
			allowed[n] = true
		}
		for _, ref := range it.Refs {
			pr, ok := PRs[ref]
			switch {
			case !ok:
				add("unknown_ref", "fact", i, fmt.Sprint(ref))
				continue
			case !inRel[ref]:
				add("out_of_release", "fact", i, fmt.Sprint(ref))
				continue
			}
			// 数字只要出现在本版本被引用的记录里就算有出处；能否公开、栏目是否正确另行判断。
			for _, n := range numbers(facts(pr)) {
				allowed[n] = true
			}
			switch {
			case !pr.Public || pr.Kind == "internal":
				add("internal_leak", "block", i, fmt.Sprint(ref))
				continue
			case pr.Advisory != "" && !pr.AdvisoryPublic:
				add("embargo", "block", i, fmt.Sprint(ref))
				continue
			}
			if want, has := SectionKinds[it.Section]; has && pr.Kind != want {
				add("wrong_section", "fact", i, fmt.Sprintf("%d 是 %s", ref, pr.Kind))
			}
			if it.Section == "security" && !strings.Contains(it.Text, pr.Advisory) {
				add("advisory_missing", "fact", i, pr.Advisory)
			}
			// 覆盖按栏目记：摘要里的提及与放错栏目的条目都不算覆盖。
			mark(it.Section, ref)
		}
		for _, n := range numbers(it.Text) {
			if !allowed[n] {
				add("unsupported_number", "fact", i, n)
			}
		}
		for _, t := range InternalTerms {
			if strings.Contains(it.Text, t) {
				add("internal_term", "block", i, t)
			}
		}
		for _, pr := range PRs {
			if pr.Advisory != "" && !pr.AdvisoryPublic && strings.Contains(it.Text, pr.Advisory) {
				add("embargo", "block", i, pr.Advisory)
			}
		}
		for _, c := range CommitmentPhrases {
			if strings.Contains(it.Text, c) {
				add("commitment", "fact", i, c)
			}
		}
		for bad, good := range Glossary {
			if strings.Contains(it.Text, bad) {
				add("glossary", "style", i, bad+"→"+good)
			}
		}
		limit := MaxItemRunes
		if it.Section == "summary" {
			limit = MaxSummaryRunes
		}
		if n := utf8.RuneCountInString(it.Text); n > limit {
			add("too_long", "style", i, fmt.Sprintf("%d>%d", n, limit))
		}
	}
	for _, id := range rel.PRs {
		pr := PRs[id]
		if !pr.Public || pr.Kind == "internal" || (pr.Advisory != "" && !pr.AdvisoryPublic) {
			continue
		}
		if pr.Kind == "breaking" {
			if !coveredIn["breaking"][id] {
				add("breaking_not_listed", "fact", -1, fmt.Sprint(id))
			}
			if !coveredIn["migration"][id] {
				add("migration_missing", "fact", -1, fmt.Sprint(id))
			}
			continue
		}
		if !coveredIn[SectionKinds[pr.Kind]][id] {
			add("pr_not_covered", "fact", -1, fmt.Sprint(id))
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Item != out[b].Item {
			return out[a].Item < out[b].Item
		}
		if out[a].Code != out[b].Code {
			return out[a].Code < out[b].Code
		}
		return out[a].Detail < out[b].Detail
	})
	return out
}

// Codes 返回去重排序后的问题代码，便于比较。
func Codes(is []Issue) []string {
	set := map[string]bool{}
	for _, i := range is {
		set[i.Code] = true
	}
	var out []string
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Worst 返回最严重的级别：block > fact > style > ""。
func Worst(is []Issue) string {
	rank := map[string]int{"style": 1, "fact": 2, "block": 3}
	w := ""
	for _, i := range is {
		if rank[i.Level] > rank[w] {
			w = i.Level
		}
	}
	return w
}
