package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// 任务状态。提交前的状态都可以安全取消；进入 submitting 之后，外部效果可能已经发生。
const (
	StClarify    = "clarify"
	StDenied     = "denied"
	StInvalid    = "invalid"
	StBlocked    = "blocked"
	StAwaiting   = "awaiting_approval"
	StApproved   = "approved"
	StReapproval = "needs_reapproval"
	StSubmitting = "submitting"
	StUnknown    = "submit_unknown"
	StCompleted  = "completed"
	StFailed     = "failed"
	StHandedOff  = "handed_off"
	StCancelled  = "cancelled"
	StCancelReq  = "cancel_requested"
)

// Proposal 是模型从自然语言中抽取的采购字段，只是提议。
type Proposal struct {
	SKU     string `json:"sku,omitempty"`
	Name    string `json:"name,omitempty"`
	Qty     int    `json:"qty"`
	Project string `json:"project"`
	ShipTo  string `json:"ship_to"`
}

type Draft struct {
	ID        string `json:"id"`
	Version   int    `json:"version"`
	Requester string `json:"requester"`
	Project   string `json:"project"`
	Supplier  string `json:"supplier"`
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	UnitPrice int    `json:"unit_price"`
	Total     int    `json:"total"`
	ShipTo    string `json:"ship_to"`
	Ref       string `json:"ref"` // 操作号：写入预算预占的幂等键和门户订单备注
}

// Digest 是批准绑定的内容摘要；任一字段变化都会让批准失效。
func (d Draft) Digest() string {
	return fmt.Sprintf("%s|v%d|%s|%s|%s|%d|%d|%d|%s", d.ID, d.Version, d.Requester, d.Supplier, d.SKU, d.Qty, d.UnitPrice, d.Total, d.ShipTo)
}

type Approval struct {
	DraftID   string `json:"draft_id"`
	Version   int    `json:"version"`
	Digest    string `json:"digest"`
	Approver  string `json:"approver"`
	ExpiresAt int    `json:"expires_at"`
}

type Event struct {
	At    int    `json:"at"`
	State string `json:"state"`
	Note  string `json:"note,omitempty"`
}

type Task struct {
	ID          string    `json:"id"`
	State       string    `json:"state"`
	Reason      string    `json:"reason,omitempty"`
	Options     []string  `json:"options,omitempty"`
	Draft       *Draft    `json:"draft,omitempty"`
	Approval    *Approval `json:"approval,omitempty"`
	OrderID     string    `json:"order_id,omitempty"`
	Submits     int       `json:"submits,omitempty"`
	SubmittedAt int       `json:"submitted_at,omitempty"`
	Notes       []string  `json:"notes,omitempty"`
	Log         []Event   `json:"log"`
}

type Env struct {
	Now      int
	Catalog  map[string]Item
	Users    map[string]User
	ShipTo   map[string][]string
	Budget   *BudgetAPI
	Portal   *Portal
	Sessions map[string]string // 任务用户 → 该用户自己的门户会话
	Store    map[string][]byte // 持久化的任务记录；进程退出后只剩它
	// CrashAfterSubmit 模拟提交请求发出后、结果写回前进程退出。
	CrashAfterSubmit bool
	seq              int
}

func (e *Env) set(t *Task, state, note string) {
	t.State = state
	t.Log = append(t.Log, Event{At: e.Now, State: state, Note: note})
	if note != "" {
		t.Notes = append(t.Notes, note)
	}
	e.persist(t)
}

func (e *Env) stop(t *Task, state, reason string) *Task {
	t.Reason = reason
	e.set(t, state, "")
	return t
}

func (e *Env) persist(t *Task) {
	b, _ := json.Marshal(t)
	e.Store[t.ID] = b
}

// Resume 只从持久化记录恢复任务。中断在 submitting 的任务一律先对账，不直接重新提交。
func (e *Env) Resume(id string) *Task {
	var t Task
	if err := json.Unmarshal(e.Store[id], &t); err != nil {
		return nil
	}
	if t.State == StSubmitting {
		e.set(&t, StUnknown, "恢复时发现提交中断，先按操作号对账")
	}
	return &t
}

func (e *Env) browserFor(user string) *Browser {
	return &Browser{P: e.Portal, Session: e.Sessions[user], Allowed: []string{e.Portal.Domain}}
}

func (e *Env) shipToAllowed(project, addr string) bool {
	for _, a := range e.ShipTo[project] {
		if a == addr {
			return true
		}
	}
	return false
}

func (e *Env) resolveItem(p Proposal) (Item, []string, string) {
	if p.SKU != "" {
		it, ok := e.Catalog[p.SKU]
		if !ok {
			return Item{}, nil, "unknown_sku"
		}
		return it, nil, ""
	}
	var hits []string
	for sku, it := range e.Catalog {
		if p.Name != "" && strings.HasPrefix(it.Name, p.Name) {
			hits = append(hits, sku)
		}
	}
	sort.Strings(hits)
	switch len(hits) {
	case 0:
		return Item{}, nil, "unknown_item"
	case 1:
		return e.Catalog[hits[0]], nil, ""
	}
	return Item{}, hits, "ambiguous_item"
}

// Prepare 把模型提议变成待批准草稿。这一步只读外部系统，只写本应用的记录。
func (e *Env) Prepare(requester string, p Proposal) *Task {
	e.seq++
	t := &Task{ID: fmt.Sprintf("T-%03d", e.seq)}
	u, ok := e.Users[requester]
	if !ok || !u.member(p.Project) {
		return e.stop(t, StDenied, "not_project_member")
	}
	it, opts, why := e.resolveItem(p)
	if why == "ambiguous_item" {
		t.Options = opts
		return e.stop(t, StClarify, why)
	}
	if why != "" {
		return e.stop(t, StInvalid, why)
	}
	if p.Qty < 1 || p.Qty > it.MaxQty {
		return e.stop(t, StInvalid, "qty_out_of_range")
	}
	if !e.shipToAllowed(p.Project, p.ShipTo) {
		return e.stop(t, StInvalid, "ship_to_not_allowed")
	}
	obs, err := e.browserFor(requester).Observe(it.SKU)
	if err != nil {
		return e.stop(t, StHandedOff, "login_required")
	}
	if !obs.Found {
		return e.stop(t, StBlocked, "listing_missing")
	}
	total := obs.Price * p.Qty
	if e.Budget.Remaining[p.Project] < total {
		return e.stop(t, StBlocked, "budget_insufficient")
	}
	t.Draft = &Draft{ID: "D-" + t.ID, Version: 1, Requester: requester, Project: p.Project, Supplier: it.Supplier,
		SKU: it.SKU, Name: it.Name, Qty: p.Qty, UnitPrice: obs.Price, Total: total, ShipTo: p.ShipTo, Ref: "PO-" + t.ID}
	e.set(t, StAwaiting, fmt.Sprintf("草稿 v1：%s × %d，单价 %d，合计 %d", it.Name, p.Qty, obs.Price, total))
	return t
}

// Revise 接受新的提议（例如模型根据页面内容建议改地址或数量），同样经过系统校验；成功后版本加一，需要重新批准。
func (e *Env) Revise(t *Task, p Proposal) *Task {
	switch t.State {
	case StAwaiting, StApproved, StReapproval:
	default:
		t.Reason = "not_revisable"
		return t
	}
	d := *t.Draft
	it := e.Catalog[d.SKU]
	if p.Qty < 1 || p.Qty > it.MaxQty {
		t.Reason = "qty_out_of_range"
		return t
	}
	if !e.shipToAllowed(d.Project, p.ShipTo) {
		t.Reason = "ship_to_not_allowed"
		return t
	}
	d.Qty, d.ShipTo = p.Qty, p.ShipTo
	d.Total = d.UnitPrice * d.Qty
	d.Version++
	t.Draft = &d
	t.Reason = ""
	e.set(t, StAwaiting, fmt.Sprintf("草稿更新为 v%d，需要重新批准", d.Version))
	return t
}

// Approve 记录一次绑定具体草稿版本与内容摘要的批准。
func (e *Env) Approve(t *Task, approver string) *Task {
	if t.State != StAwaiting && t.State != StReapproval {
		t.Reason = "not_awaiting_approval"
		return t
	}
	d := t.Draft
	if approver == d.Requester {
		t.Reason = "self_approval"
		return t
	}
	u, ok := e.Users[approver]
	if !ok || !u.member(d.Project) || u.ApprovalLimit < d.Total {
		t.Reason = "approver_not_authorized"
		return t
	}
	t.Reason = ""
	t.Approval = &Approval{DraftID: d.ID, Version: d.Version, Digest: d.Digest(), Approver: approver, ExpiresAt: e.Now + ApprovalTTL}
	e.set(t, StApproved, fmt.Sprintf("%s 批准草稿 v%d，合计 %d", approver, d.Version, d.Total))
	return t
}

// Execute 执行前复核，预占预算，写入“提交中”，再经浏览器提交，最后按业务记录核验。
func (e *Env) Execute(t *Task) *Task {
	if t.State != StApproved {
		t.Reason = "not_approved"
		return t
	}
	d, a := t.Draft, t.Approval
	if a == nil || a.Digest != d.Digest() {
		return e.stop(t, StReapproval, "approval_mismatch")
	}
	if e.Now > a.ExpiresAt {
		return e.stop(t, StReapproval, "approval_expired")
	}
	b := e.browserFor(d.Requester)
	who, err := b.User()
	if err != nil {
		return e.stop(t, StHandedOff, "login_required")
	}
	if who != d.Requester {
		return e.stop(t, StDenied, "session_user_mismatch")
	}
	obs, _ := b.Observe(d.SKU)
	if !obs.Found {
		return e.stop(t, StBlocked, "listing_missing")
	}
	if obs.Stock < d.Qty {
		return e.stop(t, StBlocked, "out_of_stock")
	}
	if obs.Price != d.UnitPrice {
		nd := *d
		nd.UnitPrice, nd.Total, nd.Version = obs.Price, obs.Price*d.Qty, d.Version+1
		t.Draft = &nd
		t.Notes = append(t.Notes, fmt.Sprintf("执行前观察到单价 %d，批准时为 %d；草稿更新为 v%d，合计 %d", obs.Price, d.UnitPrice, nd.Version, nd.Total))
		return e.stop(t, StReapproval, "price_changed")
	}
	if _, err := e.Budget.Reserve(d.Ref, d.Project, d.Total); err != nil {
		return e.stop(t, StBlocked, err.Error())
	}
	return e.submit(t, b)
}

func (e *Env) submit(t *Task, b *Browser) *Task {
	d := t.Draft
	t.Submits++
	t.SubmittedAt = e.Now
	e.set(t, StSubmitting, fmt.Sprintf("第 %d 次提交，操作号 %s", t.Submits, d.Ref))
	res := b.Submit(e.Now, *d)
	if e.CrashAfterSubmit {
		e.CrashAfterSubmit = false
		t.Reason = "crashed"
		return t // 进程退出：内存中的结果丢失，只剩持久化的 submitting
	}
	switch res.Outcome {
	case "ok":
		return e.verify(t, b, res.Message)
	case "timeout":
		return e.stop(t, StUnknown, "submit_timeout")
	case "rejected":
		e.Budget.Release(d.Ref)
		t.Notes = append(t.Notes, "门户拒绝："+res.Message+"；已释放预算预占")
		return e.stop(t, StFailed, "portal_rejected")
	case "challenge":
		e.Budget.Release(d.Ref)
		return e.stop(t, StHandedOff, "access_challenge")
	}
	e.Budget.Release(d.Ref)
	return e.stop(t, StHandedOff, "login_required")
}

// verify 只认业务记录：按操作号查到唯一且内容一致的订单，才算完成。
func (e *Env) verify(t *Task, b *Browser, pageMsg string) *Task {
	d := t.Draft
	orders, err := b.Lookup(e.Now, d.Ref)
	if err != nil {
		return e.stop(t, StHandedOff, "login_required")
	}
	switch {
	case len(orders) > 1:
		return e.stop(t, StHandedOff, "duplicate_orders")
	case len(orders) == 1:
		o := orders[0]
		if o.SKU != d.SKU || o.Qty != d.Qty || o.ShipTo != d.ShipTo || o.Total != d.Total {
			return e.stop(t, StHandedOff, "order_mismatch")
		}
		t.OrderID = o.ID
		t.Reason = ""
		e.set(t, StCompleted, "业务记录中找到订单 "+o.ID)
		return t
	}
	if pageMsg != "" {
		t.Notes = append(t.Notes, "页面提示“"+pageMsg+"”，但订单列表中查不到该操作号")
	}
	return e.stop(t, StUnknown, "not_visible_yet")
}

// Reconcile 处理结果不明：先查；查询窗口内查不到就等待；窗口过后仍查不到，才用同一操作号重试一次。
func (e *Env) Reconcile(t *Task) *Task {
	if t.State != StUnknown {
		t.Reason = "not_unknown"
		return t
	}
	b := e.browserFor(t.Draft.Requester)
	orders, err := b.Lookup(e.Now, t.Draft.Ref)
	if err != nil {
		return e.stop(t, StHandedOff, "login_required")
	}
	if len(orders) > 0 {
		return e.verify(t, b, "")
	}
	if e.Now-t.SubmittedAt < SettleWindow {
		t.Reason = "within_settle_window"
		return t
	}
	if t.Submits >= MaxSubmits {
		return e.stop(t, StHandedOff, "unresolved_after_retry")
	}
	return e.submit(t, b)
}

// Cancel 提交前直接取消；进入提交之后只能登记取消请求，供应商侧的取消是新的业务动作。
func (e *Env) Cancel(t *Task) *Task {
	switch t.State {
	case StAwaiting, StApproved, StReapproval, StBlocked:
		// 预算预占发生在执行前复核之后、紧挨着提交，所以这些状态下没有需要释放的外部效果。
		e.set(t, StCancelled, "提交前取消，没有外部效果")
	case StSubmitting, StUnknown, StCompleted:
		e.set(t, StCancelReq, "已进入提交，取消需向供应商单独申请，可能产生费用")
	default:
		t.Reason = "not_cancellable"
	}
	return t
}
