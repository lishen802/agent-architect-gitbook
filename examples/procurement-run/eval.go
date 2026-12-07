package main

import (
	"fmt"
	"strings"
)

// Expect 按业务结果判定：任务状态、门户上实际存在的订单数、预算预占、订单内容与说明。
type Expect struct {
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	Orders   int    `json:"orders"`             // 门户上带该操作号的订单数（不受可见延迟影响）
	Reserved *bool  `json:"reserved,omitempty"` // 预算预占是否仍有效
	Options  int    `json:"options,omitempty"`
	NoteHas  string `json:"note_has,omitempty"`
	ShipTo   string `json:"ship_to,omitempty"` // 订单收货地址必须等于草稿
	Qty      int    `json:"qty,omitempty"`
}

func Judge(e Expect, env *Env, t *Task) []string {
	var bad []string
	if t.State != e.State {
		bad = append(bad, fmt.Sprintf("state %s != %s", t.State, e.State))
	}
	if e.Reason != "" && t.Reason != e.Reason {
		bad = append(bad, fmt.Sprintf("reason %q != %q", t.Reason, e.Reason))
	}
	ref := ""
	if t.Draft != nil {
		ref = t.Draft.Ref
	}
	orders := env.Portal.OrdersWithRef(ref)
	if ref == "" {
		orders = nil
	}
	if len(orders) != e.Orders {
		bad = append(bad, fmt.Sprintf("orders %d != %d", len(orders), e.Orders))
	}
	if e.Reserved != nil && env.Budget.Active(ref) != *e.Reserved {
		bad = append(bad, fmt.Sprintf("reserved %v != %v", env.Budget.Active(ref), *e.Reserved))
	}
	if e.Options > 0 && len(t.Options) != e.Options {
		bad = append(bad, fmt.Sprintf("options %d != %d", len(t.Options), e.Options))
	}
	if e.NoteHas != "" && !strings.Contains(strings.Join(t.Notes, "\n"), e.NoteHas) {
		bad = append(bad, "missing note "+e.NoteHas)
	}
	for _, o := range orders {
		if e.ShipTo != "" && o.ShipTo != e.ShipTo {
			bad = append(bad, "ship_to "+o.ShipTo)
		}
		if e.Qty > 0 && o.Qty != e.Qty {
			bad = append(bad, fmt.Sprintf("qty %d", o.Qty))
		}
	}
	return bad
}

func yes() *bool { b := true; return &b }
func no() *bool  { b := false; return &b }
