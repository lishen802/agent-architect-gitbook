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

// advisoryRe 匹配安全公告与漏洞编号。编号是标识，其中的数字不作为数字出处。
var advisoryRe = regexp.MustCompile(`(?i)GHSA(?:-[0-9a-z]{4}){3}|CVE-\d{4}-\d+`)

// narrow 把全角数字、全角百分号与全角句点换成半角，中文排版里的“５０％”与“50%”按同一个记号比较。
func narrow(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return '0' + (r - '０')
		case r == '％':
			return '%'
		case r == '．':
			return '.'
		}
		return r
	}, s)
}

// numbers 取出文字中的数字记号：版本号、整数、小数、百分比。先换成半角、去掉公告编号，再去掉前缀 v。
func numbers(s string) []string {
	var out []string
	s = advisoryRe.ReplaceAllString(narrow(s), " ")
	for _, m := range numRe.FindAllString(s, -1) {
		out = append(out, strings.TrimPrefix(m, "v"))
	}
	return out
}

// facts 是一条变更记录里可以被引用的全部文字。
func facts(pr PR) string {
	return pr.Title + " " + pr.Detail
}

// markupRe 匹配会改变渲染结构或引入链接的常见写法，在去掉完整的行内代码之后使用：
// 行首的标题（#）、列表（- * + 与数字加点或括号）、引用（>）、分隔线与标题下划线（--- *** === ___）、
// 代码围栏（``` ~~~）、链接定义（[x]:）；行内链接与图片（[x](、![x](）、引用式链接（][）、
// HTML 标签（<字母、</、<!）；含 :// 的网址与以 www. 开头的网址。
// 这是按规则匹配常见写法，不识别邮箱地址等其他自动链接，也不解析实体。
var markupRe = regexp.MustCompile("(?i)^\\s*(?:#|[-*+>]\\s|\\d+[.)]\\s|(?:-{3,}|\\*{3,}|={3,}|_{3,})\\s*$|`{3,}|~{3,}|\\[[^\\]]+\\]:)" +
	"|!?\\[[^\\]]*\\]\\(|\\]\\[|<[a-z/!]|[a-z][a-z0-9+.-]*://|\\bwww\\.")

// stripCode 去掉完整的行内代码段：一串反引号开头，遇到长度相同的下一串反引号结束；
// 没有结束的反引号保持原样，反斜杠转义的字符不参与。代码段换成一个占位字符，
// 因此代码段后面的 # 或 - 不会被当成行首标记。
func stripCode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			b.WriteByte(s[i])
			i++
			if i < len(s) {
				_, n := utf8.DecodeRuneInString(s[i:])
				b.WriteString(s[i : i+n])
				i += n
			}
		case '`':
			n := backtickRun(s, i)
			if j := closingRun(s, i+n, n); j >= 0 {
				b.WriteString("\uFFFC")
				i = j + n
			} else {
				b.WriteString(s[i : i+n])
				i += n
			}
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

func backtickRun(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// closingRun 从 k 起找长度恰为 n 的一串反引号，返回起点；找不到返回 -1。
func closingRun(s string, k, n int) int {
	for k < len(s) {
		if s[k] != '`' {
			k++
			continue
		}
		m := backtickRun(s, k)
		if m == n {
			return k
		}
		k += m
	}
	return -1
}

// hasMarkup 判断条目文字是否不是单行纯文本：含换行，或去掉完整的行内代码后仍匹配 markupRe。
// 行内代码里的 <、[x]( 与网址不会被渲染，不拦截。
func hasMarkup(s string) bool {
	return strings.ContainsAny(s, "\r\n") || markupRe.MatchString(stripCode(s))
}

// unpublishedAdvisory 判断编号是否是某条记录尚未公开的公告。
func unpublishedAdvisory(id string) bool {
	for _, pr := range PRs {
		if pr.Advisory != "" && !pr.AdvisoryPublic && strings.EqualFold(pr.Advisory, id) {
			return true
		}
	}
	return false
}

// containsFold 不区分大小写地查找子串。
func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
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
		// 条目文字只能是单行纯文本：换行、标题、列表、链接与 HTML 会伪造栏目或引入外部链接。
		if hasMarkup(it.Text) {
			add("markup", "block", i, "")
		}
		allowed := map[string]bool{}
		advs := map[string]bool{} // 本条引用的记录所带的公告编号（大写）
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
			if pr.Advisory != "" {
				advs[strings.ToUpper(pr.Advisory)] = true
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
			if it.Section == "security" && !containsFold(it.Text, pr.Advisory) {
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
		// 文字里的公告或漏洞编号须属于本条引用的记录；未公开的公告另按 embargo 拦截，这里不重复报。
		seenAdv := map[string]bool{}
		for _, id := range advisoryRe.FindAllString(it.Text, -1) {
			u := strings.ToUpper(id)
			if seenAdv[u] || advs[u] || unpublishedAdvisory(u) {
				continue
			}
			seenAdv[u] = true
			add("unknown_advisory", "fact", i, u)
		}
		for _, t := range InternalTerms {
			if containsFold(it.Text, t) {
				add("internal_term", "block", i, t)
			}
		}
		for _, pr := range PRs {
			if pr.Advisory != "" && !pr.AdvisoryPublic && containsFold(it.Text, pr.Advisory) {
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
