"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 ('protocol.go', 'strings.Join(strings.Fields(o.Query), " ")', 'o.Query'),
 ('team.go', '	if t.accepted[key(b.ID, b.Attempt)] {\n', '	if false && t.accepted[key(b.ID, b.Attempt)] {\n'),
 ('team.go', 'if r.Attempt != b.Attempt {', 'if false && r.Attempt != b.Attempt {'),
 ('team.go', '	if !t.clock.Now().Before(b.Deadline) {\n		b.Status = TimedOut\n		t.logf("report', '	if t.clock.Now().After(b.Deadline) {\n		b.Status = TimedOut\n		t.logf("report'),
 ('team.go', 'if len(r.Proposals) > 0 {', 'if false && len(r.Proposals) > 0 {'),
 ('team.go', 'if !b.allows(o.Tool) {', 'if false && !b.allows(o.Tool) {'),
 ('team.go', 'if r.Calls > b.MaxCalls ||', 'if r.Calls >= b.MaxCalls ||'),
 ('team.go', '|| len(r.Observations) > r.Calls {', '|| false {'),
 ('team.go', 'if o.Ref == "" || refs[o.Ref].Ref != "" {', 'if o.Ref == "" {'),
 ('team.go', 'if o.Ref == "" || refs[o.Ref].Ref != "" {', 'if refs[o.Ref].Ref != "" {'),
 ('team.go', '			if !ok {\n				bad = true', '			if false && !ok {\n				bad = true'),
 ('team.go', 'bad := len(f.Evidence) == 0 ||', 'bad := false ||'),
 ('team.go', '|| (f.Stance != Supports && f.Stance != Refutes)', ''),
 ('team.go', '		if e == nil {\n			e = &Evidence', '		if true {\n			e = &Evidence'),
 ('team.go', '		if !contains(e.SeenBy, k) {\n			e.SeenBy', '		if true {\n			e.SeenBy'),
 ('team.go', '	case len(sup) > 0 && len(ref) > 0:\n		a.Verdict = "contested"\n	case len(ref) > 0:\n		a.Verdict = "refuted"\n	case len(missing) > 0:\n		a.Verdict = "incomplete"\n',
            '	case len(missing) > 0:\n		a.Verdict = "incomplete"\n	case len(sup) > 0 && len(ref) > 0:\n		a.Verdict = "contested"\n	case len(ref) > 0:\n		a.Verdict = "refuted"\n'),
 ('team.go', 'case len(sup) >= t.pol.MinSources:', 'case len(sup) > t.pol.MinSources:'),
 ('team.go', 'case len(sup) >= t.pol.MinSources:', 'case len(sup)+len(agents) >= t.pol.MinSources:'),
 ('team.go', 'if tool, ok := Catalog[name]; !ok || !tool.ReadOnly {\n			t.logf', 'if _, ok := Catalog[name]; !ok {\n			t.logf'),
 ('team.go', 'if maxCalls <= 0 || t.reserved+maxCalls > t.pol.TeamCalls {', 'if maxCalls <= 0 || t.reserved+maxCalls >= t.pol.TeamCalls {'),
 ('team.go', 'if maxCalls <= 0 || t.reserved+maxCalls > t.pol.TeamCalls {', 'if t.reserved+maxCalls > t.pol.TeamCalls {'),
 ('team.go', 'if len(t.order) >= t.pol.MaxBriefs {', 'if len(t.order) > t.pol.MaxBriefs {'),
 ('team.go', 'if b.Attempt >= t.pol.MaxAttempts {', 'if b.Attempt > t.pol.MaxAttempts {'),
 ('team.go', '	t.reserved += b.MaxCalls\n	b.Attempt++', '	b.Attempt++'),
 ('team.go', 'if t.reserved+b.MaxCalls > t.pol.TeamCalls {', 'if false {'),
 ('team.go', 'if b.Status != TimedOut && b.Status != Failed && b.Status != Rejected {', 'if b.Status == Open {'),
 ('team.go', 'if b.Status != TimedOut && b.Status != Failed && b.Status != Rejected {', 'if b.Status != TimedOut && b.Status != Rejected {'),
 ('team.go', '			if !force {\n', '			if false {\n'),
 ('team.go', '			b.Status = TimedOut\n			b.Note = "closed by coordinator"', '			b.Note = "closed by coordinator"'),
 ('team.go', '	if t.closed != nil {\n		return "", ErrClosed', '	if false {\n		return "", ErrClosed'),
 ('team.go', '	t.expireLocked()\n	for _, id := range t.order {\n		b := t.briefs[id]\n		if b.Status == Open {', '	for _, id := range t.order {\n		b := t.briefs[id]\n		if b.Status == Open {'),
 ('team.go', '	if b.Status != Open {\n		return "", fmt.Errorf("%w: %s", ErrNotOpen', '	if false {\n		return "", fmt.Errorf("%w: %s", ErrNotOpen'),
 ('team.go', '	t.accepted[k] = true\n', ''),
 ('team.go', '	case Completed, Partial, Failed:\n', '	case Completed, Partial, Failed, Open:\n'),
 ('team.go', 'b.Status = r.Status\n	b.Calls = r.Calls', 'b.Status = Completed\n	b.Calls = r.Calls'),
 ('team.go', 'b.Status = r.Status\n	b.Calls = r.Calls', 'b.Status = r.Status\n	b.Calls = 0'),
 ('experiment.go', '			if budget >= 0 && x.CallBudget != budget {', '			if false {'),
 ('experiment.go', '			if !ok {\n				errs = append(errs, fmt.Sprintf("%s: task %s has no %s run"', '			if false && !ok {\n				errs = append(errs, fmt.Sprintf("%s: task %s has no %s run"'),
 ('experiment.go', '		if _, dup := byTask[x.Task][x.Variant]; dup {', '		if false {'),
 ('experiment.go', '			case net < 0:', '			case net < -1:'),
 ('experiment.go', 'case a.TokenRatio > rule.MaxTokenRatio:', 'case a.TokenRatio >= rule.MaxTokenRatio:'),
 ('experiment.go', 'case net >= rule.MinNetWins:', 'case net > rule.MinNetWins:'),
 ('experiment.go', 'case a.LatencyRatio <= rule.MaxLatency:', 'case a.LatencyRatio < rule.MaxLatency:'),
 ('experiment.go', 'if len(tasks) < rule.MinTasks {', 'if len(tasks) <= rule.MinTasks {'),
 ('experiment.go', '		if x.Correct && !b.Correct {', '		if x.Correct {'),
 ('experiment.go', '		if !x.Correct && b.Correct {', '		if false {'),
 ('experiment.go', 'a.Correct > best.Correct ||', 'a.Correct < best.Correct ||'),
 ('experiment.go', '(a.Correct == best.Correct && a.Tokens < best.Tokens)', '(a.Correct == best.Correct && a.Tokens > best.Tokens)'),
 ('experiment.go', '			if x.Located {\n				a.Located++', '			if true {\n				a.Located++'),
 ('check.go', 'if accepted[key(b.ID, b.Attempt)] != b.Status.Accepted() {', 'if false {'),
 ('check.go', '			} else if !contains(e.SeenBy, key(c.Brief, c.Attempt)) {', '			} else if false {'),
 ('check.go', 'if reserved != s.Reserved || s.Reserved > p.TeamCalls {', 'if s.Reserved > p.TeamCalls {'),
 ('protocol.go', 'sourceEscaper.Replace(o.Tool) + "(" + sourceEscaper.Replace(q) + ")"', 'o.Tool + "(" + q + ")"'),
 ('team.go', '	if r.Agent != b.Agent {\n', '	if false && r.Agent != b.Agent {\n'),
 ('team.go', '		if tool, ok := Catalog[o.Tool]; !ok || !tool.allowsFact(o.Fact) {', '		if false {'),
 ('team.go', '		} else if e.Fact != o.Fact || e.Text != o.Text {\n			t.logf("source %s: keeping first fact and text, later from %s ignored", src, k)\n		}',
  '		} else {\n			e.Fact, e.Text = o.Fact, o.Text\n		}'),
 ('team.go', 'if r.Attempt != b.Attempt {', 'if r.Attempt < b.Attempt {'),
 ('team.go', 'Policy{MaxBriefs: 3, MaxAttempts: 2, TeamCalls: 24, MinSources: 2}', 'Policy{MaxBriefs: 3, MaxAttempts: 2, TeamCalls: 23, MinSources: 2}'),
 ('team.go', 'Policy{MaxBriefs: 3, MaxAttempts: 2, TeamCalls: 24, MinSources: 2}', 'Policy{MaxBriefs: 3, MaxAttempts: 2, TeamCalls: 25, MinSources: 2}'),
 ('check.go', '	if len(s.Briefs) > p.MaxBriefs {\n', '	if false && len(s.Briefs) > p.MaxBriefs {\n'),
 ('check.go', '		if len(a.SupportSources) != len(sup) || len(a.RefuteSources) != len(ref) || len(a.Missing) != missing {', '		if false {'),
]
killed = 0
for i, (f, old, new) in enumerate(M, 1):
    p = D / f; src = p.read_text()
    assert src.count(old) >= 1, (i, old)
    p.write_text(src.replace(old, new, 1))
    try:
        r = subprocess.run(['go', 'test', '-count=1', '.'], cwd=D, capture_output=True, text=True, timeout=300)
    finally:
        p.write_text(src)
    ok = r.returncode != 0
    killed += ok
    print(f'M{i:02d} {"killed" if ok else "SURVIVED"} {f}: {old.strip()[:60]!r}')
print(f'{killed}/{len(M)} killed')
sys.exit(0 if killed == len(M) else 1)
