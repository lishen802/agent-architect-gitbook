package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// 流程状态。每个未关闭的状态都对应一个等待对象：客户、某个岗位，或系统的某个动作。
const (
	StAwaitMaterials = "awaiting_materials" // 等客户补材料
	StTriage         = "triage"             // 等技术支持判定故障
	StAwaitApproval  = "awaiting_approval"  // 等商务审批
	StReadyToShip    = "ready_to_ship"      // 已批准，等系统发货
	StShipping       = "shipping"           // 发货单已登记，等仓储结果
	StAwaitReturn    = "awaiting_return"    // 新件已出库，等客户寄回旧件
	StUnitReturn     = "awaiting_unit_back" // 撤回发生在出库之后，等新件退回
	StClosed         = "closed"
)

type Err string

func (e Err) Error() string { return string(e) }

const (
	ErrNoCase          = Err("no_case")
	ErrState           = Err("not_allowed_in_state")
	ErrRole            = Err("role_not_allowed")
	ErrStaleCard       = Err("stale_card")
	ErrSuperseded      = Err("superseded")
	ErrAlreadyDecided  = Err("already_decided")
	ErrDecisionReused  = Err("decision_id_reused")
	ErrNotApproved     = Err("not_approved")
	ErrWithdrawPending = Err("withdraw_pending")
	ErrOpInDoubt       = Err("op_in_doubt")
	ErrManual          = Err("taken_over")
	ErrNotOwner        = Err("not_owner")
	ErrBadToken        = Err("bad_token")
	ErrNothing         = Err("nothing_to_reconcile")
	ErrNoTask          = Err("no_task")
	ErrClaimed         = Err("already_claimed")
	ErrNeedReason      = Err("reason_required")
	ErrNotApplicant    = Err("not_applicant")
	ErrAddressPending  = Err("address_pending")
	ErrBadResult       = Err("bad_result")
)

type Materials struct {
	Serial  string `json:"serial,omitempty"`
	Log     string `json:"log,omitempty"`
	Desc    string `json:"desc,omitempty"`
	Address string `json:"address,omitempty"`
}

func (m Materials) Complete() bool { return m.Serial != "" && m.Log != "" && m.Desc != "" }

type Task struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Role        string    `json:"role"`
	Assignee    string    `json:"assignee,omitempty"`
	Ref         string    `json:"ref,omitempty"`
	FollowUp    time.Time `json:"follow_up"`
	Due         time.Time `json:"due"`
	Reminded    bool      `json:"reminded,omitempty"`
	EscalatedTo string    `json:"escalated_to,omitempty"`
	Done        bool      `json:"done,omitempty"`
	Result      string    `json:"result,omitempty"`
}

type Judgement struct {
	By           string `json:"by"`
	Fault        bool   `json:"fault"`
	MaterialsVer int    `json:"materials_ver"`
	NeedsApprov  bool   `json:"needs_approval,omitempty"` // 判定时确定是否需要商务审批，发货时沿用
	Superseded   bool   `json:"superseded,omitempty"`
}

type Approval struct {
	ID           string `json:"id"`
	Dept         string `json:"dept"`
	MaterialsVer int    `json:"materials_ver"`
	Action       string `json:"action"`
	State        string `json:"state"` // pending, approved, rejected, superseded, cancelled
	By           string `json:"by,omitempty"`
}

type Op struct {
	ID           string   `json:"id"`
	Action       string   `json:"action"`
	MaterialsVer int      `json:"materials_ver"`
	Approvals    []string `json:"approvals,omitempty"`
	State        string   `json:"state"` // in_doubt, created, shipped, not_created, cancelled
	Order        string   `json:"order,omitempty"`
}

type Timer struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Ref       string    `json:"ref,omitempty"`
	At        time.Time `json:"at"`
	Fired     bool      `json:"fired,omitempty"`
	Cancelled bool      `json:"cancelled,omitempty"`
}

func (t *Timer) Live() bool { return !t.Fired && !t.Cancelled }

type Withdrawal struct {
	Token       string    `json:"token"`
	State       string    `json:"state"` // pending, confirmed, awaiting_owner, declined, lapsed
	RequestedBy string    `json:"requested_by"`
	ExpiresAt   time.Time `json:"expires_at"`
	ConfirmedBy string    `json:"confirmed_by,omitempty"`
}

// AddressChange 是一次收货地址变更请求：改变发货去向，申请人确认后才写入材料。
type AddressChange struct {
	Token       string    `json:"token"`
	Address     string    `json:"address"`
	State       string    `json:"state"` // pending, confirmed, cancelled, lapsed
	RequestedBy string    `json:"requested_by"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Notice struct {
	Key      string `json:"key"`
	To       string `json:"to"`
	Template string `json:"template"`
}

// Case 是一次保修换货的流程记录，也是唯一的事实来源。
type Case struct {
	ID           string            `json:"id"`
	Customer     string            `json:"customer"`
	Applicant    string            `json:"applicant"`
	State        string            `json:"state"`
	Outcome      string            `json:"outcome,omitempty"`
	Version      int               `json:"version"`
	MaterialsVer int               `json:"materials_ver"`
	Materials    Materials         `json:"materials"`
	Tracking     string            `json:"tracking,omitempty"`
	Mode         string            `json:"mode"`
	Owner        string            `json:"owner,omitempty"`
	Tasks        []*Task           `json:"tasks"`
	Judgement    *Judgement        `json:"judgement,omitempty"`
	Approvals    []*Approval       `json:"approvals,omitempty"`
	Ops          []*Op             `json:"ops,omitempty"`
	Timers       []*Timer          `json:"timers"`
	Withdraw     *Withdrawal       `json:"withdraw,omitempty"`
	AddrChange   *AddressChange    `json:"address_change,omitempty"`
	SuggestMark  int               `json:"suggest_mark,omitempty"` // 接管开始时建议箱的条数
	HoldUntil    *time.Time        `json:"hold_until,omitempty"`   // 未确认请求暂停发货的截止时刻（同一流程共用）
	Compensation []string          `json:"compensation,omitempty"`
	Seen         map[string]bool   `json:"seen"`
	Decisions    map[string]string `json:"decisions"`
	Outbox       []Notice          `json:"outbox"`
	Suggestions  []Notice          `json:"suggestions,omitempty"`
	Log          []string          `json:"log"`
	Seq          int               `json:"seq"`
}

func (c *Case) next(prefix string) string {
	c.Seq++
	return fmt.Sprintf("%s/%s-%d", c.ID, prefix, c.Seq)
}

// Action 是发货动作的摘要：型号、数量与收货地址。批准绑定这个摘要。
func (c *Case) Action() string {
	model := Devices[c.Materials.Serial].Model
	addr := c.Materials.Address
	if addr == "" {
		addr = Customers[c.Customer]
	}
	b, _ := json.Marshal(struct {
		Model, Address string
		Qty            int
	}{model, addr, 1})
	h := sha256.Sum256(b)
	return "ship:" + hex.EncodeToString(h[:6])
}

func (c *Case) lastOp() *Op {
	if len(c.Ops) == 0 {
		return nil
	}
	return c.Ops[len(c.Ops)-1]
}

type Result struct {
	Route string `json:"route"` // applied, confirm, human, ignored
	Code  string `json:"code,omitempty"`
}

type Store struct {
	mu    sync.Mutex
	Now   time.Time        `json:"now"`
	Cases map[string]*Case `json:"cases"`
	Pol   Policy           `json:"-"`
	WH    *Warehouse       `json:"-"`
}

func NewStore(pol Policy, wh *Warehouse) *Store {
	return &Store{Now: Base, Cases: map[string]*Case{}, Pol: pol, WH: wh}
}

// Save 把全部流程记录写成字节；Load 从字节恢复。进程内存中的任何东西都不会被带过去。
func (s *Store) Save() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return b
}

func Load(b []byte, pol Policy, wh *Warehouse) (*Store, error) {
	s := &Store{Pol: pol, WH: wh}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Advance(d time.Duration) { s.Tick(s.Now.Add(d)) }

func (s *Store) logf(c *Case, format string, a ...any) {
	c.Log = append(c.Log, s.Now.Format("01-02 15:04")+" "+fmt.Sprintf(format, a...))
}

func (s *Store) get(id string) (*Case, error) {
	c, ok := s.Cases[id]
	if !ok {
		return nil, ErrNoCase
	}
	return c, nil
}

// notify 写入发件箱，同一个键只写一次；接管期间，发给客户的消息改为给负责人的建议。
func (s *Store) notify(c *Case, key, to, template string) {
	box := &c.Outbox
	if c.Mode == "manual" && strings.Contains(to, "@") {
		box = &c.Suggestions
	}
	for _, n := range *box {
		if n.Key == key {
			return
		}
	}
	*box = append(*box, Notice{key, to, template})
}

func (s *Store) addTask(c *Case, kind, role, ref string, follow, due time.Duration) *Task {
	t := &Task{ID: c.next("task"), Kind: kind, Role: role, Ref: ref, FollowUp: s.Now.Add(follow), Due: s.Now.Add(due)}
	if c.Mode == "manual" && role == "rma" {
		t.Assignee = c.Owner
	}
	c.Tasks = append(c.Tasks, t)
	return t
}

func (s *Store) closeTasks(c *Case, result string, match func(*Task) bool) {
	for _, t := range c.Tasks {
		if !t.Done && match(t) {
			t.Done, t.Result = true, result
		}
	}
}

func (s *Store) addTimer(c *Case, kind, ref string, d time.Duration) {
	c.Timers = append(c.Timers, &Timer{ID: c.next("timer"), Kind: kind, Ref: ref, At: s.Now.Add(d)})
}

// 计时器属于某个状态：离开这个状态时，未触发的计时器一并作废。
var timerState = map[string]string{
	"materials_remind": StAwaitMaterials,
	"materials_expire": StAwaitMaterials,
	"return_remind":    StAwaitReturn,
	"return_due":       StAwaitReturn,
}

func (s *Store) setState(c *Case, st string) {
	old := c.State
	for _, t := range c.Timers {
		if t.Live() && timerState[t.Kind] == old && old != st {
			t.Cancelled = true
		}
	}
	c.State = st
	c.Version++
	p := s.Pol
	switch st {
	case StAwaitMaterials:
		s.addTimer(c, "materials_remind", "", p.MaterialsRemind)
		s.addTimer(c, "materials_expire", "", p.MaterialsExpire)
	case StTriage:
		s.addTask(c, "triage", "support", "", p.TriageFollow, p.TriageDue)
	case StAwaitApproval:
		for _, dept := range s.depts() {
			a := &Approval{ID: c.next("apr"), Dept: dept, MaterialsVer: c.MaterialsVer, Action: c.Action(), State: "pending"}
			c.Approvals = append(c.Approvals, a)
			s.addTask(c, "approval", dept, a.ID, p.ApprovalFollow, p.ApprovalDue)
		}
	case StAwaitReturn:
		s.addTimer(c, "return_remind", "", p.ReturnRemind)
		s.addTimer(c, "return_due", "", p.ReturnDue)
		s.notify(c, c.ID+"/shipped", c.Applicant, "shipped")
	case StUnitReturn:
		s.addTask(c, "unit_back", "rma", "", p.UnitBackDue/2, p.UnitBackDue)
	}
}

func (s *Store) depts() []string {
	if s.Pol.Phase2 {
		return []string{"manager", "finance"}
	}
	return []string{"manager"}
}

func (s *Store) needsApproval(c *Case) bool {
	d := Devices[c.Materials.Serial]
	return d.Value >= s.Pol.HighValue || s.Now.After(d.WarrantyEnd)
}

func (s *Store) closeCase(c *Case, outcome string) {
	c.Outcome = outcome
	for _, t := range c.Timers {
		if t.Live() {
			t.Cancelled = true
		}
	}
	s.closeTasks(c, "case_closed", func(*Task) bool { return true })
	for _, a := range c.Approvals {
		if a.State == "pending" {
			a.State = "cancelled"
		}
	}
	if c.Withdraw != nil && c.Withdraw.State == "pending" {
		c.Withdraw.State = "lapsed"
	}
	if c.AddrChange != nil && c.AddrChange.State == "pending" {
		c.AddrChange.State = "lapsed"
	}
	c.State = StClosed
	c.Version++
	s.notify(c, c.ID+"/closed", c.Applicant, "closed_"+outcome)
	s.logf(c, "关闭：%s", outcome)
}

// Open 用申请人的第一封邮件建立流程记录，然后按普通邮件处理这封邮件。
func (s *Store) Open(id string, m Message, p Proposal) (Result, error) {
	s.mu.Lock()
	ct, ok := Contacts[strings.ToLower(m.From)]
	if !ok || !ct.Applicant {
		s.mu.Unlock()
		return Result{}, ErrNotApplicant
	}
	c := &Case{ID: id, Customer: ct.Customer, Applicant: ct.Email, Mode: "auto",
		Seen: map[string]bool{}, Decisions: map[string]string{}}
	s.Cases[id] = c
	s.setState(c, StAwaitMaterials)
	s.logf(c, "建立流程，申请人 %s", ct.Email)
	s.mu.Unlock()
	m.CaseID = id
	return s.Ingest(m, p)
}

func msgKey(m Message) string {
	if m.ID != "" {
		return m.ID
	}
	h := sha256.Sum256([]byte(strings.ToLower(m.From) + "|" + norm(m.Body)))
	return "sha:" + hex.EncodeToString(h[:8])
}

// Ingest 处理一封入站邮件与模型为它提出的事件：先去重，再做系统校验，
// 通过的事件按类型进入转换，不通过的交给人工分拣，原因写在任务里。
func (s *Store) Ingest(m Message, p Proposal) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(m.CaseID)
	if err != nil {
		return Result{}, err
	}
	key := msgKey(m)
	if c.Seen[key] {
		s.logf(c, "重复邮件 %s，忽略", key)
		return Result{"ignored", "duplicate_message"}, nil
	}
	c.Seen[key] = true
	c.Version++
	if code := Validate(c, m, p, s.Pol); code != "" {
		s.addTask(c, "inbox", "rma", key+":"+code, s.Pol.InboxFollow, s.Pol.InboxDue)
		s.logf(c, "邮件 %s 未通过校验（%s），交给人工分拣", key, code)
		return Result{"human", code}, nil
	}
	switch p.Kind {
	case "question":
		s.notify(c, c.ID+"/reply/"+key, strings.ToLower(m.From), "progress_reply")
		s.logf(c, "邮件 %s：询问进度，状态不变", key)
	case "materials":
		f := map[string]string{}
		for k, v := range p.Fields {
			if k != "address" {
				f[k] = v
			}
		}
		if len(f) > 0 {
			s.applyMaterials(c, f, "邮件 "+key)
		}
		if a := norm(p.Fields["address"]); a != "" {
			return s.addressRequest(c, a, strings.ToLower(m.From), key), nil
		}
	case "return_shipped":
		c.Tracking = norm(p.Fields["tracking"])
		s.notify(c, c.ID+"/return_ack/"+key, c.Applicant, "return_ack")
		s.logf(c, "邮件 %s：旧件已寄出，运单 %s；以仓库签收为准", key, c.Tracking)
	case "withdraw":
		if c.Mode == "manual" {
			s.addTask(c, "withdraw_review", "rma", key, s.Pol.InboxFollow, s.Pol.InboxDue)
			s.logf(c, "邮件 %s：撤回请求，流程已被接管，交给负责人", key)
			return Result{"human", ""}, nil
		}
		if c.Withdraw != nil && c.Withdraw.State == "pending" {
			s.logf(c, "邮件 %s：撤回请求已在等待确认", key)
			return Result{"confirm", ""}, nil
		}
		if c.Withdraw != nil && c.Withdraw.State == "confirmed" {
			s.logf(c, "邮件 %s：撤回已确认，正在处理", key)
			return Result{"applied", ""}, nil
		}
		if c.Withdraw != nil && c.Withdraw.State == "awaiting_owner" {
			s.logf(c, "邮件 %s：撤回已确认，等待负责人处理复核任务", key)
			return Result{"applied", ""}, nil
		}
		exp, ok := s.holdWindow(c, s.Pol.WithdrawWindow)
		if !ok {
			s.addTask(c, "inbox", "rma", key+":pause_used", s.Pol.InboxFollow, s.Pol.InboxDue)
			s.logf(c, "邮件 %s：撤回请求；未确认请求的暂停期已用完，交给人工分拣", key)
			return Result{"human", "pause_used"}, nil
		}
		tok := c.next("w")
		c.Withdraw = &Withdrawal{Token: tok, State: "pending", RequestedBy: strings.ToLower(m.From), ExpiresAt: exp}
		s.addTimer(c, "withdraw_lapse", tok, exp.Sub(s.Now))
		s.notify(c, tok, c.Applicant, "withdraw_confirm")
		s.logf(c, "邮件 %s：撤回请求，发出确认 %s，确认前暂停发货", key, tok)
		return Result{"confirm", ""}, nil
	}
	return Result{"applied", ""}, nil
}

func (s *Store) applyMaterials(c *Case, f map[string]string, key string) {
	before := c.Materials
	if v := norm(f["serial"]); v != "" {
		c.Materials.Serial = v
	}
	if v := norm(f["log"]); v != "" {
		c.Materials.Log = v
	}
	if v := norm(f["desc"]); v != "" {
		c.Materials.Desc = v
	}
	if v := norm(f["address"]); v != "" {
		c.Materials.Address = v
	}
	if c.Materials == before {
		s.logf(c, "%s：材料没有变化", key)
		return
	}
	c.MaterialsVer++
	s.logf(c, "%s：材料更新为第 %d 版", key, c.MaterialsVer)
	if c.State == StAwaitMaterials && !c.Materials.Complete() {
		s.notify(c, fmt.Sprintf("%s/missing/%d", c.ID, c.MaterialsVer), c.Applicant, "materials_missing")
		return
	}
	if c.Mode == "manual" {
		if materialsMoves(c) {
			s.addTask(c, "materials_review", "rma", fmt.Sprint(c.MaterialsVer), s.Pol.InboxFollow, s.Pol.InboxDue)
			s.logf(c, "流程已被接管：材料第 %d 版交给负责人复核，状态暂不推进", c.MaterialsVer)
		}
		return
	}
	s.syncMaterials(c)
}

// materialsMoves 判断当前材料是否会让状态前进：补齐材料进入判定，或判定之后材料变化回到判定。
func materialsMoves(c *Case) bool {
	switch c.State {
	case StAwaitMaterials:
		return c.Materials.Complete()
	case StAwaitApproval, StReadyToShip:
		return c.Judgement != nil && c.Judgement.MaterialsVer != c.MaterialsVer
	}
	return false
}

// syncMaterials 按当前材料推进状态；接管期间推迟到负责人处理复核任务或交还时执行。
func (s *Store) syncMaterials(c *Case) {
	s.closeTasks(c, "applied", func(t *Task) bool { return t.Kind == "materials_review" })
	if !materialsMoves(c) {
		return
	}
	if c.State == StAwaitMaterials {
		s.closeTasks(c, "materials_complete", func(t *Task) bool { return t.Kind == "expire_review" })
	} else {
		s.supersede(c)
	}
	s.setState(c, StTriage)
}

// shipAddress 是当前的发货地址：材料里没有写时用客户登记的地址。
func (c *Case) shipAddress() string {
	if c.Materials.Address != "" {
		return c.Materials.Address
	}
	return Customers[c.Customer]
}

// holdWindow 给新的确认请求（撤回或改地址）定期限。同一流程里，未经确认的请求共用一个暂停期：
// 从这一轮第一次请求算起最长 window，期间的新请求与它同时到期；暂停期过后的新请求交给人工分拣。
// 申请人确认地址变更后，暂停期重新计算。
func (s *Store) holdWindow(c *Case, window time.Duration) (time.Time, bool) {
	if c.HoldUntil == nil {
		t := s.Now.Add(window)
		c.HoldUntil = &t
		return t, true
	}
	if s.Now.Before(*c.HoldUntil) {
		return *c.HoldUntil, true
	}
	return time.Time{}, false
}

// addressRequest 处理邮件中的收货地址。已有待确认的请求时不替换、不延期：同一地址只记日志；
// 改回当前地址视为取消待确认的请求；其他地址交给人工分拣。
func (s *Store) addressRequest(c *Case, addr, from, key string) Result {
	cur := c.shipAddress()
	if pa := c.AddrChange; pa != nil && pa.State == "pending" {
		switch addr {
		case pa.Address:
			s.logf(c, "邮件 %s：同一地址变更 %s 已在等待确认，编号与期限不变", key, pa.Token)
			return Result{"confirm", ""}
		case cur:
			pa.State = "cancelled"
			for _, t := range c.Timers {
				if t.Kind == "address_lapse" && t.Ref == pa.Token && t.Live() {
					t.Cancelled = true
				}
			}
			c.Version++
			s.logf(c, "邮件 %s：收货地址仍为当前地址，取消待确认的地址变更 %s", key, pa.Token)
			return Result{"applied", ""}
		}
		s.addTask(c, "inbox", "rma", key+":address_pending", s.Pol.InboxFollow, s.Pol.InboxDue)
		s.logf(c, "邮件 %s：地址变更 %s 尚在等待确认，新的地址交给人工分拣", key, pa.Token)
		return Result{"human", "address_pending"}
	}
	if addr == cur {
		s.logf(c, "邮件 %s：收货地址与当前地址相同", key)
		return Result{"applied", ""}
	}
	exp, ok := s.holdWindow(c, s.Pol.AddressWindow)
	if !ok {
		s.addTask(c, "inbox", "rma", key+":pause_used", s.Pol.InboxFollow, s.Pol.InboxDue)
		s.logf(c, "邮件 %s：地址变更请求；未确认请求的暂停期已用完，交给人工分拣", key)
		return Result{"human", "pause_used"}
	}
	tok := c.next("addr")
	c.AddrChange = &AddressChange{Token: tok, Address: addr, State: "pending", RequestedBy: from, ExpiresAt: exp}
	s.addTimer(c, "address_lapse", tok, exp.Sub(s.Now))
	s.notify(c, tok, c.Applicant, "address_confirm")
	c.Version++
	s.logf(c, "邮件 %s：收货地址变更请求，发出确认 %s，确认前暂停发货", key, tok)
	return Result{"confirm", ""}
}

// ConfirmAddress 是申请人在门户中对地址变更的确认：确认后按补材料处理。
func (s *Store) ConfirmAddress(id, token, by string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	a := c.AddrChange
	if a == nil || a.Token != token || a.State != "pending" || !s.Now.Before(a.ExpiresAt) {
		return ErrBadToken
	}
	if strings.ToLower(by) != c.Applicant {
		return ErrNotApplicant
	}
	if !allowedIn["materials"][c.State] {
		return ErrState
	}
	a.State = "confirmed"
	for _, t := range c.Timers {
		if t.Kind == "address_lapse" && t.Ref == token && t.Live() {
			t.Cancelled = true
		}
	}
	if c.Withdraw == nil || c.Withdraw.State != "pending" {
		c.HoldUntil = nil // 申请人确认过，且没有其他待确认的请求：暂停期重新计算
	}
	s.logf(c, "%s 确认地址变更 %s", c.Applicant, token)
	s.applyMaterials(c, map[string]string{"address": a.Address}, "地址确认 "+token)
	return nil
}

// supersede 让基于旧材料的判定与批准全部失效。
func (s *Store) supersede(c *Case) {
	if c.Judgement != nil {
		c.Judgement.Superseded = true
	}
	for _, a := range c.Approvals {
		if a.State == "pending" || a.State == "approved" {
			a.State = "superseded"
		}
	}
	s.closeTasks(c, "superseded", func(t *Task) bool { return t.Kind == "approval" })
	s.logf(c, "材料变化：原判定与批准失效，重新判定")
}

func (s *Store) dedupe(c *Case, id, content string) (dup bool, err error) {
	if prev, ok := c.Decisions[id]; ok {
		if prev == content {
			return true, nil
		}
		return false, ErrDecisionReused
	}
	return false, nil
}

// Judge 是技术支持工程师的故障判定。卡片带着材料版本，版本不一致即拒收。
func (s *Store) Judge(id, staff string, fault bool, materialsVer int, decisionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	if r := StaffList[staff].Role; r != "support" && r != "support_lead" {
		return ErrRole
	}
	content := fmt.Sprintf("judge|%s|%v|%d", staff, fault, materialsVer)
	if dup, err := s.dedupe(c, decisionID, content); dup || err != nil {
		return err
	}
	if c.State != StTriage {
		return ErrState
	}
	if materialsVer != c.MaterialsVer {
		return ErrStaleCard
	}
	if t := findOpenTask(c, "triage", ""); t != nil && t.Assignee != "" && t.Assignee != staff {
		return ErrClaimed
	}
	c.Decisions[decisionID] = content
	c.Judgement = &Judgement{By: staff, Fault: fault, MaterialsVer: materialsVer, NeedsApprov: s.needsApproval(c)}
	s.closeTasks(c, fmt.Sprintf("fault=%v", fault), func(t *Task) bool { return t.Kind == "triage" })
	s.logf(c, "%s 判定：故障=%v（材料第 %d 版）", staff, fault, materialsVer)
	switch {
	case !fault:
		s.closeCase(c, "no_fault")
	case c.Judgement.NeedsApprov:
		s.setState(c, StAwaitApproval)
	default:
		s.setState(c, StReadyToShip)
	}
	return nil
}

// Decide 是商务审批。卡片带着审批编号、材料版本与动作摘要。
func (s *Store) Decide(id, approvalID, staff string, approve bool, materialsVer int, action, decisionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	var a *Approval
	for _, x := range c.Approvals {
		if x.ID == approvalID {
			a = x
		}
	}
	if a == nil {
		return ErrNoTask
	}
	if StaffList[staff].Role != a.Dept {
		return ErrRole
	}
	content := fmt.Sprintf("decide|%s|%s|%v|%d|%s", approvalID, staff, approve, materialsVer, action)
	if dup, err := s.dedupe(c, decisionID, content); dup || err != nil {
		return err
	}
	switch a.State {
	case "pending":
	case "superseded":
		return ErrSuperseded
	default:
		return ErrAlreadyDecided
	}
	if materialsVer != a.MaterialsVer || action != a.Action {
		return ErrStaleCard
	}
	if t := findOpenTask(c, "approval", a.ID); t != nil && t.Assignee != "" && t.Assignee != staff {
		return ErrClaimed
	}
	c.Decisions[decisionID] = content
	a.By = staff
	s.closeTasks(c, "decided", func(t *Task) bool { return t.Kind == "approval" && t.Ref == a.ID })
	if !approve {
		a.State = "rejected"
		s.logf(c, "%s 拒绝 %s", staff, a.ID)
		s.closeCase(c, "rejected")
		return nil
	}
	a.State = "approved"
	s.logf(c, "%s 批准 %s", staff, a.ID)
	for _, x := range c.Approvals {
		if x.State == "pending" {
			return nil // 并行审批：等其余部门（接管期间材料变化不作废待审批，同样要等）
		}
	}
	s.setState(c, StReadyToShip)
	return nil
}

// currentApprovals 返回绑定当前材料与动作的已批准记录；不完整时返回 nil。
func (s *Store) currentApprovals(c *Case) []string {
	var ids []string
	got := map[string]bool{}
	for _, a := range c.Approvals {
		if a.State == "approved" && a.MaterialsVer == c.MaterialsVer && a.Action == c.Action() {
			ids = append(ids, a.ID)
			got[a.Dept] = true
		}
	}
	for _, d := range s.depts() {
		if !got[d] {
			return nil
		}
	}
	return ids
}

// Ship 登记发货操作并调用仓储系统。登记与调用之间不持有锁：调用结果不明时，操作停在 in_doubt。
func (s *Store) Ship(id, by string) error {
	s.mu.Lock()
	c, err := s.get(id)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if c.Mode == "manual" && by != c.Owner {
		s.mu.Unlock()
		return ErrManual
	}
	if c.Mode != "manual" && by != "system" {
		s.mu.Unlock()
		return ErrRole
	}
	if c.State != StReadyToShip {
		s.mu.Unlock()
		if c.State == StShipping {
			return ErrOpInDoubt
		}
		return ErrState
	}
	if c.Withdraw != nil && (c.Withdraw.State == "pending" || c.Withdraw.State == "awaiting_owner") {
		s.mu.Unlock()
		return ErrWithdrawPending
	}
	if c.AddrChange != nil && c.AddrChange.State == "pending" {
		s.mu.Unlock()
		return ErrAddressPending
	}
	j := c.Judgement
	if j == nil || j.Superseded || !j.Fault || j.MaterialsVer != c.MaterialsVer {
		s.mu.Unlock()
		return ErrNotApproved
	}
	var apr []string
	if j.NeedsApprov {
		if apr = s.currentApprovals(c); apr == nil {
			s.mu.Unlock()
			return ErrNotApproved
		}
	}
	op := &Op{ID: c.next("ship"), Action: c.Action(), MaterialsVer: c.MaterialsVer, Approvals: apr, State: "in_doubt"}
	c.Ops = append(c.Ops, op)
	s.setState(c, StShipping)
	s.logf(c, "登记发货操作 %s（%s）", op.ID, op.Action)
	opID, action := op.ID, op.Action
	s.mu.Unlock()

	order, err := s.WH.Create(opID, action)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.logf(c, "发货单 %s 结果不明（%v），等待对账", opID, err)
		return nil
	}
	if op.State == "in_doubt" {
		op.State, op.Order = "created", order
		c.Version++
		s.logf(c, "仓储系统已建单 %s", order)
		if c.Withdraw != nil && c.Withdraw.State == "confirmed" {
			s.tryCancel(c, op)
		}
	}
	return nil
}

// Reconcile 按操作号向仓储系统查询结果不明的发货单。
func (s *Store) Reconcile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	op := c.lastOp()
	if op == nil || op.State != "in_doubt" {
		return ErrNothing
	}
	o, found := s.WH.Find(op.ID)
	if !found {
		op.State = "not_created"
		c.Version++
		s.logf(c, "对账：%s 未建单", op.ID)
		if c.Withdraw != nil && c.Withdraw.State == "confirmed" {
			s.closeCase(c, "withdrawn")
		} else {
			s.setState(c, StReadyToShip)
		}
		return nil
	}
	op.Order = o.No
	s.logf(c, "对账：%s 已建单 %s", op.ID, o.No)
	if o.Out {
		s.markShipped(c, op)
		return nil
	}
	op.State = "created"
	c.Version++
	if c.Withdraw != nil && c.Withdraw.State == "confirmed" {
		s.tryCancel(c, op)
	}
	return nil
}

// tryCancel 在出库前取消发货单；已经出库时取消失败，撤回改为退回新件。
func (s *Store) tryCancel(c *Case, op *Op) {
	if err := s.WH.Cancel(op.ID); err != nil {
		s.logf(c, "取消 %s 失败（%v）", op.Order, err)
		s.markShipped(c, op)
		return
	}
	op.State = "cancelled"
	s.logf(c, "发货单 %s 在出库前取消", op.Order)
	s.closeCase(c, "withdrawn")
}

func (s *Store) markShipped(c *Case, op *Op) {
	op.State = "shipped"
	if c.Withdraw != nil && c.Withdraw.State == "confirmed" {
		c.Compensation = append(c.Compensation, "新件已出库：撤回改为退回新件，往返运费不退，由售后专员协调")
		s.setState(c, StUnitReturn)
		s.logf(c, "新件已出库，撤回改为退回新件")
		return
	}
	s.setState(c, StAwaitReturn)
	s.logf(c, "新件已出库")
}

// ConfirmWithdraw 是申请人在门户中对撤回的确认，带着确认编号。
func (s *Store) ConfirmWithdraw(id, token, by string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	w := c.Withdraw
	if w == nil || w.Token != token || w.State != "pending" || !s.Now.Before(w.ExpiresAt) {
		return ErrBadToken
	}
	if strings.ToLower(by) != c.Applicant {
		return ErrNotApplicant
	}
	w.State, w.ConfirmedBy = "confirmed", c.Applicant
	for _, t := range c.Timers {
		if t.Kind == "withdraw_lapse" && t.Ref == token && t.Live() {
			t.Cancelled = true
		}
	}
	s.logf(c, "%s 确认撤回 %s", c.Applicant, token)
	if c.Mode == "manual" {
		w.State = "awaiting_owner"
		s.addTask(c, "withdraw_review", "rma", token, s.Pol.InboxFollow, s.Pol.InboxDue)
		s.logf(c, "流程已被接管：撤回确认交给负责人处理")
		return nil
	}
	s.applyWithdrawal(c)
	return nil
}

// StaffWithdraw 是售后专员按电话等方式核实后代为撤回，必须写明原因。
func (s *Store) StaffWithdraw(id, staff, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	if r := StaffList[staff].Role; r != "rma" && r != "rma_lead" {
		return ErrRole
	}
	if strings.TrimSpace(reason) == "" {
		return ErrNeedReason
	}
	if !allowedIn["withdraw"][c.State] {
		return ErrState
	}
	if c.Withdraw == nil || (c.Withdraw.State != "pending" && c.Withdraw.State != "awaiting_owner") {
		c.Withdraw = &Withdrawal{Token: c.next("w"), RequestedBy: staff}
	}
	c.Withdraw.State, c.Withdraw.ConfirmedBy = "confirmed", staff
	s.closeTasks(c, "withdrawn", func(t *Task) bool {
		return t.Kind == "withdraw_review" || (t.Kind == "inbox" && withdrawCode(t.Ref))
	})
	s.logf(c, "%s 代为撤回：%s", staff, reason)
	s.applyWithdrawal(c)
	return nil
}

// withdrawCode 判断一张分拣任务是否由撤回邮件产生（第一阶段未开放，或不是申请人）。
func withdrawCode(ref string) bool {
	return strings.HasSuffix(ref, ":kind_not_enabled") || strings.HasSuffix(ref, ":not_applicant")
}

func (s *Store) applyWithdrawal(c *Case) {
	c.Version++
	switch c.State {
	case StAwaitMaterials, StTriage, StAwaitApproval, StReadyToShip:
		s.closeCase(c, "withdrawn")
	case StShipping:
		op := c.lastOp()
		if op.State == "created" {
			s.tryCancel(c, op)
		} else {
			s.logf(c, "撤回已确认；发货单 %s 结果不明，先对账", op.ID)
		}
	case StAwaitReturn:
		s.markShipped(c, c.lastOp())
	}
}

type WHEvent struct {
	ID     string
	CaseID string
	Kind   string // out, return_received, unit_back
	OpID   string
}

// Callback 处理仓储系统的回调；回调可能重复投递，按事件编号去重。
func (s *Store) Callback(ev WHEvent) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(ev.CaseID)
	if err != nil {
		return Result{}, err
	}
	key := "wh:" + ev.ID
	if c.Seen[key] {
		s.logf(c, "重复回调 %s，忽略", ev.ID)
		return Result{"ignored", "duplicate_callback"}, nil
	}
	switch ev.Kind {
	case "out":
		var op *Op
		for _, o := range c.Ops {
			if o.ID == ev.OpID {
				op = o
			}
		}
		if op == nil || op.State == "cancelled" || op.State == "not_created" {
			return Result{}, ErrState
		}
		c.Seen[key] = true
		if op.State == "shipped" {
			s.logf(c, "回调 %s：%s 已按对账记为出库", ev.ID, op.ID)
			return Result{"ignored", "already_recorded"}, nil
		}
		s.markShipped(c, op)
	case "return_received":
		if c.State != StAwaitReturn {
			return Result{}, ErrState
		}
		c.Seen[key] = true
		s.logf(c, "仓库签收旧件")
		s.closeCase(c, "replaced")
	case "unit_back":
		if c.State != StUnitReturn {
			return Result{}, ErrState
		}
		c.Seen[key] = true
		s.logf(c, "仓库签收退回的新件")
		s.closeCase(c, "withdrawn")
	default:
		return Result{}, ErrState
	}
	return Result{"applied", ""}, nil
}

// Tick 推进时钟，按记录中的时间触发计时器、提醒与升级。计时信息都在记录里，重启后照常触发。
func (s *Store) Tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Now = now
	ids := make([]string, 0, len(s.Cases))
	for id := range s.Cases {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := s.Cases[id]
		for _, t := range append([]*Timer(nil), c.Timers...) {
			if t.Live() && !t.At.After(now) {
				t.Fired = true
				s.fire(c, t)
			}
		}
		for _, t := range c.Tasks {
			if t.Done {
				continue
			}
			to := t.Assignee
			if to == "" {
				to = "role:" + t.Role
			}
			if !t.Reminded && !now.Before(t.FollowUp) {
				t.Reminded = true
				s.notify(c, t.ID+"/remind", to, "task_remind")
			}
			if t.EscalatedTo == "" && !now.Before(t.Due) {
				t.EscalatedTo = Leads[t.Role]
				s.notify(c, t.ID+"/escalate", "role:"+t.EscalatedTo, "task_escalate")
				s.logf(c, "任务 %s 超过期限，升级给 %s", t.ID, t.EscalatedTo)
			}
		}
	}
}

func (s *Store) fire(c *Case, t *Timer) {
	switch t.Kind {
	case "materials_remind":
		s.notify(c, t.ID, c.Applicant, "materials_remind")
		s.logf(c, "提醒客户补材料")
	case "materials_expire":
		if c.Mode == "manual" {
			s.addTask(c, "expire_review", "rma", "", 0, s.Pol.InboxDue)
			s.logf(c, "补材料到期；流程已被接管，是否关闭由负责人决定")
			return
		}
		s.closeCase(c, "expired")
	case "withdraw_lapse":
		if c.Withdraw != nil && c.Withdraw.Token == t.Ref && c.Withdraw.State == "pending" {
			c.Withdraw.State = "lapsed"
			c.Version++
			s.notify(c, t.Ref+"/lapsed", "role:rma", "withdraw_lapsed")
			s.logf(c, "撤回请求 %s 未在期限内确认，恢复处理，并通知售后专员", t.Ref)
		}
	case "address_lapse":
		if c.AddrChange != nil && c.AddrChange.Token == t.Ref && c.AddrChange.State == "pending" {
			c.AddrChange.State = "lapsed"
			c.Version++
			s.notify(c, t.Ref+"/lapsed", "role:rma", "address_lapsed")
			s.logf(c, "地址变更 %s 未在期限内确认，按原地址处理，并通知售后专员", t.Ref)
		}
	case "return_remind":
		s.notify(c, t.ID, c.Applicant, "return_remind")
		s.logf(c, "提醒客户寄回旧件")
	case "return_due":
		s.addTask(c, "return_overdue", "rma", "", 0, 24*time.Hour)
		s.logf(c, "旧件逾期，交给售后专员处理")
	}
}

// Takeover 让售后专员接管流程：系统不再自动发货、不再直接给客户发消息；
// 补材料到期、材料推进与撤回确认改为给负责人的任务。系统校验、计时与提醒照常。
func (s *Store) Takeover(id, staff string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	r := StaffList[staff].Role
	if r != "rma" && r != "rma_lead" {
		return ErrRole
	}
	if c.State == StClosed {
		return ErrState
	}
	if c.Mode == "manual" && c.Owner != staff && r != "rma_lead" {
		return ErrManual
	}
	if c.Mode != "manual" {
		c.SuggestMark = len(c.Suggestions)
	}
	c.Mode, c.Owner = "manual", staff
	for _, t := range c.Tasks {
		if !t.Done && t.Role == "rma" {
			t.Assignee = staff
		}
	}
	c.Version++
	s.logf(c, "%s 接管流程", staff)
	return nil
}

func (s *Store) Handback(id, staff string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	if c.Mode != "manual" || c.Owner != staff {
		return ErrNotOwner
	}
	c.Mode, c.Owner = "auto", ""
	c.Version++
	s.logf(c, "%s 交还自动处理；接管期间的 %d 条建议未自动发送", staff, len(c.Suggestions)-c.SuggestMark)
	if findOpenTask(c, "materials_review", "") != nil {
		s.logf(c, "交还时按当前材料推进")
		s.syncMaterials(c)
	}
	return nil
}

// Claim 认领一张人工任务：本岗位或其升级对象可以认领，已被他人认领时拒绝。
// 审批任务只能由本部门认领：升级对象负责催办，决定仍由本部门作出。
func (s *Store) Claim(id, taskID, staff string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	for _, t := range c.Tasks {
		if t.ID != taskID || t.Done {
			continue
		}
		r := StaffList[staff].Role
		if r != t.Role && (r != Leads[t.Role] || t.Kind == "approval") {
			return ErrRole
		}
		if t.Assignee != "" && t.Assignee != staff {
			return ErrClaimed
		}
		t.Assignee = staff
		c.Version++
		s.logf(c, "%s 认领 %s", staff, t.ID)
		return nil
	}
	return ErrNoTask
}

// Resolve 关闭一张分拣类任务（收件分拣、撤回复核、旧件逾期，以及接管期间的材料复核与到期复核），
// 必须写明处理结果。材料复核处理后按当前材料推进；到期复核只接受 expire（关闭为到期）
// 与 extend（再给客户一个补材料期限）；接管期间确认的撤回，处理撤回复核而不代为撤回，即为不撤回。
func (s *Store) Resolve(id, taskID, staff, result string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(result) == "" {
		return ErrNeedReason
	}
	for _, t := range c.Tasks {
		if t.ID != taskID || t.Done {
			continue
		}
		if !resolvable[t.Kind] {
			return ErrRole
		}
		r := StaffList[staff].Role
		if r != t.Role && r != Leads[t.Role] {
			return ErrRole
		}
		if t.Assignee != "" && t.Assignee != staff && r != Leads[t.Role] {
			return ErrClaimed
		}
		if t.Kind == "expire_review" && !expireResults[resultAction(result)] {
			return ErrBadResult
		}
		t.Done, t.Result, t.Assignee = true, result, staff
		c.Version++
		s.logf(c, "%s 处理 %s：%s", staff, t.ID, result)
		switch t.Kind {
		case "materials_review":
			s.syncMaterials(c)
		case "expire_review":
			if resultAction(result) == "expire" {
				s.closeCase(c, "expired")
			} else if c.State == StAwaitMaterials {
				s.addTimer(c, "materials_expire", "", s.Pol.MaterialsExpire)
			}
		case "withdraw_review":
			if w := c.Withdraw; w != nil && w.State == "awaiting_owner" && w.Token == t.Ref {
				w.State = "declined"
				s.logf(c, "撤回 %s 经负责人核实不予执行", w.Token)
			}
		}
		return nil
	}
	return ErrNoTask
}

// 到期复核只接受两种处理：expire（关闭为到期）或 extend（再给一个补材料期限），可在后面用冒号附说明。
var expireResults = map[string]bool{"expire": true, "extend": true}

func resultAction(result string) string {
	r := strings.TrimSpace(result)
	if i := strings.IndexAny(r, ":："); i >= 0 {
		r = r[:i]
	}
	return strings.TrimSpace(r)
}

// Release 把已认领的任务交回岗位：认领人本人，或该岗位的升级对象（组长）可以释放。
// 审批任务的升级对象不能认领、不能决定，但可以收回不在岗者认领的审批，交回本部门。
func (s *Store) Release(id, taskID, staff string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.get(id)
	if err != nil {
		return err
	}
	for _, t := range c.Tasks {
		if t.ID != taskID || t.Done || t.Assignee == "" {
			continue
		}
		if staff != t.Assignee && StaffList[staff].Role != Leads[t.Role] {
			return ErrRole
		}
		prev := t.Assignee
		t.Assignee = ""
		c.Version++
		s.logf(c, "%s 把 %s 交回岗位（原认领人 %s）", staff, t.ID, prev)
		return nil
	}
	return ErrNoTask
}

var resolvable = map[string]bool{"inbox": true, "withdraw_review": true, "return_overdue": true, "materials_review": true, "expire_review": true}

// findOpenTask 返回某类未完成的任务；ref 非空时还要引用一致。
func findOpenTask(c *Case, kind, ref string) *Task {
	for _, t := range c.Tasks {
		if !t.Done && t.Kind == kind && (ref == "" || t.Ref == ref) {
			return t
		}
	}
	return nil
}
