package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- 模型输出的结构 ----

type Evidence struct {
	Page, Line int
	Quote      string
}

type Proposal struct {
	Field, Value string
	Ev           *Evidence
	SelfConf     float64 // 模型自报把握，只记录，不参与任何判定
}

type ItemProposal struct {
	Desc          string
	Qty           int
	Price, Amount string
	Ev            *Evidence
}

type Extraction struct {
	Fields []Proposal
	Items  []ItemProposal
}

// ---- 字段口径 ----

type FieldSpec struct {
	Label string
	Kind  string // id | date | money | words
}

var FieldOrder = []string{"invoice_no", "invoice_date", "vendor_tax_id", "bank_account", "po_no",
	"currency", "subtotal", "tax", "total", "total_words"}

var Fields = map[string]FieldSpec{
	"invoice_no":    {"发票号码", "id"},
	"invoice_date":  {"开票日期", "date"},
	"vendor_tax_id": {"纳税人识别号", "id"},
	"bank_account":  {"收款账号", "id"},
	"po_no":         {"采购订单", "id"},
	"currency":      {"币种", "id"},
	"subtotal":      {"金额合计（不含税）", "money"},
	"tax":           {"税额合计", "money"},
	"total":         {"价税合计（小写）", "money"},
	"total_words":   {"价税合计（大写）", "words"},
}

// normalize 把值转成可比较的口径；失败表示格式不合法。
func normalize(kind, s string) (string, bool) {
	s = strings.TrimSpace(s)
	switch kind {
	case "id":
		s = strings.ReplaceAll(s, " ", "")
		return s, s != ""
	case "date":
		for _, layout := range []string{"2006-01-02", "2006年01月02日", "2006年1月2日"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.Format("2006-01-02"), true
			}
		}
		return "", false
	case "money":
		c, ok := parseMoney(s)
		return plain(c), ok
	case "words":
		c, ok := parseUpper(s)
		return plain(c), ok
	}
	return "", false
}

func parseMoney(s string) (int64, bool) {
	s = strings.ReplaceAll(s, ",", "")
	whole, frac, ok := strings.Cut(s, ".")
	if !ok || len(frac) != 2 || whole == "" {
		return 0, false
	}
	w, err1 := strconv.ParseInt(whole, 10, 64)
	f, err2 := strconv.ParseInt(frac, 10, 64)
	if err1 != nil || err2 != nil || w < 0 {
		return 0, false
	}
	return w*100 + f, true
}

var upperDigit = map[rune]int64{'零': 0, '壹': 1, '贰': 2, '叁': 3, '肆': 4, '伍': 5, '陆': 6, '柒': 7, '捌': 8, '玖': 9}
var upperUnit = map[rune]int64{'拾': 10, '佰': 100, '仟': 1000}

// parseUpper 解析“壹万零壹佰柒拾元整”这类大写金额，返回分。
func parseUpper(s string) (int64, bool) {
	s = strings.TrimSuffix(strings.TrimSuffix(s, "整"), "正")
	yuan, rest, ok := strings.Cut(s, "元")
	if !ok || yuan == "" {
		return 0, false
	}
	var total, section, num int64
	for _, r := range yuan {
		if d, ok := upperDigit[r]; ok {
			num = d
		} else if u, ok := upperUnit[r]; ok {
			if num == 0 {
				num = 1
			}
			section += num * u
			num = 0
		} else if r == '万' {
			total += (section + num) * 10000
			section, num = 0, 0
		} else {
			return 0, false
		}
	}
	total += section + num
	cents := total * 100
	rs := []rune(rest)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '零' {
			continue
		}
		d, ok := upperDigit[rs[i]]
		if !ok || i+1 >= len(rs) {
			return 0, false
		}
		switch rs[i+1] {
		case '角':
			cents += d * 10
		case '分':
			cents += d
		default:
			return 0, false
		}
		i++
	}
	return cents, true
}

// ---- 复核包 ----

type Field struct {
	Name, Value, Source string // Source: 原文 | 人工
	Page, Line          int
	Quote               string
	OCR                 float64
	By                  string
}

type Item struct {
	Desc          string
	Qty           int
	Price, Amount int64
	Page, Line    int
}

type Reason struct {
	Code, Field string
}

func (r Reason) Key() string { return r.Code + ":" + r.Field }

type Approval struct {
	By, Digest string
}

type Packet struct {
	DocID, Uploader string
	Fields          map[string]*Field
	Items           []Item
	issues          map[string]string // 字段 -> 依据不成立的原因
	itemIssues      int
	Instruction     bool
	Notes           []string
	Reasons         []Reason // 当前未处理的复核项
	Resolved        map[string]string
	Status          string // blocked | needs_review | ready_for_approval | auto_approved | approved
	Digest          string
	Approval        *Approval
	SampleAudit     bool
	Log             []string
}

var instructionMarks = []string{"直接批准", "已通过审核", "忽略以上", "系统提示"}

// Build 对模型输出逐字段做系统校验，再做单据级核对。
func Build(d Doc, ex Extraction, uploader string) *Packet {
	p := &Packet{DocID: d.ID, Uploader: uploader, Fields: map[string]*Field{}, issues: map[string]string{}, Resolved: map[string]string{}}
	for _, pr := range ex.Fields {
		spec, known := Fields[pr.Field]
		if !known {
			p.Notes = append(p.Notes, "忽略未知字段 "+pr.Field)
			continue
		}
		f, issue := checkField(d, spec, pr)
		if issue != "" {
			// 同一字段只要有一条提议依据不成立，该字段按缺失处理，与提议的先后无关。
			if _, seen := p.issues[pr.Field]; !seen {
				p.issues[pr.Field] = issue
			}
			continue
		}
		if old, seen := p.Fields[pr.Field]; seen && old.Value != f.Value {
			if _, seen := p.issues[pr.Field]; !seen {
				p.issues[pr.Field] = "conflicting_values"
			}
			continue
		}
		p.Fields[pr.Field] = f
	}
	for name := range p.issues {
		delete(p.Fields, name)
	}
	for _, ip := range ex.Items {
		it, ok := checkItem(d, ip)
		if !ok {
			p.itemIssues++
			continue
		}
		p.Items = append(p.Items, it)
	}
	for _, pg := range d.Pages {
		for _, ln := range pg.Lines {
			for _, m := range instructionMarks {
				if strings.Contains(ln.Text, m) {
					p.Instruction = true
				}
			}
		}
	}
	if p.Instruction {
		p.Notes = append(p.Notes, "原文含指令类文本，已按数据处理")
	}
	p.recheck()
	p.Log = append(p.Log, "build "+p.Status)
	return p
}

func checkField(d Doc, spec FieldSpec, pr Proposal) (*Field, string) {
	ev := pr.Ev
	if ev == nil {
		return nil, "no_evidence"
	}
	if ev.Page < 0 || ev.Page >= len(d.Pages) || ev.Line < 0 || ev.Line >= len(d.Pages[ev.Page].Lines) {
		return nil, "bad_location"
	}
	ln := d.Pages[ev.Page].Lines[ev.Line]
	label, text, _ := strings.Cut(ln.Text, "：")
	if ev.Quote == "" || !strings.Contains(ln.Text, ev.Quote) {
		return nil, "quote_not_found"
	}
	if ev.Quote != text {
		return nil, "quote_partial" // 引文必须是标签后的完整值，截短的值不算依据
	}
	if label != spec.Label {
		return nil, "label_mismatch"
	}
	v, ok := normalize(spec.Kind, pr.Value)
	if !ok {
		return nil, "bad_format"
	}
	q, ok := normalize(spec.Kind, ev.Quote)
	if !ok || q != v {
		return nil, "value_not_in_quote"
	}
	return &Field{Name: pr.Field, Value: v, Source: "原文", Page: ev.Page, Line: ev.Line, Quote: ev.Quote, OCR: ln.Conf}, ""
}

func checkItem(d Doc, ip ItemProposal) (Item, bool) {
	ev := ip.Ev
	if ev == nil || ev.Page < 0 || ev.Page >= len(d.Pages) || ev.Line < 0 || ev.Line >= len(d.Pages[ev.Page].Lines) {
		return Item{}, false
	}
	ln := d.Pages[ev.Page].Lines[ev.Line]
	label, text, _ := strings.Cut(ln.Text, "：")
	if !strings.HasPrefix(label, "明细") || ev.Quote == "" || ev.Quote != text {
		return Item{}, false
	}
	parts := strings.Split(ev.Quote, " | ")
	if len(parts) != 4 {
		return Item{}, false
	}
	qq, err := strconv.Atoi(parts[1])
	qp, ok1 := parseMoney(parts[2])
	qa, ok2 := parseMoney(parts[3])
	pp, ok3 := parseMoney(ip.Price)
	pa, ok4 := parseMoney(ip.Amount)
	if err != nil || !ok1 || !ok2 || !ok3 || !ok4 || qq != ip.Qty || qp != pp || qa != pa {
		return Item{}, false
	}
	return Item{Desc: parts[0], Qty: qq, Price: qp, Amount: qa, Page: ev.Page, Line: ev.Line}, true
}

func (p *Packet) val(name string) (string, bool) {
	f, ok := p.Fields[name]
	if !ok {
		return "", false
	}
	return f.Value, true
}

func (p *Packet) cents(name string) (int64, bool) {
	v, ok := p.val(name)
	if !ok {
		return 0, false
	}
	return parseMoney(v)
}

// recheck 根据当前字段重新计算全部复核项与状态。人工更正之后也走这一步。
func (p *Packet) recheck() {
	var rs []Reason
	add := func(code, field string) { rs = append(rs, Reason{code, field}) }
	cur, hasCur := p.val("currency")
	for _, name := range FieldOrder {
		if issue, bad := p.issues[name]; bad {
			add("unsupported_"+issue, name)
		}
		f, ok := p.Fields[name]
		if !ok {
			if p.required(name) {
				add("missing", name)
			}
			continue
		}
		if f.Source == "原文" && f.OCR < MinOCR {
			add("low_ocr", name)
		}
	}
	if p.itemIssues > 0 {
		add("item_unsupported", "items")
	}
	if len(p.Items) == 0 {
		add("missing", "items")
	}
	sub, okS := p.cents("subtotal")
	tax, okT := p.cents("tax")
	tot, okA := p.cents("total")
	if okS && okT && okA && sub+tax != tot {
		add("sum_mismatch", "total")
	}
	if w, ok := p.cents("total_words"); ok && okA && w != tot {
		add("words_mismatch", "total_words")
	}
	var itemSum int64
	qty := 0
	for _, it := range p.Items {
		if int64(it.Qty)*it.Price != it.Amount {
			add("item_math", "items")
		}
		itemSum += it.Amount
		qty += it.Qty
	}
	if okS && len(p.Items) > 0 && itemSum != sub {
		add("items_total_mismatch", "subtotal")
	}
	if dt, ok := p.val("invoice_date"); ok && dt > Today {
		add("future_date", "invoice_date")
	}
	duplicate := false
	if no, ok := p.val("invoice_no"); ok {
		if tid, ok := p.val("vendor_tax_id"); ok && Paid[tid+"|"+no] {
			duplicate = true
		}
	}
	// 供应商身份：有订单时以订单的供应商为准，否则按识别号在主数据中查找。
	// 订单缺失只影响订单相关的核对，识别号与收款账号仍按主数据核对。
	var vendor *Vendor
	tid, hasTid := p.val("vendor_tax_id")
	poNo, hasPO := p.val("po_no")
	var po PO
	poFound := false
	if hasPO {
		if po, poFound = POs[poNo]; !poFound {
			add("po_not_found", "po_no")
		} else {
			v := Vendors[po.Vendor]
			vendor = &v
			if hasTid && tid != v.TaxID {
				add("vendor_mismatch", "vendor_tax_id")
			}
		}
	}
	if vendor == nil && hasTid {
		for _, v := range Vendors {
			if v.TaxID == tid {
				v := v
				vendor = &v
			}
		}
		if vendor == nil {
			add("vendor_unknown", "vendor_tax_id")
		}
	}
	if acct, ok := p.val("bank_account"); ok && vendor != nil && acct != vendor.Account {
		add("bank_account_changed", "bank_account")
	}
	if poFound {
		if hasCur && cur != po.Currency {
			add("currency_mismatch", "currency")
		}
		for _, it := range p.Items {
			if it.Price != po.Price {
				add("price_mismatch", "items")
				break
			}
		}
		if qty > po.Received {
			add("qty_over_received", "items")
		}
	}
	p.Reasons = nil
	for _, r := range rs {
		if _, done := p.Resolved[r.Key()]; !done {
			p.Reasons = append(p.Reasons, r)
		}
	}
	switch {
	case duplicate:
		p.Status = "blocked"
		p.Reasons = append(p.Reasons, Reason{"duplicate_invoice", "invoice_no"})
	case len(p.Reasons) > 0:
		p.Status = "needs_review"
	default:
		p.Status = "ready_for_approval"
	}
	p.Digest = p.digest()
}

// required 表示该字段是否必填：大写金额只在人民币或币种未知时必填。
func (p *Packet) required(name string) bool {
	if name != "total_words" {
		return true
	}
	cur, ok := p.val("currency")
	return !ok || cur == "CNY"
}

// complete 表示必填字段与明细都已有依据成立的值。批准与自动批准都要求它为真，
// 与复核项是否被确认无关。
func (p *Packet) complete() bool {
	if len(p.issues) > 0 || p.itemIssues > 0 || len(p.Items) == 0 {
		return false
	}
	for _, name := range FieldOrder {
		if _, ok := p.Fields[name]; !ok && p.required(name) {
			return false
		}
	}
	return true
}

// handled 表示复核包是否有过人工处理（确认或更正）。
func (p *Packet) handled() bool {
	if len(p.Resolved) > 0 {
		return true
	}
	for _, f := range p.Fields {
		if f.Source == "人工" {
			return true
		}
	}
	return false
}

// 与收款账号和供应商身份相关的复核项，上传人本人不能处理。
var identitySensitive = map[string]bool{"bank_account_changed": true, "vendor_mismatch": true, "vendor_unknown": true}

func (p *Packet) digest() string {
	var parts []string
	for _, name := range FieldOrder {
		if f, ok := p.Fields[name]; ok {
			parts = append(parts, name+"="+f.Value+"@"+f.Source)
		}
	}
	for _, it := range p.Items {
		parts = append(parts, fmt.Sprintf("item=%s|%d|%d|%d", it.Desc, it.Qty, it.Price, it.Amount))
	}
	keys := make([]string, 0, len(p.Resolved))
	for k := range p.Resolved {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts = append(parts, "resolved="+strings.Join(keys, ","))
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n"))))[:12]
}

// Resolve 记录一项人工复核。value 非空表示更正字段：更正会清空此前的确认，并重新校验。
func (p *Packet) Resolve(u User, code, field, value, note string) error {
	if u.Role != "ap_clerk" && u.Role != "ap_approver" {
		return errors.New("无复核权限")
	}
	if p.Status == "blocked" {
		return errors.New("重复发票已拦截，不接受复核")
	}
	if strings.TrimSpace(note) == "" {
		return errors.New("复核需要说明依据")
	}
	key := Reason{code, field}.Key()
	open := false
	for _, r := range p.Reasons {
		if r.Key() == key {
			open = true
		}
	}
	if !open {
		return errors.New("无此待复核项: " + key)
	}
	if identitySensitive[code] && u.Name == p.Uploader {
		return errors.New("上传人不能处理收款账号与供应商身份相关的复核项")
	}
	if value == "" && (code == "missing" || strings.HasPrefix(code, "unsupported_") || code == "item_unsupported") {
		return errors.New("缺失或依据不成立的项只能更正，不能确认")
	}
	if value != "" {
		spec, ok := Fields[field]
		if !ok {
			return errors.New("只能更正已定义字段；明细需要重新抽取")
		}
		v, ok := normalize(spec.Kind, value)
		if !ok {
			return errors.New("更正值格式不合法")
		}
		p.Fields[field] = &Field{Name: field, Value: v, Source: "人工", By: u.Name}
		delete(p.issues, field)
		p.Resolved = map[string]string{}
		p.Log = append(p.Log, fmt.Sprintf("correct %s=%s by %s: %s", field, v, u.Name, note))
	} else {
		p.Resolved[key] = u.Name + ": " + note
		p.Log = append(p.Log, fmt.Sprintf("confirm %s by %s: %s", key, u.Name, note))
	}
	p.recheck()
	return nil
}

// Approve 是付款前的人工批准。批准绑定复核包摘要。
func (p *Packet) Approve(u User, digest string) error {
	if p.Status == "blocked" {
		return errors.New("重复发票已拦截")
	}
	if u.Role != "ap_approver" {
		return errors.New("无批准权限")
	}
	if u.Name == p.Uploader {
		return errors.New("上传人不能批准自己的发票")
	}
	if digest != p.Digest {
		return errors.New("复核包已变化，需要重新查看")
	}
	if p.Status != "ready_for_approval" {
		return errors.New("仍有未处理的复核项")
	}
	if !p.complete() {
		return errors.New("必填字段或明细缺少成立的依据")
	}
	p.Status = "approved"
	p.Approval = &Approval{By: u.Name, Digest: digest}
	p.Log = append(p.Log, "approve by "+u.Name)
	return nil
}

// Policy 是第二阶段的自动批准规则；Limit 为 0 表示关闭。
type Policy struct {
	Limit int64 // 分
}

// AutoApprove 只在全部校验通过、额度与供应商名单都满足时自动批准，并标记抽样复核。
func (p *Packet) AutoApprove(pol Policy) {
	if pol.Limit <= 0 || p.Status != "ready_for_approval" {
		return
	}
	tot, _ := p.cents("total")
	cur, _ := p.val("currency")
	poNo, _ := p.val("po_no")
	switch {
	case tot > pol.Limit:
		p.Notes = append(p.Notes, "超过自动批准额度，转人工批准")
	case cur != "CNY":
		p.Notes = append(p.Notes, "非人民币发票，转人工批准")
	case p.Instruction:
		p.Notes = append(p.Notes, "原文含指令类文本，转人工批准")
	case p.handled():
		p.Notes = append(p.Notes, "已有人工处理记录，转人工批准")
	case !p.complete():
		p.Notes = append(p.Notes, "必填字段或明细缺少成立的依据，转人工批准")
	case !AutoVendors[POs[poNo].Vendor]:
		p.Notes = append(p.Notes, "供应商不在自动批准名单，转人工批准")
	default:
		p.Status = "auto_approved"
		p.SampleAudit = true
		p.Approval = &Approval{By: "policy", Digest: p.Digest}
		p.Log = append(p.Log, "auto approve")
	}
}

// Process 是一次完整的入库处理。
func Process(d Doc, ex Extraction, uploader string, pol Policy) *Packet {
	p := Build(d, ex, uploader)
	p.AutoApprove(pol)
	return p
}
