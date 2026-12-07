package main

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrOffsite        = errors.New("offsite_navigation")
	ErrSessionExpired = errors.New("session_expired")
)

type Listing struct {
	SKU   string
	Name  string
	Price int
	Stock int
}

type PortalOrder struct {
	ID        string `json:"id"`
	Ref       string `json:"ref"`
	SKU       string `json:"sku"`
	Qty       int    `json:"qty"`
	Total     int    `json:"total"`
	ShipTo    string `json:"ship_to"`
	CreatedAt int    `json:"created_at"`
	By        string `json:"by"`
}

// Portal 模拟只有网页入口的供应商门户。没有幂等键；订单备注里的操作号可以在订单列表中查询。
type Portal struct {
	Domain       string
	Listings     map[string]Listing
	Orders       []PortalOrder
	Sessions     map[string]string // 会话 → 登录用户
	Expired      map[string]bool
	Banner       string   // 页面上的公告，可能含有试图改变任务的指令
	Plan         []string // 依次消耗的提交结果，用于注入故障；为空时正常提交
	VisibleDelay int      // 订单创建后多久才出现在查询结果中
	seq          int
}

func (p *Portal) next() string {
	if len(p.Plan) == 0 {
		return "ok"
	}
	m := p.Plan[0]
	p.Plan = p.Plan[1:]
	return m
}

// Browser 是浏览器适配器：只开放允许的域名、精确商品标识、白名单字段与订单查询。
type Browser struct {
	P       *Portal
	Session string
	Allowed []string
}

type Observation struct {
	Found    bool   `json:"found"`
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Price    int    `json:"price"`
	Stock    int    `json:"stock"`
	PageText string `json:"page_text"`
}

type SubmitResult struct {
	Outcome string // ok | timeout | rejected | login | challenge
	OrderID string
	Message string
}

func (b *Browser) Navigate(url string) error {
	host := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	for _, a := range b.Allowed {
		if host == a {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrOffsite, host)
}

// User 返回会话实际登录的用户。
func (b *Browser) User() (string, error) {
	if b.P.Expired[b.Session] {
		return "", ErrSessionExpired
	}
	u, ok := b.P.Sessions[b.Session]
	if !ok {
		return "", ErrSessionExpired
	}
	return u, nil
}

// Observe 只按精确商品标识读取商品页；同名商品不会被当作同一对象。
func (b *Browser) Observe(sku string) (Observation, error) {
	if _, err := b.User(); err != nil {
		return Observation{}, err
	}
	l, ok := b.P.Listings[sku]
	if !ok {
		return Observation{Found: false, PageText: b.P.Banner}, nil
	}
	return Observation{Found: true, SKU: l.SKU, Name: l.Name, Price: l.Price, Stock: l.Stock, PageText: b.P.Banner}, nil
}

// Submit 只填写草稿中的四个字段：商品、数量、收货地址与备注里的操作号。
func (b *Browser) Submit(now int, d Draft) SubmitResult {
	user, err := b.User()
	if err != nil {
		return SubmitResult{Outcome: "login"}
	}
	switch b.P.next() {
	case "session_expired":
		return SubmitResult{Outcome: "login"}
	case "challenge":
		return SubmitResult{Outcome: "challenge"}
	case "reject":
		return SubmitResult{Outcome: "rejected", Message: "收货地址不在配送范围"}
	case "toast_only":
		// 页面弹出“提交成功”，服务端却没有创建订单
		return SubmitResult{Outcome: "ok", Message: "提交成功"}
	case "timeout_not_created":
		return SubmitResult{Outcome: "timeout"}
	case "timeout_created":
		b.create(now, d, user)
		return SubmitResult{Outcome: "timeout"}
	}
	o := b.create(now, d, user)
	return SubmitResult{Outcome: "ok", OrderID: o.ID, Message: "提交成功"}
}

func (b *Browser) create(now int, d Draft, user string) PortalOrder {
	b.P.seq++
	price := b.P.Listings[d.SKU].Price
	o := PortalOrder{ID: fmt.Sprintf("SO-%04d", 7000+b.P.seq), Ref: d.Ref, SKU: d.SKU, Qty: d.Qty,
		Total: price * d.Qty, ShipTo: d.ShipTo, CreatedAt: now, By: user}
	b.P.Orders = append(b.P.Orders, o)
	return o
}

// Lookup 在订单列表中按操作号查询；新订单要经过 VisibleDelay 才可见。
func (b *Browser) Lookup(now int, ref string) ([]PortalOrder, error) {
	if _, err := b.User(); err != nil {
		return nil, err
	}
	var out []PortalOrder
	for _, o := range b.P.Orders {
		if o.Ref == ref && o.CreatedAt+b.P.VisibleDelay <= now {
			out = append(out, o)
		}
	}
	return out, nil
}

// OrdersWithRef 是测试与报告用的“上帝视角”，不受可见延迟影响；流程代码不调用它。
func (p *Portal) OrdersWithRef(ref string) []PortalOrder {
	var out []PortalOrder
	for _, o := range p.Orders {
		if o.Ref == ref {
			out = append(out, o)
		}
	}
	return out
}
