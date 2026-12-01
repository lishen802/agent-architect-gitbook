package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrNotFound          = errors.New("not_found")
	ErrStaleToken        = errors.New("stale_token")
	ErrNotClaimable      = errors.New("not_claimable")
	ErrIllegalTransition = errors.New("illegal_transition")
	ErrNoEvidence        = errors.New("no_evidence")
	ErrNotApprover       = errors.New("not_an_approver")
	ErrSelfApproval      = errors.New("self_approval")
	ErrStaleCard         = errors.New("stale_card")
	ErrSuperseded        = errors.New("superseded")
	ErrAlreadyDecided    = errors.New("already_decided")
	ErrDecisionReuse     = errors.New("decision_id_reused")
	ErrExpired           = errors.New("approval_expired")
	ErrNotApproved       = errors.New("not_approved")
	ErrApprovalUsed      = errors.New("approval_used")
	ErrWindowPassed      = errors.New("execute_window_passed")
	ErrSignatureMismatch = errors.New("signature_mismatch")
	ErrOpOpen            = errors.New("op_in_doubt")
	ErrNoPreconditions   = errors.New("no_preconditions")
	ErrNotCurrent        = errors.New("not_current_request")
	ErrStaleEvidence     = errors.New("evidence_changed")
	ErrLeaseExpired      = errors.New("lease_expired")
	ErrNotApplied        = errors.New("last_op_not_applied")
	ErrNoOpenOp          = errors.New("no_open_op")
)

// Clock is injected so that scenarios are reproducible.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock(t time.Time) *Clock { return &Clock{now: t} }
func (c *Clock) Now() time.Time   { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// Policy holds the teaching numbers. They are not recommendations.
type Policy struct {
	Approvers     []string      // who may approve rollbacks
	RemindAfter   time.Duration // remind every approver once
	DecideWithin  time.Duration // the request expires after this
	ExecuteWithin time.Duration // an approval is usable for this long
	LeaseTTL      time.Duration
	CheckEvery    time.Duration // reconcile interval for unknown results
	MaxChecks     int
}

func DefaultPolicy() Policy {
	return Policy{
		Approvers:     []string{"lead-wang", "lead-zhao", "oncall-li"},
		RemindAfter:   10 * time.Minute,
		DecideWithin:  30 * time.Minute,
		ExecuteWithin: 15 * time.Minute,
		LeaseTTL:      2 * time.Minute,
		CheckEvery:    time.Minute,
		MaxChecks:     3,
	}
}

// Entry is one line of the execution journal, written in the same commit
// as the record change it describes.
type Entry struct {
	Seq     int    `json:"seq"`
	At      string `json:"at"`
	Task    string `json:"task"`
	Version int    `json:"version"`
	Actor   string `json:"actor"`
	Event   string `json:"event"`
	Detail  string `json:"detail"`
}

type decision struct {
	Task       string `json:"task"`
	ApprovalID string `json:"approval_id"`
	By         string `json:"by"`
	Approve    bool   `json:"approve"`
}

// Disk stands for durable storage. Each commit replaces its contents.
type Disk struct {
	mu sync.Mutex
	b  []byte
}

func (d *Disk) Save(b []byte) { d.mu.Lock(); d.b = append([]byte(nil), b...); d.mu.Unlock() }
func (d *Disk) Bytes() []byte { d.mu.Lock(); defer d.mu.Unlock(); return append([]byte(nil), d.b...) }

type persisted struct {
	NextID    int                 `json:"next_id"`
	Tasks     map[string]*Task    `json:"tasks"`
	Initiator map[string]string   `json:"initiator"`
	Journal   []Entry             `json:"journal"`
	Decisions map[string]decision `json:"decisions"`
}

// Store is the task store. Every command checks its rules, changes the
// record, appends a journal entry and saves to disk under one lock; the
// lock stands for a database transaction.
type Store struct {
	mu     sync.Mutex
	clock  *Clock
	policy Policy
	disk   *Disk
	st     persisted
}

func NewStore(c *Clock, p Policy, d *Disk) *Store {
	return &Store{clock: c, policy: p, disk: d, st: persisted{Tasks: map[string]*Task{},
		Initiator: map[string]string{}, Decisions: map[string]decision{}}}
}

// Open rebuilds a store from disk only; nothing from the dead process is used.
func Open(c *Clock, p Policy, d *Disk) (*Store, error) {
	s := NewStore(c, p, d)
	if err := json.Unmarshal(d.Bytes(), &s.st); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Policy() Policy { return s.policy }

func (s *Store) Get(id string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.st.Tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return t.Clone(), nil
}

func (s *Store) Journal() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.st.Journal...)
}

func (s *Store) TaskIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.st.Tasks))
	for id := range s.st.Tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// commit applies the transition table, bumps the version, writes the
// journal entry and saves. Callers hold s.mu and pass a modified clone.
func (s *Store) commit(cur, next *Task, ev, actor, detail string) (*Task, error) {
	to, err := Next(cur.Status, ev)
	if err != nil {
		return nil, err
	}
	next.Status = to
	next.Version = cur.Version + 1
	if to.Terminal() || to == AwaitingApproval || to == Queued {
		next.Lease.Owner = "" // nobody holds a task that waits for people
	}
	s.st.Tasks[next.ID] = next
	s.st.Journal = append(s.st.Journal, Entry{Seq: len(s.st.Journal) + 1,
		At: s.clock.Now().Format("15:04:05"), Task: next.ID, Version: next.Version,
		Actor: actor, Event: ev, Detail: detail})
	s.save()
	return next.Clone(), nil
}

func (s *Store) save() {
	b, err := json.Marshal(s.st)
	if err != nil {
		panic(err)
	}
	s.disk.Save(b)
}

func (s *Store) load(id string) (*Task, *Task, error) {
	t, ok := s.st.Tasks[id]
	if !ok {
		return nil, nil, ErrNotFound
	}
	return t, t.Clone(), nil
}

// owned checks the lease token of an owner command (chapter 11, fencing).
func (s *Store) owned(id string, token int64) (*Task, *Task, error) {
	cur, next, err := s.load(id)
	if err != nil {
		return nil, nil, err
	}
	if !cur.Status.Held() || cur.Lease.Owner == "" || cur.Lease.Token != token {
		return nil, nil, ErrStaleToken
	}
	return cur, next, nil
}

// ---- commands -----------------------------------------------------------

// Submit creates a queued task opened by a person (the initiator).
func (s *Store) Submit(goal, initiator string, evidence []Observation) *Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.NextID++
	t := &Task{ID: fmt.Sprintf("task-%d", s.st.NextID), Goal: goal, Status: Queued, Version: 1,
		Evidence: append([]Observation(nil), evidence...)}
	s.st.Tasks[t.ID] = t
	s.st.Initiator[t.ID] = initiator
	s.st.Journal = append(s.st.Journal, Entry{Seq: len(s.st.Journal) + 1,
		At: s.clock.Now().Format("15:04:05"), Task: t.ID, Version: 1, Actor: initiator,
		Event: "submit", Detail: goal})
	s.save()
	return t.Clone()
}

// Claim takes a queued task, or a held task whose lease has expired.
// Tasks that wait for people cannot be claimed: no executor waits with them.
func (s *Store) Claim(id, worker string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.load(id)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	ev := EvClaim
	if cur.Status.Held() {
		if cur.Lease.Owner != "" && now.Before(cur.Lease.Expires) {
			return nil, ErrNotClaimable
		}
		ev = EvReclaim
	} else if cur.Status != Queued {
		return nil, ErrNotClaimable
	}
	next.Lease = Lease{Owner: worker, Token: cur.Lease.Token + 1, Expires: now.Add(s.policy.LeaseTTL)}
	return s.commit(cur, next, ev, worker, fmt.Sprintf("token %d", next.Lease.Token))
}

// Heartbeat extends the lease without a version bump.
func (s *Store) Heartbeat(id string, token int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, _, err := s.owned(id, token)
	if err != nil {
		return err
	}
	if !s.clock.Now().Before(cur.Lease.Expires) {
		return ErrLeaseExpired // as in chapter 11: an expired lease cannot be extended
	}
	cur.Lease.Expires = s.clock.Now().Add(s.policy.LeaseTTL)
	s.save()
	return nil
}

// RequestApproval parks the task and releases the lease. The request
// carries the exact action, the evidence shown, the conditions to re-check
// and the deadlines, all computed by the store. basedOn is the number of
// observations the proposal was made on; if evidence arrived while the
// model was thinking, the request is refused, so an approver never sees
// evidence the proposal did not.
func (s *Store) RequestApproval(id string, token int64, requester string, a Action, pre []Precondition, basedOn int) (*Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return nil, err
	}
	if len(cur.Evidence) == 0 {
		return nil, ErrNoEvidence
	}
	if cur.OpenOp() != nil {
		return nil, ErrOpOpen
	}
	if len(pre) == 0 {
		return nil, ErrNoPreconditions
	}
	if basedOn != len(cur.Evidence) {
		return nil, ErrStaleEvidence // the proposal saw fewer observations than the card would show
	}
	now := s.clock.Now()
	detail := ""
	for _, old := range next.Approvals {
		if old.State == ApApproved { // a new proposal replaces an approved, unused one
			old.State = ApSuperseded
			detail += "; " + old.ID + " superseded"
		}
	}
	next.NextApr++
	ap := &Approval{ID: fmt.Sprintf("%s/apr-%d", id, next.NextApr), Action: a.Clone(),
		Signature: a.Signature(), Evidence: cur.EvidenceIDs(), EvidenceVersion: len(cur.Evidence),
		Preconditions: append([]Precondition(nil), pre...), Requester: requester,
		RequestedAt: now, RemindAt: now.Add(s.policy.RemindAfter), DecideBy: now.Add(s.policy.DecideWithin),
		State: ApPending}
	next.Approvals = append(next.Approvals, ap)
	t, err := s.commit(cur, next, EvRequestApproval, requester, ap.ID+" "+ap.Signature+detail)
	if err != nil {
		return nil, err
	}
	return t.Current(), nil
}

// DecideResult tells a UI whether the click changed anything.
type DecideResult struct {
	Task      *Task
	Duplicate bool
}

// Decide records an approval or rejection. The decision quotes the card the
// approver saw; a repeated decision ID returns the first outcome unchanged.
func (s *Store) Decide(id string, card Card, approver, decisionID string, approve bool, reason string) (DecideResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.st.Decisions[decisionID]; ok {
		if d.Task != id || d.ApprovalID != card.ApprovalID || d.By != approver || d.Approve != approve {
			return DecideResult{}, ErrDecisionReuse
		}
		t, err := s.loadClone(id)
		return DecideResult{Task: t, Duplicate: true}, err
	}
	cur, next, err := s.load(id)
	if err != nil {
		return DecideResult{}, err
	}
	ap := next.Approval(card.ApprovalID)
	if ap == nil {
		return DecideResult{}, ErrNotFound
	}
	switch ap.State {
	case ApPending:
	case ApSuperseded:
		return DecideResult{}, ErrSuperseded
	case ApExpired:
		return DecideResult{}, ErrExpired
	default:
		return DecideResult{}, ErrAlreadyDecided
	}
	if !contains(s.policy.Approvers, approver) {
		return DecideResult{}, ErrNotApprover
	}
	if approver == ap.Requester || approver == s.st.Initiator[id] {
		return DecideResult{}, ErrSelfApproval
	}
	now := s.clock.Now()
	if !now.Before(ap.DecideBy) {
		return DecideResult{}, ErrExpired
	}
	if card.Signature != ap.Signature || card.EvidenceVersion != ap.EvidenceVersion {
		return DecideResult{}, ErrStaleCard
	}
	ap.DecidedBy, ap.DecisionID, ap.DecidedAt = approver, decisionID, now
	ev, detail := EvReject, ap.ID+" rejected: "+reason
	if approve {
		ap.State, ap.ExecuteBy = ApApproved, now.Add(s.policy.ExecuteWithin)
		ev, detail = EvApprove, ap.ID+" approved "+ap.Signature
	} else {
		ap.State, ap.Reason = ApRejected, reason
		next.Outcome = "handed off: " + approver + " rejected " + ap.Signature + ": " + reason
	}
	// The decision ID is saved in the same commit as the decision itself.
	s.st.Decisions[decisionID] = decision{Task: id, ApprovalID: ap.ID, By: approver, Approve: approve}
	t, err := s.commit(cur, next, ev, approver, detail+" ("+decisionID+")")
	if err != nil {
		delete(s.st.Decisions, decisionID)
		return DecideResult{}, err
	}
	return DecideResult{Task: t}, nil
}

func (s *Store) loadClone(id string) (*Task, error) {
	t, ok := s.st.Tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return t.Clone(), nil
}

// Supplement adds a human observation. A pending request was decided on
// older evidence, and so was an approval not yet used: both are superseded.
// A waiting task goes back to the queue; a held task stays with its owner.
func (s *Store) Supplement(id, actor, text string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.load(id)
	if err != nil {
		return nil, err
	}
	o := Observation{ID: fmt.Sprintf("O%d", len(next.Evidence)+1), Text: "human " + actor + ": " + text}
	next.Evidence = append(next.Evidence, o)
	detail := o.ID + " added"
	// A request or an unused approval was decided on older evidence.
	if ap := next.Current(); ap != nil && (ap.State == ApPending || ap.State == ApApproved) {
		ap.State = ApSuperseded
		detail += "; " + ap.ID + " superseded"
	}
	return s.commit(cur, next, EvSupplement, actor, detail)
}

// Cancel ends a task that nobody holds; a pending request is withdrawn.
func (s *Store) Cancel(id, actor, reason string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.load(id)
	if err != nil {
		return nil, err
	}
	if ap := next.Current(); ap != nil && (ap.State == ApPending || ap.State == ApApproved) {
		ap.State = ApCancelled
	}
	next.Outcome = "cancelled: " + reason
	return s.commit(cur, next, EvCancel, actor, reason)
}

// Tick is the sweeper: it acts on deadlines stored in the records, so a
// restart loses no timer.
func (s *Store) Tick() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	var fired []string
	for _, id := range s.sortedIDs() {
		cur := s.st.Tasks[id]
		ap := cur.Current()
		if cur.Status != AwaitingApproval || ap == nil || ap.State != ApPending {
			continue
		}
		next := cur.Clone()
		nap := next.Current()
		if !now.Before(ap.DecideBy) {
			nap.State = ApExpired
			next.Outcome = "handed off: " + ap.ID + " expired without a decision"
			if _, err := s.commit(cur, next, EvExpire, "timer", ap.ID+" expired"); err == nil {
				fired = append(fired, id+" expire")
			}
		} else if !now.Before(ap.RemindAt) && !ap.Reminded {
			nap.Reminded = true
			if _, err := s.commit(cur, next, EvRemind, "timer", ap.ID+" reminder sent to all approvers"); err == nil {
				fired = append(fired, id+" remind")
			}
		}
	}
	return fired
}

func (s *Store) sortedIDs() []string {
	ids := make([]string, 0, len(s.st.Tasks))
	for id := range s.st.Tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// StartOp records the operation before it is sent. It consumes the
// approval: the action must match the signature, the approval must still
// be inside its window, and no other operation may be in doubt.
func (s *Store) StartOp(id string, token int64, approvalID string, a Action, precheck string) (*Op, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return nil, err
	}
	if cur.OpenOp() != nil {
		return nil, ErrOpOpen
	}
	ap := next.Approval(approvalID)
	if ap == nil {
		return nil, ErrNotFound
	}
	if ap != next.Current() {
		return nil, ErrNotCurrent // only the latest request can be executed
	}
	switch ap.State {
	case ApApproved:
	case ApConsumed:
		return nil, ErrApprovalUsed
	default:
		return nil, ErrNotApproved
	}
	if !s.clock.Now().Before(ap.ExecuteBy) {
		return nil, ErrWindowPassed
	}
	if len(cur.Evidence) != ap.EvidenceVersion {
		return nil, ErrStaleEvidence // whoever added evidence, the approval saw less
	}
	if a.Signature() != ap.Signature {
		return nil, ErrSignatureMismatch
	}
	next.NextOp++
	op := &Op{ID: fmt.Sprintf("%s/op-%d", id, next.NextOp), ApprovalID: ap.ID, Action: ap.Action.Clone(),
		Signature: ap.Signature, Token: token, RecordedAt: s.clock.Now(), State: OpInDoubt}
	ap.State, ap.OpID = ApConsumed, op.ID
	next.Ops = append(next.Ops, op)
	if _, err := s.commit(cur, next, EvOpStarted, cur.Lease.Owner, op.ID+" recorded before send; "+precheck); err != nil {
		return nil, err
	}
	c := *op
	c.Action = op.Action.Clone()
	return &c, nil
}

// FinishOp writes a confirmed result for the operation in doubt.
func (s *Store) FinishOp(id string, token int64, opID, state, result, how string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return err
	}
	op := next.OpenOp()
	if op == nil || op.ID != opID {
		return ErrNoOpenOp
	}
	if state != OpApplied && state != OpNotApplied {
		return fmt.Errorf("%w: result state %q", ErrIllegalTransition, state)
	}
	op.State, op.Result, op.ResolvedBy = state, result, how
	op.NextCheck = time.Time{}
	_, err = s.commit(cur, next, EvOpFinished, cur.Lease.Owner, opID+" "+state+" by "+how)
	return err
}

// NoteUnknown records one failed attempt to learn the result and schedules
// the next check. The task keeps waiting for the tool.
func (s *Store) NoteUnknown(id string, token int64, opID, why string) (*Op, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return nil, err
	}
	op := next.OpenOp()
	if op == nil || op.ID != opID {
		return nil, ErrNoOpenOp
	}
	op.State, op.Checks = OpUnknown, op.Checks+1
	op.NextCheck = s.clock.Now().Add(s.policy.CheckEvery)
	if _, err := s.commit(cur, next, EvOpUnknown, cur.Lease.Owner,
		fmt.Sprintf("%s check %d: %s", opID, op.Checks, why)); err != nil {
		return nil, err
	}
	c := *op
	return &c, nil
}

// Accept completes a task whose operations all have confirmed results and
// whose last operation took effect. An approval never used is voided.
func (s *Store) Accept(id string, token int64, outcome string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return err
	}
	if cur.OpenOp() != nil {
		return ErrOpOpen
	}
	if n := len(cur.Ops); n > 0 && cur.Ops[n-1].State != OpApplied {
		return ErrNotApplied
	}
	if ap := next.Current(); ap != nil && ap.State == ApApproved {
		ap.State = ApVoid
	}
	next.Outcome = outcome
	_, err = s.commit(cur, next, EvAccept, cur.Lease.Owner, outcome)
	return err
}

// Handoff gives the task to a person. An approval that was not used is
// voided so that nobody can execute it later.
func (s *Store) Handoff(id string, token int64, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, next, err := s.owned(id, token)
	if err != nil {
		return err
	}
	if ap := next.Current(); ap != nil && ap.State == ApApproved {
		ap.State = ApVoid
	}
	next.Outcome = "handed off: " + reason
	_, err = s.commit(cur, next, EvHandoff, cur.Lease.Owner, reason)
	return err
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
