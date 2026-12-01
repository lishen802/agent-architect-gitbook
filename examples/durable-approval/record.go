package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Status uses the same names as chapter 11.
type Status string

const (
	Queued           Status = "queued"
	Running          Status = "running"
	WaitingTool      Status = "waiting_tool"
	AwaitingApproval Status = "awaiting_approval"
	Completed        Status = "completed"
	HandedOff        Status = "handed_off"
	Cancelled        Status = "cancelled"
)

func (s Status) Terminal() bool { return s == Completed || s == HandedOff || s == Cancelled }
func (s Status) Held() bool     { return s == Running || s == WaitingTool }

// Events. Owner events need the current lease token; external events come
// from people; timer events come from the sweeper that reads stored deadlines.
const (
	EvClaim           = "claim"
	EvReclaim         = "reclaim"
	EvRequestApproval = "request_approval"
	EvApprove         = "approve"
	EvReject          = "reject"
	EvRemind          = "remind"
	EvExpire          = "expire"
	EvSupplement      = "supplement"
	EvCancel          = "cancel"
	EvOpStarted       = "op_started"
	EvOpFinished      = "op_finished"
	EvOpUnknown       = "op_unknown"
	EvAccept          = "accept"
	EvHandoff         = "handoff"
)

var transitions = map[string]map[Status]Status{
	EvClaim:           {Queued: Running},
	EvReclaim:         {Running: Running, WaitingTool: WaitingTool},
	EvRequestApproval: {Running: AwaitingApproval},
	EvApprove:         {AwaitingApproval: Queued},
	EvReject:          {AwaitingApproval: HandedOff},
	EvRemind:          {AwaitingApproval: AwaitingApproval},
	EvExpire:          {AwaitingApproval: HandedOff},
	EvSupplement:      {AwaitingApproval: Queued, Queued: Queued, Running: Running, WaitingTool: WaitingTool},
	EvCancel:          {Queued: Cancelled, AwaitingApproval: Cancelled},
	EvOpStarted:       {Running: WaitingTool},
	EvOpFinished:      {WaitingTool: Running},
	EvOpUnknown:       {WaitingTool: WaitingTool},
	EvAccept:          {Running: Completed},
	EvHandoff:         {Running: HandedOff, WaitingTool: HandedOff},
}

// Next returns the target status, or ErrIllegalTransition.
func Next(from Status, ev string) (Status, error) {
	if to, ok := transitions[ev][from]; ok {
		return to, nil
	}
	return "", fmt.Errorf("%w: %s from %s", ErrIllegalTransition, ev, from)
}

// Action is what a person approves: a tool and its exact arguments.
type Action struct {
	Tool string            `json:"tool"`
	Args map[string]string `json:"args"`
}

// Signature is deterministic: keys sorted, as in chapters 10 and 11. Keys
// and values are escaped so that different arguments never share a
// signature: '%', ',', '=', '(' and ')' become %25, %2C, %3D, %28, %29.
// Arguments without these characters keep the chapter 10 format.
func (a Action) Signature() string {
	keys := make([]string, 0, len(a.Args))
	for k := range a.Args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, sigEscape(k)+"="+sigEscape(a.Args[k]))
	}
	return sigEscape(a.Tool) + "(" + strings.Join(parts, ",") + ")"
}

var sigEscaper = strings.NewReplacer("%", "%25", ",", "%2C", "=", "%3D", "(", "%28", ")", "%29")

func sigEscape(s string) string { return sigEscaper.Replace(s) }

func (a Action) Clone() Action {
	c := Action{Tool: a.Tool, Args: map[string]string{}}
	for k, v := range a.Args {
		c.Args[k] = v
	}
	return c
}

// Precondition is a fact about the outside world that must still hold when
// the approved action is about to be sent.
type Precondition struct {
	Key  string `json:"key"`
	Want string `json:"want"`
}

// Approval states.
const (
	ApPending    = "pending"
	ApApproved   = "approved"
	ApRejected   = "rejected"
	ApExpired    = "expired"
	ApSuperseded = "superseded" // new evidence or a newer request before use
	ApVoid       = "void"       // conditions failed, handed off, or task accepted
	ApConsumed   = "consumed"   // an operation was recorded under it
	ApCancelled  = "cancelled"
)

// Approval binds a decision to one action, the evidence shown, the
// conditions to re-check, who may decide, and until when.
type Approval struct {
	ID              string         `json:"id"`
	Action          Action         `json:"action"`
	Signature       string         `json:"signature"`
	Evidence        []string       `json:"evidence"`
	EvidenceVersion int            `json:"evidence_version"`
	Preconditions   []Precondition `json:"preconditions"`
	Requester       string         `json:"requester"`
	RequestedAt     time.Time      `json:"requested_at"`
	RemindAt        time.Time      `json:"remind_at"`
	DecideBy        time.Time      `json:"decide_by"`
	State           string         `json:"state"`
	Reminded        bool           `json:"reminded,omitempty"`
	DecidedBy       string         `json:"decided_by,omitempty"`
	DecisionID      string         `json:"decision_id,omitempty"`
	DecidedAt       time.Time      `json:"decided_at,omitempty"`
	ExecuteBy       time.Time      `json:"execute_by,omitempty"`
	Reason          string         `json:"reason,omitempty"`
	OpID            string         `json:"op_id,omitempty"`
}

// Card is what the approver saw. A decision must quote it back.
type Card struct {
	ApprovalID      string
	Signature       string
	EvidenceVersion int
}

// Result states of an operation with a side effect.
const (
	OpInDoubt    = ""            // recorded, no result yet: may or may not have happened
	OpApplied    = "applied"     // confirmed by response, lookup or idempotent resend
	OpNotApplied = "not_applied" // confirmed by the service
	OpUnknown    = "unknown"     // checked, still not visible
)

// Op is recorded before the request leaves the process (chapter 7, 7.6).
type Op struct {
	ID         string    `json:"id"`
	ApprovalID string    `json:"approval_id"`
	Action     Action    `json:"action"`
	Signature  string    `json:"signature"`
	Token      int64     `json:"token"`
	RecordedAt time.Time `json:"recorded_at"`
	State      string    `json:"state"`
	Result     string    `json:"result,omitempty"`
	ResolvedBy string    `json:"resolved_by,omitempty"` // response, lookup, resend
	Checks     int       `json:"checks,omitempty"`
	NextCheck  time.Time `json:"next_check,omitempty"`
}

type Observation struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Lease struct {
	Owner   string    `json:"owner,omitempty"`
	Token   int64     `json:"token"`
	Expires time.Time `json:"expires"`
}

// Task is the durable record. Only what is in here survives a crash.
type Task struct {
	ID        string        `json:"id"`
	Goal      string        `json:"goal"`
	Status    Status        `json:"status"`
	Version   int           `json:"version"`
	Evidence  []Observation `json:"evidence"`
	Approvals []*Approval   `json:"approvals"`
	Ops       []*Op         `json:"ops"`
	Lease     Lease         `json:"lease"`
	Outcome   string        `json:"outcome,omitempty"`
	NextApr   int           `json:"next_apr"`
	NextOp    int           `json:"next_op"`
}

// Clone is a deep copy via JSON, the same path the record takes to disk.
func (t *Task) Clone() *Task {
	b, err := json.Marshal(t)
	if err != nil {
		panic(err)
	}
	var c Task
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return &c
}

// Current returns the latest approval request, or nil.
func (t *Task) Current() *Approval {
	if len(t.Approvals) == 0 {
		return nil
	}
	return t.Approvals[len(t.Approvals)-1]
}

func (t *Task) Approval(id string) *Approval {
	for _, a := range t.Approvals {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// OpenOp is the recorded operation that has no confirmed result yet.
func (t *Task) OpenOp() *Op {
	for _, o := range t.Ops {
		if o.State == OpInDoubt || o.State == OpUnknown {
			return o
		}
	}
	return nil
}

func (t *Task) EvidenceIDs() []string {
	ids := make([]string, 0, len(t.Evidence))
	for _, o := range t.Evidence {
		ids = append(ids, o.ID)
	}
	return ids
}
