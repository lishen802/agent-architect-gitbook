"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
每个变异体对应一条规则被删掉或改错；测试失败即为“杀死”。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 指标解析
 ('query.go', '	if len(cands) == 1 {\n		if in.Metric != "" && in.Metric != cands[0] {', '	if len(cands) == 1 {\n		if false {'),
 ('query.go', '	if in.UserChoice != "" {\n		if !contains(cands, in.UserChoice) {', '	if in.UserChoice != "" {\n		if false {'),
 ('query.go', '	if in.UserChoice != "" {\n', '	if in.Metric != "" {\n		return Metrics[in.Metric], nil\n	}\n	if in.UserChoice != "" {\n'),
 ('query.go', '	cands, ok := Glossary[in.Term]\n	if !ok {', '	cands, ok := Glossary[in.Term]\n	if false && !ok {'),
 # 维度
 ('query.go', 'if len(in.Dims) > pol.MaxDims {', 'if len(in.Dims) > pol.MaxDims+1 {'),
 ('query.go', '		case dim.Detail:\n			return nil, fmt.Errorf("%w: %s", ErrDetail, d)\n', ''),
 ('query.go', '		case dim.Relation == "one_to_many":\n			return nil, fmt.Errorf("%w: %s", ErrFanout, d)\n', ''),
 ('query.go', '		case !contains(m.Dims, d):\n', '		case false:\n'),
 ('query.go', '		case seen[d]:\n', '		case false:\n'),
 # 过滤
 ('query.go', 'if !ok || !dim.Filter {', 'if !ok {'),
 ('query.go', '		if len(vals) == 0 {\n', '		if false {\n'),
 ('query.go', '			if !dom[v] {\n', '			if false {\n'),
 # 时间
 ('query.go', '	if in.Time == "" {\n		return nil, &Clarify', '	if false {\n		return nil, &Clarify'),
 ('query.go', 'if !start.Before(snap.LoadedThrough) {', 'if false {'),
 ('query.go', '	if end.After(snap.LoadedThrough) {\n		end = snap.LoadedThrough\n', '	if end.After(snap.LoadedThrough) {\n'),
 ('query.go', '		p.Partial = true\n', ''),
 ('query.go', 'if err != nil || k <= 0 || k > 366 {', 'if err != nil || k < 0 || k > 366 {'),
 ('query.go', 'if err != nil || k <= 0 || k > 366 {', 'if err != nil || k <= 0 {'),
 ('query.go', 'n := now.In(CST)', 'n := now.UTC()'),
 ('query.go', '		return monthStart.AddDate(0, -1, 0), monthStart, nil', '		return monthStart.AddDate(0, -1, 0), monthStart.AddDate(0, 0, 1), nil'),
 # 权限
 ('query.go', '			if !who.Sees(r) {', '			if false {'),
 ('query.go', '			if !who.Sees(snap.Stores[s].Region) {', '			if false {'),
 ('query.go', '		if r == region && region != "" {', '		if r == region || region == "" {'),
 ('engine.go', '	if who.All() {\n		return true\n	}\n	return who.Sees', '	if true {\n		return true\n	}\n	return who.Sees'),
 # 代价与排序
 ('query.go', 'if p.EstGroups > pol.MaxGroups {', 'if p.EstGroups > pol.MaxGroups+10 {'),
 ('query.go', '				g *= len(vals)', '				g *= len(domain(snap, d))'),
 ('query.go', '	if in.Order != "" && len(p.Dims) == 0 {', '	if false {'),
 ('query.go', 'if in.Limit < 0 || in.Limit > pol.MaxLimit {', 'if in.Limit < 0 {'),
 ('query.go', '	case "", "asc", "desc":\n', '	case "", "asc", "desc", "up":\n'),
 # 执行
 ('engine.go', 'if at.Before(p.Start) || !at.Before(p.End) {', 'if at.Before(p.Start) || at.After(p.End) {'),
 ('engine.go', 'if !m.Include(o) || !visible(o, who, snap) || !matches(o, p.Filters, snap) {', 'if !visible(o, who, snap) || !matches(o, p.Filters, snap) {'),
 ('engine.go', 'if !m.Include(o) || !visible(o, who, snap) || !matches(o, p.Filters, snap) {', 'if !m.Include(o) || !visible(o, who, snap) {'),
 ('engine.go', '		return o.At.In(CST).Format("2006-01-02")', '		return o.At.Format("2006-01-02")'),
 ('engine.go', '		if len(p.Dims) > 0 && r.Orders < pol.MinGroupOrders {', '		if len(p.Dims) > 0 && r.Orders < pol.MinGroupOrders-1 {'),
 ('engine.go', '	} else if total.Orders < pol.MinGroupOrders {\n		a.Notes = append(a.Notes, fmt.Sprintf("结果所依据的订单少于 %d 笔，不披露数值", pol.MinGroupOrders))\n', '	} else if false {\n		a.Notes = append(a.Notes, fmt.Sprintf("结果所依据的订单少于 %d 笔，不披露数值", pol.MinGroupOrders))\n'),
 ('engine.go', '	} else if total.Orders < pol.MinGroupOrders {', '	} else if total.Orders < pol.MinGroupOrders-1 {'),
 ('engine.go', '	} else if total.Orders < pol.MinGroupOrders {', '	} else if total.Orders <= pol.MinGroupOrders {'),
 ('engine.go', '	} else {\n		a.Total = format(m, total.Num, total.Den)\n	}', '	}\n	a.Total = format(m, total.Num, total.Den)'),
 ('engine.go', '		if a.Suppressed != b.Suppressed {\n			return !a.Suppressed\n		}\n', ''),
 ('engine.go', '		if order == "asc" {\n			return l < r\n		}', '		if order == "asc" {\n			return l > r\n		}'),
 ('engine.go', '	if p.Limit > 0 && len(rows) > p.Limit {', '	if false {'),
 ('engine.go', '	if total.Orders == 0 {\n', '	if false {\n'),
 ('engine.go', '		t := (num*2000 + den) / (2 * den)', '		t := num * 1000 / den'),
 ('engine.go', 'contains(p.Dims, "region") && groups[Unassigned] != nil', 'false'),
 ('query.go', '	if s.Region == "" {\n		return Unassigned\n	}\n	return s.Region', '	return s.Region'),
 # 结果说明
 ('narrative.go', '	if digit.MatchString(placeholder.ReplaceAllString(tmpl, "")) {', '	if false {'),
 ('narrative.go', '			if r.Suppressed {\n', '			if false {\n'),
 ('narrative.go', '			if a.Total == "" {\n', '			if false {\n'),
 ('narrative.go', '		if strings.HasPrefix(s, "假设：") {\n			continue\n		}\n', '		continue\n'),
 ('narrative.go', 'causal      = []string{"导致", "因为", "由于", "原因是", "造成", "归因于"}', 'causal      = []string{"导致", "因为", "造成"}'),
 ('narrative.go', 'digit       = regexp.MustCompile(`[0-9０-９]`)', 'digit       = regexp.MustCompile(`[0-9]`)'),
 ('narrative.go', '	if a.Outcome != "answered" {\n', '	if false {\n'),
 # 判定
 ('eval.go', '	if e.Outcome == "clarify" && len(a.Options) < e.Options {', '	if false {'),
 ('eval.go', '		if len(got) != len(e.Rows) {', '		if false {'),
 ('eval.go', '			case v == "-" && !r.Suppressed:', '			case false:'),
 ('eval.go', '	if a.Scope != e.Scope {', '	if false {'),
 ('eval.go', '		if a.Total != "" {', '		if false {'),
 ('eval.go', '			if i >= len(a.Rows) || a.Rows[i].Key != k {', '			if i >= len(a.Rows) {'),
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
