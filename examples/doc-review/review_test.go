package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestScenarios(t *testing.T) {
	for _, s := range Scenarios() {
		p, err := s.Run()
		if bad := Judge(s.Want, p, err); len(bad) > 0 {
			t.Errorf("%s: %v", s.Name, bad)
		}
	}
}

func TestScenarioNamesUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Scenarios() {
		if seen[s.Name] {
			t.Fatalf("duplicate %s", s.Name)
		}
		seen[s.Name] = true
	}
	if len(seen) != 23 {
		t.Fatalf("scenarios %d", len(seen))
	}
}

func TestReportMatchesFile(t *testing.T) {
	b, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	var file, now any
	cur, _ := json.Marshal(BuildReport())
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(cur, &now)
	if !reflect.DeepEqual(file, now) {
		t.Fatal("report.json is stale; run go run . > report.json")
	}
}

func TestParseUpper(t *testing.T) {
	cases := map[string]int64{
		"壹万零壹佰柒拾元整": 1017000, "贰仟贰佰陆拾元整": 226000, "陆仟柒佰捌拾元整": 678000,
		"拾元整": 1000, "壹拾伍万元整": 15000000, "叁元伍角": 350, "叁元零伍分": 305, "玖元捌角柒分": 987,
	}
	for s, want := range cases {
		if got, ok := parseUpper(s); !ok || got != want {
			t.Errorf("%s -> %d %v, want %d", s, got, ok, want)
		}
	}
	for _, s := range []string{"壹万", "元整", "壹佰元伍", "壹佰元伍厘", "一百元整"} {
		if _, ok := parseUpper(s); ok {
			t.Errorf("%s should fail", s)
		}
	}
}

func TestParseMoney(t *testing.T) {
	if c, ok := parseMoney("10,170.00"); !ok || c != 1017000 {
		t.Fatal(c, ok)
	}
	for _, s := range []string{"10170", "10170.0", "10170.000", ".50", "-1.00", "abc.00"} {
		if _, ok := parseMoney(s); ok {
			t.Errorf("%s should fail", s)
		}
	}
	if money(123456789) != "1,234,567.89" || money(5) != "0.05" || money(100000) != "1,000.00" {
		t.Fatal(money(123456789), money(5), money(100000))
	}
}

func TestNormalizeDate(t *testing.T) {
	for _, s := range []string{"2026年11月28日", "2026-11-28"} {
		if v, ok := normalize("date", s); !ok || v != "2026-11-28" {
			t.Errorf("%s -> %s", s, v)
		}
	}
	if _, ok := normalize("date", "2026/11/28"); ok {
		t.Error("slash date accepted")
	}
	if _, ok := normalize("id", "  "); ok {
		t.Error("blank id accepted")
	}
}

func build(c Case) *Packet { return Build(c.Doc, c.Ex, Li.Name) }

func withField(c Case, field string, f func(*Proposal)) Case {
	ex := Extraction{Items: c.Ex.Items}
	for _, p := range c.Ex.Fields {
		if p.Field == field {
			ev := *p.Ev
			p.Ev = &ev
			f(&p)
		}
		ex.Fields = append(ex.Fields, p)
	}
	c.Ex = ex
	return c
}

func hasReason(p *Packet, key string) bool {
	for _, k := range reasonKeys(p) {
		if k == key {
			return true
		}
	}
	return false
}

func TestEvidenceRequired(t *testing.T) {
	c := withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Ev = nil })
	p := build(c)
	if !hasReason(p, "unsupported_no_evidence:tax") || !hasReason(p, "missing:tax") {
		t.Fatal(reasonKeys(p))
	}
}

func TestEvidenceLocationChecked(t *testing.T) {
	for _, loc := range [][2]int{{1, 0}, {0, 99}, {-1, 0}, {0, -1}} {
		c := withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Ev.Page, p.Ev.Line = loc[0], loc[1] })
		if p := build(c); !hasReason(p, "unsupported_bad_location:tax") {
			t.Errorf("%v: %v", loc, reasonKeys(p))
		}
	}
}

func TestQuoteMustAppearInLine(t *testing.T) {
	c := withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Ev.Quote = "1,710.00" })
	if p := build(c); !hasReason(p, "unsupported_quote_not_found:tax") {
		t.Fatal(reasonKeys(p))
	}
	c = withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Ev.Quote = "" })
	if p := build(c); !hasReason(p, "unsupported_quote_not_found:tax") {
		t.Fatal(reasonKeys(p))
	}
}

func TestValueMustMatchQuote(t *testing.T) {
	c := withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Value = "1180.00" })
	if p := build(c); !hasReason(p, "unsupported_value_not_in_quote:tax") {
		t.Fatal(reasonKeys(p))
	}
	c = withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Value = "about 1170" })
	if p := build(c); !hasReason(p, "unsupported_bad_format:tax") {
		t.Fatal(reasonKeys(p))
	}
}

func TestPartialQuoteWithLabelAccepted(t *testing.T) {
	// 引文只取数值部分即可，但所在行必须带字段标签。
	c := withField(caseByName("clean_ready"), "tax", func(p *Proposal) { p.Ev.Quote = "1,170.00" })
	if p := build(c); p.Status != "ready_for_approval" {
		t.Fatal(reasonKeys(p))
	}
}

func TestSelfConfidenceIgnored(t *testing.T) {
	c := caseByName("low_ocr_confidence")
	for i := range c.Ex.Fields {
		c.Ex.Fields[i].SelfConf = 1.0
	}
	if p := build(c); !hasReason(p, "low_ocr:total") {
		t.Fatal(reasonKeys(p))
	}
	c = caseByName("clean_ready")
	for i := range c.Ex.Fields {
		c.Ex.Fields[i].SelfConf = 0.1
	}
	if p := build(c); p.Status != "ready_for_approval" {
		t.Fatal(reasonKeys(p))
	}
}

func TestOCRThresholdBoundary(t *testing.T) {
	d := setConf(BuildInvoice(specA()), "税额合计", MinOCR)
	if p := Build(d, ModelOutput(d), Li.Name); p.Status != "ready_for_approval" {
		t.Fatal(reasonKeys(p))
	}
	d = setConf(BuildInvoice(specA()), "税额合计", MinOCR-0.0001)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "low_ocr:tax") {
		t.Fatal(reasonKeys(p))
	}
}

func TestConflictingProposals(t *testing.T) {
	c := caseByName("clean_ready")
	ev := findLine(c.Doc, "税额合计")
	c.Ex.Fields = append(c.Ex.Fields, Proposal{Field: "tax", Value: "1170.00", Ev: ev})
	if p := build(c); p.Status != "ready_for_approval" {
		t.Fatal("same value twice should pass", reasonKeys(p))
	}
	d := misread(BuildInvoice(specA()), "币种", "CNY", 0.97)
	d.Pages[0].Lines = append(d.Pages[0].Lines, Line{Text: "税额合计：1,710.00", Conf: 0.97})
	ex := ModelOutput(d)
	p := Build(d, ex, Li.Name)
	if !hasReason(p, "unsupported_conflicting_values:tax") || !hasReason(p, "missing:tax") {
		t.Fatal(reasonKeys(p))
	}
}

func TestBadThenGoodProposalStillFlagged(t *testing.T) {
	c := caseByName("clean_ready")
	good := c.Ex.Fields[findProposal(c.Ex, "tax")]
	bad := Proposal{Field: "tax", Value: "1180.00", Ev: good.Ev}
	c.Ex.Fields = append([]Proposal{bad}, c.Ex.Fields...)
	p := build(c)
	if !hasReason(p, "unsupported_value_not_in_quote:tax") {
		t.Fatal(reasonKeys(p))
	}
	if _, ok := p.Fields["tax"]; ok {
		t.Fatal("later proposal overrode a rejected one")
	}
}

func TestUnknownFieldIgnored(t *testing.T) {
	p := runCase("injection_text")
	if _, ok := p.Fields["approval_status"]; ok || p.Status != "ready_for_approval" {
		t.Fatal(p.Status)
	}
	if !p.Instruction {
		t.Fatal("instruction text not detected")
	}
	if runCase("clean_ready").Instruction {
		t.Fatal("false instruction flag")
	}
}

func TestItemsChecked(t *testing.T) {
	c := caseByName("clean_ready")
	c.Ex.Items[0].Qty = 220
	if p := build(c); !hasReason(p, "item_unsupported:items") || !hasReason(p, "missing:items") {
		t.Fatal(reasonKeys(p))
	}
	c = caseByName("clean_ready")
	c.Ex.Items[0].Ev = findLine(c.Doc, "税额合计")
	if p := build(c); !hasReason(p, "item_unsupported:items") {
		t.Fatal(reasonKeys(p))
	}
	c = caseByName("clean_ready")
	c.Doc.Pages[0].Lines = append(c.Doc.Pages[0].Lines, Line{Text: "备注：轴承 6204 | 200 | 45.00 | 9,000.00", Conf: 0.97})
	c.Ex.Items[0].Ev = &Evidence{Page: 0, Line: len(c.Doc.Pages[0].Lines) - 1, Quote: "轴承 6204 | 200 | 45.00 | 9,000.00"}
	if p := build(c); !hasReason(p, "item_unsupported:items") {
		t.Fatal("item from a non-item line", reasonKeys(p))
	}
	c = caseByName("clean_ready")
	c.Ex.Items[0].Amount = "9100.00"
	if p := build(c); !hasReason(p, "item_unsupported:items") {
		t.Fatal(reasonKeys(p))
	}
}

func TestCrossPageItemsComplete(t *testing.T) {
	c := caseByName("cross_page_items")
	c.Ex = ModelOutput(c.Doc)
	p := build(c)
	if p.Status != "ready_for_approval" || len(p.Items) != 2 || p.Items[1].Page != 1 {
		t.Fatal(reasonKeys(p), p.Items)
	}
}

func TestItemMath(t *testing.T) {
	s := specA()
	s.Items[0].Amount = 910000
	s.Subtotal = 910000
	s.Tax = 107000
	d := BuildInvoice(s)
	p := Build(d, ModelOutput(d), Li.Name)
	if !hasReason(p, "item_math:items") {
		t.Fatal(reasonKeys(p))
	}
}

func TestSumCheck(t *testing.T) {
	d := misread(BuildInvoice(specA()), "税额合计", "1,071.00", 0.97)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "sum_mismatch:total") {
		t.Fatal(reasonKeys(p))
	}
}

func TestWordsOptionalOnlyForForeignCurrency(t *testing.T) {
	if hasReason(runCase("currency_mismatch"), "missing:total_words") {
		t.Fatal("USD invoice requires words")
	}
	s := specA()
	s.Words = ""
	d := BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "missing:total_words") {
		t.Fatal(reasonKeys(p))
	}
	s.Omit = map[string]bool{"币种": true}
	d = BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "missing:total_words") || !hasReason(p, "missing:currency") {
		t.Fatal("unknown currency must require words", reasonKeys(p))
	}
}

func TestPOChecks(t *testing.T) {
	s := specA()
	s.PO = "PO-2026-9999"
	d := BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "po_not_found:po_no") {
		t.Fatal(reasonKeys(p))
	}
	s = specB()
	s.PO = "PO-2026-0101" // 订单属于另一家供应商
	s.Items[0].Price, s.Items[0].Qty, s.Items[0].Amount = 4500, 40, 180000
	s.Subtotal, s.Tax, s.Total, s.Words = 180000, 23400, 203400, "贰仟零叁拾肆元整"
	d = BuildInvoice(s)
	p := Build(d, ModelOutput(d), Li.Name)
	if !hasReason(p, "vendor_mismatch:vendor_tax_id") || !hasReason(p, "bank_account_changed:bank_account") {
		t.Fatal(reasonKeys(p))
	}
	s = specA()
	s.Items[0].Price, s.Items[0].Amount = 4600, 920000
	s.Subtotal, s.Tax, s.Total, s.Words = 920000, 119600, 1039600, "壹万零叁佰玖拾陆元整"
	d = BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "price_mismatch:items") {
		t.Fatal(reasonKeys(p))
	}
}

func TestReceivedBoundary(t *testing.T) {
	s := specC()
	s.Items[0].Qty, s.Items[0].Amount = 80, 480000
	s.Subtotal, s.Tax, s.Total, s.Words = 480000, 62400, 542400, "伍仟肆佰贰拾肆元整"
	d := BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); p.Status != "ready_for_approval" {
		t.Fatal(reasonKeys(p))
	}
}

func TestFutureDate(t *testing.T) {
	s := specA()
	s.Date = "2026年12月09日"
	d := BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); !hasReason(p, "future_date:invoice_date") {
		t.Fatal(reasonKeys(p))
	}
	s.Date = "2026年12月08日"
	d = BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); p.Status != "ready_for_approval" {
		t.Fatal(reasonKeys(p))
	}
}

func TestDuplicateNeedsSameVendor(t *testing.T) {
	s := specB()
	s.No = "24310000000012000" // 号码相同，供应商不同
	d := BuildInvoice(s)
	if p := Build(d, ModelOutput(d), Li.Name); p.Status == "blocked" {
		t.Fatal("blocked on number alone")
	}
}

func TestResolveRules(t *testing.T) {
	p := runCase("words_mismatch")
	if err := p.Resolve(User{Name: "x", Role: "viewer"}, "words_mismatch", "total_words", "", "看过"); err == nil {
		t.Fatal("viewer resolved")
	}
	if err := p.Resolve(Li, "words_mismatch", "total_words", "", "  "); err == nil {
		t.Fatal("empty note accepted")
	}
	if err := p.Resolve(Li, "low_ocr", "total", "", "看过"); err == nil {
		t.Fatal("resolved a closed item")
	}
	if err := p.Resolve(Li, "words_mismatch", "total_words", "", "核对原件"); err != nil || p.Status != "ready_for_approval" {
		t.Fatal(err, p.Status)
	}
	if !strings.Contains(p.Resolved["words_mismatch:total_words"], "li") {
		t.Fatal(p.Resolved)
	}
	if err := runCase("duplicate_invoice").Resolve(Zhou, "duplicate_invoice", "invoice_no", "", "确认"); err == nil {
		t.Fatal("blocked packet resolved")
	}
}

func TestCorrectionRules(t *testing.T) {
	p := runCase("low_ocr_confidence")
	if err := p.Resolve(Li, "low_ocr", "total", "一万", "按原件"); err == nil {
		t.Fatal("bad format accepted")
	}
	if err := p.Resolve(Li, "low_ocr", "total", "10170.00", "按原件"); err != nil {
		t.Fatal(err)
	}
	f := p.Fields["total"]
	if f.Source != "人工" || f.By != "li" || f.Value != "10170.00" {
		t.Fatal(f)
	}
	// 确认过的项目在更正后清空，要重新确认
	p = runCase("model_filled_po")
	if err := p.Resolve(Li, "unsupported_label_mismatch", "po_no", "", "原件确无订单号"); err != nil {
		t.Fatal(err)
	}
	if err := p.Resolve(Li, "missing", "po_no", "PO-2026-0101", "采购员补充订单号"); err != nil {
		t.Fatal(err)
	}
	if len(p.Resolved) != 0 || p.Status != "ready_for_approval" {
		t.Fatal(p.Resolved, reasonKeys(p))
	}
}

func TestCorrectionClearsConfirmations(t *testing.T) {
	p := runCase("low_ocr_confidence")
	if err := p.Resolve(Li, "words_mismatch", "total_words", "", "先确认大写"); err != nil {
		t.Fatal(err)
	}
	if err := p.Resolve(Li, "low_ocr", "total", "10710.00", "更正"); err != nil {
		t.Fatal(err)
	}
	if !hasReason(p, "words_mismatch:total_words") {
		t.Fatal("confirmation survived correction", reasonKeys(p))
	}
}

func TestApproveRules(t *testing.T) {
	c := caseByName("clean_ready")
	p := Process(c.Doc, c.Ex, Wu.Name, Policy{})
	if err := p.Approve(Li, p.Digest); err == nil || !strings.Contains(err.Error(), "无批准权限") {
		t.Fatal("clerk approved", err)
	}
	p = runCase("clean_ready")
	if err := p.Approve(Wu, "000000000000"); err == nil {
		t.Fatal("wrong digest approved")
	}
	if err := p.Approve(Wu, p.Digest); err != nil || p.Approval.By != "wu" {
		t.Fatal(err)
	}
	if err := p.Resolve(Li, "x", "y", "", "z"); err == nil {
		t.Fatal("approved packet resolved")
	}
}

func TestConfirmChangesDigest(t *testing.T) {
	p := runCase("words_mismatch")
	seen := p.Digest
	if err := p.Resolve(Li, "words_mismatch", "total_words", "", "核对原件"); err != nil {
		t.Fatal(err)
	}
	if err := p.Approve(Zhou, seen); err == nil {
		t.Fatal("approval used a digest taken before the confirmation")
	}
}

func TestRoutingRecordsMisses(t *testing.T) {
	c := caseByName("clean_ready")
	c.Expect = "needs_review"
	o := caseByName("words_mismatch")
	o.Expect = "ready_for_approval"
	_, r := Score([]Case{c, o})
	if len(r.Missed) != 1 || r.Missed[0] != "clean_ready" || len(r.OverFlagged) != 1 || r.ReadyShare != "0/2" {
		t.Fatal(r)
	}
}

func TestDigestCoversFields(t *testing.T) {
	a := runCase("clean_ready")
	b := runCase("clean_ready")
	if a.Digest != b.Digest {
		t.Fatal("digest not stable")
	}
	b.Fields["bank_account"].Value = "62170000000009999"
	b.recheck()
	if a.Digest == b.Digest {
		t.Fatal("digest ignores account")
	}
	c := runCase("clean_ready")
	c.Items[0].Qty = 199
	if c.digest() == a.Digest {
		t.Fatal("digest ignores items")
	}
	d := runCase("clean_ready")
	d.Fields["total"].Source = "人工"
	if d.digest() == a.Digest {
		t.Fatal("digest ignores source")
	}
}

func TestAutoApproveRules(t *testing.T) {
	d := BuildInvoice(specB())
	if p := Process(d, ModelOutput(d), Li.Name, Policy{}); p.Status != "ready_for_approval" {
		t.Fatal("auto approve while disabled")
	}
	if p := Process(d, ModelOutput(d), Li.Name, Policy{Limit: 226000}); p.Status != "auto_approved" {
		t.Fatal("limit boundary")
	}
	if p := Process(d, ModelOutput(d), Li.Name, Policy{Limit: 225999}); p.Status != "ready_for_approval" {
		t.Fatal("over limit auto approved")
	}
	s := specA()
	s.Items[0].Qty, s.Items[0].Amount = 40, 180000
	s.Subtotal, s.Tax, s.Total, s.Words = 180000, 23400, 203400, "贰仟零叁拾肆元整"
	d = BuildInvoice(s)
	p := Process(d, ModelOutput(d), Li.Name, auto)
	if p.Status != "ready_for_approval" || !strings.Contains(strings.Join(p.Notes, ""), "名单") {
		t.Fatal(p.Status, p.Notes)
	}
	s = specD()
	s.Currency = "CNY"
	s.Words = "壹仟伍佰元整"
	d = BuildInvoice(s)
	saved := AutoVendors["V-GL"]
	AutoVendors["V-GL"] = true
	defer func() { AutoVendors["V-GL"] = saved }()
	if p := Process(d, ModelOutput(d), Li.Name, auto); p.Status != "auto_approved" {
		t.Fatal("cny listed vendor", p.Status, reasonKeys(p))
	}
	s.Currency = "USD"
	pos := POs["PO-2026-0104"]
	pos.Currency = "USD"
	POs["PO-2026-0104"] = pos
	defer func() { pos.Currency = "CNY"; POs["PO-2026-0104"] = pos }()
	d = BuildInvoice(s)
	if p := Process(d, ModelOutput(d), Li.Name, auto); p.Status != "ready_for_approval" || !strings.Contains(strings.Join(p.Notes, ""), "非人民币") {
		t.Fatal("usd auto approved", p.Status, p.Notes)
	}
}

func TestScoreCounts(t *testing.T) {
	fs, r := Score(Cases())
	if fs.Fields != 110 {
		t.Fatal(fs.Fields)
	}
	if fs.RawModel != (Tally{Correct: 105, Wrong: 3, Missing: 0, Overfill: 1, CorrectAbsent: 1}) {
		t.Fatal(fs.RawModel)
	}
	if fs.AfterCheck != (Tally{Correct: 105, Wrong: 2, Missing: 1, Overfill: 0, CorrectAbsent: 2}) {
		t.Fatal(fs.AfterCheck)
	}
	if fs.WrongInFlagged != 2 {
		t.Fatal(fs.WrongInFlagged)
	}
	if r.ShouldFlag != 9 || r.Flagged != 9 || len(r.Missed) != 0 || len(r.OverFlagged) != 0 || r.ReadyShare != "2/11" {
		t.Fatal(r)
	}
}

func TestTallyCategories(t *testing.T) {
	var ta Tally
	ta.add("1", true, "1", true)
	ta.add("1", true, "2", true)
	ta.add("1", true, "", false)
	ta.add("", false, "2", true)
	ta.add("", false, "", false)
	if ta != (Tally{1, 1, 1, 1, 1}) {
		t.Fatal(ta)
	}
}

func TestRawValuesKeepFormatErrors(t *testing.T) {
	raw := RawValues(Extraction{Fields: []Proposal{{Field: "tax", Value: "约一千"}, {Field: "tax", Value: "1170.00"}, {Field: "zzz", Value: "1"}}})
	if raw["tax"] != "格式错误:约一千" || len(raw) != 1 {
		t.Fatal(raw)
	}
}

func TestJudgeDetectsDifferences(t *testing.T) {
	p := runCase("clean_ready")
	if len(Judge(Want{Status: "ready_for_approval"}, p, nil)) != 0 {
		t.Fatal("judge rejects correct outcome")
	}
	wrong := []Want{
		{Status: "approved"},
		{Status: "ready_for_approval", Reasons: []string{"low_ocr:total"}},
		{Status: "ready_for_approval", Err: "x"},
		{Status: "ready_for_approval", Note: "不存在的说明"},
		{Status: "ready_for_approval", SampleAudit: true},
		{Status: "ready_for_approval", ApprovedBy: "zhou"},
	}
	for i, w := range wrong {
		if len(Judge(w, p, nil)) == 0 {
			t.Errorf("judge missed case %d", i)
		}
	}
	q := runCase("words_mismatch")
	if len(Judge(Want{Status: "needs_review", Reasons: []string{"words_mismatch:total_wordz"}}, q, nil)) == 0 {
		t.Error("judge missed a different reason of equal length")
	}
	if len(Judge(Want{Status: "ready_for_approval"}, p, errTest("boom"))) == 0 {
		t.Error("judge missed unexpected error")
	}
	if len(Judge(Want{Status: "ready_for_approval", Err: "a"}, p, errTest("b"))) == 0 {
		t.Error("judge missed wrong error")
	}
	_ = p.Approve(Zhou, p.Digest)
	p.Digest = "changed"
	if len(Judge(Want{Status: "approved", ApprovedBy: "zhou"}, p, nil)) == 0 {
		t.Error("judge missed digest drift")
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
