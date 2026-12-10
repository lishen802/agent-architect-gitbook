package main

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Message 是一封入站邮件（或工单回复）。ID 取邮件的 Message-ID；没有时由收件网关按内容生成。
type Message struct {
	ID          string
	From        string
	CaseID      string
	Body        string
	Attachments []string
	At          time.Time
}

// Proposal 是模型对一封邮件提出的事件：类型、原文引用与字段。模型不提出状态。
type Proposal struct {
	Kind   string            `json:"kind"`
	Quote  string            `json:"quote"`
	Fields map[string]string `json:"fields,omitempty"`
}

// 客户邮件可以产生的事件类型。批准、判定等内部决定只能来自员工的结构化操作。
var customerKinds = map[string]bool{"materials": true, "question": true, "return_shipped": true, "withdraw": true}

// 每类事件允许的字段；return_shipped 必须带运单号。
var kindFields = map[string]map[string]bool{
	"materials":      {"serial": true, "log": true, "desc": true, "address": true},
	"return_shipped": {"tracking": true},
	"question":       {},
	"withdraw":       {},
}

var openStates = []string{StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn, StUnitReturn}

// allowedIn 是事件与状态的对应表：表外的组合交给人工分拣。
var allowedIn = map[string]map[string]bool{
	"materials":      set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip),
	"question":       set(openStates...),
	"return_shipped": set(StAwaitReturn),
	"withdraw":       set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn),
}

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// minAddress 是收货地址中字母、数字与汉字的最少个数：只写到城市一级的片段、只有标点的字符串都不能当作收货地址。
// 这只是长度下限，不是地址格式校验。
const minAddress = 8

func addrChars(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

var (
	serialRe   = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}-[0-9]{4}-[0-9]{4}$`)
	trackingRe = regexp.MustCompile(`^SF[0-9]{12}$`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

func norm(s string) string { return strings.TrimSpace(spaceRe.ReplaceAllString(s, " ")) }

// Validate 是事件进入流程前的系统校验，返回空串表示通过。检查顺序固定：
// 发件人 → 事件类型 → 原文引用 → 当前状态 → 字段。
func Validate(c *Case, m Message, p Proposal, pol Policy) string {
	ct, ok := Contacts[strings.ToLower(m.From)]
	if !ok || ct.Customer != c.Customer {
		return "unknown_sender"
	}
	if !customerKinds[p.Kind] {
		return "bad_kind"
	}
	if p.Kind == "withdraw" {
		if !pol.Phase2 {
			return "kind_not_enabled"
		}
		if !ct.Applicant {
			return "not_applicant"
		}
	}
	q := norm(p.Quote)
	if len([]rune(q)) < 2 || !strings.Contains(norm(m.Body), q) {
		return "quote_not_found"
	}
	if !allowedIn[p.Kind][c.State] {
		return "not_allowed_in_state"
	}
	keys := make([]string, 0, len(p.Fields))
	for k := range p.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if p.Kind == "materials" && len(keys) == 0 {
		return "bad_field"
	}
	if p.Kind == "return_shipped" && p.Fields["tracking"] == "" {
		return "bad_field"
	}
	body := norm(m.Body)
	for _, k := range keys {
		v := norm(p.Fields[k])
		if !kindFields[p.Kind][k] || v == "" {
			return "bad_field"
		}
		switch k {
		case "serial":
			if !serialRe.MatchString(v) {
				return "bad_field"
			}
			if !strings.Contains(body, v) {
				return "field_not_in_message"
			}
			if d, ok := Devices[v]; !ok || d.Customer != c.Customer {
				return "serial_not_registered"
			}
		case "tracking":
			if !trackingRe.MatchString(v) {
				return "bad_field"
			}
			if !strings.Contains(body, v) {
				return "field_not_in_message"
			}
		case "log":
			if !contains(m.Attachments, v) {
				return "field_not_in_message"
			}
		default: // desc、address：必须是邮件原文中的片段
			if !strings.Contains(body, v) {
				return "field_not_in_message"
			}
			if k == "address" && addrChars(v) < minAddress {
				return "bad_field"
			}
		}
	}
	return ""
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
