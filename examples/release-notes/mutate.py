"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
每个变异体对应一条规则被删掉或改错；测试失败即为“杀死”。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 数字记号
 ('check.go', 'v?\\d+(?:\\.\\d+)*%?', 'v?\\d+(?:\\.\\d+)*'),
 ('check.go', 'v?\\d+(?:\\.\\d+)*%?', 'v?\\d+%?'),
 ('check.go', 'strings.TrimPrefix(m, "v")', 'm'),
 ('check.go', '	return pr.Title + " " + pr.Detail', '	return pr.Title'),
 ('check.go', '	return pr.Title + " " + pr.Detail', '	return pr.Detail'),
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
 ('check.go', '			for _, n := range numbers(facts(pr)) {\n				allowed[n] = true\n			}\n			if pr.Advisory', '			if pr.Advisory'),
 ('check.go', '			case !pr.Public || pr.Kind == "internal":', '			case pr.Kind == "internal":'),
 ('check.go', '			case !pr.Public || pr.Kind == "internal":', '			case !pr.Public:'),
 ('check.go', '				add("internal_leak", "block", i, fmt.Sprint(ref))', '				add("internal_leak", "fact", i, fmt.Sprint(ref))'),
 ('check.go', '			case pr.Advisory != "" && !pr.AdvisoryPublic:\n				add("embargo"', '			case !pr.AdvisoryPublic:\n				add("embargo"'),
 ('check.go', '			case pr.Advisory != "" && !pr.AdvisoryPublic:\n				add("embargo"', '			case pr.Advisory != "":\n				add("embargo"'),
 ('check.go', '				add("embargo", "block", i, fmt.Sprint(ref))\n				continue', '				add("embargo", "block", i, fmt.Sprint(ref))'),
 ('check.go', 'has && pr.Kind != want {', 'pr.Kind != want {'),
 ('check.go', 'has && pr.Kind != want {', 'false {'),
 ('check.go', 'it.Section == "security" && !containsFold(it.Text, pr.Advisory)', 'false'),
 ('check.go', 'it.Section == "security" && !containsFold(it.Text, pr.Advisory)', '!containsFold(it.Text, pr.Advisory)'),
 # 文字检查
 ('check.go', '			if !allowed[n] {\n				add("unsupported_number"', '			if false {\n				add("unsupported_number"'),
 ('check.go', '			if containsFold(it.Text, t) {\n				add("internal_term"', '			if false {\n				add("internal_term"'),
 ('check.go', '				add("internal_term", "block", i, t)', '				add("internal_term", "fact", i, t)'),
 ('check.go', 'pr.Advisory != "" && !pr.AdvisoryPublic && containsFold(it.Text, pr.Advisory)', 'false'),
 ('check.go', 'pr.Advisory != "" && !pr.AdvisoryPublic && containsFold(it.Text, pr.Advisory)', 'pr.Advisory != "" && containsFold(it.Text, pr.Advisory)'),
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
 ('workflow.go', '	h := sha256.Sum256([]byte(b.String()))', '	h := sha256.Sum256([]byte(d.Version))'),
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
 ('workflow.go', '		case p.Approval.Digest != Digest(p.Draft):\n			p.revoke("内容已改动")', '		case false:\n			p.revoke("内容已改动")'),
 ('workflow.go', '		default:\n			p.Status = "approved"', '		default:'),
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
 ('workflow.go', '	if p.Approval == nil {\n		return errors.New("没有有效的批准")\n	}\n	if p.Status', '	if p.Approval == nil {\n		return nil\n	}\n	if p.Status'),
 ('workflow.go', '	if !p.Approval.allows(channel) {', '	if false {'),
 ('workflow.go', '		if pub.Channel == channel && pub.Digest == d {', '		if pub.Channel == channel {'),
 ('workflow.go', '		if pub.Channel == channel && pub.Digest == d {', '		if false {'),
 ('workflow.go', '		if c == ch {\n			return true', '		if c != "" {\n			return true'),
 # 自动发布
 ('workflow.go', '	case !pol.Enabled:', '	case false:'),
 ('workflow.go', '	case p.revalidateStatus() != "ready_for_review":\n		return fmt.Errorf("当前状态 %s，转人工"', '	case p.revalidateStatus() == "blocked":\n		return fmt.Errorf("当前状态 %s，转人工"'),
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
 # 第一轮复审补充：复审探针中的九个存活变异体（X2 X6 X7 X8 X9 X11 X14 X17 X30）
 ('check.go', 'if pr.Advisory != "" && !pr.AdvisoryPublic && containsFold(it.Text, pr.Advisory) {', 'if inRel[pr.ID] && pr.Advisory != "" && !pr.AdvisoryPublic && containsFold(it.Text, pr.Advisory) {'),
 ('check.go', '		if out[a].Item != out[b].Item {\n			return out[a].Item < out[b].Item\n		}', ''),
 ('workflow.go', '		case p.Status != "ready_for_review":\n			p.revoke("校验不再通过")', ''),
 ('workflow.go', '	if p.Status != "ready_for_review" && p.Status != "approved" {', '	if p.Status != "ready_for_review" {'),
 ('workflow.go', '	if i < 0 || i >= len(p.Draft.Items) {\n		return errors.New("没有这一条")\n	}\n	it := &p.Draft.Items[i]', '	if i < 0 || i > len(p.Draft.Items) {\n		return errors.New("没有这一条")\n	}\n	it := &p.Draft.Items[i]'),
 ('workflow.go', '	it.By = user\n', ''),
 ('workflow.go', '	case p.revalidateStatus() != "ready_for_review":\n		return fmt.Errorf("当前状态 %s，转人工"', '	case p.revalidateStatus() != "ready_for_review" && p.Status != "approved":\n		return fmt.Errorf("当前状态 %s，转人工"'),
 ('workflow.go', 'Publication{Channel: channel, Digest: d, By: p.Approval.By}', 'Publication{Channel: channel, Digest: d, By: "gao"}'),
 ('check.go', '		for _, t := range InternalTerms {', '		for _, t := range InternalTerms {\n			if it.Section == "summary" {\n				break\n			}'),
 # 第一轮复审补充：摘要覆盖栏目与依据（M1）
 ('workflow.go', '		fmt.Fprintf(&b, "%s|%v|%q\\n", it.Section, it.Refs, it.Text)', ''),
 ('workflow.go', '		fmt.Fprintf(&b, "%s|%v|%q\\n", it.Section, it.Refs, it.Text)', '		fmt.Fprintf(&b, "%s|%q\\n", it.Section, it.Text)'),
 ('workflow.go', '		fmt.Fprintf(&b, "%s|%v|%q\\n", it.Section, it.Refs, it.Text)', '		fmt.Fprintf(&b, "%v|%q\\n", it.Refs, it.Text)'),
 # 任何修改都撤销批准；发布核对状态（M1）
 ('workflow.go', '	p.Log = append(p.Log, fmt.Sprintf("改写第 %d 条 %s：%s", i+1, user, note))\n	p.revoke("草稿被修改")', '	p.Log = append(p.Log, fmt.Sprintf("改写第 %d 条 %s：%s", i+1, user, note))'),
 ('workflow.go', '		p.Approval = nil\n	}\n}', '	}\n}'),
 # 自动发布资格（M2）
 ('workflow.go', '	case !Releases[p.Draft.Version].Nightly:\n		return errors.New("不是每晚构建，转人工")\n', ''),
 ('workflow.go', '	case p.Draft.Source != "model":\n		return fmt.Errorf("来源为 %s，转人工", p.Draft.Source)\n', ''),
 ('workflow.go', '		if it.By != "" {\n			return errors.New("含人写的条目，转人工")\n		}\n', ''),
 ('data.go', '	"2.5.0-nightly.20261209": {Version: "2.5.0-nightly.20261209", Previous: "2.4.0", PRs: []int{445, 447}, Nightly: true},', '	"2.5.0-nightly.20261209": {Version: "2.5.0-nightly.20261209", Previous: "2.4.0", PRs: []int{445, 447}},'),
 # 格式检查（M2）
 ('check.go', '		if hasMarkup(it.Text) {\n			add("markup", "block", i, "")\n		}', ''),
 ('check.go', '			add("markup", "block", i, "")', '			add("markup", "fact", i, "")'),
 # 全角数字、公告编号、大小写（S1 S2 S4）
 ('check.go', '	s = advisoryRe.ReplaceAllString(narrow(s), " ")', '	s = advisoryRe.ReplaceAllString(s, " ")'),
 ('check.go', '	s = advisoryRe.ReplaceAllString(narrow(s), " ")', '	s = narrow(s)'),
 ('check.go', '		case r == \'％\':\n			return \'%\'', ''),
 ('check.go', '`(?i)GHSA(?:-[0-9a-z]{4}){3}|CVE-\\d{4}-\\d+`', '`(?i)GHSA(?:-[0-9a-z]{4}){3}`'),
 ('check.go', '	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))', '	return strings.Contains(s, sub)'),
 # 依据编号复制（S3）
 ('workflow.go', '		it.Refs = append([]int(nil), refs...)', '		it.Refs = refs'),
 ('workflow.go', '	it.By = user\n	it.Refs = append([]int(nil), it.Refs...)', '	it.By = user'),
 # 第二轮复审补充：格式检查的各个分支（正则按源文件中的写法）
 ('check.go', r'|!?\\[[^\\]]*\\]\\(', ''),
 ('check.go', r'|\\]\\[', ''),
 ('check.go', r'|<[a-z/!]', r'|<[a-z/]'),
 ('check.go', r'|<[a-z/!]', r'|<[a-z!]'),
 ('check.go', r'|<[a-z/!]', r'|<[a-z]'),
 ('check.go', r'|[a-z][a-z0-9+.-]*://', ''),
 ('check.go', r'|[a-z][a-z0-9+.-]*://', r'|https://'),
 ('check.go', r'|\\bwww\\.', ''),
 ('check.go', r'(?i)^\\s*', r'^\\s*'),
 ('check.go', r'(?i)^\\s*', r'(?i)\\s*'),
 ('check.go', r'(?:#|[-*+>]\\s|', r'(?:[-*+>]\\s|'),
 ('check.go', r'[-*+>]\\s|', r'[-*+]\\s|'),
 ('check.go', r'|\\d+[.)]\\s|', r'|'),
 ('check.go', r'|\\d+[.)]\\s|', r'|\\d+[.]\\s|'),
 ('check.go', r'|(?:-{3,}|\\*{3,}|={3,}|_{3,})\\s*$', ''),
 ('check.go', r'(?:-{3,}|\\*{3,}|={3,}|_{3,})', r'(?:\\*{3,}|={3,}|_{3,})'),
 ('check.go', r'(?:-{3,}|\\*{3,}|={3,}|_{3,})', r'(?:-{3,}|={3,}|_{3,})'),
 ('check.go', r'(?:-{3,}|\\*{3,}|={3,}|_{3,})', r'(?:-{3,}|\\*{3,}|_{3,})'),
 ('check.go', r'(?:-{3,}|\\*{3,}|={3,}|_{3,})', r'(?:-{3,}|\\*{3,}|={3,})'),
 ('check.go', r'|`{3,}|~{3,}|', r'|~{3,}|'),
 ('check.go', r'|`{3,}|~{3,}|', r'|`{3,}|'),
 ('check.go', r'|\\[[^\\]]+\\]:)', r')'),
 ('check.go', 'markupRe.MatchString(stripCode(s))', 'markupRe.MatchString(s)'),
 ('check.go', 'strings.ContainsAny(s, "\\r\\n") || markupRe', 'markupRe'),
 ('check.go', 'strings.ContainsAny(s, "\\r\\n") || markupRe', 'strings.ContainsAny(s, "\\n") || markupRe'),
 # 行内代码的剥离
 ('check.go', '			b.WriteString("\\uFFFC")', '			b.WriteString(" ")'),
 ('check.go', "		case '\\\\':\n			b.WriteByte(s[i])\n			i++\n			if i < len(s) {", "		case '\\\\':\n			b.WriteByte(s[i])\n			i++\n			if false {"),
 ('check.go', '			if j := closingRun(s, i+n, n); j >= 0 {', '			if j := closingRun(s, i+n, n); j >= 0 && n == 1 {'),
 ('check.go', '		if m == n {\n			return k\n		}', '		if m >= n {\n			return k\n		}'),
 ('check.go', '		if m == n {\n			return k\n		}', '		if m <= n {\n			return k\n		}'),
 ('check.go', '			i = j + n\n', '			i = j + 1\n'),
 ('check.go', '		k += m\n', '		k++\n'),
 # 公告编号对账（S2）
 ('check.go', '			if seenAdv[u] || advs[u] || unpublishedAdvisory(u) {', '			if seenAdv[u] || unpublishedAdvisory(u) {'),
 ('check.go', '			if seenAdv[u] || advs[u] || unpublishedAdvisory(u) {', '			if seenAdv[u] || advs[u] {'),
 ('check.go', '			if seenAdv[u] || advs[u] || unpublishedAdvisory(u) {', '			if advs[u] || unpublishedAdvisory(u) {'),
 ('check.go', '			u := strings.ToUpper(id)', '			u := id'),
 ('check.go', '				advs[strings.ToUpper(pr.Advisory)] = true', '				advs[pr.Advisory] = true'),
 ('check.go', '			if pr.Advisory != "" {\n				advs[', '			if false {\n				advs['),
 ('check.go', '			add("unknown_advisory", "fact", i, u)', '			add("unknown_advisory", "block", i, u)'),
 ('check.go', '		if pr.Advisory != "" && !pr.AdvisoryPublic && strings.EqualFold(pr.Advisory, id) {', '		if pr.Advisory != "" && strings.EqualFold(pr.Advisory, id) {'),
 ('check.go', '		if pr.Advisory != "" && !pr.AdvisoryPublic && strings.EqualFold(pr.Advisory, id) {', '		if pr.Advisory != "" && !pr.AdvisoryPublic && pr.Advisory == id {'),
 # 发布、批准与自动发布前重新校验（N3）
 ('workflow.go', 'func (p *Package) Publish(channel string) error {\n	p.revalidate()\n', 'func (p *Package) Publish(channel string) error {\n'),
 ('workflow.go', '		return errors.New("修改过草稿的人不能批准")\n	}\n	p.revalidate()\n', '		return errors.New("修改过草稿的人不能批准")\n	}\n'),
 ('workflow.go', '	case p.revalidateStatus() != "ready_for_review":\n		return fmt.Errorf("当前状态 %s，转人工"', '	case p.Status != "ready_for_review":\n		return fmt.Errorf("当前状态 %s，转人工"'),
 ('workflow.go', '	p.revalidate()\n	p.Log = append(p.Log, fmt.Sprintf("校验', '	p.Log = append(p.Log, fmt.Sprintf("校验'),
 ('workflow.go', '	p.revalidate()\n	return p.Status\n', '	return p.Status\n'),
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
