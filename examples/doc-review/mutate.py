"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
每个变异体对应一条规则被删掉或改错；测试失败即为“杀死”。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 字段依据
 ('review.go', '	if ev == nil {\n		return nil, "no_evidence"\n	}\n', '	if ev == nil {\n		return &Field{Name: pr.Field, Value: pr.Value, Source: "原文", OCR: 1}, ""\n	}\n'),
 ('review.go', 'if ev.Page < 0 || ev.Page >= len(d.Pages) || ev.Line < 0 || ev.Line >= len(d.Pages[ev.Page].Lines) {\n		return nil, "bad_location"', 'if ev.Page < 0 || ev.Page >= len(d.Pages) || ev.Line >= len(d.Pages[ev.Page].Lines) {\n		return nil, "bad_location"'),
 ('review.go', '	if ev.Quote == "" || !strings.Contains(ln.Text, ev.Quote) {\n		return nil, "quote_not_found"', '	if !strings.Contains(ln.Text, ev.Quote) {\n		return nil, "quote_not_found"'),
 ('review.go', '	if ev.Quote == "" || !strings.Contains(ln.Text, ev.Quote) {\n		return nil, "quote_not_found"', '	if ev.Quote == "" {\n		return nil, "quote_not_found"'),
 ('review.go', '	if !ok || q != v {\n		return nil, "value_not_in_quote"', '	if !ok {\n		return nil, "value_not_in_quote"'),
 ('review.go', '	v, ok := normalize(spec.Kind, pr.Value)\n	if !ok {\n		return nil, "bad_format"\n	}', '	v, _ := normalize(spec.Kind, pr.Value)'),
 # 多条提议
 ('review.go', '		if old, seen := p.Fields[pr.Field]; seen && old.Value != f.Value {', '		if old, seen := p.Fields[pr.Field]; false && seen && old.Value != f.Value {'),
 ('review.go', '			p.Notes = append(p.Notes, "忽略未知字段 "+pr.Field)\n			continue', '			p.Notes = append(p.Notes, "忽略未知字段 "+pr.Field)\n			p.Fields[pr.Field] = &Field{Name: pr.Field, Value: pr.Value}\n			continue'),
 # 明细
 ('review.go', '|| qq != ip.Qty || qp != pp || qa != pa {', '|| qp != pp || qa != pa {'),
 ('review.go', '|| qq != ip.Qty || qp != pp || qa != pa {', '|| qq != ip.Qty || qp != pp {'),
 ('review.go', '	if p.itemIssues > 0 {\n		add("item_unsupported", "items")\n	}\n', ''),
 ('review.go', '	if len(p.Items) == 0 {\n		add("missing", "items")\n	}\n', ''),
 ('review.go', '		if int64(it.Qty)*it.Price != it.Amount {', '		if false {'),
 ('review.go', '	if okS && len(p.Items) > 0 && itemSum != sub {', '	if false {'),
 # 识别置信度与字段缺失
 ('review.go', 'if f.Source == "原文" && f.OCR < MinOCR {', 'if f.Source == "原文" && f.OCR < MinOCR-0.001 {'),
 ('review.go', 'if f.Source == "原文" && f.OCR < MinOCR {', 'if f.OCR < MinOCR {'),
 ('review.go', '			add("unsupported_"+issue, name)\n', ''),
 ('fixtures.go', 'const MinOCR = 0.85', 'const MinOCR = 0.60'),
 # 单据级核对
 ('review.go', '	if okS && okT && okA && sub+tax != tot {', '	if false {'),
 ('review.go', '	if w, ok := p.cents("total_words"); ok && okA && w != tot {', '	if w, ok := p.cents("total_words"); false && ok && okA && w != tot {'),
 ('review.go', '	if dt, ok := p.val("invoice_date"); ok && dt > Today {', '	if dt, ok := p.val("invoice_date"); ok && dt >= Today {'),
 ('review.go', '	if dt, ok := p.val("invoice_date"); ok && dt > Today {', '	if dt, ok := p.val("invoice_date"); false && ok && dt > Today {'),
 ('review.go', 'ok && Paid[tid+"|"+no] {', 'ok && Paid[tid+"|"+no] || strings.HasSuffix(no, "12000") {'),
 ('review.go', '		if tid, ok := p.val("vendor_tax_id"); ok && Paid[tid+"|"+no] {', '		if _, ok := p.val("vendor_tax_id"); ok && Paid[Vendors["V-HD"].TaxID+"|"+no] {'),
 ('review.go', 'if hasCur && cur != po.Currency {', 'if false {'),
 ('review.go', '	case duplicate:\n', '	case false:\n'),
 ('review.go', '					p.Instruction = true', '					p.Instruction = false'),
 # 摘要
 ('review.go', 'parts = append(parts, name+"="+f.Value+"@"+f.Source)', 'parts = append(parts, name+"="+f.Value)'),
 ('review.go', '		parts = append(parts, fmt.Sprintf("item=%s|%d|%d|%d", it.Desc, it.Qty, it.Price, it.Amount))\n', ''),
 ('review.go', '	parts = append(parts, "resolved="+strings.Join(keys, ","))\n', ''),
 # 人工复核
 ('review.go', '	if u.Role != "ap_clerk" && u.Role != "ap_approver" {\n		return errors.New("无复核权限")', '	if false {\n		return errors.New("无复核权限")'),
 ('review.go', '	if p.Status == "blocked" {\n		return errors.New("重复发票已拦截，不接受复核")', '	if false {\n		return errors.New("重复发票已拦截，不接受复核")'),
 ('review.go', '	if strings.TrimSpace(note) == "" {', '	if note == "" {'),
 ('review.go', '	if !open {\n		return errors.New("无此待复核项: " + key)', '	if false {\n		return errors.New("无此待复核项: " + key)'),
 ('review.go', '		v, ok := normalize(spec.Kind, value)\n		if !ok {\n			return errors.New("更正值格式不合法")\n		}', '		v, _ := normalize(spec.Kind, value)'),
 ('review.go', '		p.Fields[field] = &Field{Name: field, Value: v, Source: "人工", By: u.Name}', '		p.Fields[field] = &Field{Name: field, Value: v, Source: "原文", By: u.Name, OCR: 1}'),
 ('review.go', '		p.Resolved = map[string]string{}\n', ''),
 ('review.go', '		delete(p.issues, field)\n', ''),
 # 批准
 ('review.go', '	if p.Status == "blocked" {\n		return errors.New("重复发票已拦截")', '	if false {\n		return errors.New("重复发票已拦截")'),
 ('review.go', '	if u.Role != "ap_approver" {\n		return errors.New("无批准权限")', '	if false {\n		return errors.New("无批准权限")'),
 ('review.go', '	if u.Name == p.Uploader {', '	if false {'),
 ('review.go', '	if digest != p.Digest {', '	if false {'),
 ('review.go', '	if p.Status != "ready_for_approval" {\n		return errors.New("仍有未处理的复核项")', '	if p.Status == "blocked" {\n		return errors.New("仍有未处理的复核项")'),
 # 自动批准
 ('review.go', '	if pol.Limit <= 0 || p.Status != "ready_for_approval" {', '	if p.Status != "ready_for_approval" {'),
 ('review.go', '	if pol.Limit <= 0 || p.Status != "ready_for_approval" {', '	if pol.Limit <= 0 {'),
 ('review.go', '	case tot > pol.Limit:', '	case tot >= pol.Limit:'),
 ('review.go', '	case cur != "CNY":', '	case false:'),
 ('review.go', '	case p.Instruction:', '	case false:'),
 ('review.go', '	case !AutoVendors[POs[poNo].Vendor]:', '	case false:'),
 ('review.go', '		p.SampleAudit = true\n', ''),
 # 金额解析
 ('review.go', '	if !ok || len(frac) != 2 || whole == "" {', '	if !ok || whole == "" {'),
 ('review.go', "			if num == 0 {\n				num = 1\n			}\n", ''),
 ('review.go', "			total += (section + num) * 10000", "			total += (section + num) * 1000"),
 ('review.go', "			cents += d * 10", "			cents += d"),
 # 评测
 ('eval.go', '	case hasGold && hasGot && gold == got:\n		t.Correct++\n	case hasGold && hasGot:\n		t.Wrong++', '	case hasGold && hasGot:\n		t.Correct++'),
 ('eval.go', '	case hasGot:\n		t.Overfill++\n', ''),
 ('eval.go', '		if _, seen := out[p.Field]; seen {\n			continue\n		}\n', ''),
 ('eval.go', '			v = "格式错误:" + p.Value', '			continue'),
 ('eval.go', '		case should:\n			r.Missed = append(r.Missed, c.Name)\n', ''),
 ('eval.go', '	if p.Status != w.Status {', '	if false {'),
 ('eval.go', '	if want := strings.Join(w.Reasons, ","); got != want {', '	if want := strings.Join(w.Reasons, ","); len(got) != len(want) {'),
 ('eval.go', '	case w.Err != "" && !strings.Contains(err.Error(), w.Err):', '	case false:'),
 ('eval.go', '		if p.Approval.Digest != p.Digest {', '		if false {'),
 ('eval.go', '	if p.SampleAudit != w.SampleAudit {', '	if false {'),
 # 引文须为完整值
 ('review.go', '	if label != spec.Label {\n		return nil, "label_mismatch"\n	}\n', ''),
 ('review.go', '	if ev.Quote != text {\n		return nil, "quote_partial"', '	if false {\n		return nil, "quote_partial"'),
 ('review.go', 'ev.Quote == "" || ev.Quote != text {', 'ev.Quote == "" {'),
 ('review.go', '!strings.HasPrefix(label, "明细") || ev.Quote == ""', 'ev.Quote == ""'),
 # 多条提议与顺序
 ('review.go', '	for name := range p.issues {\n		delete(p.Fields, name)\n	}\n', ''),
 ('review.go', '			if _, seen := p.issues[pr.Field]; !seen {\n				p.issues[pr.Field] = "conflicting_values"', '			if true {\n				p.issues[pr.Field] = "conflicting_values"'),
 # 必填与完整性
 ('review.go', '	return !ok || cur == "CNY"', '	return cur == "CNY"'),
 ('review.go', '	return !ok || cur == "CNY"', '	return !ok'),
 ('review.go', '	if name != "total_words" {\n		return true\n	}', '	if false {\n		return true\n	}'),
 ('review.go', '	if len(p.issues) > 0 || p.itemIssues > 0 || len(p.Items) == 0 {', '	if p.itemIssues > 0 || len(p.Items) == 0 {'),
 ('review.go', '	if len(p.issues) > 0 || p.itemIssues > 0 || len(p.Items) == 0 {', '	if len(p.issues) > 0 || len(p.Items) == 0 {'),
 ('review.go', '	if len(p.issues) > 0 || p.itemIssues > 0 || len(p.Items) == 0 {', '	if len(p.issues) > 0 || p.itemIssues > 0 {'),
 ('review.go', '; !ok && p.required(name) {', '; !ok && false {'),
 ('review.go', '	if !p.complete() {\n		return errors.New("必填字段或明细缺少成立的依据")', '	if false {\n		return errors.New("必填字段或明细缺少成立的依据")'),
 ('review.go', '	case !p.complete():', '	case false:'),
 ('review.go', '	case p.handled():', '	case false:'),
 ('review.go', '	if len(p.Resolved) > 0 {\n		return true', '	if false {\n		return true'),
 ('review.go', 'if f.Source == "人工" {\n			return true', 'if false {\n			return true'),
 # 确认与更正的限制
 ('review.go', 'value == "" && (code == "missing" || ', 'value == "" && ('),
 ('review.go', 'strings.HasPrefix(code, "unsupported_") || ', ''),
 ('review.go', ' || code == "item_unsupported") {', ') {'),
 ('review.go', '	if identitySensitive[code] && u.Name == p.Uploader {', '	if false {'),
 ('review.go', '"vendor_mismatch": true, ', ''),
 ('review.go', ', "vendor_unknown": true}', '}'),
 ('review.go', '"bank_account_changed": true, ', ''),
 # 订单缺失时的主数据核对
 ('review.go', '	if vendor == nil && hasTid {', '	if false {'),
 ('review.go', '			if v.TaxID == tid {', '			if false {'),
 ('review.go', '			add("vendor_unknown", "vendor_tax_id")', '			p.Notes = append(p.Notes, "x")'),
 ('review.go', '		if po, poFound = POs[poNo]; !poFound {\n			add("po_not_found", "po_no")', '		if po, poFound = POs[poNo]; !poFound {\n			p.Notes = append(p.Notes, "x")'),
 ('review.go', '			if hasTid && tid != v.TaxID {', '			if false {'),
 ('review.go', 'ok && vendor != nil && acct != vendor.Account {', 'ok && false {'),
 ('review.go', '	if poFound {\n		if hasCur && cur != po.Currency {', '	if false {\n		if hasCur && cur != po.Currency {'),
 ('review.go', '			if it.Price != po.Price {', '			if false {'),
 ('review.go', '		if qty > po.Received {', '		if qty > po.Qty {'),
 ('review.go', '		if qty > po.Received {', '		if qty > po.Received+20 {'),
]
fails = 0
for i, (f, old, new) in enumerate(M, 1):
    p = D / f
    src = p.read_text(encoding='utf-8')
    if src.count(old) != 1:
        print(f'#{i} {f}: pattern found {src.count(old)} times'); fails += 1; continue
    p.write_text(src.replace(old, new), encoding='utf-8')
    try:
        r = subprocess.run(['go', 'test', '-count=1', '.'], cwd=D, capture_output=True, text=True)
    finally:
        p.write_text(src, encoding='utf-8')
    killed = r.returncode != 0
    print(f'#{i} {"killed" if killed else "SURVIVED"} {f}: {old[:60]!r}')
    fails += 0 if killed else 1
print(f'{len(M)} mutants, {len(M) - fails} killed')
sys.exit(1 if fails else 0)
