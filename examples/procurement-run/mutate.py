"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 准备草稿：系统校验模型提议
 ("flow.go", "\tif !ok || !u.member(p.Project) {\n\t\treturn e.stop(t, StDenied, \"not_project_member\")", "\tif !ok {\n\t\treturn e.stop(t, StDenied, \"not_project_member\")"),
 ("flow.go", "\tif why == \"ambiguous_item\" {\n", "\tif false {\n"),
 ("flow.go", "\t\tif p.Name != \"\" && strings.HasPrefix(it.Name, p.Name) {\n", "\t\tif strings.Contains(it.Name, p.Name) {\n"),
 ("flow.go", "\tif p.Qty < 1 || p.Qty > it.MaxQty {\n\t\treturn e.stop(t, StInvalid, \"qty_out_of_range\")", "\tif p.Qty > it.MaxQty {\n\t\treturn e.stop(t, StInvalid, \"qty_out_of_range\")"),
 ("flow.go", "\tif !e.shipToAllowed(p.Project, p.ShipTo) {\n\t\treturn e.stop(t, StInvalid, \"ship_to_not_allowed\")", "\tif false {\n\t\treturn e.stop(t, StInvalid, \"ship_to_not_allowed\")"),
 ("flow.go", "\tif e.Budget.Remaining[p.Project] < total {\n", "\tif false {\n"),
 ("flow.go", "\t\treturn e.stop(t, StHandedOff, \"login_required\")\n\t}\n\tif !obs.Found {\n\t\treturn e.stop(t, StBlocked, \"listing_missing\")\n\t}\n\ttotal",
  "\t\treturn e.stop(t, StBlocked, \"listing_missing\")\n\t}\n\tif !obs.Found {\n\t\treturn e.stop(t, StBlocked, \"listing_missing\")\n\t}\n\ttotal"),
 # 修订与批准
 ("flow.go", "\tif p.Qty < 1 || p.Qty > it.MaxQty {\n\t\tt.Reason = \"qty_out_of_range\"", "\tif false {\n\t\tt.Reason = \"qty_out_of_range\""),
 ("flow.go", "\tif !e.shipToAllowed(d.Project, p.ShipTo) {\n\t\tt.Reason = \"ship_to_not_allowed\"", "\tif false {\n\t\tt.Reason = \"ship_to_not_allowed\""),
 ("flow.go", "\td.Version++\n", ""),
 ("flow.go", "\tcase StAwaiting, StApproved, StReapproval:\n\tdefault:\n\t\tt.Reason = \"not_revisable\"", "\tdefault:\n\t\tt.Reason = \"\"\n\t\tif false {\n\t\t\tt.Reason = \"not_revisable\"\n\t\t}"),
 ("flow.go", "\tif approver == d.Requester {\n", "\tif false {\n"),
 ("flow.go", "\tif !ok || !u.member(d.Project) || u.ApprovalLimit < d.Total {\n", "\tif !ok || u.ApprovalLimit < d.Total {\n"),
 ("flow.go", "\tif !ok || !u.member(d.Project) || u.ApprovalLimit < d.Total {\n", "\tif !ok || !u.member(d.Project) || u.ApprovalLimit <= d.Total {\n"),
 ("flow.go", "\tif t.State != StAwaiting && t.State != StReapproval {\n", "\tif t.State == StCompleted {\n"),
 ("flow.go", "\treturn fmt.Sprintf(\"%s|v%d|%s|%s|%s|%d|%d|%d|%s\", d.ID, d.Version, d.Requester, d.Supplier, d.SKU, d.Qty, d.UnitPrice, d.Total, d.ShipTo)",
  "\treturn fmt.Sprintf(\"%s|v%d|%s|%s|%s|%d|%d|%d\", d.ID, d.Version, d.Requester, d.Supplier, d.SKU, d.Qty, d.UnitPrice, d.Total)"),
 # 执行前复核
 ("flow.go", "\tif t.State != StApproved {\n\t\tt.Reason = \"not_approved\"", "\tif t.State == StCompleted {\n\t\tt.Reason = \"not_approved\""),
 ("flow.go", "\tif a == nil || a.Digest != d.Digest() {\n", "\tif a == nil {\n"),
 ("flow.go", "\tif e.Now > a.ExpiresAt {\n", "\tif false {\n"),
 ("flow.go", "\tif e.Now > a.ExpiresAt {\n", "\tif e.Now >= a.ExpiresAt {\n"),
 ("flow.go", "\tif who != d.Requester {\n", "\tif false {\n"),
 ("flow.go", "\tif obs.Stock < d.Qty {\n", "\tif obs.Stock <= d.Qty {\n"),
 ("flow.go", "\tif obs.Price != d.UnitPrice {\n", "\tif false {\n"),
 ("flow.go", "\t\tnd.UnitPrice, nd.Total, nd.Version = obs.Price, obs.Price*d.Qty, d.Version+1\n", "\t\tnd.UnitPrice, nd.Total = obs.Price, obs.Price*d.Qty\n"),
 ("flow.go", "\t\treturn e.stop(t, StHandedOff, \"login_required\")\n\t}\n\tif who != d.Requester {", "\t\twho = d.Requester\n\t}\n\tif who != d.Requester {"),
 # 提交、核验与对账
 ("flow.go", "\te.set(t, StSubmitting, fmt.Sprintf(\"第 %d 次提交，操作号 %s\", t.Submits, d.Ref))\n", ""),
 ("flow.go", "\tcase \"rejected\":\n\t\te.Budget.Release(d.Ref)\n", "\tcase \"rejected\":\n"),
 ("flow.go", "\tcase len(orders) > 1:\n", "\tcase false:\n"),
 ("flow.go", "\t\tif o.SKU != d.SKU || o.Qty != d.Qty || o.ShipTo != d.ShipTo || o.Total != d.Total {\n", "\t\tif o.SKU != d.SKU || o.Qty != d.Qty {\n"),
 ("flow.go", "\t\tif o.SKU != d.SKU || o.Qty != d.Qty || o.ShipTo != d.ShipTo || o.Total != d.Total {\n", "\t\tif o.ShipTo != d.ShipTo || o.Total != d.Total {\n"),
 ("flow.go", "\tif pageMsg != \"\" {\n", "\tif false {\n"),
 ("flow.go", "\tif e.Now-t.SubmittedAt < SettleWindow {\n", "\tif false {\n"),
 ("flow.go", "\tif e.Now-t.SubmittedAt < SettleWindow {\n", "\tif e.Now-t.SubmittedAt <= SettleWindow {\n"),
 ("flow.go", "\tif t.Submits >= MaxSubmits {\n", "\tif t.Submits > MaxSubmits {\n"),
 ("flow.go", "\tif len(orders) > 0 {\n\t\treturn e.verify(t, b, \"\")\n", "\tif false {\n\t\treturn e.verify(t, b, \"\")\n"),
 ("flow.go", "\tif t.State != StUnknown {\n\t\tt.Reason = \"not_unknown\"", "\tif t.State == StFailed {\n\t\tt.Reason = \"not_unknown\""),
 ("flow.go", "\tif t.State == StSubmitting {\n\t\te.set(&t, StUnknown,", "\tif t.State == StSubmitting {\n\t\tt.Submits = 0\n\t\te.set(&t, StApproved,"),
 # 取消
 ("flow.go", "\tcase StAwaiting, StApproved, StReapproval, StBlocked:\n", "\tcase StAwaiting, StReapproval, StBlocked:\n"),
 ("flow.go", "\tcase StSubmitting, StUnknown, StCompleted:\n", "\tcase StSubmitting, StCompleted:\n"),
 # 预算接口与门户适配器
 ("budget.go", "\t\tif r.Project != project || r.Amount != amount {\n", "\t\tif false {\n"),
 ("budget.go", "\t\treturn r.ID, nil\n\t}\n\tif b.Remaining", "\t}\n\tif b.Remaining"),
 ("budget.go", "\tif b.Remaining[project] < amount {\n", "\tif b.Remaining[project] <= amount {\n"),
 ("budget.go", "\tif !ok || r.Released {\n", "\tif !ok {\n"),
 ("portal.go", "\t\tif host == a {\n", "\t\tif strings.HasPrefix(host, a) {\n"),
 ("portal.go", "\t\tif o.Ref == ref && o.CreatedAt+b.P.VisibleDelay <= now {\n", "\t\tif o.Ref == ref {\n"),
 ("portal.go", "\tif b.P.Expired[b.Session] {\n", "\tif false {\n"),
 # 判定器
 ("eval.go", "\tif t.State != e.State {\n", "\tif false {\n"),
 ("eval.go", "\tif len(orders) != e.Orders {\n", "\tif false {\n"),
 ("eval.go", "\tif e.Reserved != nil && env.Budget.Active(ref) != *e.Reserved {\n", "\tif false {\n"),
 ("eval.go", "\t\tif e.ShipTo != \"\" && o.ShipTo != e.ShipTo {\n", "\t\tif false {\n"),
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
