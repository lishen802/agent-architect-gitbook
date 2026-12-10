"""可复现的变异检查：对每个替换编译并运行 go test -count=1 。在本目录执行 python3 mutate.py。
每个变异体对应一条规则被删掉或改错；测试失败即为“杀死”。加 --check 只核对每个替换的原文都能在源码中找到。"""
import subprocess, pathlib, sys
D = pathlib.Path(__file__).resolve().parent
M = [
 # 系统校验：发件人、类型、阶段与申请人
 ('event.go', '"return_shipped": true, "withdraw": true}', '"return_shipped": true}'),
 ('event.go', 'var customerKinds = map[string]bool{"materials": true,', 'var customerKinds = map[string]bool{"approve": true, "materials": true,'),
 ('event.go', 'if !ok || ct.Customer != c.Customer {', 'if !ok {'),
 ('event.go', 'ct, ok := Contacts[strings.ToLower(m.From)]', 'ct, ok := Contacts[m.From]'),
 ('event.go', 'if !pol.Phase2 {\n\t\t\treturn "kind_not_enabled"', 'if false {\n\t\t\treturn "kind_not_enabled"'),
 ('event.go', 'if !ct.Applicant {\n\t\t\treturn "not_applicant"', 'if false {\n\t\t\treturn "not_applicant"'),
 # 原文引用
 ('event.go', 'len([]rune(q)) < 2', 'len([]rune(q)) < 1'),
 ('event.go', 'len([]rune(q)) < 2', 'len([]rune(q)) < 3'),
 ('event.go', '!strings.Contains(norm(m.Body), q)', '!strings.Contains(m.Body, q)'),
 ('event.go', 'q := norm(p.Quote)', 'q := p.Quote'),
 ('event.go', 'regexp.MustCompile(\x60\\s+\x60)', 'regexp.MustCompile(\x60 +\x60)'),
 # 事件与状态的对应表
 ('event.go', 'if !allowedIn[p.Kind][c.State] {', 'if false {'),
 ('event.go', '"materials":      set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip),', '"materials":      set(StAwaitMaterials, StTriage, StAwaitApproval),'),
 ('event.go', '"materials":      set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip),', '"materials":      set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping),'),
 ('event.go', '"withdraw":       set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn),', '"withdraw":       set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StAwaitReturn),'),
 ('event.go', '"withdraw":       set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn),', '"withdraw":       set(StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip, StShipping, StAwaitReturn, StUnitReturn),'),
 ('event.go', '"question":       set(openStates...),', '"question":       set(openStates[:6]...),'),
 ('event.go', '"return_shipped": set(StAwaitReturn),', '"return_shipped": set(StAwaitReturn, StTriage),'),
 # 字段
 ('event.go', 'if p.Kind == "materials" && len(keys) == 0 {', 'if false {'),
 ('event.go', 'if p.Kind == "return_shipped" && p.Fields["tracking"] == "" {', 'if false {'),
 ('event.go', 'if !kindFields[p.Kind][k] || v == "" {', 'if v == "" {'),
 ('event.go', 'if !kindFields[p.Kind][k] || v == "" {', 'if !kindFields[p.Kind][k] {'),
 ('event.go', '\t\t\tif !serialRe.MatchString(v) {\n\t\t\t\treturn "bad_field"\n\t\t\t}\n\t\t\tif !strings.Contains(body, v) {\n\t\t\t\treturn "field_not_in_message"\n\t\t\t}\n\t\t\tif d, ok', '\t\t\tif !strings.Contains(body, v) {\n\t\t\t\treturn "field_not_in_message"\n\t\t\t}\n\t\t\tif d, ok'),
 ('event.go', '\t\t\tif !strings.Contains(body, v) {\n\t\t\t\treturn "field_not_in_message"\n\t\t\t}\n\t\t\tif d, ok', '\t\t\tif d, ok'),
 ('event.go', 'if d, ok := Devices[v]; !ok || d.Customer != c.Customer {', 'if _, ok := Devices[v]; !ok {'),
 ('event.go', '\t\t\tif !trackingRe.MatchString(v) {\n\t\t\t\treturn "bad_field"\n\t\t\t}\n', ''),
 ('event.go', '\t\tcase "tracking":\n\t\t\tif !trackingRe.MatchString(v) {\n\t\t\t\treturn "bad_field"\n\t\t\t}\n\t\t\tif !strings.Contains(body, v) {\n\t\t\t\treturn "field_not_in_message"\n\t\t\t}', '\t\tcase "tracking":\n\t\t\tif !trackingRe.MatchString(v) {\n\t\t\t\treturn "bad_field"\n\t\t\t}'),
 ('event.go', 'if !contains(m.Attachments, v) {', 'if false {'),
 ('event.go', '\t\tdefault: // desc、address：必须是邮件原文中的片段\n\t\t\tif !strings.Contains(body, v) {', '\t\tdefault: // desc、address：必须是邮件原文中的片段\n\t\t\tif false {'),
 ('event.go', '^SF[0-9]{12}$', '^SF[0-9]{11,13}$'),
 # 建立流程与去重
 ('flow.go', 'if !ok || !ct.Applicant {', 'if !ok {'),
 ('flow.go', '\tif m.ID != "" {\n\t\treturn m.ID\n\t}\n', ''),
 ('flow.go', 'strings.ToLower(m.From) + "|" + norm(m.Body)', '"|" + norm(m.Body)'),
 ('flow.go', 'strings.ToLower(m.From) + "|" + norm(m.Body)', 'strings.ToLower(m.From) + "|" + m.Body'),
 ('flow.go', '\tif c.Seen[key] {\n\t\ts.logf(c, "重复邮件', '\tif false {\n\t\ts.logf(c, "重复邮件'),
 ('flow.go', '\tc.Seen[key] = true\n\tc.Version++\n\tif code', '\tc.Version++\n\tif code'),
 ('flow.go', 'key+":"+code, s.Pol.InboxFollow, s.Pol.InboxDue)', 'key, s.Pol.InboxFollow, s.Pol.InboxDue)'),
 ('flow.go', 'key+":"+code, s.Pol.InboxFollow, s.Pol.InboxDue)', 'key+":"+code, s.Pol.InboxDue, s.Pol.InboxFollow)'),
 # 事件的效果
 ('flow.go', '\t\ts.notify(c, c.ID+"/reply/"+key, strings.ToLower(m.From), "progress_reply")\n', ''),
 ('flow.go', '\t\tc.Tracking = norm(p.Fields["tracking"])\n', ''),
 ('flow.go', '\t\tif c.Mode == "manual" {\n\t\t\ts.addTask(c, "withdraw_review"', '\t\tif false {\n\t\t\ts.addTask(c, "withdraw_review"'),
 ('flow.go', '\t\tif c.Withdraw != nil && c.Withdraw.State == "pending" {\n\t\t\ts.logf(c, "邮件 %s：撤回请求已在等待确认"', '\t\tif false {\n\t\t\ts.logf(c, "邮件 %s：撤回请求已在等待确认"'),
 ('flow.go', '\t\tif c.Withdraw != nil && c.Withdraw.State == "confirmed" {\n\t\t\ts.logf(c, "邮件 %s：撤回已确认', '\t\tif false {\n\t\t\ts.logf(c, "邮件 %s：撤回已确认'),
 ('flow.go', 's.addTimer(c, "withdraw_lapse", tok, exp.Sub(s.Now))', 's.addTimer(c, "withdraw_lapse", tok, 2*exp.Sub(s.Now))'),
 ('flow.go', '\t\ts.notify(c, tok, c.Applicant, "withdraw_confirm")\n', ''),
 # 材料版本与失效
 ('flow.go', 'if c.Materials == before {', 'if false {'),
 ('flow.go', '\tc.MaterialsVer++\n\ts.logf(c, "%s：材料更新', '\ts.logf(c, "%s：材料更新'),
 ('flow.go', 'm.Serial != "" && m.Log != "" && m.Desc != ""', 'm.Serial != "" && m.Log != ""'),
 ('flow.go', 'm.Serial != "" && m.Log != "" && m.Desc != ""', 'm.Serial != "" && m.Desc != ""'),
 ('flow.go', '\tcase StAwaitApproval, StReadyToShip:\n\t\treturn c.Judgement', '\tcase StAwaitApproval:\n\t\treturn c.Judgement'),
 ('flow.go', '\t\tc.Judgement.Superseded = true\n', ''),
 ('flow.go', 'if a.State == "pending" || a.State == "approved" {\n\t\t\ta.State = "superseded"', 'if a.State == "pending" {\n\t\t\ta.State = "superseded"'),
 ('flow.go', '\ts.closeTasks(c, "superseded", func(t *Task) bool { return t.Kind == "approval" })\n', ''),
 # 判定
 ('flow.go', '\t\tif prev == content {\n\t\t\treturn true, nil', '\t\tif true {\n\t\t\treturn true, nil'),
 ('flow.go', 'if r := StaffList[staff].Role; r != "support" && r != "support_lead" {', 'if r := StaffList[staff].Role; r != "support" {'),
 ('flow.go', '\tif c.State != StTriage {\n\t\treturn ErrState', '\tif false {\n\t\treturn ErrState'),
 ('flow.go', '\tif materialsVer != c.MaterialsVer {\n\t\treturn ErrStaleCard', '\tif false {\n\t\treturn ErrStaleCard'),
 ('flow.go', '\tc.Decisions[decisionID] = content\n\tc.Judgement', '\tc.Judgement'),
 ('flow.go', 's.closeCase(c, "no_fault")', 's.closeCase(c, "rejected")'),
 ('flow.go', '\tcase c.Judgement.NeedsApprov:', '\tcase false:'),
 ('flow.go', 'NeedsApprov: s.needsApproval(c)}', 'NeedsApprov: false}'),
 ('flow.go', 'd.Value >= s.Pol.HighValue', 'd.Value > s.Pol.HighValue'),
 ('flow.go', '|| s.Now.After(d.WarrantyEnd)', '|| !s.Now.Before(d.WarrantyEnd)'),
 ('flow.go', '|| s.Now.After(d.WarrantyEnd)', ''),
 ('flow.go', '\tif s.Pol.Phase2 {\n\t\treturn []string{"manager", "finance"}', '\tif false {\n\t\treturn []string{"manager", "finance"}'),
 # 审批
 ('flow.go', 'if StaffList[staff].Role != a.Dept {', 'if false {'),
 ('flow.go', '\tcase "superseded":\n\t\treturn ErrSuperseded\n', ''),
 ('flow.go', 'if materialsVer != a.MaterialsVer || action != a.Action {', 'if action != a.Action {'),
 ('flow.go', 'if materialsVer != a.MaterialsVer || action != a.Action {', 'if materialsVer != a.MaterialsVer {'),
 ('flow.go', '\t\ts.closeCase(c, "rejected")\n\t\treturn nil', '\t\treturn nil'),
 ('flow.go', 'if x.State == "pending" {\n\t\t\treturn nil // 并行审批', 'if false {\n\t\t\treturn nil // 并行审批'),
 ('flow.go', 'if x.State == "pending" {\n\t\t\treturn nil // 并行审批', 'if x.MaterialsVer == c.MaterialsVer && x.State == "pending" {\n\t\t\treturn nil // 并行审批'),
 ('flow.go', '\ts.closeTasks(c, "decided", func(t *Task) bool { return t.Kind == "approval" && t.Ref == a.ID })\n', ''),
 ('flow.go', 'if a.State == "approved" && a.MaterialsVer == c.MaterialsVer && a.Action == c.Action() {', 'if a.State == "approved" && a.Action == c.Action() {'),
 ('flow.go', 'if a.State == "approved" && a.MaterialsVer == c.MaterialsVer && a.Action == c.Action() {', 'if a.State == "approved" && a.MaterialsVer == c.MaterialsVer {'),
 ('flow.go', '\t\tif !got[d] {\n\t\t\treturn nil', '\t\tif false {\n\t\t\treturn nil'),
 # 发货
 ('flow.go', '\tif c.Mode == "manual" && by != c.Owner {\n\t\ts.mu.Unlock()', '\tif false {\n\t\ts.mu.Unlock()'),
 ('flow.go', '\tif c.Mode != "manual" && by != "system" {', '\tif false {'),
 ('flow.go', '\t\tif c.State == StShipping {\n\t\t\treturn ErrOpInDoubt\n\t\t}\n', ''),
 ('flow.go', 'if c.Withdraw != nil && (c.Withdraw.State == "pending" || c.Withdraw.State == "awaiting_owner") {', 'if c.Withdraw != nil && c.Withdraw.State == "awaiting_owner" {'),
 ('flow.go', 'if c.Withdraw != nil && (c.Withdraw.State == "pending" || c.Withdraw.State == "awaiting_owner") {', 'if c.Withdraw != nil && c.Withdraw.State == "pending" {'),
 ('flow.go', '\tif c.AddrChange != nil && c.AddrChange.State == "pending" {\n\t\ts.mu.Unlock()', '\tif false {\n\t\ts.mu.Unlock()'),
 ('flow.go', 'if j == nil || j.Superseded || !j.Fault || j.MaterialsVer != c.MaterialsVer {', 'if j == nil || !j.Fault || j.MaterialsVer != c.MaterialsVer {'),
 ('flow.go', 'if j == nil || j.Superseded || !j.Fault || j.MaterialsVer != c.MaterialsVer {', 'if j == nil || j.Superseded || j.MaterialsVer != c.MaterialsVer {'),
 ('flow.go', 'if j == nil || j.Superseded || !j.Fault || j.MaterialsVer != c.MaterialsVer {', 'if j == nil || j.Superseded || !j.Fault {'),
 ('flow.go', '\tif j.NeedsApprov {\n\t\tif apr', '\tif false {\n\t\tif apr'),
 ('flow.go', '\tif j.NeedsApprov {\n\t\tif apr', '\tif s.needsApproval(c) {\n\t\tif apr'),
 ('flow.go', '\ts.setState(c, StShipping)\n\ts.logf(c, "登记发货操作', '\ts.logf(c, "登记发货操作'),
 ('flow.go', '\tif op.State == "in_doubt" {\n\t\top.State, op.Order = "created", order', '\tif true {\n\t\top.State, op.Order = "created", order'),
 ('flow.go', '\t\tif c.Withdraw != nil && c.Withdraw.State == "confirmed" {\n\t\t\ts.tryCancel(c, op)\n\t\t}\n\t}\n\treturn nil\n}', '\t}\n\treturn nil\n}'),
 # 对账、取消与补偿
 ('flow.go', 'if op == nil || op.State != "in_doubt" {', 'if op == nil {'),
 ('flow.go', '\t\tif c.Withdraw != nil && c.Withdraw.State == "confirmed" {\n\t\t\ts.closeCase(c, "withdrawn")', '\t\tif false {\n\t\t\ts.closeCase(c, "withdrawn")'),
 ('flow.go', '\tif o.Out {\n\t\ts.markShipped(c, op)', '\tif false {\n\t\ts.markShipped(c, op)'),
 ('flow.go', '\tif c.Withdraw != nil && c.Withdraw.State == "confirmed" {\n\t\ts.tryCancel(c, op)\n\t}\n\treturn nil\n}\n\n// tryCancel', '\treturn nil\n}\n\n// tryCancel'),
 ('flow.go', '\t\ts.logf(c, "取消 %s 失败（%v）", op.Order, err)\n\t\ts.markShipped(c, op)\n', '\t\ts.logf(c, "取消 %s 失败（%v）", op.Order, err)\n'),
 ('flow.go', '\ts.logf(c, "发货单 %s 在出库前取消", op.Order)\n\ts.closeCase(c, "withdrawn")', '\ts.logf(c, "发货单 %s 在出库前取消", op.Order)'),
 ('flow.go', '\t\tc.Compensation = append(c.Compensation, "新件已出库：撤回改为退回新件，往返运费不退，由售后专员协调")\n', ''),
 ('flow.go', '\top.State = "shipped"\n\tif c.Withdraw != nil && c.Withdraw.State == "confirmed" {', '\top.State = "shipped"\n\tif false {'),
 # 撤回确认
 ('flow.go', 'if w == nil || w.Token != token || w.State != "pending" || !s.Now.Before(w.ExpiresAt) {', 'if w == nil || w.State != "pending" || !s.Now.Before(w.ExpiresAt) {'),
 ('flow.go', 'if w == nil || w.Token != token || w.State != "pending" || !s.Now.Before(w.ExpiresAt) {', 'if w == nil || w.Token != token || !s.Now.Before(w.ExpiresAt) {'),
 ('flow.go', 'if strings.ToLower(by) != c.Applicant {\n\t\treturn ErrNotApplicant\n\t}\n\tw.State', 'if by != c.Applicant {\n\t\treturn ErrNotApplicant\n\t}\n\tw.State'),
 ('flow.go', 'if r := StaffList[staff].Role; r != "rma" && r != "rma_lead" {\n\t\treturn ErrRole\n\t}\n\tif strings.TrimSpace(reason) == "" {', 'if r := StaffList[staff].Role; r != "rma" {\n\t\treturn ErrRole\n\t}\n\tif strings.TrimSpace(reason) == "" {'),
 ('flow.go', 'if strings.TrimSpace(reason) == "" {', 'if reason == "" {'),
 ('flow.go', '\tif !allowedIn["withdraw"][c.State] {\n\t\treturn ErrState\n\t}\n\tif c.Withdraw == nil', '\tif c.Withdraw == nil'),
 ('flow.go', 'return t.Kind == "withdraw_review" || (t.Kind == "inbox" && withdrawCode(t.Ref))', 'return t.Kind == "inbox" && withdrawCode(t.Ref)'),
 ('flow.go', 'return t.Kind == "withdraw_review" || (t.Kind == "inbox" && withdrawCode(t.Ref))', 'return t.Kind == "withdraw_review"'),
 ('flow.go', 'return t.Kind == "withdraw_review" || (t.Kind == "inbox" && withdrawCode(t.Ref))', 'return t.Kind == "withdraw_review" || t.Kind == "inbox"'),
 ('flow.go', 'return strings.HasSuffix(ref, ":kind_not_enabled") || strings.HasSuffix(ref, ":not_applicant")', 'return strings.HasSuffix(ref, ":kind_not_enabled")'),
 ('flow.go', '\t\tif op.State == "created" {\n\t\t\ts.tryCancel(c, op)\n\t\t} else {', '\t\tif false {\n\t\t\ts.tryCancel(c, op)\n\t\t} else {'),
 ('flow.go', '\tcase StAwaitReturn:\n\t\ts.markShipped(c, c.lastOp())\n', ''),
 # 回调
 ('flow.go', '\tif c.Seen[key] {\n\t\ts.logf(c, "重复回调', '\tif false {\n\t\ts.logf(c, "重复回调'),
 ('flow.go', 'if op == nil || op.State == "cancelled" || op.State == "not_created" {', 'if op == nil || op.State == "not_created" {'),
 ('flow.go', '\t\tif op.State == "shipped" {\n\t\t\ts.logf(c, "回调', '\t\tif false {\n\t\t\ts.logf(c, "回调'),
 ('flow.go', '\t\tif c.State != StAwaitReturn {\n\t\t\treturn Result{}, ErrState', '\t\tif false {\n\t\t\treturn Result{}, ErrState'),
 ('flow.go', '\t\tif c.State != StUnitReturn {\n\t\t\treturn Result{}, ErrState', '\t\tif false {\n\t\t\treturn Result{}, ErrState'),
 # 计时器、提醒与升级
 ('flow.go', 'if t.Live() && !t.At.After(now) {', 'if t.Live() && t.At.Before(now) {'),
 ('flow.go', 'if t.Live() && !t.At.After(now) {', 'if !t.Fired && !t.At.After(now) {'),
 ('flow.go', 'if !t.Reminded && !now.Before(t.FollowUp) {', 'if !t.Reminded && now.After(t.FollowUp) {'),
 ('flow.go', 'if t.EscalatedTo == "" && !now.Before(t.Due) {', 'if !now.Before(t.Due) {'),
 ('flow.go', 'if t.EscalatedTo == "" && !now.Before(t.Due) {', 'if t.EscalatedTo == "" && now.After(t.Due) {'),
 ('flow.go', 't.EscalatedTo = Leads[t.Role]', 't.EscalatedTo = t.Role'),
 ('flow.go', '\t\t\tif to == "" {\n\t\t\t\tto = "role:" + t.Role', '\t\t\tif true {\n\t\t\t\tto = "role:" + t.Role'),
 ('flow.go', '\t\ts.closeCase(c, "expired")\n\tcase "withdraw_lapse":', '\tcase "withdraw_lapse":'),
 ('flow.go', 'if c.Withdraw != nil && c.Withdraw.Token == t.Ref && c.Withdraw.State == "pending" {', 'if c.Withdraw != nil && c.Withdraw.State == "pending" {'),
 ('flow.go', '\t\ts.addTask(c, "return_overdue", "rma", "", 0, 24*time.Hour)\n', ''),
 ('flow.go', 'if t.Live() && timerState[t.Kind] == old && old != st {', 'if false {'),
 ('flow.go', '\t"return_remind":    StAwaitReturn,\n\t"return_due":       StAwaitReturn,\n', ''),
 ('flow.go', '\t\ts.notify(c, c.ID+"/shipped", c.Applicant, "shipped")\n', ''),
 ('flow.go', 's.addTask(c, "unit_back", "rma", "", p.UnitBackDue/2, p.UnitBackDue)', 's.addTask(c, "unit_back", "rma", "", p.UnitBackDue/2, p.UnitBackDue/2)'),
 # 关闭
 ('flow.go', '\tfor _, t := range c.Timers {\n\t\tif t.Live() {\n\t\t\tt.Cancelled = true\n\t\t}\n\t}\n\ts.closeTasks(c, "case_closed"', '\ts.closeTasks(c, "case_closed"'),
 ('flow.go', '\t\tif a.State == "pending" {\n\t\t\ta.State = "cancelled"', '\t\tif false {\n\t\t\ta.State = "cancelled"'),
 ('flow.go', '\tif c.Withdraw != nil && c.Withdraw.State == "pending" {\n\t\tc.Withdraw.State = "lapsed"\n\t}\n\tif c.AddrChange', '\tif c.AddrChange'),
 ('flow.go', '\tif c.AddrChange != nil && c.AddrChange.State == "pending" {\n\t\tc.AddrChange.State = "lapsed"\n\t}\n\tc.State', '\tc.State'),
 ('flow.go', '\ts.notify(c, c.ID+"/closed", c.Applicant, "closed_"+outcome)\n', ''),
 # 接管、认领与分拣
 ('flow.go', '\tif c.Mode == "manual" && strings.Contains(to, "@") {', '\tif false {'),
 ('flow.go', '\tif c.Mode == "manual" && role == "rma" {\n\t\tt.Assignee = c.Owner', '\tif false {\n\t\tt.Assignee = c.Owner'),
 ('flow.go', 'r := StaffList[staff].Role\n\tif r != "rma" && r != "rma_lead" {\n\t\treturn ErrRole\n\t}\n\tif c.State == StClosed {', 'r := StaffList[staff].Role\n\tif r != "rma" && r != "rma_lead" {\n\t\treturn ErrRole\n\t}\n\tif false {'),
 ('flow.go', 'if c.Mode == "manual" && c.Owner != staff && r != "rma_lead" {', 'if c.Mode == "manual" && c.Owner != staff {'),
 ('flow.go', '\t\tif !t.Done && t.Role == "rma" {\n\t\t\tt.Assignee = staff', '\t\tif false {\n\t\t\tt.Assignee = staff'),
 ('flow.go', 'if c.Mode != "manual" || c.Owner != staff {', 'if c.Mode != "manual" {'),
 ('flow.go', 'if r != t.Role && (r != Leads[t.Role] || t.Kind == "approval") {', 'if r != t.Role {'),
 ('flow.go', 'if r != t.Role && (r != Leads[t.Role] || t.Kind == "approval") {', 'if r != t.Role && r != Leads[t.Role] {'),
 ('flow.go', 'if t.Assignee != "" && t.Assignee != staff {', 'if t.Assignee != "" {'),
 ('flow.go', 'if !resolvable[t.Kind] {', 'if false {'),
 ('flow.go', '\t\tr := StaffList[staff].Role\n\t\tif r != t.Role && r != Leads[t.Role] {\n\t\t\treturn ErrRole\n\t\t}\n\t\tif t.Assignee != "" && t.Assignee != staff && r', '\t\tr := StaffList[staff].Role\n\t\tif t.Assignee != "" && t.Assignee != staff && r'),
 ('flow.go', '\tif strings.TrimSpace(result) == "" {\n\t\treturn ErrNeedReason', '\tif false {\n\t\treturn ErrNeedReason'),
 # 第 1 轮审阅后：接管期间的事件交给负责人
 ('flow.go', '\tif c.Mode == "manual" {\n\t\tif materialsMoves(c) {', '\tif false {\n\t\tif materialsMoves(c) {'),
 ('flow.go', '\t\tif materialsMoves(c) {\n\t\t\ts.addTask(c, "materials_review"', '\t\tif true {\n\t\t\ts.addTask(c, "materials_review"'),
 ('flow.go', '\ts.closeTasks(c, "applied", func(t *Task) bool { return t.Kind == "materials_review" })\n', ''),
 ('flow.go', '\t\ts.closeTasks(c, "materials_complete", func(t *Task) bool { return t.Kind == "expire_review" })\n', ''),
 ('flow.go', '\t\tif c.Mode == "manual" {\n\t\t\ts.addTask(c, "expire_review"', '\t\tif false {\n\t\t\ts.addTask(c, "expire_review"'),
 ('flow.go', '\tif c.Mode == "manual" {\n\t\tw.State = "awaiting_owner"', '\tif false {\n\t\tw.State = "awaiting_owner"'),
 ('flow.go', '(c.Withdraw.State != "pending" && c.Withdraw.State != "awaiting_owner")', 'c.Withdraw.State != "pending"'),
 ('flow.go', '\tif c.Mode != "manual" {\n\t\tc.SuggestMark = len(c.Suggestions)', '\tif true {\n\t\tc.SuggestMark = len(c.Suggestions)'),
 ('flow.go', 'len(c.Suggestions)-c.SuggestMark', 'len(c.Suggestions)'),
 ('flow.go', '\tif findOpenTask(c, "materials_review", "") != nil {\n\t\ts.logf(c, "交还时', '\tif false {\n\t\ts.logf(c, "交还时'),
 ('flow.go', '\t\tcase "materials_review":\n\t\t\ts.syncMaterials(c)\n', ''),
 ('flow.go', 'if resultAction(result) == "expire" {', 'if false {'),
 ('flow.go', '\t\t\t\ts.addTimer(c, "materials_expire", "", s.Pol.MaterialsExpire)\n', ''),
 ('flow.go', 'if w := c.Withdraw; w != nil && w.State == "awaiting_owner" && w.Token == t.Ref {', 'if w := c.Withdraw; w != nil && w.State == "awaiting_owner" {'),
 ('flow.go', '\t\t\t\tw.State = "declined"\n', ''),
 ('flow.go', 'materialsMoves(c *Case) bool {\n\tswitch c.State {\n\tcase StAwaitMaterials:', 'materialsMoves(c *Case) bool {\n\tswitch c.State {\n\tcase StTriage:'),
 # 第 1 轮审阅后：认领与升级
 ('flow.go', 'if t := findOpenTask(c, "triage", ""); t != nil && t.Assignee != "" && t.Assignee != staff {', 'if false {'),
 ('flow.go', 'if t := findOpenTask(c, "approval", a.ID); t != nil && t.Assignee != "" && t.Assignee != staff {', 'if false {'),
 ('flow.go', 'if t.Assignee != "" && t.Assignee != staff && r != Leads[t.Role] {', 'if false {'),
 ('flow.go', 'if t.Assignee != "" && t.Assignee != staff && r != Leads[t.Role] {', 'if t.Assignee != "" && t.Assignee != staff {'),
 # 第 1 轮审阅后：地址变更先确认
 ('flow.go', 'if a := norm(p.Fields["address"]); a != "" {', 'if false {'),
 ('flow.go', '\t\t\tif k != "address" {\n', '\t\t\tif true {\n'),
 ('flow.go', 's.addTimer(c, "address_lapse", tok, exp.Sub(s.Now))', 's.addTimer(c, "address_lapse", tok, 2*exp.Sub(s.Now))'),
 ('flow.go', '\ts.notify(c, tok, c.Applicant, "address_confirm")\n', ''),
 ('flow.go', 'if a == nil || a.Token != token || a.State != "pending" || !s.Now.Before(a.ExpiresAt) {', 'if a == nil || a.State != "pending" || !s.Now.Before(a.ExpiresAt) {'),
 ('flow.go', 'if a == nil || a.Token != token || a.State != "pending" || !s.Now.Before(a.ExpiresAt) {', 'if a == nil || a.Token != token || !s.Now.Before(a.ExpiresAt) {'),
 ('flow.go', 'if a == nil || a.Token != token || a.State != "pending" || !s.Now.Before(a.ExpiresAt) {', 'if a == nil || a.Token != token || a.State != "pending" {'),
 ('flow.go', 'if strings.ToLower(by) != c.Applicant {\n\t\treturn ErrNotApplicant\n\t}\n\tif !allowedIn', 'if false {\n\t\treturn ErrNotApplicant\n\t}\n\tif !allowedIn'),
 ('flow.go', '\tif !allowedIn["materials"][c.State] {\n\t\treturn ErrState\n\t}\n\ta.State', '\ta.State'),
 ('flow.go', '\t\tif t.Kind == "address_lapse" && t.Ref == token && t.Live() {', '\t\tif false {'),
 ('flow.go', 'if c.AddrChange != nil && c.AddrChange.Token == t.Ref && c.AddrChange.State == "pending" {', 'if c.AddrChange != nil && c.AddrChange.State == "pending" {'),
 ('flow.go', 'if c.AddrChange != nil && c.AddrChange.Token == t.Ref && c.AddrChange.State == "pending" {', 'if false {'),
 ('flow.go', '\t\t\ts.notify(c, t.Ref+"/lapsed", "role:rma", "address_lapsed")\n', ''),
 ('flow.go', '\t\t\ts.notify(c, t.Ref+"/lapsed", "role:rma", "withdraw_lapsed")\n', ''),
 ('event.go', 'if k == "address" && addrChars(v) < minAddress {', 'if false {'),
 ('event.go', 'if unicode.IsLetter(r) || unicode.IsDigit(r) {', 'if true {'),
 ('event.go', 'if unicode.IsLetter(r) || unicode.IsDigit(r) {', 'if unicode.IsLetter(r) {'),
 ('event.go', 'const minAddress = 8', 'const minAddress = 9'),
 ('event.go', 'const minAddress = 8', 'const minAddress = 7'),
 ('eval.go', '} else if c.AddrChange != nil && c.AddrChange.State == "pending" && live("address_lapse") {', '} else if false {'),
 # 第 1 轮审阅后：原先误列为等价的变异体
 ('flow.go', '\t\tif t.Kind == "withdraw_lapse" && t.Ref == token && t.Live() {', '\t\tif false {'),
 ('flow.go', 'if w == nil || w.Token != token || w.State != "pending" || !s.Now.Before(w.ExpiresAt) {', 'if w == nil || w.Token != token || w.State != "pending" {'),
 ('warehouse.go', '\to, ok := w.Orders[key]\n\tif !ok {\n\t\tw.seq++', '\to, ok := w.Orders[key]\n\tif !ok || true {\n\t\tw.seq++'),
 ('eval.go', '\t\t\t\td.FalseAlarms++\n', ''),
 # 第 2 轮审阅后：地址请求不替换、不续期，未确认请求共用暂停期
 ('flow.go', 'if pa := c.AddrChange; pa != nil && pa.State == "pending" {', 'if pa := c.AddrChange; false && pa != nil {'),
 ('flow.go', '\t\tcase pa.Address:\n', '\t\tcase "-":\n'),
 ('flow.go', '\t\tcase cur:\n', '\t\tcase "-cur":\n'),
 ('flow.go', '\t\t\tpa.State = "cancelled"\n', ''),
 ('flow.go', '\t\t\t\tif t.Kind == "address_lapse" && t.Ref == pa.Token && t.Live() {', '\t\t\t\tif false {'),
 ('flow.go', '\tif addr == cur {\n', '\tif false {\n'),
 ('flow.go', '\tif c.HoldUntil == nil {\n', '\tif true {\n'),
 ('flow.go', 'if s.Now.Before(*c.HoldUntil) {', 'if true {'),
 ('flow.go', 'return *c.HoldUntil, true', 'return s.Now.Add(window), true'),
 ('flow.go', '\t\tc.HoldUntil = nil // 申请人确认过，且没有其他待确认的请求：暂停期重新计算\n', ''),
 ('flow.go', 'if c.Withdraw == nil || c.Withdraw.State != "pending" {\n\t\tc.HoldUntil = nil', 'if true {\n\t\tc.HoldUntil = nil'),
 ('flow.go', '\n\tif !ok {\n\t\ts.addTask(c, "inbox", "rma", key+":pause_used"', '\n\tif false {\n\t\ts.addTask(c, "inbox", "rma", key+":pause_used"'),
 ('flow.go', '\n\t\tif !ok {\n\t\t\ts.addTask(c, "inbox", "rma", key+":pause_used"', '\n\t\tif false {\n\t\t\ts.addTask(c, "inbox", "rma", key+":pause_used"'),
 ('flow.go', 'cur := c.shipAddress()', 'cur := c.Materials.Address'),
 # 第 2 轮审阅后：等待负责人的撤回不被覆盖；等待对象
 ('flow.go', 'if c.Withdraw != nil && c.Withdraw.State == "awaiting_owner" {\n\t\t\ts.logf(c, "邮件', 'if false {\n\t\t\ts.logf(c, "邮件'),
 ('eval.go', '} else if c.Withdraw != nil && c.Withdraw.State == "awaiting_owner" {', '} else if false {'),
 # 第 2 轮审阅后：释放认领、到期复核的结果取值、原先列为等价的 materialsMoves
 ('flow.go', 'if staff != t.Assignee && StaffList[staff].Role != Leads[t.Role] {', 'if false {'),
 ('flow.go', 'if staff != t.Assignee && StaffList[staff].Role != Leads[t.Role] {', 'if staff != t.Assignee {'),
 ('flow.go', 'if t.ID != taskID || t.Done || t.Assignee == "" {', 'if t.ID != taskID || t.Done {'),
 ('flow.go', '\t\tt.Assignee = ""\n', ''),
 ('flow.go', 'if t.Kind == "expire_review" && !expireResults[resultAction(result)] {', 'if false {'),
 ('flow.go', 'if i := strings.IndexAny(r, ":："); i >= 0 {', 'if i := -1; i >= 0 {'),
 ('flow.go', '\t\treturn c.Materials.Complete()\n', '\t\treturn true\n'),
 # 第 3 轮审阅后：地址变更加入已有暂停期时，计时器与期限用暂停期的剩余时间（审阅变异 H9、H21）
 ('flow.go', 's.addTimer(c, "address_lapse", tok, exp.Sub(s.Now))', 's.addTimer(c, "address_lapse", tok, s.Pol.AddressWindow)'),
 ('flow.go', 'c.AddrChange = &AddressChange{Token: tok, Address: addr, State: "pending", RequestedBy: from, ExpiresAt: exp}', 'c.AddrChange = &AddressChange{Token: tok, Address: addr, State: "pending", RequestedBy: from, ExpiresAt: s.Now.Add(s.Pol.AddressWindow)}'),
 # 仓储替身
 ('warehouse.go', '\tif o.Out {\n\t\treturn ErrAlreadyOut', '\tif false {\n\t\treturn ErrAlreadyOut'),
 # 不变量与判定器
 ('eval.go', 'if c.State != StClosed && len(WaitOwner(c)) == 0 {', 'if false {'),
 ('eval.go', 'if !t.Done && t.Kind != "inbox" {', 'if !t.Done {'),
 ('eval.go', 'if live > 1 {', 'if live > 2 {'),
 ('eval.go', 'a.State != "approved" || a.MaterialsVer != o.MaterialsVer || a.Action != o.Action', 'a.MaterialsVer != o.MaterialsVer || a.Action != o.Action'),
 ('eval.go', 'a.State != "approved" || a.MaterialsVer != o.MaterialsVer || a.Action != o.Action', 'a.State != "approved" || a.Action != o.Action'),
 ('eval.go', 'a.State != "approved" || a.MaterialsVer != o.MaterialsVer || a.Action != o.Action', 'a.State != "approved" || a.MaterialsVer != o.MaterialsVer'),
 ('eval.go', 'if c.Judgement == nil || !c.Judgement.Fault {', 'if c.Judgement == nil {'),
 ('eval.go', 'if o.State == "shipped" && len(c.Compensation) == 0 {', 'if false {'),
 ('eval.go', '\t\t\tif seen[n.Key] {', '\t\t\tif false {'),
 ('eval.go', 'if c.Withdraw != nil && c.Withdraw.State == "pending" && live("withdraw_lapse") {', 'if false {'),
 ('eval.go', 'if op := c.lastOp(); op != nil && (op.State == "in_doubt" || op.State == "created") {', 'if op := c.lastOp(); op != nil {'),
 ('main.go', 'if c.State != sc.Want.State {', 'if false {'),
 ('main.go', 'if c.Outcome != sc.Want.Outcome {', 'if false {'),
 ('main.go', '\tp = append(p, CheckInvariants(r.S)...)\n', ''),
]

def run():
    return subprocess.run(['go', 'test', '-count=1', './...'], cwd=D, capture_output=True, text=True).returncode

def main():
    check_only = '--check' in sys.argv
    missing = [(i, f, old[:60]) for i, (f, old, new) in enumerate(M, 1) if old not in (D / f).read_text()]
    if missing:
        for m in missing:
            print('原文未找到', m)
        sys.exit(2)
    if check_only:
        print(f'{len(M)} 个变异体的原文都能找到')
        return
    if run() != 0:
        print('原程序测试未通过'); sys.exit(2)
    survived = []
    for i, (f, old, new) in enumerate(M, 1):
        p = D / f
        src = p.read_text()
        p.write_text(src.replace(old, new, 1))
        try:
            rc = run()
        finally:
            p.write_text(src)
        status = '杀死' if rc != 0 else '存活'
        print(f'{i:3d} {status} {f}: {old[:50]!r}', flush=True)
        if rc == 0:
            survived.append(i)
    print(f'变异体 {len(M)} 个，杀死 {len(M) - len(survived)} 个，存活 {len(survived)} 个 {survived}')
    sys.exit(1 if survived else 0)

if __name__ == '__main__':
    main()
