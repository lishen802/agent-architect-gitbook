package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Clock is shared by the store and the scenarios. Lease expiry is always
// judged by the store's clock, never by the worker's own sense of time.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock(t time.Time) *Clock { return &Clock{now: t} }

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

var (
	ErrNotFound        = errors.New("not_found")
	ErrVersionConflict = errors.New("version_conflict")
	ErrFenced          = errors.New("fenced_stale_token")
	ErrLeaseExpired    = errors.New("lease_expired")
	ErrLeaseHeld       = errors.New("lease_held")
	ErrNotClaimable    = errors.New("not_claimable")
	ErrTenantBusy      = errors.New("tenant_concurrency_limit")
	ErrNeedsToken      = errors.New("owner_event_needs_token")
	ErrNotHeld         = errors.New("not_held")
	// Guards of the write entry (see guard below).
	ErrProtected          = errors.New("protected_field")
	ErrCancelSeen         = errors.New("cancel_requested")
	ErrNoCancelRequest    = errors.New("no_cancel_request")
	ErrSideEffectInFlight = errors.New("side_effect_in_flight")
	ErrReadsInFlight      = errors.New("reads_in_flight")
)

// Event is the execution record written in the same commit as the state change.
type Event struct {
	Seq     int    `json:"seq"`
	Tenant  string `json:"tenant"`
	TaskID  string `json:"task_id"`
	Version int64  `json:"version"` // task version after this event
	Type    string `json:"type"`
	From    Status `json:"from"`
	To      Status `json:"to"`
	Actor   string `json:"actor"`
	Token   int64  `json:"token"`
	Detail  string `json:"detail,omitempty"`
	At      string `json:"at"`
}

// Store is an in-memory stand-in for a database table plus an event table.
// Every method holds one mutex for its whole body, which plays the role of a
// single transaction: check version and token, apply, bump version, append event.
type Store struct {
	mu          sync.Mutex
	clock       *Clock
	LeaseTTL    time.Duration
	TenantLimit int // max tasks a tenant may have in Held() states at once
	tasks       map[string]map[string]*Task
	byKey       map[string]map[string]string
	tokens      map[string]int64 // per task, strictly increasing fencing tokens
	events      []Event
	nextID      int
	ToolLimit   int
	// afterRead, if set, runs in Retry between reading the task and writing
	// it. Tests use it to inject a competing write at a fixed point.
	afterRead func(attempt int)
}

func NewStore(c *Clock) *Store {
	return &Store{clock: c, LeaseTTL: 30 * time.Second, TenantLimit: 2, ToolLimit: 10,
		tasks: map[string]map[string]*Task{}, byKey: map[string]map[string]string{},
		tokens: map[string]int64{}}
}

func (s *Store) at() string { return s.clock.Now().Format("15:04:05") }

func (s *Store) appendEvent(t *Task, typ string, from Status, actor string, token int64, detail string) {
	s.events = append(s.events, Event{Seq: len(s.events) + 1, Tenant: t.TenantID, TaskID: t.ID,
		Version: t.Version, Type: typ, From: from, To: t.Status, Actor: actor, Token: token,
		Detail: detail, At: s.at()})
}

// Submit creates a task for (tenant, key) or returns the existing one. The key
// is the business identity of the request, e.g. an alert fingerprint; a
// redelivered alert therefore lands on the same task.
func (s *Store) Submit(tenant, key, goal string) (*Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.byKey[tenant][key]; ok {
		return s.tasks[tenant][id].Clone(), false
	}
	s.nextID++
	t := &Task{TenantID: tenant, ID: fmt.Sprintf("task-%d", s.nextID), Key: key, Goal: goal,
		Status: Queued, Facts: map[string]Fact{}, ToolCallLimit: s.ToolLimit, Version: 1}
	if s.tasks[tenant] == nil {
		s.tasks[tenant] = map[string]*Task{}
		s.byKey[tenant] = map[string]string{}
	}
	s.tasks[tenant][t.ID] = t
	s.byKey[tenant][key] = t.ID
	s.appendEvent(t, "submit", "", "gateway", 0, key)
	return t.Clone(), true
}

func (s *Store) get(tenant, id string) (*Task, error) {
	t, ok := s.tasks[tenant][id]
	if !ok {
		// Same answer whether the ID exists in another tenant or nowhere.
		return nil, ErrNotFound
	}
	return t, nil
}

// Get returns a copy of the task as seen by tenant.
func (s *Store) Get(tenant, id string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.get(tenant, id)
	if err != nil {
		return nil, err
	}
	return t.Clone(), nil
}

// heldCount counts the tenant's tasks in Held() states, whether or not the
// lease has expired. A task whose holder stalled still occupies its slot until
// it is reclaimed or ends, so a stalled holder plus a new claim can never
// exceed the limit; reclaiming replaces the holder and does not add a task.
func (s *Store) heldCount(tenant string) int {
	n := 0
	for _, t := range s.tasks[tenant] {
		if t.Status.Held() {
			n++
		}
	}
	return n
}

// Claim gives owner the lease. A queued task is claimed; a task whose
// holder's lease has expired is reclaimed with a larger fencing token.
func (s *Store) Claim(tenant, id, owner string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.get(tenant, id)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	ev := EvClaim
	switch {
	case t.Status == Queued:
		if s.heldCount(tenant) >= s.TenantLimit {
			return nil, ErrTenantBusy
		}
	case t.Status.Held():
		if now.Before(t.Lease.Expires) {
			return nil, fmt.Errorf("%w: by %s until %s", ErrLeaseHeld, t.Lease.Owner, t.Lease.Expires.Format("15:04:05"))
		}
		ev = EvReclaim
	default:
		return nil, fmt.Errorf("%w: %s", ErrNotClaimable, t.Status)
	}
	from := t.Status
	to, err := Next(from, ev)
	if err != nil {
		return nil, err
	}
	s.tokens[t.ID]++
	prev := t.Lease.Owner
	t.Lease = Lease{Owner: owner, Token: s.tokens[t.ID], Expires: now.Add(s.LeaseTTL)}
	t.Status = to
	t.Version++
	detail := ""
	if ev == EvReclaim {
		detail = "lease of " + prev + " expired"
	}
	s.appendEvent(t, ev, from, owner, t.Lease.Token, detail)
	return t.Clone(), nil
}

// Heartbeat extends the lease if token is still current. It returns the task
// so the worker also learns about cancel requests and supplements.
func (s *Store) Heartbeat(tenant, id string, token int64) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.get(tenant, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkToken(t, token); err != nil {
		return nil, err
	}
	t.Lease.Expires = s.clock.Now().Add(s.LeaseTTL)
	return t.Clone(), nil
}

func (s *Store) checkToken(t *Task, token int64) error {
	if !t.Status.Held() {
		return fmt.Errorf("%w: status %s", ErrNotHeld, t.Status)
	}
	if token != t.Lease.Token {
		return fmt.Errorf("%w: got %d, current %d", ErrFenced, token, t.Lease.Token)
	}
	if !s.clock.Now().Before(t.Lease.Expires) {
		return ErrLeaseExpired
	}
	return nil
}

// Mutation changes a copy of the task and names the event it represents.
type Mutation func(t *Task) (event, detail string, err error)

// Update is the only write path for business state. It checks the expected
// version (optimistic concurrency), the fencing token for owner events, and
// the transition table, then commits the change and its event together.
func (s *Store) Update(tenant, id string, expect, token int64, actor string, m Mutation) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.get(tenant, id)
	if err != nil {
		return nil, err
	}
	if cur.Version != expect {
		return nil, fmt.Errorf("%w: expected %d, current %d", ErrVersionConflict, expect, cur.Version)
	}
	// A writer that presents a token claims to be the lease holder: check that
	// before running its logic, so a stale owner learns nothing and changes nothing.
	if token != 0 {
		if err := s.checkToken(cur, token); err != nil {
			return nil, err
		}
	}
	next := cur.Clone()
	ev, detail, err := m(next)
	if err != nil {
		return nil, err
	}
	r, ok := transitions[ev]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownEvent, ev)
	}
	if r.owner && token == 0 {
		return nil, ErrNeedsToken
	}
	// The guard runs before the table so that, for example, a cancel_ack
	// during an in-flight rollback reports side_effect_in_flight.
	if err := guard(cur, next, ev); err != nil {
		return nil, err
	}
	to, err := Next(cur.Status, ev)
	if err != nil {
		return nil, err
	}
	next.Status = to
	if !to.Held() {
		next.Lease.Owner, next.Lease.Expires = "", time.Time{} // waiting for people or done: release
	}
	next.Version = cur.Version + 1
	s.tasks[tenant][id] = next
	s.appendEvent(next, ev, cur.Status, actor, token, detail)
	return next.Clone(), nil
}

// guard holds the rules that every write must satisfy whoever wrote the
// mutation. Identity and control fields are written only by the store itself;
// the cancel protocol and in-flight calls are checked here, not left to each
// worker's discipline.
func guard(cur, next *Task, ev string) error {
	owner := transitions[ev].owner
	switch {
	case next.TenantID != cur.TenantID || next.ID != cur.ID || next.Key != cur.Key || next.Goal != cur.Goal:
		return fmt.Errorf("%w: identity", ErrProtected)
	case next.Status != cur.Status || next.Version != cur.Version:
		return fmt.Errorf("%w: status/version", ErrProtected)
	case next.Lease != cur.Lease:
		return fmt.Errorf("%w: lease", ErrProtected)
	case next.ToolCallLimit != cur.ToolCallLimit:
		return fmt.Errorf("%w: tool_call_limit", ErrProtected)
	case next.ToolCallsUsed < cur.ToolCallsUsed || (next.ToolCallsUsed > cur.ToolCallsUsed && ev != EvToolStarted):
		return fmt.Errorf("%w: tool_calls_used only grows, when calls are recorded", ErrProtected)
	case cur.CancelRequested && !next.CancelRequested:
		return fmt.Errorf("%w: cancel_requested cannot be cleared", ErrProtected)
	case (next.CancelRequested != cur.CancelRequested || next.CancelReason != cur.CancelReason) && ev != EvCancelRequest:
		return fmt.Errorf("%w: only cancel_request sets the cancel flag", ErrProtected)
	case !owner && (!samePending(cur.Pending, next.Pending) || !sameEvidence(cur.Evidence, next.Evidence)):
		return fmt.Errorf("%w: only the lease holder records calls and observations", ErrProtected)
	}
	if err := guardActions(cur, next, ev); err != nil {
		return err
	}
	if err := guardCalls(cur, next, ev); err != nil {
		return err
	}
	if err := guardOutcome(cur, next, ev); err != nil {
		return err
	}
	if err := guardFacts(cur, next, owner, ev); err != nil {
		return err
	}
	// Cancel protocol: once the flag is set, nothing new may start or finish
	// successfully; acknowledging needs a request to acknowledge.
	if cur.CancelRequested {
		switch ev {
		case EvToolStarted, EvAccept, EvRequestApproval, EvAskHuman:
			return fmt.Errorf("%w: %s refused", ErrCancelSeen, ev)
		}
	}
	if ev == EvCancelAck && !cur.CancelRequested {
		return ErrNoCancelRequest
	}
	// Ending a task while calls are in flight would lose their results: a
	// side effect must be written back first (or the task handed off when the
	// result is unknown); read-only calls must be recorded, e.g. as aborted.
	switch ev {
	case EvAccept, EvFail, EvCancelAck:
		for _, p := range cur.Pending {
			if !p.ReadOnly {
				return fmt.Errorf("%w: %s", ErrSideEffectInFlight, p.OpID)
			}
		}
		if len(cur.Pending) > 0 {
			return fmt.Errorf("%w: %d call(s)", ErrReadsInFlight, len(cur.Pending))
		}
	}
	return nil
}

// guardActions limits who may change the approval fields. A pending approval
// is set only by request_approval and cleared only by approval_granted or
// cancel_request. An approved action is set only by approval_granted, as a
// copy of the pending approval, and consumed only when the lease holder
// records it as a call; every side-effecting call must be that action.
func guardActions(cur, next *Task, ev string) error {
	if !reflect.DeepEqual(cur.PendingApproval, next.PendingApproval) {
		switch {
		case ev == EvRequestApproval && cur.PendingApproval == nil && next.PendingApproval != nil:
			pa := next.PendingApproval
			if pa.Signature != signature(pa.Tool, pa.Args) {
				return fmt.Errorf("%w: approval signature does not match tool and arguments", ErrProtected)
			}
		case (ev == EvApprovalGranted || ev == EvCancelRequest) && next.PendingApproval == nil:
		default:
			return fmt.Errorf("%w: pending_approval is changed only by approval events", ErrProtected)
		}
	}
	if ev == EvApprovalGranted && next.PendingApproval != nil {
		return fmt.Errorf("%w: approval_granted must clear the pending approval", ErrProtected)
	}
	if !reflect.DeepEqual(cur.ApprovedAction, next.ApprovedAction) {
		switch {
		case ev == EvApprovalGranted && cur.ApprovedAction == nil && next.ApprovedAction != nil:
			pa, a := cur.PendingApproval, next.ApprovedAction
			if pa == nil || a.Tool != pa.Tool || !sameArgs(a.Args, pa.Args) || a.ReadOnly || a.OpID == "" {
				return fmt.Errorf("%w: approved action must copy the pending approval", ErrProtected)
			}
		case ev == EvToolStarted && cur.ApprovedAction != nil && next.ApprovedAction == nil:
			// consumed: checked with the new pending calls below
		case ev == EvCancelRequest && next.ApprovedAction == nil:
		default:
			return fmt.Errorf("%w: approved_action is changed only by approval events", ErrProtected)
		}
	}
	known := map[string]bool{}
	for _, p := range cur.Pending {
		known[p.OpID] = true
	}
	consumed := false
	for _, p := range next.Pending {
		if known[p.OpID] {
			continue
		}
		if p.ReadOnly {
			// The writer does not decide what is read-only: the tool must be
			// in the read-only catalog, otherwise the call is a write.
			if !readOnlyTools[p.Tool] {
				return fmt.Errorf("%w: %s is not a read-only tool", ErrProtected, p.Tool)
			}
			continue
		}
		a := cur.ApprovedAction
		if consumed || a == nil || next.ApprovedAction != nil || p.OpID != a.OpID || p.Tool != a.Tool || !sameArgs(p.Args, a.Args) {
			return fmt.Errorf("%w: a side-effecting call must be the approved action", ErrProtected)
		}
		consumed = true
	}
	if ev == EvToolStarted && cur.ApprovedAction != nil && next.ApprovedAction == nil && !consumed {
		return fmt.Errorf("%w: approved action dropped without being recorded", ErrProtected)
	}
	return nil
}

// readOnlyTools is the catalog of tools that may be recorded as read-only
// (in a real system it comes from the tool contracts of chapter 7).
var readOnlyTools = func() map[string]bool {
	m := map[string]bool{}
	for k := range worldTools {
		m[k] = true
	}
	return m
}()

// guardCalls keeps the record of calls and observations append-only.
// Recorded calls are not edited; a call leaves Pending only in tool_finished,
// together with exactly one new observation for it. Existing observations are
// never changed or removed, so facts cannot lose or rewrite their evidence.
func guardCalls(cur, next *Task, ev string) error {
	byOp := map[string]PendingAction{}
	for _, p := range cur.Pending {
		byOp[p.OpID] = p
	}
	kept := map[string]bool{}
	for _, p := range next.Pending {
		if c, ok := byOp[p.OpID]; ok {
			if !reflect.DeepEqual(c, p) {
				return fmt.Errorf("%w: recorded call %s cannot be edited", ErrProtected, p.OpID)
			}
			kept[p.OpID] = true
		}
	}
	if len(next.Evidence) < len(cur.Evidence) || !sameEvidence(cur.Evidence, next.Evidence[:len(cur.Evidence)]) {
		return fmt.Errorf("%w: observations are append-only", ErrProtected)
	}
	removed := map[string]PendingAction{}
	for op, p := range byOp {
		if !kept[op] {
			removed[op] = p
		}
	}
	// Every new observation must answer a removed call (checked below), so
	// checking removed calls here also covers observations added elsewhere.
	if len(removed) > 0 && ev != EvToolFinished {
		return fmt.Errorf("%w: calls finish and observations are added only by tool_finished", ErrProtected)
	}
	added := next.Evidence[len(cur.Evidence):]
	ids := map[string]bool{}
	for _, o := range cur.Evidence {
		ids[o.ID] = true
	}
	for _, o := range added {
		p, ok := removed[o.OpID]
		if !ok || o.Tool != p.Tool || o.ID == "" || ids[o.ID] {
			return fmt.Errorf("%w: observation %s must answer a call finished in this write", ErrProtected, o.ID)
		}
		delete(removed, o.OpID)
		ids[o.ID] = true
	}
	if len(removed) > 0 {
		return fmt.Errorf("%w: %d finished call(s) without an observation", ErrProtected, len(removed))
	}
	return nil
}

// guardOutcome: the outcome is written only by events that end the task.
func guardOutcome(cur, next *Task, ev string) error {
	if next.Outcome == cur.Outcome {
		return nil
	}
	switch ev {
	case EvAccept, EvFail, EvCancelAck, EvHandoff:
		return nil
	case EvCancelRequest:
		if !cur.Status.Held() { // an idle task ends at once
			return nil
		}
	}
	return fmt.Errorf("%w: outcome is written only when the task ends", ErrProtected)
}

// guardFacts keeps chapter 10's rule that every fact points to evidence.
// Facts are never deleted. Tool facts are written only by the lease holder
// when results come back and must cite successful observations; external
// events may add or change only human facts, and may cite a person
// ("human:<actor>") or an existing successful observation.
func guardFacts(cur, next *Task, owner bool, ev string) error {
	for k := range cur.Facts {
		if _, ok := next.Facts[k]; !ok {
			return fmt.Errorf("%w: fact %s cannot be deleted", ErrProtected, k)
		}
	}
	okObs := map[string]bool{}
	for _, o := range next.Evidence {
		if o.Status == "ok" {
			okObs[o.ID] = true
		}
	}
	for _, k := range sortedKeys(next.Facts) {
		nf := next.Facts[k]
		cf, existed := cur.Facts[k]
		if existed && reflect.DeepEqual(cf, nf) {
			continue
		}
		want := "human"
		if owner {
			want = "tool"
			if ev != EvToolFinished {
				return fmt.Errorf("%w: fact %s: tool facts are written with results", ErrProtected, k)
			}
		}
		if nf.Source != want || (existed && cf.Source != want) {
			return fmt.Errorf("%w: fact %s: source %q cannot be written by this event", ErrProtected, k, nf.Source)
		}
		if len(nf.Evidence) == 0 {
			return fmt.Errorf("%w: fact %s has no evidence", ErrProtected, k)
		}
		for _, e := range nf.Evidence {
			if strings.HasPrefix(e, "human:") && nf.Source == "human" {
				continue
			}
			if !okObs[e] {
				return fmt.Errorf("%w: fact %s cites %s, which is not a successful observation", ErrProtected, k, e)
			}
		}
	}
	return nil
}

func sameArgs(a, b map[string]string) bool {
	return len(a) == len(b) && (len(a) == 0 || reflect.DeepEqual(a, b))
}

func samePending(a, b []PendingAction) bool {
	return len(a) == len(b) && (len(a) == 0 || reflect.DeepEqual(a, b))
}

func sameEvidence(a, b []Observation) bool {
	return len(a) == len(b) && (len(a) == 0 || reflect.DeepEqual(a, b))
}

// UnsafePut overwrites the stored task without any version or token check.
// It exists only to demonstrate the lost update that Update prevents.
func (s *Store) UnsafePut(t *Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := t.Clone()
	c.Version++
	s.tasks[t.TenantID][t.ID] = c
}

// Events returns the execution records of one task in commit order.
func (s *Store) Events(tenant, id string) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Event
	for _, e := range s.events {
		if e.Tenant == tenant && e.TaskID == id {
			out = append(out, e)
		}
	}
	return out
}

// Retry runs read-decide-update with fresh state after a version conflict.
// The mutation sees the latest task each time, so its guards are re-evaluated.
func (s *Store) Retry(tenant, id string, token int64, actor string, attempts int, m Mutation) (*Task, int, error) {
	var lastErr error
	for i := 1; i <= attempts; i++ {
		t, err := s.Get(tenant, id)
		if err != nil {
			return nil, i, err
		}
		if s.afterRead != nil {
			s.afterRead(i)
		}
		nt, err := s.Update(tenant, id, t.Version, token, actor, m)
		if err == nil {
			return nt, i, nil
		}
		if !errors.Is(err, ErrVersionConflict) {
			return nil, i, err
		}
		lastErr = err
	}
	return nil, attempts, lastErr
}
