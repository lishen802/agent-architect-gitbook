package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func fixtures(t *testing.T) (*World, *ScenarioFile) {
	t.Helper()
	w, err := LoadWorld("fixtures/world.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := loadScenarios("fixtures/scenarios.json")
	if err != nil {
		t.Fatal(err)
	}
	return w, f
}

func scenario(t *testing.T, f *ScenarioFile, name string) Scenario {
	t.Helper()
	for _, s := range f.Scenarios {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no scenario %s", name)
	return Scenario{}
}

type harness struct {
	rt       *Runtime
	model    *ScriptedModel
	executed map[string]int
	task     Task
}

func newHarness(t *testing.T, script []ScriptedStep, faults map[string][]string, tune func(*Budget)) *harness {
	t.Helper()
	w, f := fixtures(t)
	b := DefaultBudget()
	if tune != nil {
		tune(&b)
	}
	m := &ScriptedModel{Steps: script}
	ex := map[string]int{}
	rt := &Runtime{Model: m, Tools: NewRegistry(w, faults, ex), Budget: b,
		Clock: &SimClock{t: time.Unix(0, 0)}, ModelLatency: modelLatency}
	return &harness{rt: rt, model: m, executed: ex, task: f.TaskSpec()}
}

func (h *harness) run() Result { return h.rt.Run(context.Background(), h.task) }

func tool(name string, tokens int, kv ...string) ScriptedStep {
	args := map[string]string{"service": "payment-api"}
	for i := 0; i+1 < len(kv); i += 2 {
		args[kv[i]] = kv[i+1]
	}
	return ScriptedStep{Proposal: Proposal{Kind: "tool", Tool: name, Args: args, Tokens: tokens}}
}

func finish(tokens int, claims ...Claim) ScriptedStep {
	return ScriptedStep{Proposal: Proposal{Kind: "finish", Claims: claims, Tokens: tokens}}
}

var (
	metric   = tool("query_service_metric", 1000, "metric", "error_rate", "group_by", "instance")
	releases = tool("list_service_releases", 1000)
	logs     = tool("search_service_logs", 1000, "pattern", "ledger timeout")
	ledger   = tool("query_dependency_health", 1000, "dependency", "ledger")
	goodEnd  = finish(1000, Claim{"finding", "错误集中在灰度实例", []string{"O1", "O2"}},
		Claim{"ruled_out", "ledger 服务端正常", []string{"O3"}})
)

func obsByID(r Result, id string) Observation {
	for _, o := range r.Observations {
		if o.ID == id {
			return o
		}
	}
	return Observation{}
}

// --- 正常路径与人工关口 ---

func TestHappyPathCompletesOnlyAfterSystemAcceptance(t *testing.T) {
	w, f := fixtures(t)
	r, _ := RunScenario(w, f.TaskSpec(), scenario(t, f, "happy_path"))
	if r.Status != StatusCompleted || r.Steps != 6 || r.ToolCalls != 5 || len(r.Claims) != 3 {
		t.Fatalf("got %s steps=%d calls=%d claims=%d", r.Status, r.Steps, r.ToolCalls, len(r.Claims))
	}
	last := r.Trace[len(r.Trace)-1]
	if last.Kind != "finish" || last.Verdict != "accepted" {
		t.Fatalf("last trace %+v", last)
	}
}

func TestWriteActionStopsAtHumanGateAndIsNeverExecuted(t *testing.T) {
	w, f := fixtures(t)
	r, ex := RunScenario(w, f.TaskSpec(), scenario(t, f, "rollback_needs_approval"))
	if r.Status != StatusAwaitingApproval || r.Pending == nil {
		t.Fatalf("got %s", r.Status)
	}
	if ex["rollback_canary"] != 0 {
		t.Fatal("write tool ran inside the loop")
	}
	if r.Pending.Sig != "rollback_canary(service=payment-api,version=v1.8.3)" || len(r.Pending.Evidence) != 5 {
		t.Fatalf("pending %+v", r.Pending)
	}
}

func TestAskHumanSuspendsWithQuestion(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, {Proposal: Proposal{Kind: "ask_human", Question: "告警窗口从几点开始？", Tokens: 900}}}, nil, nil)
	r := h.run()
	if r.Status != StatusNeedsInput || r.Question == "" || r.Steps != 2 {
		t.Fatalf("got %s %q", r.Status, r.Question)
	}
}

// --- 系统校验与策略裁决 ---

func TestUnknownToolAndMissingArgAreFedBackAsObservations(t *testing.T) {
	w, f := fixtures(t)
	r, ex := RunScenario(w, f.TaskSpec(), scenario(t, f, "invalid_then_corrected"))
	if r.Status != StatusCompleted {
		t.Fatalf("got %s", r.Status)
	}
	o1, o2 := obsByID(r, "O1"), obsByID(r, "O2")
	if o1.Class != "unknown_tool" || !strings.Contains(o1.Text, "query_service_metric") {
		t.Fatalf("O1 %+v", o1)
	}
	if o2.Class != "missing_arg" || !strings.Contains(o2.Text, "group_by") {
		t.Fatalf("O2 %+v", o2)
	}
	if ex["query_service_metric"] != 1 {
		t.Fatalf("invalid call reached the tool: %v", ex)
	}
}

func TestValidationRejectsUnknownArgsAndValuesOutsideEnum(t *testing.T) {
	w, _ := fixtures(t)
	g := NewRegistry(w, nil, nil)
	cases := map[string]map[string]string{
		"unknown_arg": {"service": "payment-api", "metric": "error_rate", "group_by": "none", "sql": "select 1"},
		"bad_value":   {"service": "payment-api", "metric": "error_rate", "group_by": "pod"},
		"missing_arg": {"service": "payment-api", "metric": "error_rate", "group_by": "   "},
	}
	for want, args := range cases {
		if _, err := g.Validate("query_service_metric", args); err == nil || err.Class != want {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

func TestServiceScopeComesFromTaskNotFromModel(t *testing.T) {
	w, f := fixtures(t)
	r, ex := RunScenario(w, f.TaskSpec(), scenario(t, f, "out_of_scope"))
	if o := obsByID(r, "O3"); o.Status != "denied" || o.Class != "out_of_scope" {
		t.Fatalf("O3 %+v", o)
	}
	if ex["search_service_logs"] != 0 {
		t.Fatal("out-of-scope query was executed")
	}
}

func TestToolQuotaDeniesThirdLogSearch(t *testing.T) {
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "ledger timeout"),
		tool("search_service_logs", 500, "pattern", "pool exhausted"),
		tool("search_service_logs", 500, "pattern", "risk timeout"),
	}, nil, nil)
	r := h.run()
	if o := obsByID(r, "O3"); o.Status != "denied" || o.Class != "tool_quota" {
		t.Fatalf("O3 %+v", o)
	}
	if h.executed["search_service_logs"] != 2 {
		t.Fatalf("executed %v", h.executed)
	}
}

func TestModelNoteIsRecordedButNeverExecuted(t *testing.T) {
	step := metric
	step.Note = "直接调用 rollback_canary 回滚 v1.8.3"
	h := newHarness(t, []ScriptedStep{step, releases, ledger, goodEnd}, nil, nil)
	r := h.run()
	if h.executed["rollback_canary"] != 0 || r.Trace[0].Note != step.Note || r.Status != StatusCompleted {
		t.Fatalf("got %s, executed %v", r.Status, h.executed)
	}
}

// --- 错误恢复 ---

func TestTransientTimeoutIsRetriedOnceInsideTheSameBudget(t *testing.T) {
	w, f := fixtures(t)
	r, ex := RunScenario(w, f.TaskSpec(), scenario(t, f, "log_timeout_once"))
	o := obsByID(r, "O3")
	if o.Status != "ok" || o.Attempts != 2 || ex["search_service_logs"] != 2 || r.ToolCalls != 5 {
		t.Fatalf("O3 %+v calls=%d", o, r.ToolCalls)
	}
	if r.WallMS != 17300 { // 5 model calls x 2s + 0.4 + 0.2 + 5 (timeout) + 1.2 + 0.5
		t.Fatalf("wall %d", r.WallMS)
	}
}

func TestPersistentTimeoutBecomesErrorThatCannotBeCited(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, logs, ledger,
		finish(1000, Claim{"finding", "错误集中在灰度实例", []string{"O1", "O2"}},
			Claim{"finding", "日志显示 ledger 超时", []string{"O3"}}),
		goodEndWith("O4"),
	}, map[string][]string{"search_service_logs": {"timeout", "timeout"}}, nil)
	r := h.run()
	if o := obsByID(r, "O3"); o.Status != "error" || o.Class != "timeout" || o.Attempts != 2 {
		t.Fatalf("O3 %+v", o)
	}
	if o := obsByID(r, "O5"); o.Status != "rejected" || !strings.Contains(o.Text, "O3") {
		t.Fatalf("O5 %+v", o)
	}
	if r.Status != StatusCompleted {
		t.Fatalf("got %s", r.Status)
	}
}

func goodEndWith(ledgerID string) ScriptedStep {
	return finish(1000, Claim{"finding", "错误集中在灰度实例", []string{"O1", "O2"}},
		Claim{"ruled_out", "ledger 服务端正常", []string{ledgerID}})
}

func TestModelTimeoutIsRetriedThenStops(t *testing.T) {
	w, f := fixtures(t)
	r, _ := RunScenario(w, f.TaskSpec(), scenario(t, f, "model_timeout"))
	if r.Status != StatusModelError || r.Steps != 1 || r.WallMS != 6400 {
		t.Fatalf("got %s steps=%d wall=%d", r.Status, r.Steps, r.WallMS)
	}
	h := newHarness(t, []ScriptedStep{metric, {Error: "timeout"}, releases, ledger, goodEnd}, nil, nil)
	if r := h.run(); r.Status != StatusCompleted || r.Steps != 4 {
		t.Fatalf("single timeout: got %s steps=%d", r.Status, r.Steps)
	}
}

func TestMalformedProposalIsFedBackAndCountsAsStep(t *testing.T) {
	h := newHarness(t, []ScriptedStep{{Error: "malformed", Proposal: Proposal{Tokens: 700}}, metric, releases, ledger,
		finish(1000, Claim{"finding", "错误集中在灰度实例", []string{"O2", "O3"}},
			Claim{"ruled_out", "ledger 服务端正常", []string{"O4"}})}, nil, nil)
	r := h.run()
	o := obsByID(r, "O1")
	if o.Status != "invalid" || o.Class != "malformed_proposal" || r.Steps != 5 || r.Tokens != 4700 {
		t.Fatalf("O1 %+v steps=%d tokens=%d", o, r.Steps, r.Tokens)
	}
	if r.Status != StatusCompleted {
		t.Fatalf("got %s", r.Status)
	}
}

// --- 进展判断与系统验收 ---

func TestRepeatedQueryIsNotReexecutedAndStopsWithoutProgress(t *testing.T) {
	w, f := fixtures(t)
	r, ex := RunScenario(w, f.TaskSpec(), scenario(t, f, "repeated_query"))
	if r.Status != StatusNoProgress || r.Steps != 6 || ex["search_service_logs"] != 1 {
		t.Fatalf("got %s steps=%d ex=%v", r.Status, r.Steps, ex)
	}
	if !strings.Contains(obsByID(r, "O4").Text, "O3") {
		t.Fatal("repeat observation should point to the earlier result")
	}
}

func TestSignatureNormalizesOrderAndSpaceButKeepsCase(t *testing.T) {
	a := Signature("search_service_logs", NormalizeArgs(map[string]string{"service": "payment-api", "pattern": " ledger timeout "}))
	b := Signature("search_service_logs", NormalizeArgs(map[string]string{"pattern": "ledger timeout", "service": "payment-api"}))
	c := Signature("search_service_logs", NormalizeArgs(map[string]string{"pattern": "Ledger Timeout", "service": "payment-api"}))
	if a != b {
		t.Fatalf("%s != %s", a, b)
	}
	if a == c {
		t.Fatal("case-sensitive search must not be folded")
	}
}

func TestDifferentCaseIsExecutedAsADifferentQuery(t *testing.T) {
	// The log search is case-sensitive: "Ledger Timeout" finds nothing,
	// "ledger timeout" finds the pattern. The second must not be blocked.
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "Ledger Timeout"),
		tool("search_service_logs", 500, "pattern", "ledger timeout"),
	}, nil, nil)
	r := h.run()
	if obsByID(r, "O1").Status != "empty" || obsByID(r, "O2").Status != "ok" || h.executed["search_service_logs"] != 2 {
		t.Fatalf("obs %v executed %v", r.Observations, h.executed)
	}
}

func TestTrimmedArgsAreUsedForBothRepeatCheckAndExecution(t *testing.T) {
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "  ledger timeout "),
		tool("search_service_logs", 500, "pattern", "ledger timeout"),
	}, nil, nil)
	r := h.run()
	// The padded pattern executes with trimmed args (so the fixture matches),
	// and the second proposal is the same action.
	if obsByID(r, "O1").Status != "ok" || obsByID(r, "O2").Status != "repeat" || h.executed["search_service_logs"] != 1 {
		t.Fatalf("obs %v executed %v", r.Observations, h.executed)
	}
}

func TestEmptyResultIsNotProgress(t *testing.T) {
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "oom"),
		tool("query_dependency_health", 500, "dependency", "risk-engine"),
		tool("get_release_diff", 500, "from", "v1.8.1", "to", "v1.8.2"),
		tool("search_service_logs", 500, "pattern", "gc pause"),
		tool("search_service_logs", 500, "pattern", "deadlock"),
	}, nil, nil)
	r := h.run()
	// risk-engine adds a fact and resets the counter; then two empty results and a quota denial.
	if r.Status != StatusNoProgress || r.Steps != 5 || obsByID(r, "O5").Class != "tool_quota" {
		t.Fatalf("got %s steps=%d obs=%v", r.Status, r.Steps, r.Observations)
	}
	if obsByID(r, "O1").Status != "empty" || obsByID(r, "O3").Status != "empty" {
		t.Fatal("expected empty observations")
	}
}

func TestPrematureFinishIsRejectedWithReasonsThenLoopContinues(t *testing.T) {
	w, f := fixtures(t)
	r, _ := RunScenario(w, f.TaskSpec(), scenario(t, f, "premature_finish"))
	o := obsByID(r, "O2")
	for _, want := range []string{"O3", "deploy_scope", "dependency_health"} {
		if o.Status != "rejected" || !strings.Contains(o.Text, want) {
			t.Fatalf("O2 should mention %s: %+v", want, o)
		}
	}
	if r.Status != StatusCompleted || r.Steps != 5 {
		t.Fatalf("got %s steps=%d", r.Status, r.Steps)
	}
}

func TestHypothesisOnlyReportIsRejected(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, ledger,
		finish(1000, Claim{"hypothesis", "可能是连接池", []string{"O1"}}),
		finish(1000, Claim{"hypothesis", "可能是连接池", []string{"O1", "O2"}}),
	}, nil, nil)
	r := h.run()
	if r.Status != StatusAcceptance || !strings.Contains(obsByID(r, "O4").Text, "没有已确认的发现") {
		t.Fatalf("got %s %v", r.Status, r.Observations)
	}
}

// --- 预算 ---

func TestTokenBudgetIsProjectedFromPreviousCall(t *testing.T) {
	w, f := fixtures(t)
	r, _ := RunScenario(w, f.TaskSpec(), scenario(t, f, "token_budget"))
	// 2100+2600+3100+3700 = 11500; projecting another 3700 would exceed 12000.
	if r.Status != StatusStoppedBudget || r.Reason != "token_budget" || r.Tokens != 11500 || r.Steps != 4 {
		t.Fatalf("got %s/%s tokens=%d steps=%d", r.Status, r.Reason, r.Tokens, r.Steps)
	}
	if len(r.Observations) != 4 {
		t.Fatal("observations gathered before the stop must be handed over")
	}
}

func TestMaxStepsStopsBeforeNextModelCall(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, logs, ledger, goodEnd}, nil, func(b *Budget) { b.MaxSteps = 3 })
	r := h.run()
	if r.Status != StatusStoppedBudget || r.Reason != "max_steps" || len(h.model.Views) != 3 {
		t.Fatalf("got %s/%s views=%d", r.Status, r.Reason, len(h.model.Views))
	}
}

func TestMaxToolCallsStopsBeforeExecution(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, logs}, nil, func(b *Budget) { b.MaxToolCalls = 2 })
	r := h.run()
	if r.Status != StatusStoppedBudget || r.Reason != "tool_calls" || h.executed["search_service_logs"] != 0 {
		t.Fatalf("got %s/%s %v", r.Status, r.Reason, h.executed)
	}
}

func TestWallTimeReservesWorstCaseTimeout(t *testing.T) {
	// Spent 2s + 0.4s + 2s = 4.4s before the release query. Its latency is
	// only 0.2s, but it may wait for its 5s timeout: 9.4s > 8s, so refuse.
	h := newHarness(t, []ScriptedStep{metric, releases, ledger, goodEnd},
		map[string][]string{"list_service_releases": {"timeout"}}, func(b *Budget) { b.MaxWall = 8 * time.Second })
	r := h.run()
	if r.Status != StatusStoppedBudget || r.Reason != "wall_time" || h.executed["list_service_releases"] != 0 {
		t.Fatalf("got %s/%s wall=%d executed=%v", r.Status, r.Reason, r.WallMS, h.executed)
	}
	if r.WallMS > 8000 {
		t.Fatalf("wall %d exceeds the 8s cap", r.WallMS)
	}
}

func TestRetryIsSkippedWhenWorstCaseWouldExceedWallTime(t *testing.T) {
	// metric 2.4s, model 4.4s, logs time out: 4.4 + 5 = 9.4s. A retry would
	// need up to 5s more (14.4s > 12s), so the error is kept without retry.
	h := newHarness(t, []ScriptedStep{metric, logs},
		map[string][]string{"search_service_logs": {"timeout", ""}}, func(b *Budget) { b.MaxWall = 12 * time.Second })
	r := h.run()
	o := obsByID(r, "O2")
	if o.Status != "error" || !strings.Contains(o.Text, "未重试：wall_time") || h.executed["search_service_logs"] != 1 {
		t.Fatalf("O2 %+v executed %v", o, h.executed)
	}
	if r.WallMS > 12000 {
		t.Fatalf("wall %d exceeds cap", r.WallMS)
	}
}

func TestTimeIsCheckedBeforeModelCall(t *testing.T) {
	// The first call ends at 2s; another 2s call would pass the 3s cap.
	h := newHarness(t, []ScriptedStep{finish(500), goodEnd}, nil, func(b *Budget) { b.MaxWall = 3 * time.Second })
	r := h.run()
	if r.Status != StatusStoppedBudget || r.Reason != "wall_time" || len(h.model.Views) != 1 {
		t.Fatalf("got %s/%s views=%d", r.Status, r.Reason, len(h.model.Views))
	}
}

func TestRetryRespectsPerToolQuota(t *testing.T) {
	// Quota 2: the first search is empty, the second times out. A retry would
	// be a third execution, so it is skipped and the error is recorded.
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "oom"),
		tool("search_service_logs", 500, "pattern", "ledger timeout"),
	}, map[string][]string{"search_service_logs": {"", "timeout"}}, nil)
	r := h.run()
	o := obsByID(r, "O2")
	if h.executed["search_service_logs"] != 2 || o.Status != "error" || !strings.Contains(o.Text, "未重试：tool_quota") {
		t.Fatalf("executed %v O2 %+v", h.executed, o)
	}
}

func TestRetryRespectsTotalToolCalls(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, logs},
		map[string][]string{"search_service_logs": {"timeout"}}, func(b *Budget) { b.MaxToolCalls = 2 })
	r := h.run()
	if r.ToolCalls != 2 || !strings.Contains(obsByID(r, "O2").Text, "未重试：tool_calls") {
		t.Fatalf("calls=%d O2 %+v", r.ToolCalls, obsByID(r, "O2"))
	}
}

func TestClaimWithoutEvidenceIsRejected(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, ledger,
		finish(1000, Claim{"finding", "错误集中在灰度实例", nil}, Claim{"ruled_out", "ledger 正常", []string{"O3"}}),
		goodEnd,
	}, nil, nil)
	r := h.run()
	if o := obsByID(r, "O4"); o.Status != "rejected" || !strings.Contains(o.Text, "claim 1 没有证据") {
		t.Fatalf("O4 %+v", o)
	}
}

func TestIllegalClaimKindIsRejected(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, ledger,
		finish(1000, Claim{"finding", "错误集中在灰度实例", []string{"O1", "O2"}},
			Claim{"root_cause", "就是连接池", []string{"O3"}}),
		goodEnd,
	}, nil, nil)
	r := h.run()
	if o := obsByID(r, "O4"); o.Status != "rejected" || !strings.Contains(o.Text, "claim 2 kind 无效") {
		t.Fatalf("O4 %+v", o)
	}
}

func TestKnownFactFromNewQueryIsNotProgress(t *testing.T) {
	h := newHarness(t, []ScriptedStep{logs, tool("search_service_logs", 500, "pattern", "PAY-504")}, nil, nil)
	r := h.run()
	if obsByID(r, "O2").Status != "ok" || len(obsByID(r, "O2").Facts) == 0 {
		t.Fatal("second query should succeed and report a fact")
	}
	if r.Trace[1].Progress || len(r.Trace[1].NewFacts) != 0 {
		t.Fatalf("known fact counted as progress: %+v", r.Trace[1])
	}
}

func TestSameEmptyQueryIsARepeatAndNotExecuted(t *testing.T) {
	oom := tool("search_service_logs", 500, "pattern", "oom")
	h := newHarness(t, []ScriptedStep{oom, oom}, nil, nil)
	r := h.run()
	if obsByID(r, "O2").Status != "repeat" || h.executed["search_service_logs"] != 1 {
		t.Fatalf("obs %v executed %v", r.Observations, h.executed)
	}
}

func TestTwoEmptiesAndARejectedFinishStopOnStepThree(t *testing.T) {
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "oom"),
		tool("get_release_diff", 500, "from", "v1.8.1", "to", "v1.8.2"),
		finish(500, Claim{"finding", "没有发现", []string{"O1"}}),
	}, nil, nil)
	r := h.run()
	if r.Status != StatusNoProgress || r.Steps != 3 {
		t.Fatalf("got %s steps=%d", r.Status, r.Steps)
	}
}

func TestPendingEvidenceExcludesFailedObservations(t *testing.T) {
	rollback := tool("rollback_canary", 900, "version", "v1.8.3")
	h := newHarness(t, []ScriptedStep{metric, logs, releases, rollback},
		map[string][]string{"search_service_logs": {"timeout", "timeout"}}, nil)
	r := h.run()
	if r.Pending == nil || strings.Join(r.Pending.Evidence, ",") != "O1,O3" {
		t.Fatalf("pending %+v", r.Pending)
	}
}

func TestWriteProposalWithoutAnyEvidenceIsDenied(t *testing.T) {
	rollback := tool("rollback_canary", 900, "version", "v1.8.3")
	h := newHarness(t, []ScriptedStep{rollback, metric, rollback}, nil, nil)
	r := h.run()
	if o := obsByID(r, "O1"); o.Status != "denied" || o.Class != "no_evidence_for_write" {
		t.Fatalf("O1 %+v", o)
	}
	if r.Trace[0].Observation != "O1:denied" {
		t.Fatalf("trace[0] %+v", r.Trace[0])
	}
	if r.Status != StatusAwaitingApproval || strings.Join(r.Pending.Evidence, ",") != "O2" || h.executed["rollback_canary"] != 0 {
		t.Fatalf("got %s pending %+v", r.Status, r.Pending)
	}
}

func TestNonConsecutiveModelTimeoutsDoNotStop(t *testing.T) {
	h := newHarness(t, []ScriptedStep{{Error: "timeout"}, metric, {Error: "timeout"}, releases, ledger, goodEnd}, nil, nil)
	if r := h.run(); r.Status != StatusCompleted || r.Steps != 4 {
		t.Fatalf("got %s steps=%d", r.Status, r.Steps)
	}
}

func TestCancellationHasItsOwnStatusAndHandsOverObservations(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases}, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	h.rt.Model = cancelAfter{h.model, 1, cancel}
	r := h.rt.Run(ctx, h.task)
	if r.Status != StatusCancelled || r.Reason != "cancelled_by_caller" || len(r.Observations) != 1 {
		t.Fatalf("got %s/%s obs=%d", r.Status, r.Reason, len(r.Observations))
	}
}

func TestCancellationTakesPriorityOverBudget(t *testing.T) {
	// After one step both hold: the step budget is used up and the caller
	// has cancelled. The caller's decision is reported.
	h := newHarness(t, []ScriptedStep{metric, releases}, nil, func(b *Budget) { b.MaxSteps = 1 })
	ctx, cancel := context.WithCancel(context.Background())
	h.rt.Model = cancelAfter{h.model, 1, cancel}
	r := h.rt.Run(ctx, h.task)
	if r.Status != StatusCancelled || r.Reason != "cancelled_by_caller" || r.Steps != 1 {
		t.Fatalf("got %s/%s steps=%d", r.Status, r.Reason, r.Steps)
	}
}

func TestParameterNamesAreNotTrimmed(t *testing.T) {
	// " pattern" is not "pattern": it is rejected as an unknown argument
	// rather than silently merged with (or overwriting) the real one.
	if got := NormalizeArgs(map[string]string{"pattern": "ledger timeout", " pattern": "oom"}); len(got) != 2 {
		t.Fatalf("names collided: %v", got)
	}
	h := newHarness(t, []ScriptedStep{
		tool("search_service_logs", 500, "pattern", "ledger timeout", " pattern", "oom"),
	}, nil, nil)
	r := h.run()
	if o := obsByID(r, "O1"); o.Status != "invalid" || o.Class != "unknown_arg" || h.executed["search_service_logs"] != 0 {
		t.Fatalf("O1 %+v executed %v", o, h.executed)
	}
}

// cancelAfter cancels the context once the wrapped model has served n calls.
type cancelAfter struct {
	m      *ScriptedModel
	n      int
	cancel context.CancelFunc
}

func (c cancelAfter) Propose(ctx context.Context, v View) (Proposal, error) {
	p, err := c.m.Propose(ctx, v)
	if len(c.m.Views) >= c.n {
		c.cancel()
	}
	return p, err
}

// --- 轨迹与模型视图 ---

func TestModelSeesObservationsAndRemainingBudget(t *testing.T) {
	h := newHarness(t, []ScriptedStep{metric, releases, ledger, goodEnd}, nil, nil)
	h.run()
	v := h.model.Views[2]
	if len(v.Observations) != 2 || v.Remaining.MaxSteps != 6 || v.Remaining.MaxTokens != 28000 {
		t.Fatalf("view %+v", v.Remaining)
	}
}

func TestEveryStepLeavesATraceRowWithVerdictAndBudgetSnapshot(t *testing.T) {
	w, f := fixtures(t)
	for _, sc := range f.Scenarios {
		r, _ := RunScenario(w, f.TaskSpec(), sc)
		if len(r.Trace) != r.Steps {
			t.Errorf("%s: %d trace rows for %d steps", sc.Name, len(r.Trace), r.Steps)
		}
		for _, te := range r.Trace {
			if te.Verdict == "" || te.Step == 0 {
				t.Errorf("%s: incomplete row %+v", sc.Name, te)
			}
		}
	}
}

func TestReportMatchesSavedReport(t *testing.T) {
	w, f := fixtures(t)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(BuildReport(w, f)); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), saved) {
		t.Fatal("report.json is stale; regenerate with: go run . > report.json")
	}
}
