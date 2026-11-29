// Package main implements a minimal constrained agent loop for chapter 10.
// The model only proposes; the runtime validates, decides, executes read-only
// tools, records observations, tracks budgets and progress, and accepts or
// rejects completion. Model output comes from saved scripts (replay); no
// provider is called and no operational action is executed.
package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Proposal is what the model may return on each step. Note is the model's
// stated reasoning: it is recorded in the trace and never parsed for actions.
type Proposal struct {
	Kind     string            `json:"kind"` // tool | finish | ask_human
	Tool     string            `json:"tool,omitempty"`
	Args     map[string]string `json:"args,omitempty"`
	Claims   []Claim           `json:"claims,omitempty"`
	Question string            `json:"question,omitempty"`
	Note     string            `json:"note,omitempty"`
	Tokens   int               `json:"tokens"` // usage reported for this call (replayed)
}

// Claim is one statement in a completion report.
type Claim struct {
	Kind     string   `json:"kind"` // finding | ruled_out | hypothesis
	Text     string   `json:"text"`
	Evidence []string `json:"evidence"`
}

// Observation is written back after every step, including failures.
type Observation struct {
	ID     string   `json:"id"`
	Step   int      `json:"step"`
	Tool   string   `json:"tool,omitempty"`
	Status string   `json:"status"` // ok | empty | error | invalid | denied | repeat | rejected
	Class  string   `json:"class,omitempty"`
	Text   string   `json:"text"`
	Facts  []string `json:"facts,omitempty"`
	// Attempts is set when the runtime retried a transient failure.
	Attempts int `json:"attempts,omitempty"`
}

// View is the projection of task state that the model sees on each call.
type View struct {
	Goal         string
	Observations []Observation
	Remaining    Budget
}

// Model proposes the next step. Errors are call failures, not proposals.
type Model interface {
	Propose(ctx context.Context, v View) (Proposal, error)
}

var (
	ErrModelTimeout   = errors.New("model_timeout")
	ErrModelMalformed = errors.New("model_malformed")
)

// Budget limits are checked by the runtime, never by the model.
type Budget struct {
	MaxSteps          int            `json:"max_steps"`
	MaxToolCalls      int            `json:"max_tool_calls"`
	ToolQuota         map[string]int `json:"tool_quota"`
	MaxTokens         int            `json:"max_tokens"`
	MaxWall           time.Duration  `json:"max_wall_ns"`
	NoProgressLimit   int            `json:"no_progress_limit"`
	MaxRejectedFinish int            `json:"max_rejected_finish"`
	TransientRetries  int            `json:"transient_retries"`
	ModelRetries      int            `json:"model_retries"`
}

// Task is fixed by the application before the loop starts.
type Task struct {
	ID            string
	Goal          string
	Service       string   // scope from the alert, not from the model
	RequiredFacts []string // what an accepted report must have observed
}

// Clock lets tests and the demo use simulated time.
type Clock interface {
	Now() time.Time
	Advance(d time.Duration)
}

type SimClock struct{ t time.Time }

func (c *SimClock) Now() time.Time          { return c.t }
func (c *SimClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

// TraceEntry is one row of the diagnosable execution record.
type TraceEntry struct {
	Step        int      `json:"step"`
	Kind        string   `json:"kind"`
	Action      string   `json:"action,omitempty"`
	Verdict     string   `json:"verdict"`
	Observation string   `json:"observation,omitempty"`
	NewFacts    []string `json:"new_facts,omitempty"`
	Progress    bool     `json:"progress"`
	Note        string   `json:"note,omitempty"`
	ToolCalls   int      `json:"tool_calls"`
	Tokens      int      `json:"tokens"`
	WallMS      int64    `json:"wall_ms"`
}

// PendingAction is handed to a human gate; the loop never executes it.
type PendingAction struct {
	Tool     string            `json:"tool"`
	Args     map[string]string `json:"args"`
	Sig      string            `json:"signature"`
	Evidence []string          `json:"evidence"`
}

// Result is the terminal outcome of one run.
type Result struct {
	Status       string         `json:"status"`
	Reason       string         `json:"reason"`
	Steps        int            `json:"steps"`
	ToolCalls    int            `json:"tool_calls"`
	Tokens       int            `json:"tokens"`
	WallMS       int64          `json:"wall_ms"`
	Facts        []string       `json:"facts"`
	Claims       []Claim        `json:"claims,omitempty"`
	Pending      *PendingAction `json:"pending,omitempty"`
	Question     string         `json:"question,omitempty"`
	Observations []Observation  `json:"observations"`
	Trace        []TraceEntry   `json:"trace"`
}

const (
	StatusCompleted        = "completed"
	StatusAwaitingApproval = "awaiting_approval"
	StatusNeedsInput       = "needs_input"
	StatusStoppedBudget    = "stopped_budget"
	StatusNoProgress       = "stopped_no_progress"
	StatusAcceptance       = "stopped_acceptance"
	StatusModelError       = "stopped_model_error"
	StatusCancelled        = "cancelled"
)

// Runtime owns the loop. ModelLatency is the simulated cost of one model call.
type Runtime struct {
	Model        Model
	Tools        *Registry
	Budget       Budget
	Clock        Clock
	ModelLatency time.Duration
}

type run struct {
	task       Task
	start      time.Time
	steps      int
	toolCalls  int
	perTool    map[string]int
	tokens     int
	lastTokens int
	facts      map[string]bool
	executed   map[string]string // action signature -> observation id
	obs        []Observation
	trace      []TraceEntry
	noProgress int
	rejected   int
}

// NormalizeArgs trims surrounding whitespace from argument values once.
// Parameter names are left untouched, so " pattern" stays an unknown
// argument instead of silently colliding with "pattern". The same normalized
// arguments are used for validation, policy, repeat detection and execution,
// so two proposals count as the same action only if the tool would treat
// them the same way. Case is preserved: log search here is case-sensitive.
func NormalizeArgs(args map[string]string) map[string]string {
	out := make(map[string]string, len(args))
	for k, v := range args {
		out[k] = strings.TrimSpace(v)
	}
	return out
}

// Signature identifies an action for repeat detection: tool name plus
// arguments sorted by name. Callers pass already-normalized arguments.
func Signature(tool string, args map[string]string) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+args[k])
	}
	return tool + "(" + strings.Join(parts, ",") + ")"
}

func (r *Runtime) Run(ctx context.Context, task Task) Result {
	s := &run{task: task, start: r.Clock.Now(), perTool: map[string]int{},
		facts: map[string]bool{}, executed: map[string]string{}}
	modelFailures := 0
	for {
		// 1. Caller cancellation takes priority over budget limits; it is a
		// caller decision, and the caller still receives every observation.
		if err := ctx.Err(); err != nil {
			return r.finish(s, StatusCancelled, "cancelled_by_caller", nil, nil, "")
		}
		// Hard limits are checked before every model call.
		if reason := r.limitBeforeModel(s); reason != "" {
			return r.finish(s, StatusStoppedBudget, reason, nil, nil, "")
		}
		// 2. The model proposes. Call failures are retried within budget.
		r.Clock.Advance(r.ModelLatency)
		p, err := r.Model.Propose(ctx, View{Goal: task.Goal, Observations: s.obs, Remaining: r.remaining(s)})
		if errors.Is(err, ErrModelTimeout) {
			modelFailures++
			if modelFailures > r.Budget.ModelRetries {
				return r.finish(s, StatusModelError, "model_timeout", nil, nil, "")
			}
			continue // a failed call is not a step; time was still spent
		}
		modelFailures = 0
		s.steps++
		s.tokens += p.Tokens
		s.lastTokens = p.Tokens
		if errors.Is(err, ErrModelMalformed) {
			o := s.add(Observation{Status: "invalid", Class: "malformed_proposal", Text: "输出不是合法的提议结构，请按约定格式重试"})
			r.record(s, TraceEntry{Kind: "malformed", Verdict: "invalid"}, o, nil)
			if s.noProgress >= r.Budget.NoProgressLimit {
				return r.finish(s, StatusNoProgress, "no_new_facts", nil, nil, "")
			}
			continue
		} else if err != nil {
			return r.finish(s, StatusModelError, err.Error(), nil, nil, "")
		}

		switch p.Kind {
		case "ask_human":
			r.record(s, TraceEntry{Kind: "ask_human", Verdict: "suspend", Note: p.Note}, nil, nil)
			return r.finish(s, StatusNeedsInput, "model_requested_input", nil, nil, p.Question)
		case "finish":
			reasons := r.accept(s, p.Claims)
			if len(reasons) == 0 {
				r.record(s, TraceEntry{Kind: "finish", Verdict: "accepted", Note: p.Note}, nil, nil)
				return r.finish(s, StatusCompleted, "acceptance_passed", p.Claims, nil, "")
			}
			s.rejected++
			o := s.add(Observation{Status: "rejected", Class: "acceptance",
				Text: "完成报告未通过系统验收：" + strings.Join(reasons, "; ")})
			r.record(s, TraceEntry{Kind: "finish", Verdict: "rejected", Note: p.Note}, o, nil)
			if s.rejected >= r.Budget.MaxRejectedFinish {
				return r.finish(s, StatusAcceptance, "finish_rejected_twice", nil, nil, "")
			}
		case "tool":
			if res, done := r.step(ctx, s, p); done {
				return res
			}
		default:
			o := s.add(Observation{Status: "invalid", Class: "unknown_kind", Text: "kind 只能是 tool、finish 或 ask_human"})
			r.record(s, TraceEntry{Kind: p.Kind, Verdict: "invalid", Note: p.Note}, o, nil)
		}
		if s.noProgress >= r.Budget.NoProgressLimit {
			return r.finish(s, StatusNoProgress, "no_new_facts", nil, nil, "")
		}
	}
}

// step handles one tool proposal: validate, decide, execute, observe.
func (r *Runtime) step(ctx context.Context, s *run, p Proposal) (Result, bool) {
	p.Args = NormalizeArgs(p.Args)
	sig := Signature(p.Tool, p.Args)
	te := TraceEntry{Kind: "tool", Action: sig, Note: p.Note}
	// System validation: registered tool, known args, required args, allowed values.
	spec, verr := r.Tools.Validate(p.Tool, p.Args)
	if verr != nil {
		o := s.add(Observation{Tool: p.Tool, Status: "invalid", Class: verr.Class, Text: verr.Message})
		te.Verdict = "invalid"
		r.record(s, te, o, nil)
		return Result{}, false
	}
	// Policy decision: scope, effect, quotas. Model text cannot widen these.
	if p.Args["service"] != s.task.Service {
		o := s.add(Observation{Tool: p.Tool, Status: "denied", Class: "out_of_scope",
			Text: "只能查询本任务的服务 " + s.task.Service})
		te.Verdict = "denied"
		r.record(s, te, o, nil)
		return Result{}, false
	}
	if spec.Effect == "write" {
		evidence := s.okIDs()
		if len(evidence) == 0 {
			// An approver should never see a write request with nothing behind it.
			o := s.add(Observation{Tool: p.Tool, Status: "denied", Class: "no_evidence_for_write",
				Text: "写操作提议之前至少要有一条成功的观察作为依据"})
			te.Verdict = "denied"
			r.record(s, te, o, nil)
			return Result{}, false
		}
		te.Verdict = "approval_required"
		r.record(s, te, nil, nil)
		pa := &PendingAction{Tool: p.Tool, Args: p.Args, Sig: sig, Evidence: evidence}
		return r.finish(s, StatusAwaitingApproval, "write_action_needs_human", nil, pa, ""), true
	}
	if prev, ok := s.executed[sig]; ok {
		o := s.add(Observation{Tool: p.Tool, Status: "repeat", Class: "duplicate_action",
			Text: "相同查询已在 " + prev + " 返回，未再次执行"})
		te.Verdict = "repeat"
		r.record(s, te, o, nil)
		return Result{}, false
	}
	if q, ok := r.Budget.ToolQuota[p.Tool]; ok && s.perTool[p.Tool] >= q {
		o := s.add(Observation{Tool: p.Tool, Status: "denied", Class: "tool_quota",
			Text: fmt.Sprintf("%s 本任务已用满 %d 次", p.Tool, q)})
		te.Verdict = "denied"
		r.record(s, te, o, nil)
		return Result{}, false
	}
	// Execute, retrying transient failures inside the same budget. Every
	// attempt, including retries, re-checks the per-tool quota, the total
	// tool-call budget and the worst-case wall time (a call may wait for its
	// full timeout).
	var out ToolResult
	attempts := 0
	for attempt := 0; ; attempt++ {
		if reason := r.limitBeforeTool(s, p.Tool, spec); reason != "" {
			if attempt == 0 {
				te.Verdict = "budget"
				r.record(s, te, nil, nil)
				return r.finish(s, StatusStoppedBudget, reason, nil, nil, ""), true
			}
			// A retry would exceed a limit: keep the failed result, say why.
			out.Text += "；未重试：" + reason
			break
		}
		s.toolCalls++
		s.perTool[p.Tool]++
		attempts++
		out = spec.Run(p.Args)
		if out.Class == "timeout" {
			r.Clock.Advance(spec.Timeout)
		} else {
			r.Clock.Advance(spec.Latency)
		}
		if out.Status != "error" || out.Class != "timeout" || attempt >= r.Budget.TransientRetries {
			break
		}
	}
	o := s.add(Observation{Tool: p.Tool, Status: out.Status, Class: out.Class, Text: out.Text, Facts: out.Facts})
	if attempts > 1 {
		s.obs[len(s.obs)-1].Attempts = attempts
		o.Attempts = attempts
	}
	if out.Status == "ok" || out.Status == "empty" {
		s.executed[sig] = o.ID
	}
	te.Verdict = "executed"
	r.record(s, te, o, out.Facts)
	return Result{}, false
}

// accept is the system's acceptance check; the model's "done" is only a request.
func (r *Runtime) accept(s *run, claims []Claim) []string {
	var reasons []string
	okIDs := map[string]bool{}
	for _, o := range s.obs {
		if o.Status == "ok" {
			okIDs[o.ID] = true
		}
	}
	findings := 0
	for i, c := range claims {
		if c.Kind == "finding" || c.Kind == "ruled_out" {
			findings++
		}
		if c.Kind != "finding" && c.Kind != "ruled_out" && c.Kind != "hypothesis" {
			reasons = append(reasons, fmt.Sprintf("claim %d kind 无效", i+1))
		}
		if len(c.Evidence) == 0 {
			reasons = append(reasons, fmt.Sprintf("claim %d 没有证据", i+1))
		}
		for _, id := range c.Evidence {
			if !okIDs[id] {
				reasons = append(reasons, fmt.Sprintf("claim %d 引用了本次运行中不存在或未成功的观察 %s", i+1, id))
			}
		}
	}
	if findings == 0 {
		reasons = append(reasons, "没有已确认的发现")
	}
	for _, f := range s.task.RequiredFacts {
		if !s.facts[f] {
			reasons = append(reasons, "缺少必查事实 "+f)
		}
	}
	return reasons
}

func (r *Runtime) limitBeforeModel(s *run) string {
	switch {
	case s.steps >= r.Budget.MaxSteps:
		return "max_steps"
	case s.tokens+s.lastTokens > r.Budget.MaxTokens:
		return "token_budget" // projected from the previous call's usage
	case r.Clock.Now().Sub(s.start)+r.ModelLatency > r.Budget.MaxWall:
		return "wall_time"
	}
	return ""
}

// limitBeforeTool is checked before every tool attempt, retries included.
func (r *Runtime) limitBeforeTool(s *run, tool string, spec *ToolSpec) string {
	if q, ok := r.Budget.ToolQuota[tool]; ok && s.perTool[tool] >= q {
		return "tool_quota"
	}
	if s.toolCalls >= r.Budget.MaxToolCalls {
		return "tool_calls"
	}
	worst := spec.Latency
	if spec.Timeout > worst {
		worst = spec.Timeout
	}
	if r.Clock.Now().Sub(s.start)+worst > r.Budget.MaxWall {
		return "wall_time"
	}
	return ""
}

func (r *Runtime) remaining(s *run) Budget {
	b := r.Budget
	b.MaxSteps -= s.steps
	b.MaxToolCalls -= s.toolCalls
	b.MaxTokens -= s.tokens
	b.MaxWall -= r.Clock.Now().Sub(s.start)
	return b
}

func (s *run) add(o Observation) *Observation {
	o.ID = fmt.Sprintf("O%d", len(s.obs)+1)
	o.Step = s.steps
	s.obs = append(s.obs, o)
	return &o
}

func (s *run) okIDs() []string {
	var ids []string
	for _, o := range s.obs {
		if o.Status == "ok" {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

// record writes the trace row and updates progress: a step makes progress
// only when it adds a fact the task did not have before.
func (r *Runtime) record(s *run, te TraceEntry, o *Observation, facts []string) {
	var fresh []string
	for _, f := range facts {
		if !s.facts[f] {
			s.facts[f] = true
			fresh = append(fresh, f)
		}
	}
	te.Step = s.steps
	if o != nil {
		te.Observation = o.ID + ":" + o.Status
	}
	te.NewFacts = fresh
	te.Progress = len(fresh) > 0
	if te.Progress {
		s.noProgress = 0
	} else if te.Verdict != "accepted" && te.Verdict != "suspend" && te.Verdict != "approval_required" {
		s.noProgress++
	}
	te.ToolCalls, te.Tokens = s.toolCalls, s.tokens
	te.WallMS = r.Clock.Now().Sub(s.start).Milliseconds()
	s.trace = append(s.trace, te)
}

func (r *Runtime) finish(s *run, status, reason string, claims []Claim, pa *PendingAction, q string) Result {
	facts := make([]string, 0, len(s.facts))
	for f := range s.facts {
		facts = append(facts, f)
	}
	sort.Strings(facts)
	return Result{Status: status, Reason: reason, Steps: s.steps, ToolCalls: s.toolCalls, Tokens: s.tokens,
		WallMS: r.Clock.Now().Sub(s.start).Milliseconds(), Facts: facts, Claims: claims, Pending: pa,
		Question: q, Observations: s.obs, Trace: s.trace}
}
