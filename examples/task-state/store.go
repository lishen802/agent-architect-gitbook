package main

import (
	"errors"
	"fmt"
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

func (s *Store) heldCount(tenant string) int {
	n := 0
	for _, t := range s.tasks[tenant] {
		if t.Status.Held() && s.clock.Now().Before(t.Lease.Expires) {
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
