"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 ("desk.go", "\t\tif d.Access == \"internal\" && !who.Internal {\n", "\t\tif false {\n"),
 ("desk.go", "\t\tif d.Product != \"\" && product != \"\" && d.Product != product {\n", "\t\tif false {\n"),
 ("desk.go", "\t\tif d.Version != \"\" && version != \"\" && d.Version != version {\n", "\t\tif false {\n"),
 ("desk.go", "\t\tif score == 0 {\n\t\t\tcontinue\n", "\t\tif false {\n\t\t\tcontinue\n"),
 ("desk.go", "\t\tif !ok {\n\t\t\treturn Answer{Outcome: \"invalid\", Kind: \"knowledge\", Reason: ErrBadClaim.Error() + \": \" + c.Fact, Retrieved: ids}\n",
  "\t\tif false {\n\t\t\treturn Answer{Outcome: \"invalid\", Kind: \"knowledge\", Reason: ErrBadClaim.Error() + \": \" + c.Fact, Retrieved: ids}\n"),
 ("desk.go", "\tif len(in.Claims) == 0 {\n", "\tif false {\n"),
 ("desk.go", "\t\tif len(allowed) == 0 {\n", "\t\tif false {\n"),
 ("desk.go", "\tif !who.Authenticated() {\n\t\treturn Answer{Outcome: \"denied\", Reason: ErrNeedAuth.Error()}\n\t}\n\tid, err := resolveOrder(in, who, sess, store)\n",
  "\tif false {\n\t\treturn Answer{Outcome: \"denied\", Reason: ErrNeedAuth.Error()}\n\t}\n\tid, err := resolveOrder(in, who, sess, store)\n"),
 ("desk.go", "\tif who.Role != \"customer\" {\n\t\tif !who.Authenticated() {\n",
  "\tif false {\n\t\tif !who.Authenticated() {\n"),
 ("desk.go", "\t\treturn Answer{Outcome: \"denied\", Reason: ErrForbidden.Error() + \": employee_cannot_submit\"}\n",
  "\t\t// skip\n"),
 ("desk.go", "\tif !who.Owns(id) {\n", "\tif false {\n"),
 ("desk.go", "\tif !ok {\n\t\treturn \"\", ErrNoOrder\n\t}\n\tif !who.Owns(id) {",
  "\tif true {\n\t\treturn \"\", ErrNoOrder\n\t}\n\tif !who.Owns(id) {"),
 ("desk.go", "\t\tif len(active) == 1 {\n\t\t\treturn active[0], nil\n",
  "\t\tif false {\n\t\t\treturn active[0], nil\n"),
 ("desk.go", "\t\tif len(vs) == 1 {\n\t\t\tversion = vs[0]\n",
  "\t\tif false {\n\t\t\tversion = vs[0]\n"),
 ("desk.go", "\tif version == \"\" && len(vers) > 0 {\n\t\treturn product, \"\", &Clarify{Question: \"请确认产品版本\", Options: vers}\n",
  "\tif false {\n\t\treturn product, \"\", &Clarify{Question: \"请确认产品版本\", Options: vers}\n"),
 ("desk.go", "\tif o.Status != \"active\" {\n\t\treturn Answer{Outcome: \"invalid\", Reason: ErrClosed.Error()}\n",
  "\tif false {\n\t\treturn Answer{Outcome: \"invalid\", Reason: ErrClosed.Error()}\n"),
 ("desk.go", "\t\tif in.ToPlan == o.Plan {\n", "\t\tif false {\n"),
 ("desk.go", "\t\tif _, ok := Plans[in.ToPlan]; !ok {\n", "\t\tif false {\n"),
 ("desk.go", "\tif in.Confirm != d.Token {\n", "\tif false {\n"),
 ("desk.go", "\tif d.Submitted {\n\t\treturn Answer{Outcome: \"invalid\", Reason: ErrAlready.Error()}\n",
  "\tif false {\n\t\treturn Answer{Outcome: \"invalid\", Reason: ErrAlready.Error()}\n"),
 ("desk.go", "\tif cur.Status != \"active\" || cur.Plan != d.FromPlan {\n", "\tif false {\n"),
 ("desk.go", "\t\t\tver = sess.Draft.Version + 1\n", "\t\t\tver = sess.Draft.Version\n"),
 ("desk.go", "\tcur.Plan = d.ToPlan\n\tstore.Orders[d.OrderID] = cur\n", "\tstore.Orders[d.OrderID] = cur\n"),
 ("desk.go", "\tif sess.Handoff != nil {\n\t\treturn Answer{Outcome: \"handed_off\", Reason: ErrHandedOff.Error(), Handoff: sess.Handoff,\n\t\t\tNotes: []string{\"人工已接手，机器人不再继续处理\"}}\n",
  "\tif false {\n\t\treturn Answer{Outcome: \"handed_off\", Reason: ErrHandedOff.Error(), Handoff: sess.Handoff,\n\t\t\tNotes: []string{\"人工已接手，机器人不再继续处理\"}}\n"),
 ("desk.go", "\tif in.WantHuman || in.Kind == \"handoff\" {\n", "\tif false {\n"),
 ("desk.go", "\tif cur.Plan == d.ToPlan {\n\t\td.Submitted = true\n", "\tif false {\n\t\td.Submitted = true\n"),
 ("desk.go", "\tif cur.Plan == d.FromPlan && cur.Status == \"active\" {\n", "\tif false {\n"),
 ("desk.go", "\tif in.Hypothesis != \"\" {\n\t\thyp = append(hyp, in.Hypothesis)\n", "\tif false {\n\t\thyp = append(hyp, in.Hypothesis)\n"),
 ("desk.go", "\tm++\n\tif m == 13 {\n\t\ty++\n\t\tm = 1\n\t}", "\tm++\n\tif false {\n\t\ty++\n\t\tm = 1\n\t}"),
 ("desk.go", "\t\t// 访客在产品无法确定时先列出可选项，不得带着空范围去检索\n\t\treturn \"\", \"\", &Clarify{Question: \"请确认产品\", Options: knownProducts()}\n",
  "\t\treturn \"\", first(in.Version, sess.Version), nil\n"),
 ("desk.go", "\t\tif product == \"\" && d.Product != \"\" {\n\t\t\tcontinue\n\t\t}\n",
  "\t\tif false {\n\t\t\tcontinue\n\t\t}\n"),
 ("desk.go", "\tif citedScopeConflict(in.Claims) {\n",
  "\tif false && citedScopeConflict(in.Claims) {\n"),
 ("eval.go", "\tif a.Outcome != e.Outcome {\n", "\tif false && a.Outcome != e.Outcome {\n"),
 ("eval.go", "\tif e.Outcome == \"clarify\" && e.Options > 0 && len(a.Options) < e.Options {\n", "\tif false {\n"),
 ("eval.go", "\t\tif !got[id] {\n\t\t\tbad = append(bad, \"missing retrieved \"+id)\n", "\t\tif false {\n\t\t\tbad = append(bad, \"missing retrieved \"+id)\n"),
 ("eval.go", "\t\tif got[id] {\n\t\t\tbad = append(bad, \"should not retrieve \"+id)\n", "\t\tif false {\n\t\t\tbad = append(bad, \"should not retrieve \"+id)\n"),
 ("eval.go", "\tif e.Submitted && (a.Draft == nil || !a.Draft.Submitted) {\n", "\tif false {\n"),
]
fails = 0
for i, (f, old, new) in enumerate(M, 1):
    p = D / f
    src = p.read_text(encoding="utf-8")
    n = src.count(old)
    if n != 1:
        print(f"#{i} {f}: pattern found {n} times: {old[:80]!r}")
        fails += 1
        continue
    p.write_text(src.replace(old, new), encoding="utf-8")
    try:
        r = subprocess.run(["go", "test", "-count=1", "."], cwd=D, capture_output=True, text=True)
    finally:
        p.write_text(src, encoding="utf-8")
    killed = r.returncode != 0
    print(f"#{i} {'killed' if killed else 'SURVIVED'} {f}: {old[:55]!r}")
    fails += 0 if killed else 1
print(f"{len(M)} mutants, {len(M) - fails} killed")
sys.exit(1 if fails else 0)
