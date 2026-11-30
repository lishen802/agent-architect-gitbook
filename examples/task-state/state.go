package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

// Status is the task's application-owned state. Only runtime events change it;
// model output never sets it directly.
type Status string

const (
	Queued           Status = "queued"
	Running          Status = "running"
	WaitingTool      Status = "waiting_tool"
	AwaitingApproval Status = "awaiting_approval"
	NeedsInput       Status = "needs_input"
	Completed        Status = "completed"
	HandedOff        Status = "handed_off"
	Failed           Status = "failed"
	Cancelled        Status = "cancelled"
)

// AllStatuses lists every status in a stable order (used by tests and docs).
var AllStatuses = []Status{Queued, Running, WaitingTool, AwaitingApproval, NeedsInput,
	Completed, HandedOff, Failed, Cancelled}

// Terminal states are absorbing: no event leaves them.
func (s Status) Terminal() bool {
	return s == Completed || s == HandedOff || s == Failed || s == Cancelled
}

// Held reports whether a worker must hold the lease while the task is in s.
// Waiting for a human releases the lease, so no executor is tied up.
func (s Status) Held() bool { return s == Running || s == WaitingTool }

// Event names. Owner events need the current lease token (fencing token);
// external events come from people or other systems and carry no token.
const (
	EvClaim           = "claim"
	EvReclaim         = "reclaim"
	EvToolStarted     = "tool_started"
	EvToolFinished    = "tool_finished"
	EvRequestApproval = "request_approval"
	EvAskHuman        = "ask_human"
	EvAccept          = "accept"
	EvHandoff         = "handoff"
	EvFail            = "fail"
	EvCancelAck       = "cancel_ack"

	EvApprovalGranted = "approval_granted"
	EvHumanAnswered   = "human_answered"
	EvCancelRequest   = "cancel_request"
	EvSupplement      = "supplement"
)

type rule struct {
	from  []Status
	to    Status // "" means the status stays the same
	owner bool   // true: only the lease holder, with its fencing token
}

// transitions is the single source of truth for allowed state changes.
var transitions = map[string]rule{
	EvClaim:           {from: []Status{Queued}, to: Running},
	EvReclaim:         {from: []Status{Running, WaitingTool}}, // lease expired; status unchanged
	EvToolStarted:     {from: []Status{Running}, to: WaitingTool, owner: true},
	EvToolFinished:    {from: []Status{WaitingTool}, to: Running, owner: true},
	EvRequestApproval: {from: []Status{Running}, to: AwaitingApproval, owner: true},
	EvAskHuman:        {from: []Status{Running}, to: NeedsInput, owner: true},
	EvAccept:          {from: []Status{Running}, to: Completed, owner: true},
	EvHandoff:         {from: []Status{Running, WaitingTool}, to: HandedOff, owner: true},
	// Failing or acknowledging a cancel needs every call written back first,
	// so both leave from running only; handing off may leave a call unresolved.
	EvFail:      {from: []Status{Running}, to: Failed, owner: true},
	EvCancelAck: {from: []Status{Running}, to: Cancelled, owner: true},

	EvApprovalGranted: {from: []Status{AwaitingApproval}, to: Queued},
	EvHumanAnswered:   {from: []Status{NeedsInput}, to: Queued},
	// Cancelling a task nobody is working on ends it at once; a task in a
	// worker's hands only gets the flag, and the worker acknowledges it at
	// its next safe point.
	EvCancelRequest: {from: []Status{Queued, AwaitingApproval, NeedsInput, Running, WaitingTool}},
	EvSupplement:    {from: []Status{Queued, Running, WaitingTool, AwaitingApproval, NeedsInput}},
}

// AllEvents lists every event name in a stable order.
func AllEvents() []string {
	out := make([]string, 0, len(transitions))
	for e := range transitions {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// OwnerEvent reports whether event e requires the lease holder's token.
func OwnerEvent(e string) bool { return transitions[e].owner }

var (
	ErrUnknownEvent      = errors.New("unknown_event")
	ErrIllegalTransition = errors.New("illegal_transition")
)

// Next returns the status after event e, or an error if e is not allowed in from.
// cancel_request is special-cased: it ends idle tasks and only flags busy ones.
func Next(from Status, e string) (Status, error) {
	r, ok := transitions[e]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownEvent, e)
	}
	for _, s := range r.from {
		if s == from {
			if e == EvCancelRequest && !from.Held() {
				return Cancelled, nil
			}
			if r.to == "" {
				return from, nil
			}
			return r.to, nil
		}
	}
	return "", fmt.Errorf("%w: %s in %s", ErrIllegalTransition, e, from)
}

// Fact is a confirmed item of the task, always tied to evidence.
type Fact struct {
	Value    string   `json:"value"`
	Evidence []string `json:"evidence"`
	Source   string   `json:"source"` // tool | human
}

// Observation is a recorded tool result. Only status "ok" can serve as evidence.
type Observation struct {
	ID     string `json:"id"`
	OpID   string `json:"op_id"`
	Tool   string `json:"tool"`
	Status string `json:"status"` // ok | error | aborted
	Text   string `json:"text"`
	Fact   string `json:"fact,omitempty"`
	Token  int64  `json:"token"` // fencing token of the writer
}

// PendingAction is a tool call that has been recorded before it is sent.
type PendingAction struct {
	OpID     string            `json:"op_id"`
	Tool     string            `json:"tool"`
	Args     map[string]string `json:"args"`
	ReadOnly bool              `json:"read_only"`
	Token    int64             `json:"token"` // fencing token of the worker that recorded it
}

// PendingApproval holds the action a human must decide on (details in ch. 12).
type PendingApproval struct {
	Tool      string            `json:"tool"`
	Args      map[string]string `json:"args"`
	Signature string            `json:"signature"`
	Evidence  []string          `json:"evidence"`
}

// Lease is store-managed metadata. Extending it does not bump Version.
type Lease struct {
	Owner   string    `json:"owner,omitempty"`
	Token   int64     `json:"token"`
	Expires time.Time `json:"expires"`
}

// Task is the source of truth for one investigation.
type Task struct {
	TenantID        string           `json:"tenant_id"`
	ID              string           `json:"id"`
	Key             string           `json:"key"`
	Goal            string           `json:"goal"`
	Status          Status           `json:"status"`
	Facts           map[string]Fact  `json:"facts"`
	Evidence        []Observation    `json:"evidence"`
	Pending         []PendingAction  `json:"pending"`
	PendingApproval *PendingApproval `json:"pending_approval"`
	ApprovedAction  *PendingAction   `json:"approved_action"`
	CancelRequested bool             `json:"cancel_requested"`
	CancelReason    string           `json:"cancel_reason,omitempty"`
	ToolCallsUsed   int              `json:"tool_calls_used"` // reserved before launch
	ToolCallLimit   int              `json:"tool_call_limit"`
	Outcome         string           `json:"outcome,omitempty"`
	Version         int64            `json:"version"`
	Lease           Lease            `json:"lease"`
	nextObs, nextOp int
}

// Clone returns a deep copy so callers never share the stored record.
func (t *Task) Clone() *Task {
	c := *t
	c.Facts = make(map[string]Fact, len(t.Facts))
	for k, v := range t.Facts {
		v.Evidence = append([]string(nil), v.Evidence...)
		c.Facts[k] = v
	}
	c.Evidence = append([]Observation(nil), t.Evidence...)
	c.Pending = make([]PendingAction, len(t.Pending))
	for i, p := range t.Pending {
		p.Args = copyArgs(p.Args)
		c.Pending[i] = p
	}
	if t.PendingApproval != nil {
		pa := *t.PendingApproval
		pa.Args = copyArgs(pa.Args)
		pa.Evidence = append([]string(nil), pa.Evidence...)
		c.PendingApproval = &pa
	}
	if t.ApprovedAction != nil {
		a := *t.ApprovedAction
		a.Args = copyArgs(a.Args)
		c.ApprovedAction = &a
	}
	return &c
}

func copyArgs(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	c := make(map[string]string, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// NewOpID allocates a task-scoped operation ID. It is persisted with the
// pending action before the call leaves the process (chapter 7, 7.6).
func (t *Task) NewOpID() string {
	t.nextOp++
	return fmt.Sprintf("%s/op-%d", t.ID, t.nextOp)
}

// NewObsID allocates the next observation ID in commit order.
func (t *Task) NewObsID() string {
	t.nextObs++
	return fmt.Sprintf("O%d", t.nextObs)
}

// Claim is one statement of a finish request, as in chapter 10: a finding,
// a ruled-out direction or a hypothesis, each with its evidence IDs.
type Claim struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Evidence []string `json:"evidence"`
}

// Proposal is what the model may return. It has no field for status, version
// or lease: unknown fields are rejected, so a model cannot "set" the state.
type Proposal struct {
	Kind     string            `json:"kind"` // tool | finish | ask_human
	Tool     string            `json:"tool,omitempty"`
	Args     map[string]string `json:"args,omitempty"`
	Claims   []Claim           `json:"claims,omitempty"`
	Question string            `json:"question,omitempty"`
	Note     string            `json:"note,omitempty"`
}

var ErrBadProposal = errors.New("bad_proposal")

// ParseProposal decodes model output strictly; unknown fields are rejected at
// every level, including inside claims.
func ParseProposal(b []byte) (Proposal, error) {
	var p Proposal
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return Proposal{}, fmt.Errorf("%w: %v", ErrBadProposal, err)
	}
	switch p.Kind {
	case "tool", "finish", "ask_human":
		return p, nil
	}
	return Proposal{}, fmt.Errorf("%w: kind %q", ErrBadProposal, p.Kind)
}
