package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Line 是识别服务给出的一行文本及其识别置信度。
type Line struct {
	Text string
	Conf float64
}

type Page struct{ Lines []Line }

type Doc struct {
	ID    string
	Pages []Page
}

// ItemSpec 与 InvoiceSpec 只用于构造教学用发票文本。
type ItemSpec struct {
	Desc   string
	Qty    int
	Price  int64
	Amount int64
	Page   int // 0 或 1
}

type InvoiceSpec struct {
	ID, No, Date, Vendor, Account, PO, Currency string
	Items                                       []ItemSpec
	Subtotal, Tax, Total                        int64
	Words                                       string
	Omit                                        map[string]bool    // 不出现在原文中的标签
	Conf                                        map[string]float64 // 按标签覆盖识别置信度
	Extra                                       []string           // 追加在最后一页的文本
}

func money(c int64) string {
	s := strconv.FormatInt(c/100, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%s.%02d", b.String(), c%100)
}

func plain(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }

func itemText(it ItemSpec) string {
	return fmt.Sprintf("%s | %d | %s | %s", it.Desc, it.Qty, money(it.Price), money(it.Amount))
}

// BuildInvoice 按规格生成识别文本。
func BuildInvoice(s InvoiceSpec) Doc {
	v := Vendors[s.Vendor]
	acct := v.Account
	if s.Account != "" {
		acct = s.Account
	}
	pages := []Page{{}, {}}
	add := func(p int, label, value string) {
		if s.Omit[label] {
			return
		}
		conf := 0.97
		if c, ok := s.Conf[label]; ok {
			conf = c
		}
		pages[p].Lines = append(pages[p].Lines, Line{Text: label + "：" + value, Conf: conf})
	}
	add(0, "发票号码", s.No)
	add(0, "开票日期", s.Date)
	add(0, "销售方", v.Name)
	add(0, "纳税人识别号", v.TaxID)
	add(0, "收款账号", acct)
	add(0, "采购订单", s.PO)
	add(0, "币种", s.Currency)
	for _, it := range s.Items {
		label := "明细"
		if it.Page == 1 {
			label = "明细（续）"
		}
		add(it.Page, label, itemText(it))
	}
	last := 0
	if len(pages[1].Lines) > 0 {
		last = 1
	}
	add(last, "金额合计（不含税）", money(s.Subtotal))
	add(last, "税额合计", money(s.Tax))
	if s.Words != "" {
		add(last, "价税合计（大写）", s.Words)
	}
	add(last, "价税合计（小写）", money(s.Total))
	for _, e := range s.Extra {
		pages[last].Lines = append(pages[last].Lines, Line{Text: e, Conf: 0.96})
	}
	if last == 0 {
		pages = pages[:1]
	}
	return Doc{ID: s.ID, Pages: pages}
}

// ModelOutput 模拟受控模型调用的结构化输出：对原文中出现的每个标签给出值和引文。
// 场景再在此基础上改动，模拟漏抽、补造和错配。
func ModelOutput(d Doc) Extraction {
	var ex Extraction
	for pi, pg := range d.Pages {
		for li, ln := range pg.Lines {
			label, quote, ok := strings.Cut(ln.Text, "：")
			if !ok {
				continue
			}
			ev := &Evidence{Page: pi, Line: li, Quote: quote}
			if strings.HasPrefix(label, "明细") {
				parts := strings.Split(quote, " | ")
				q, _ := strconv.Atoi(parts[1])
				ex.Items = append(ex.Items, ItemProposal{Desc: parts[0], Qty: q,
					Price: strings.ReplaceAll(parts[2], ",", ""), Amount: strings.ReplaceAll(parts[3], ",", ""), Ev: ev})
				continue
			}
			for _, name := range FieldOrder {
				if Fields[name].Label == label {
					ex.Fields = append(ex.Fields, Proposal{Field: name, Value: modelValue(Fields[name].Kind, quote), Ev: ev, SelfConf: 0.95})
				}
			}
		}
	}
	return ex
}

// modelValue 模拟模型按输出约定改写格式：金额去掉千分位，日期改成 ISO 格式。
func modelValue(kind, quote string) string {
	switch kind {
	case "money":
		return strings.ReplaceAll(quote, ",", "")
	case "date":
		if v, ok := normalize("date", quote); ok {
			return v
		}
	}
	return quote
}
