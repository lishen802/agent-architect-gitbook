"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
每个变异体对应一条规则被删掉或改错；测试失败即为“杀死”。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 数字记号
 ('check.go', 'v?\\d+(?:\\.\\d+)*%?', 'v?\\d+(?:\\.\\d+)*'),
 ('check.go', 'v?\\d+(?:\\.\\d+)*%?', 'v?\\d+%?'),
 ('check.go', 'strings.TrimPrefix(m, "v")', 'm'),
 ('check.go', 'return pr.Title + " " + pr.Detail + " " + pr.Advisory', 'return pr.Title + " " + pr.Advisory'),
 ('check.go', 'return pr.Title + " " + pr.Detail + " " + pr.Advisory', 'return pr.Title + " " + pr.Detail'),
 # 版本与栏目
 ('check.go', '	if !ok {\n		add("unknown_release", "fact", -1, d.Version)\n		return out\n	}', '	if !ok {\n		return out\n	}'),
 ('check.go', '		if !known[it.Section] {\n			add("bad_section", "fact", i, it.Section)\n			continue\n		}', '		if !known[it.Section] {\n			continue\n		}'),
 ('check.go', '		if len(it.Refs) == 0 {\n			add("no_ref", "fact", i, "")\n		}', ''),
 ('check.go', 'numbers(rel.Version + " " + rel.Previous)', 'numbers(rel.Version)'),
 ('check.go', 'numbers(rel.Version + " " + rel.Previous)', 'numbers(rel.Previous)'),
 # 依据编号
 ('check.go', '			case !ok:\n				add("unknown_ref", "fact", i, fmt.Sprint(ref))\n				continue', '			case !ok:\n				continue'),
 ('check.go', '			case !inRel[ref]:\n				add("out_of_release", "fact", i, fmt.Sprint(ref))\n				continue\n			}', '			}'),
 ('check.go', '			case !inRel[ref]:\n				add("out_of_release", "fact", i, fmt.Sprint(ref))\n				continue\n			}', '			case !inRel[ref]:\n				add("out_of_release", "fact", i, fmt.Sprint(ref))\n			}'),
 ('check.go', '			for _, n := range numbers(facts(pr)) {\n				allowed[n] = true\n			}\n			switch {', '			switch {'),
 ('check.go', '			case !pr.Public || pr.Kind == "internal":', '			case pr.Kind == "internal":'),
 ('check.go', '			case !pr.Public || pr.Kind == "internal":', '			case !pr.Public:'),
 ('check.go', '				add("internal_leak", "block", i, fmt.Sprint(ref))', '				add("internal_leak", "fact", i, fmt.Sprint(ref))'),
 ('check.go', '			case pr.Advisory != "" && !pr.AdvisoryPublic:\n				add("embargo"', '			case !pr.AdvisoryPublic:\n				add("embargo"'),
 ('check.go', '			case pr.Advisory != "" && !pr.AdvisoryPublic:\n				add("embargo"', '			case pr.Advisory != "":\n				add("embargo"'),
 ('check.go', '				add("embargo", "block", i, fmt.Sprint(ref))\n				continue', '				add("embargo", "block", i, fmt.Sprint(ref))'),
 ('check.go', 'has && pr.Kind != want {', 'pr.Kind != want {'),
 ('check.go', 'has && pr.Kind != want {', 'false {'),
 ('check.go', 'it.Section == "security" && !strings.Contains(it.Text, pr.Advisory)', 'false'),
 ('check.go', 'it.Section == "security" && !strings.Contains(it.Text, pr.Advisory)', '!strings.Contains(it.Text, pr.Advisory)'),
 # 文字检查
 ('check.go', '			if !allowed[n] {\n				add("unsupported_number"', '			if false {\n				add("unsupported_number"'),
 ('check.go', '			if strings.Contains(it.Text, t) {\n				add("internal_term"', '			if false {\n				add("internal_term"'),
 ('check.go', '				add("internal_term", "block", i, t)', '				add("internal_term", "fact", i, t)'),
 ('check.go', 'pr.Advisory != "" && !pr.AdvisoryPublic && strings.Contains(it.Text, pr.Advisory)', 'false'),
 ('check.go', 'pr.Advisory != "" && !pr.AdvisoryPublic && strings.Contains(it.Text, pr.Advisory)', 'pr.Advisory != "" && strings.Contains(it.Text, pr.Advisory)'),
 ('check.go', '			if strings.Contains(it.Text, c) {\n				add("commitment"', '			if false {\n				add("commitment"'),
 ('check.go', '				add("commitment", "fact", i, c)', '				add("commitment", "style", i, c)'),
 ('check.go', '			if strings.Contains(it.Text, bad) {\n				add("glossary"', '			if false {\n				add("glossary"'),
 ('check.go', '				add("glossary", "style", i, bad+"→"+good)', '				add("glossary", "fact", i, bad+"→"+good)'),
 ('check.go', '		if it.Section == "summary" {\n			limit = MaxSummaryRunes', '		if false {\n			limit = MaxSummaryRunes'),
 ('check.go', '; n > limit {', '; n >= limit {'),
 ('check.go', '; n > limit {', '; n > limit+5 {'),
 ('check.go', '			add("too_long", "style", i,', '			add("too_long", "fact", i,'),
 # 覆盖
 ('check.go', '		if !pr.Public || pr.Kind == "internal" || (pr.Advisory != "" && !pr.AdvisoryPublic) {\n			continue\n		}\n		if pr.Kind == "breaking"', '		if pr.Kind == "internal" {\n			continue\n		}\n		if pr.Kind == "breaking"'),
 ('check.go', '		if !pr.Public || pr.Kind == "internal" || (pr.Advisory != "" && !pr.AdvisoryPublic) {\n			continue\n		}\n		if pr.Kind == "breaking"', '		if !pr.Public || pr.Kind == "internal" {\n			continue\n		}\n		if pr.Kind == "breaking"'),
 ('check.go', '			if !coveredIn["breaking"][id] {', '			if false {'),
 ('check.go', '			if !coveredIn["migration"][id] {', '			if false {'),
 ('check.go', '			if !coveredIn["migration"][id] {', '			if !coveredIn["breaking"][id] {'),
 ('check.go', '		if !coveredIn[SectionKinds[pr.Kind]][id] {', '		if false {'),
 # 排序与级别
 ('check.go', '		if out[a].Code != out[b].Code {\n			return out[a].Code < out[b].Code\n		}', ''),
 ('check.go', '		return out[a].Detail < out[b].Detail', '		return false'),
 ('check.go', 'rank := map[string]int{"style": 1, "fact": 2, "block": 3}', 'rank := map[string]int{"style": 1, "fact": 3, "block": 2}'),
 ('check.go', 'rank := map[string]int{"style": 1, "fact": 2, "block": 3}', 'rank := map[string]int{"style": 0, "fact": 2, "block": 3}'),
 # 渲染与摘要
 ('workflow.go', '	h := sha256.Sum256([]byte(Render(d)))', '	h := sha256.Sum256([]byte(d.Version))'),
 ('workflow.go', '			if first {\n				fmt.Fprintf(&b, "\\n## %s\\n\\n", SectionTitles[sec])', '			if true {\n				fmt.Fprintf(&b, "\\n## %s\\n\\n", SectionTitles[sec])'),
 # 提交、修改
 ('workflow.go', '	d.Items = items\n', ''),
 ('workflow.go', '		it.Refs = append([]int(nil), it.Refs...)\n', ''),
 ('workflow.go', '	if !ok || u.Role != "technical_writer" {\n		return nil, errors.New', '	if !ok {\n		return nil, errors.New'),
 ('workflow.go', '(u.Role != "technical_writer" && u.Role != "release_manager")', '(u.Role != "technical_writer")'),
 ('workflow.go', '	if strings.TrimSpace(note) == "" {', '	if note == "" {'),
 ('workflow.go', '	if strings.TrimSpace(note) == "" {', '	if false {'),
 ('workflow.go', '	it := &p.Draft.Items[i]\n	it.Text, it.By = text, user\n	if refs != nil {', '	it := &p.Draft.Items[i]\n	it.Text, it.By = text, user\n	if true {'),
 ('workflow.go', '	it := &p.Draft.Items[i]\n	it.Text, it.By = text, user', '	it := &p.Draft.Items[i]\n	it.Text = text'),
 ('workflow.go', '	p.Editors[user] = true\n	p.Log = append(p.Log, fmt.Sprintf("改写', '	p.Log = append(p.Log, fmt.Sprintf("改写'),
 ('workflow.go', '	p.Editors[user] = true\n	p.Log = append(p.Log, fmt.Sprintf("删除', '	p.Log = append(p.Log, fmt.Sprintf("删除'),
 ('workflow.go', '	p.Editors[user] = true\n	p.Log = append(p.Log, fmt.Sprintf("新增', '	p.Log = append(p.Log, fmt.Sprintf("新增'),
 # 重新校验与批准失效
 ('workflow.go', '		if p.Approval.Digest != Digest(p.Draft) {\n			p.Log', '		if false {\n			p.Log'),
 ('workflow.go', '		} else if p.Status == "ready_for_review" {\n			p.Status = "approved"', '		} else if false {\n			p.Status = "approved"'),
 ('workflow.go', '	case "fact":\n		p.Status = "needs_fix"', '	case "fact":\n		p.Status = "ready_for_review"'),
 ('workflow.go', '	case "block":\n		p.Status = "blocked"', '	case "block":\n		p.Status = "needs_fix"'),
 # 批准
 ('workflow.go', '	if !ok || u.Role != "release_manager" {', '	if !ok {'),
 ('workflow.go', '	if p.Editors[user] {', '	if false {'),
 ('workflow.go', '	if p.Status != "ready_for_review" && p.Status != "approved" {', '	if p.Status == "blocked" {'),
 ('workflow.go', '	if p.Status != "ready_for_review" && p.Status != "approved" {', '	if p.Status == "needs_fix" {'),
 ('workflow.go', '	if digest != Digest(p.Draft) {\n		return errors.New("批准的摘要', '	if false {\n		return errors.New("批准的摘要'),
 ('workflow.go', '	if len(channels) == 0 {', '	if false {'),
 ('workflow.go', '		if !Channels[c] {', '		if false {'),
 ('workflow.go', 'Channels: append([]string(nil), channels...)}', 'Channels: channels}'),
 ('workflow.go', '		if i.Level == "style" {\n			style++', '		if true {\n			style++'),
 # 发布
 ('workflow.go', '	if p.Approval == nil {\n		return errors.New("没有有效的批准")\n	}\n	d := Digest(p.Draft)', '	if p.Approval == nil {\n		return nil\n	}\n	d := Digest(p.Draft)'),
 ('workflow.go', '	if p.Approval.Digest != d {\n		return errors.New', '	if false {\n		return errors.New'),
 ('workflow.go', '	if !p.Approval.allows(channel) {', '	if false {'),
 ('workflow.go', '		if pub.Channel == channel && pub.Digest == d {', '		if pub.Channel == channel {'),
 ('workflow.go', '		if pub.Channel == channel && pub.Digest == d {', '		if false {'),
 ('workflow.go', '		if c == ch {\n			return true', '		if c != "" {\n			return true'),
 # 自动发布
 ('workflow.go', '	case !pol.Enabled:', '	case false:'),
 ('workflow.go', '	case p.Status != "ready_for_review":\n		return fmt.Errorf("当前状态 %s，转人工"', '	case p.Status == "blocked":\n		return fmt.Errorf("当前状态 %s，转人工"'),
 ('workflow.go', '	case len(p.Editors) > 0:', '	case false:'),
 ('workflow.go', '		if it.Section == "security" {\n			return errors.New("含安全修复条目', '		if false {\n			return errors.New("含安全修复条目'),
 ('workflow.go', 'Channels: []string{"internal"}}', 'Channels: []string{"internal", "docs"}}'),
 # 基线与评测
 ('drafts.go', '			if !pr.Public || pr.Kind == "internal" || (pr.Advisory != "" && !pr.AdvisoryPublic) {\n				continue\n			}\n			if SectionKinds', '			if !pr.Public || pr.Kind == "internal" {\n				continue\n			}\n			if SectionKinds'),
 ('drafts.go', '		if pr.Public && pr.Kind != "internal" && (pr.Advisory == "" || pr.AdvisoryPublic) {', '		if pr.Public {'),
 ('eval.go', '	if p.Status != w.Status {', '	if false {'),
 ('eval.go', '	if by != w.ApprovedBy {', '	if false {'),
 ('eval.go', '	case w.Err != "" && (err == nil || !strings.Contains(err.Error(), w.Err)):', '	case w.Err != "" && err == nil:'),
 ('eval.go', '			if got == want && w == "style" {', '			if got == want {'),
 ('eval.go', '			if got == want && w == s.Kind {', '			if got == want {'),
 ('eval.go', '			if got == "" {\n				det.LeftToHuman++', '			if true {\n				det.LeftToHuman++'),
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
