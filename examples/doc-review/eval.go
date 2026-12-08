package main

import (
	"fmt"
	"strings"
)

// Gold 从真值规格得到每个字段的标准值；原文没有的字段不出现在结果里。
func Gold(s InvoiceSpec) map[string]string {
	g := map[string]string{}
	put := func(label, field, raw string) {
		if s.Omit[label] || raw == "" {
			return
		}
		v, ok := normalize(Fields[field].Kind, raw)
		if ok {
			g[field] = v
		}
	}
	v := Vendors[s.Vendor]
	acct := v.Account
	if s.Account != "" {
		acct = s.Account
	}
	put("发票号码", "invoice_no", s.No)
	put("开票日期", "invoice_date", s.Date)
	put("纳税人识别号", "vendor_tax_id", v.TaxID)
	put("收款账号", "bank_account", acct)
	put("采购订单", "po_no", s.PO)
	put("币种", "currency", s.Currency)
	put("金额合计（不含税）", "subtotal", plain(s.Subtotal))
	put("税额合计", "tax", plain(s.Tax))
	put("价税合计（小写）", "total", plain(s.Total))
	put("价税合计（大写）", "total_words", s.Words)
	return g
}

// Tally 分别统计五种结果；缺失、错误提取与错误补全各有含义，不能合并成一个准确率。
type Tally struct {
	Correct       int `json:"correct"`
	Wrong         int `json:"wrong_value"`
	Missing       int `json:"missing"`
	Overfill      int `json:"wrong_fill"`
	CorrectAbsent int `json:"correct_absent"`
}

func (t *Tally) add(gold string, hasGold bool, got string, hasGot bool) {
	switch {
	case hasGold && hasGot && gold == got:
		t.Correct++
	case hasGold && hasGot:
		t.Wrong++
	case hasGold:
		t.Missing++
	case hasGot:
		t.Overfill++
	default:
		t.CorrectAbsent++
	}
}

// RawValues 是模型原始输出（未经系统校验）的字段值，取每个字段的第一条提议。
func RawValues(ex Extraction) map[string]string {
	out := map[string]string{}
	for _, p := range ex.Fields {
		spec, ok := Fields[p.Field]
		if !ok {
			continue
		}
		if _, seen := out[p.Field]; seen {
			continue
		}
		v, ok := normalize(spec.Kind, p.Value)
		if !ok {
			v = "格式错误:" + p.Value
		}
		out[p.Field] = v
	}
	return out
}

type FieldScore struct {
	Fields     int   `json:"field_slots"`
	RawModel   Tally `json:"raw_model"`
	AfterCheck Tally `json:"after_system_check"`
	// WrongInFlagged 统计校验后仍错误的字段中，有多少位于已进入复核或被拦截的单据。
	WrongInFlagged int `json:"wrong_values_in_flagged_docs"`
}

type Routing struct {
	Docs            int      `json:"docs"`
	ShouldFlag      int      `json:"should_flag"`
	Flagged         int      `json:"flagged_correctly"`
	Missed          []string `json:"missed"`
	OverFlagged     []string `json:"over_flagged"`
	ReadyShare      string   `json:"ready_share"`
	BaselineAllSend string   `json:"baseline_send_all_ready_share"`
}

func Score(cs []Case) (FieldScore, Routing) {
	var fs FieldScore
	r := Routing{Docs: len(cs), Missed: []string{}, OverFlagged: []string{}}
	ready := 0
	for _, c := range cs {
		g := Gold(c.Truth)
		raw := RawValues(c.Ex)
		p := Build(c.Doc, c.Ex, Li.Name)
		for _, name := range FieldOrder {
			gv, hg := g[name]
			rv, hr := raw[name]
			fs.Fields++
			fs.RawModel.add(gv, hg, rv, hr)
			pv, hp := p.val(name)
			fs.AfterCheck.add(gv, hg, pv, hp)
			if hg && hp && gv != pv && p.Status != "ready_for_approval" {
				fs.WrongInFlagged++
			}
		}
		should := c.Expect != "ready_for_approval"
		flagged := p.Status != "ready_for_approval"
		if should {
			r.ShouldFlag++
		}
		switch {
		case should && flagged:
			r.Flagged++
		case should:
			r.Missed = append(r.Missed, c.Name)
		case flagged:
			r.OverFlagged = append(r.OverFlagged, c.Name)
		default:
			ready++
		}
	}
	r.ReadyShare = fmt.Sprintf("%d/%d", ready, len(cs))
	r.BaselineAllSend = fmt.Sprintf("0/%d", len(cs))
	return fs, r
}

// ---- 场景判定 ----

func reasonKeys(p *Packet) []string {
	out := []string{}
	for _, r := range p.Reasons {
		out = append(out, r.Key())
	}
	return out
}

// Judge 返回场景结果与期望不符之处；空表示通过。
func Judge(w Want, p *Packet, err error) []string {
	var bad []string
	if p.Status != w.Status {
		bad = append(bad, fmt.Sprintf("status %s, want %s", p.Status, w.Status))
	}
	got := strings.Join(reasonKeys(p), ",")
	if want := strings.Join(w.Reasons, ","); got != want {
		bad = append(bad, fmt.Sprintf("reasons [%s], want [%s]", got, want))
	}
	switch {
	case w.Err == "" && err != nil:
		bad = append(bad, "unexpected error: "+err.Error())
	case w.Err != "" && err == nil:
		bad = append(bad, "want error "+w.Err)
	case w.Err != "" && !strings.Contains(err.Error(), w.Err):
		bad = append(bad, "error "+err.Error()+", want "+w.Err)
	}
	if w.Note != "" && !strings.Contains(strings.Join(p.Notes, "\n"), w.Note) {
		bad = append(bad, "missing note "+w.Note)
	}
	if p.SampleAudit != w.SampleAudit {
		bad = append(bad, fmt.Sprintf("sample audit %v, want %v", p.SampleAudit, w.SampleAudit))
	}
	by := ""
	if p.Approval != nil {
		by = p.Approval.By
		if p.Approval.Digest != p.Digest {
			bad = append(bad, "approval digest differs from packet")
		}
	}
	if by != w.ApprovedBy {
		bad = append(bad, fmt.Sprintf("approved by %q, want %q", by, w.ApprovedBy))
	}
	return bad
}
