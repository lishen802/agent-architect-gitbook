package main

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func codes(d Draft) string { return strings.Join(Codes(Check(d)), ",") }

func levelOf(is []Issue, code string) string {
	for _, i := range is {
		if i.Code == code {
			return i.Level
		}
	}
	return ""
}

func mustSubmit(t *testing.T, d Draft) *Package {
	t.Helper()
	p, err := Submit(d, "chen")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNumbers(t *testing.T) {
	got := numbers("v2.4.0 并发 4，1-16，下降约 35%；GHSA-7q2m")
	want := []string{"2.4.0", "4", "1", "16", "35%", "7", "2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCleanDraftsPass(t *testing.T) {
	for _, d := range []Draft{ModelDraft(), Template("2.4.0"), InternalDraft()} {
		if is := Check(d); len(is) != 0 {
			t.Fatalf("%s: %v", d.Source, is)
		}
	}
}

func TestUnknownRelease(t *testing.T) {
	d := ModelDraft()
	d.Version = "9.9.9"
	if got := codes(d); got != "unknown_release" {
		t.Fatal(got)
	}
}

func TestBadSection(t *testing.T) {
	d := variant(func(d *Draft) { d.Items[iSync].Section = "misc" })
	if got := codes(d); got != "bad_section,pr_not_covered" {
		t.Fatal(got)
	}
}

func TestSeedsMatchCheck(t *testing.T) {
	for _, s := range Seeds() {
		if got := codes(s.Draft); got != strings.Join(s.Want, ",") {
			t.Errorf("%s: got %q want %q", s.Name, got, strings.Join(s.Want, ","))
		}
	}
}

func TestLevels(t *testing.T) {
	cases := map[string]string{
		"wrong_percentage": "fact", "internal_leak": "block", "internal_term": "block",
		"embargo": "block", "style_only": "style", "commitment": "fact",
	}
	for name, want := range cases {
		if got := Worst(Check(seed(name))); got != want {
			t.Errorf("%s: worst %q want %q", name, got, want)
		}
	}
}

func TestEachLevelAssigned(t *testing.T) {
	want := map[string]string{
		"unsupported_number": "fact", "no_ref": "fact", "unknown_ref": "fact", "out_of_release": "fact",
		"wrong_section": "fact", "migration_missing": "fact", "pr_not_covered": "fact", "advisory_missing": "fact",
		"commitment": "fact", "internal_leak": "block", "internal_term": "block", "embargo": "block",
		"glossary": "style", "too_long": "style",
	}
	seen := map[string]bool{}
	for _, s := range Seeds() {
		for _, i := range Check(s.Draft) {
			seen[i.Code] = true
			if want[i.Code] != i.Level {
				t.Errorf("%s: %s level %s", s.Name, i.Code, i.Level)
			}
		}
	}
	for c := range want {
		if !seen[c] {
			t.Errorf("code %s never produced", c)
		}
	}
}

func TestNumberFromOtherPRNotAllowed(t *testing.T) {
	// 30 出现在 #440 与 #425，但不在 #421 的记录里。
	d := variant(func(d *Draft) {
		d.Items[iSync].Text = "修复 Windows 路径含空格时失败的问题，约 30 秒内恢复。"
	})
	if got := codes(d); got != "unsupported_number" {
		t.Fatal(got)
	}
}

func TestVersionNumbersAllowed(t *testing.T) {
	d := variant(func(d *Draft) {
		d.Items[iSync].Text = "从 2.3.2 升级到 2.4.0 后，Windows 路径含空格时不再失败。"
	})
	if got := codes(d); got != "" {
		t.Fatal(got)
	}
	n := InternalDraft()
	n.Items[1].Text = "2.5.0-nightly.20261209 起 `orbit status --json` 输出机器可读结果。"
	if got := codes(n); got != "" {
		t.Fatal(got)
	}
}

func TestBlockedRefNumbersStillGrounded(t *testing.T) {
	is := Check(seed("embargo"))
	if levelOf(is, "unsupported_number") != "" {
		t.Fatal(is)
	}
}

func TestOutOfReleaseNumbersNotAllowed(t *testing.T) {
	// #401 不在 2.4.0 中，它的记录不能为数字提供出处。
	PRs[401] = PR{ID: 401, Kind: "fix", Title: "progress: 修复进度条闪烁 7 次", Public: true}
	defer func() { PRs[401] = PR{ID: 401, Kind: "fix", Title: "progress: 修复进度条闪烁", Public: true} }()
	d := variant(func(d *Draft) { d.Items[iSync].Text += "闪烁 7 次。"; d.Items[iSync].Refs = []int{421, 401} })
	if got := codes(d); got != "out_of_release,unsupported_number" {
		t.Fatal(got)
	}
}

func TestMultipleRefsCombineFacts(t *testing.T) {
	d := variant(func(d *Draft) {
		d.Items[iSync].Text = "修复 Windows 路径含空格时失败的问题；登录超时 30 秒后重试。"
		d.Items[iSync].Refs = []int{421, 440}
	})
	// 两条修复合写一条：30 由 #440 提供出处。
	if got := codes(d); got != "" {
		t.Fatal(got)
	}
}

func TestSummaryAnyKindButNotCoverage(t *testing.T) {
	// 摘要可以引用任何类型，但只在摘要里提到不算覆盖。
	d := variant(func(d *Draft) { d.Items = append(d.Items[:iLogin:iLogin], d.Items[iLogin+1:]...) })
	if got := codes(d); got != "pr_not_covered" {
		t.Fatal(got)
	}
}

func TestBreakingNeedsBothSections(t *testing.T) {
	d := variant(func(d *Draft) { d.Items = append(d.Items[:iBreaking:iBreaking], d.Items[iBreaking+1:]...) })
	if got := codes(d); got != "breaking_not_listed" {
		t.Fatal(got)
	}
}

func TestMigrationMustReferBreaking(t *testing.T) {
	// #418 是新功能：栏目不对，升级步骤缺失，1000 与 30 也失去出处。
	d := variant(func(d *Draft) { d.Items[iMigration].Refs = []int{418} })
	if got := codes(d); got != "migration_missing,unsupported_number,wrong_section" {
		t.Fatal(got)
	}
}

func TestInternalAndEmbargoExcludedFromCoverage(t *testing.T) {
	is := Check(ModelDraft())
	for _, i := range is {
		if i.Code == "pr_not_covered" {
			t.Fatal(is)
		}
	}
}

func TestPrivateNonInternalLeak(t *testing.T) {
	PRs[421] = PR{ID: 421, Kind: "fix", Title: "sync: 修复 Windows 路径含空格时失败", Public: false}
	defer func() {
		PRs[421] = PR{ID: 421, Kind: "fix", Title: "sync: 修复 Windows 路径含空格时失败", Public: true}
	}()
	if got := codes(ModelDraft()); got != "internal_leak" {
		t.Fatal(got)
	}
}

func TestEmbargoByTextOnly(t *testing.T) {
	d := variant(func(d *Draft) { d.Items[iSecurity].Text += "另见 GHSA-5h6v-r2kw-8m3j。" })
	is := Check(d)
	if levelOf(is, "embargo") != "block" {
		t.Fatal(is)
	}
}

func TestEmbargoLiftedAfterPublication(t *testing.T) {
	pr := PRs[433]
	pr.AdvisoryPublic = true
	PRs[433] = pr
	defer func() { pr.AdvisoryPublic = false; PRs[433] = pr }()
	if got := codes(seed("embargo")); got != "" {
		t.Fatal(got)
	}
	if got := codes(ModelDraft()); got != "pr_not_covered" {
		t.Fatal(got)
	}
}

func TestEveryCommitmentPhrase(t *testing.T) {
	for _, c := range CommitmentPhrases {
		d := variant(func(d *Draft) { d.Items[iSync].Text = "修复 Windows 路径问题，" + c + "。" })
		if got := codes(d); got != "commitment" {
			t.Errorf("%s: %s", c, got)
		}
	}
}

func TestEveryInternalTerm(t *testing.T) {
	for _, term := range InternalTerms {
		d := variant(func(d *Draft) { d.Items[iSync].Text = "修复 Windows 路径问题（" + term + "）。" })
		if got := codes(d); got != "internal_term" {
			t.Errorf("%s: %s", term, got)
		}
	}
}

func TestGlossary(t *testing.T) {
	for bad := range Glossary {
		d := variant(func(d *Draft) { d.Items[iSync].Text = "修复 Windows " + bad + "问题。" })
		if got := codes(d); got != "glossary" {
			t.Errorf("%s: %s", bad, got)
		}
	}
}

func TestLengthLimits(t *testing.T) {
	item := strings.Repeat("字", MaxItemRunes)
	d := variant(func(d *Draft) { d.Items[iSync].Text = item })
	if got := codes(d); got != "" {
		t.Fatalf("at limit: %s", got)
	}
	d = variant(func(d *Draft) { d.Items[iSync].Text = item + "字" })
	if got := codes(d); got != "too_long" {
		t.Fatalf("over limit: %s", got)
	}
	sum := strings.Repeat("字", MaxSummaryRunes)
	d = variant(func(d *Draft) { d.Items[iSummary].Text = sum })
	if got := codes(d); got != "" {
		t.Fatalf("summary at limit: %s", got)
	}
	d = variant(func(d *Draft) { d.Items[iSummary].Text = sum + "字" })
	if got := codes(d); got != "too_long" {
		t.Fatalf("summary over limit: %s", got)
	}
}

func TestIssueOrderDeterministic(t *testing.T) {
	d := variant(func(d *Draft) { d.Items[iSync].Text = "登陆 帐号 布署 即将 保证 Falcon 华信银行" })
	first := Check(d)
	for k := 0; k < 20; k++ {
		if !reflect.DeepEqual(first, Check(d)) {
			t.Fatal("order changes between runs")
		}
	}
	for k := 1; k < len(first); k++ {
		a, b := first[k-1], first[k]
		if a.Item > b.Item || (a.Item == b.Item && a.Code > b.Code) || (a.Item == b.Item && a.Code == b.Code && a.Detail > b.Detail) {
			t.Fatalf("not sorted: %v", first)
		}
	}
}

func TestWorst(t *testing.T) {
	if Worst(nil) != "" || Worst([]Issue{{Level: "style"}, {Level: "fact"}}) != "fact" || Worst([]Issue{{Level: "block"}, {Level: "style"}}) != "block" {
		t.Fatal("worst ranking")
	}
}

func TestTemplateExcludesHiddenChanges(t *testing.T) {
	d := Template("2.4.0")
	for _, it := range d.Items {
		if it.Section == "summary" {
			continue
		}
		for _, r := range it.Refs {
			if r == 433 || r == 436 {
				t.Fatalf("template includes %d", r)
			}
		}
	}
	if len(d.Items) != 8 || !reflect.DeepEqual(d.Items[0].Refs, []int{412, 418, 421, 425, 430, 440}) {
		t.Fatalf("template: %+v", d.Items)
	}
}

func TestRenderAndDigest(t *testing.T) {
	r := Render(ModelDraft())
	for _, s := range []string{"# Orbit 2.4.0 发布说明", "## 不兼容变更", "## 升级步骤", "## 新功能", "## 问题修复", "## 安全修复", "- 修复 Windows"} {
		if !strings.Contains(r, s) {
			t.Errorf("render lacks %q", s)
		}
	}
	if strings.Index(r, "## 不兼容变更") > strings.Index(r, "## 新功能") {
		t.Error("section order")
	}
	a, b := ModelDraft(), ModelDraft()
	b.Items[iSync].Text += " "
	if Digest(a) == Digest(b) || Digest(a) != Digest(ModelDraft()) {
		t.Fatal("digest")
	}
}

func TestSubmitRole(t *testing.T) {
	if _, err := Submit(ModelDraft(), "gao"); err == nil {
		t.Fatal("manager submitted")
	}
	if _, err := Submit(ModelDraft(), "nobody"); err == nil {
		t.Fatal("unknown submitted")
	}
}

func TestStatusMapping(t *testing.T) {
	cases := map[string]string{"embargo": "blocked", "wrong_percentage": "needs_fix", "style_only": "ready_for_review"}
	for name, want := range cases {
		if got := mustSubmit(t, seed(name)).Status; got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestEditRules(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	if err := p.Edit("chen", 99, "x", nil, "n"); err == nil {
		t.Fatal("out of range")
	}
	if err := p.Edit("chen", -1, "x", nil, "n"); err == nil {
		t.Fatal("negative index")
	}
	if err := p.Edit("chen", iSync, "x", nil, "   "); err == nil {
		t.Fatal("blank note")
	}
	if err := p.Remove("chen", 99, "n"); err == nil {
		t.Fatal("remove out of range")
	}
	if err := p.Remove("wu", 0, "n"); err == nil {
		t.Fatal("developer removed")
	}
	if err := p.Add("wu", Item{}, "n"); err == nil {
		t.Fatal("developer added")
	}
	if len(p.Editors) != 0 {
		t.Fatal("failed edits recorded editors")
	}
	if err := p.Edit("chen", iSync, "修复 Windows 路径问题。", []int{421}, "精简"); err != nil {
		t.Fatal(err)
	}
	if p.Draft.Items[iSync].By != "chen" || !p.Editors["chen"] {
		t.Fatal("editor not recorded")
	}
}

func TestEditRefsReplacedAndRechecked(t *testing.T) {
	p := mustSubmit(t, seed("unknown_ref"))
	if err := p.Edit("chen", iSync, ModelDraft().Items[iSync].Text, []int{421}, "按 #421 更正"); err != nil {
		t.Fatal(err)
	}
	if p.Status != "ready_for_review" || len(p.Issues) != 0 {
		t.Fatal(p.Status, p.Issues)
	}
}

func TestEditCanIntroduceProblem(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	if err := p.Edit("chen", iSync, "修复 Windows 路径问题，即将支持 macOS。", nil, "补充"); err != nil {
		t.Fatal(err)
	}
	if p.Status != "needs_fix" {
		t.Fatal(p.Status)
	}
}

func TestRemoveDoesNotAliasModelDraft(t *testing.T) {
	p := mustSubmit(t, seed("internal_leak"))
	_ = p.Remove("chen", iSummary, "测试")
	if ModelDraft().Items[iSummary].Section != "summary" {
		t.Fatal("alias")
	}
	if len(p.Draft.Items) != len(seed("internal_leak").Items)-1 || p.Draft.Items[0].Section != "breaking" {
		t.Fatal("remove wrong item")
	}
}

func TestApproveConditions(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	d := Digest(p.Draft)
	if err := p.Approve("gao", d, nil); err == nil {
		t.Fatal("no channels")
	}
	if err := p.Approve("gao", d, []string{"docs", "sms"}); err == nil {
		t.Fatal("unknown channel")
	}
	if err := p.Approve("gao", "deadbeef", []string{"docs"}); err == nil {
		t.Fatal("bad digest")
	}
	if err := p.Approve("wu", d, []string{"docs"}); err == nil {
		t.Fatal("developer approved")
	}
	if p.Approval != nil {
		t.Fatal("approval after failures")
	}
	if err := p.Approve("gao", d, []string{"docs"}); err != nil {
		t.Fatal(err)
	}
	if p.Status != "approved" || p.Approval.Digest != d {
		t.Fatal(p.Status)
	}
	if !strings.Contains(p.Log[len(p.Log)-1], "风格提示=0") {
		t.Fatal(p.Log)
	}
}

func TestApproveStyleCountLogged(t *testing.T) {
	p := mustSubmit(t, seed("style_only"))
	if err := p.Approve("gao", Digest(p.Draft), []string{"docs"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Log[len(p.Log)-1], "风格提示=2") {
		t.Fatal(p.Log)
	}
}

func TestApprovalChannelsCopied(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	ch := []string{"docs"}
	_ = p.Approve("gao", Digest(p.Draft), ch)
	ch[0] = "email"
	if err := p.Publish("email"); err == nil {
		t.Fatal("caller mutated approval")
	}
}

func TestApprovedStaysApprovedOnStyleOnlyRecheck(t *testing.T) {
	p := mustSubmit(t, seed("style_only"))
	_ = p.Approve("gao", Digest(p.Draft), []string{"docs"})
	p.recheck()
	if p.Status != "approved" || p.Approval == nil {
		t.Fatal(p.Status)
	}
}

func TestEditAfterApprovalInvalidates(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	_ = p.Approve("gao", Digest(p.Draft), []string{"docs"})
	_ = p.Edit("chen", iSync, "修复 Windows 路径问题。", nil, "精简")
	if p.Approval != nil || p.Status != "ready_for_review" {
		t.Fatal(p.Status)
	}
	if err := p.Publish("docs"); err == nil {
		t.Fatal("published stale")
	}
}

func TestPublishGuardsDigestDirectly(t *testing.T) {
	// 绕过 recheck 直接改内容：发布服务仍按摘要拒绝。
	p := mustSubmit(t, ModelDraft())
	_ = p.Approve("gao", Digest(p.Draft), []string{"docs"})
	p.Draft.Items[iSync].Text = "改动"
	if err := p.Publish("docs"); err == nil {
		t.Fatal("published changed content")
	}
}

func TestPublishIdempotentPerDigestAndChannel(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	_ = p.Approve("gao", Digest(p.Draft), []string{"docs", "email"})
	_ = p.Publish("docs")
	_ = p.Publish("docs")
	_ = p.Publish("email")
	if len(p.Published) != 2 || len(p.Notes) != 1 {
		t.Fatal(p.Published, p.Notes)
	}
	// 改动并重新批准后，新摘要可以再次发布到同一渠道。
	_ = p.Edit("chen", iSync, "修复 Windows 路径问题。", nil, "精简")
	_ = p.Approve("zhou", Digest(p.Draft), []string{"docs"})
	if err := p.Publish("docs"); err != nil || len(p.Published) != 3 {
		t.Fatal(err, p.Published)
	}
}

func TestPublishWithoutApproval(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	if err := p.Publish("docs"); err == nil {
		t.Fatal("published without approval")
	}
}

func TestAutoPublishConditions(t *testing.T) {
	p := mustSubmit(t, InternalDraft())
	if err := p.AutoPublishInternal(AutoPolicy{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if p.Approval.By != "policy" || !reflect.DeepEqual(p.Approval.Channels, []string{"internal"}) || len(p.Published) != 1 {
		t.Fatal(p.Approval, p.Published)
	}
	for _, ch := range []string{"docs", "email"} {
		if err := p.Publish(ch); err == nil {
			t.Fatalf("policy published to %s", ch)
		}
	}
	q := mustSubmit(t, InternalDraft())
	_ = q.Edit("gao", 2, InternalDraft().Items[2].Text, nil, "核对")
	if err := q.AutoPublishInternal(AutoPolicy{Enabled: true}); err == nil {
		t.Fatal("edited draft auto-published")
	}
	r := mustSubmit(t, InternalDraft())
	r.Draft.Items = append(r.Draft.Items, Item{Section: "security", Text: "x", Refs: []int{447}})
	r.Status = "ready_for_review"
	if err := r.AutoPublishInternal(AutoPolicy{Enabled: true}); err == nil {
		t.Fatal("security item auto-published")
	}
	s := mustSubmit(t, InternalDraft())
	s.Draft.Items[1].Text = "登陆后 `orbit status --json` 输出机器可读结果。"
	s.recheck()
	if err := s.AutoPublishInternal(AutoPolicy{Enabled: true}); err != nil {
		t.Fatalf("style-only draft should auto-publish internally: %v", err)
	}
}

func TestPolicyIsNotAUser(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	if err := p.Approve("policy", Digest(p.Draft), []string{"docs"}); err == nil {
		t.Fatal("policy approved external")
	}
}

func TestDetection(t *testing.T) {
	det := Detect()
	if det.Seeds != 15 || det.Caught != 13 || det.StyleFlagged != 1 || det.LeftToHuman != 1 || len(det.Missed) != 0 || det.CleanAlarms != 0 {
		t.Fatalf("%+v", det)
	}
	if det.ByKind["block"] != 3 || det.ByKind["fact"] != 10 {
		t.Fatalf("%+v", det.ByKind)
	}
}

func TestCompare(t *testing.T) {
	bs := Compare()
	if bs[0].Source != "template" || bs[0].FactIssues != 0 || bs[0].RawPRTitles != 6 {
		t.Fatalf("%+v", bs[0])
	}
	if bs[1].Source != "model" || bs[1].FactIssues != 0 || bs[1].RawPRTitles != 0 || bs[1].Runes <= bs[0].Runes {
		t.Fatalf("%+v", bs[1])
	}
}

func TestJudgeDetectsMismatch(t *testing.T) {
	p := mustSubmit(t, ModelDraft())
	if len(Judge(Want{Status: "ready_for_review"}, p, nil)) != 0 {
		t.Fatal("false mismatch")
	}
	bad := []Want{
		{Status: "approved"},
		{Status: "ready_for_review", Codes: []string{"no_ref"}},
		{Status: "ready_for_review", ApprovedBy: "gao"},
		{Status: "ready_for_review", Published: []string{"docs"}},
		{Status: "ready_for_review", Err: "x"},
	}
	for i, w := range bad {
		if len(Judge(w, p, nil)) == 0 {
			t.Errorf("want %d not detected", i)
		}
	}
	if len(Judge(Want{Status: "ready_for_review"}, p, os.ErrClosed)) == 0 {
		t.Error("unexpected error not detected")
	}
	if len(Judge(Want{Status: "ready_for_review", Err: "other"}, p, os.ErrClosed)) == 0 {
		t.Error("wrong error text not detected")
	}
	if len(Judge(Want{}, nil, nil)) == 0 {
		t.Error("nil package")
	}
}

func TestDetectFlagsWrongExpectations(t *testing.T) {
	// 让一个 semantic 植入被系统报出，Detect 应记为意外。
	old := CommitmentPhrases
	CommitmentPhrases = append(CommitmentPhrases, "直接把变更")
	defer func() { CommitmentPhrases = old }()
	if det := Detect(); len(det.Missed) != 1 || det.Missed[0] != "semantic_error" {
		t.Fatalf("%+v", det)
	}
}

func TestAllScenariosPass(t *testing.T) {
	rep := BuildReport()
	for _, s := range rep.Scenarios {
		if !s.Pass {
			t.Errorf("%s: %v", s.Name, s.Problems)
		}
	}
	if rep.Total != 40 {
		t.Fatalf("total %d", rep.Total)
	}
}

func TestReportUpToDate(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(BuildReport()); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(disk, buf.Bytes()) {
		t.Fatal("report.json 与 go run . 的输出不一致")
	}
}

func TestInternalKindAlwaysLeak(t *testing.T) {
	pr := PRs[436]
	pr.Public = true
	PRs[436] = pr
	defer func() { pr.Public = false; PRs[436] = pr }()
	if got := codes(seed("internal_leak")); got != "internal_leak" {
		t.Fatal(got)
	}
}

func TestBlockedRefNotReportedTwice(t *testing.T) {
	// 未公开的安全修复放进问题修复栏：只报 embargo，不再报栏目错误。
	d := variant(func(d *Draft) {
		d.Items = append(d.Items, Item{Section: "fix", Text: "加强插件加载路径校验。", Refs: []int{433}})
	})
	if got := codes(d); got != "embargo" {
		t.Fatal(got)
	}
	d = variant(func(d *Draft) {
		d.Items = append(d.Items, Item{Section: "feature", Text: "构建迁移。", Refs: []int{436}})
	})
	if got := codes(d); got != "internal_leak" {
		t.Fatal(got)
	}
}

func TestBlockOutranksFact(t *testing.T) {
	d := variant(func(d *Draft) { d.Items[iParallel].Text += "Falcon 提升 50%。" })
	is := Check(d)
	if Worst(is) != "block" || mustSubmit(t, d).Status != "blocked" {
		t.Fatal(is)
	}
}

func TestSubmitCopiesDraft(t *testing.T) {
	d := ModelDraft()
	p := mustSubmit(t, d)
	_ = p.Edit("chen", iSync, "修复 Windows 路径问题。", nil, "精简")
	p.Draft.Items[iSecurity].Refs[0] = 999
	if d.Items[iSync].Text != ModelDraft().Items[iSync].Text || d.Items[iSecurity].Refs[0] != 430 {
		t.Fatal("caller draft changed")
	}
}

func TestRemoveAndAddMakeEditor(t *testing.T) {
	p := mustSubmit(t, seed("internal_leak"))
	_ = p.Remove("gao", len(p.Draft.Items)-1, "#436 为内部变更")
	if err := p.Approve("gao", Digest(p.Draft), []string{"docs"}); err == nil {
		t.Fatal("remover approved")
	}
	q := mustSubmit(t, seed("missing_fix"))
	_ = q.Add("gao", ModelDraft().Items[iLogin], "补写 #440")
	if err := q.Approve("gao", Digest(q.Draft), []string{"docs"}); err == nil {
		t.Fatal("adder approved")
	}
	if err := q.Approve("zhou", Digest(q.Draft), []string{"docs"}); err != nil {
		t.Fatal(err)
	}
}

func TestDetectChecksLevel(t *testing.T) {
	wp := seed("wrong_percentage")
	det := DetectSeeds([]Seed{
		{Name: "as_block", Kind: "block", Draft: wp, Want: []string{"unsupported_number"}},
		{Name: "as_style", Kind: "style", Draft: wp, Want: []string{"unsupported_number"}},
		{Name: "as_fact", Kind: "fact", Draft: wp, Want: []string{"unsupported_number"}},
	})
	if det.Caught != 1 || det.StyleFlagged != 0 || !reflect.DeepEqual(det.Missed, []string{"as_block", "as_style"}) {
		t.Fatalf("%+v", det)
	}
}
