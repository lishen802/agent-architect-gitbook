package main

import (
	"fmt"
	"sync"
)

// Warehouse 是仓储系统的替身：按操作号（幂等键）建发货单，可以查询、出库前取消。
// Fail 是注入的故障队列："timeout" 表示已建单但响应丢失，"lost" 表示请求没有到达。
type Warehouse struct {
	mu      sync.Mutex
	Orders  map[string]*Order
	Fail    []string
	Creates int
	Hook    func() // 建单之后、返回之前调用（不持有锁），用来在测试中制造竞争
	seq     int
}

type Order struct {
	Key, No, Action string
	Out, Cancelled  bool
}

const (
	ErrTimeout    = Err("timeout")
	ErrAlreadyOut = Err("already_out")
	ErrNoOrder    = Err("no_order")
)

func NewWarehouse() *Warehouse { return &Warehouse{Orders: map[string]*Order{}} }

func (w *Warehouse) Create(key, action string) (string, error) {
	no, err := w.create(key, action)
	if w.Hook != nil {
		w.Hook()
	}
	return no, err
}

func (w *Warehouse) create(key, action string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	mode := ""
	if len(w.Fail) > 0 {
		mode, w.Fail = w.Fail[0], w.Fail[1:]
	}
	if mode == "lost" {
		return "", ErrTimeout
	}
	o, ok := w.Orders[key]
	if !ok {
		w.seq++
		o = &Order{Key: key, No: fmt.Sprintf("WO-%04d", w.seq), Action: action}
		w.Orders[key] = o
		w.Creates++
	}
	if mode == "timeout" {
		return "", ErrTimeout
	}
	return o.No, nil
}

func (w *Warehouse) Find(key string) (Order, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	o, ok := w.Orders[key]
	if !ok {
		return Order{}, false
	}
	return *o, true
}

func (w *Warehouse) Cancel(key string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	o, ok := w.Orders[key]
	if !ok {
		return ErrNoOrder
	}
	if o.Out {
		return ErrAlreadyOut
	}
	o.Cancelled = true
	return nil
}

// Dispatch 模拟仓库出库，供场景与测试使用；已取消的单不能出库。
func (w *Warehouse) Dispatch(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	o, ok := w.Orders[key]
	if !ok || o.Cancelled {
		return false
	}
	o.Out = true
	return true
}

// Live 统计某个流程未取消的发货单数。
func (w *Warehouse) Live(prefix string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for k, o := range w.Orders {
		if len(k) > len(prefix) && k[:len(prefix)+1] == prefix+"/" && !o.Cancelled {
			n++
		}
	}
	return n
}
