package main

import "errors"

var (
	ErrBudget   = errors.New("budget_insufficient")
	ErrKeyReuse = errors.New("idempotency_key_reused_with_different_params")
)

type Reservation struct {
	ID       string
	Key      string
	Project  string
	Amount   int
	Released bool
}

// BudgetAPI 是内部预算接口：预占带幂等键。同键同参数返回同一笔预占，同键不同参数报错。
type BudgetAPI struct {
	Remaining map[string]int
	ByKey     map[string]*Reservation
	Writes    int // 实际扣减次数，用于检查重试没有重复扣减
}

func NewBudgetAPI(r map[string]int) *BudgetAPI {
	return &BudgetAPI{Remaining: r, ByKey: map[string]*Reservation{}}
}

func (b *BudgetAPI) Reserve(key, project string, amount int) (string, error) {
	if r, ok := b.ByKey[key]; ok {
		if r.Project != project || r.Amount != amount {
			return "", ErrKeyReuse
		}
		return r.ID, nil
	}
	if b.Remaining[project] < amount {
		return "", ErrBudget
	}
	b.Remaining[project] -= amount
	b.Writes++
	r := &Reservation{ID: "RSV-" + key, Key: key, Project: project, Amount: amount}
	b.ByKey[key] = r
	return r.ID, nil
}

// Release 释放预占，是一个新的业务动作；重复释放不会重复加回。
func (b *BudgetAPI) Release(key string) bool {
	r, ok := b.ByKey[key]
	if !ok || r.Released {
		return false
	}
	r.Released = true
	b.Remaining[r.Project] += r.Amount
	return true
}

func (b *BudgetAPI) Active(key string) bool {
	r, ok := b.ByKey[key]
	return ok && !r.Released
}
