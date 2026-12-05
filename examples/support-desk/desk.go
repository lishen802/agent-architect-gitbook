package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Intent 是模型提出的结构化提议。路由、权限、引用和提交都要经过系统校验。
type Intent struct {
	Kind       string  `json:"kind"` // knowledge | record | action | handoff
	Question   string  `json:"question"`
	Product    string  `json:"product,omitempty"`
	Version    string  `json:"version,omitempty"`
	OrderID    string  `json:"order_id,omitempty"`
	ToPlan     string  `json:"to_plan,omitempty"`
	Claims     []Claim `json:"claims,omitempty"`
	Confirm    string  `json:"confirm,omitempty"` // 必须等于当前草稿的确认令牌
	WantHuman  bool    `json:"want_human,omitempty"`
	Hypothesis string  `json:"hypothesis,omitempty"` // 模型假设，转人工时单独标注
}

type Claim struct {
	Fact string `json:"fact"`
}

// Session 是显式会话状态，由应用维护，不靠模型记忆。
type Session struct {
	Product string   `json:"product,omitempty"`
	Version string   `json:"version,omitempty"`
	OrderID string   `json:"order_id,omitempty"`
	Draft   *Draft   `json:"draft,omitempty"`
	Handoff *Packet  `json:"handoff,omitempty"`
	Tried   []string `json:"tried,omitempty"`
}

type Draft struct {
	ID        string `json:"id"`
	Version   int    `json:"version"`
	OrderID   string `json:"order_id"`
	FromPlan  string `json:"from_plan"`
	ToPlan    string `json:"to_plan"`
	Effective string `json:"effective"`
	Token     string `json:"token"`
	Submitted bool   `json:"submitted,omitempty"`
}

type Packet struct {
	Reason       string   `json:"reason"`
	UserSaid     string   `json:"user_said"`
	Observations []string `json:"observations"`
	Hypotheses   []string `json:"hypotheses,omitempty"`
	Tried        []string `json:"tried,omitempty"`
	Assignee     string   `json:"assignee"`
}

type Answer struct {
	Outcome   string            `json:"outcome"` // answered | clarify | denied | invalid | insufficient | pending_confirm | submitted | handed_off
	Reason    string            `json:"reason,omitempty"`
	Question  string            `json:"question,omitempty"`
	Options   []string          `json:"options,omitempty"`
	Kind      string            `json:"kind,omitempty"`
	Text      string            `json:"text,omitempty"`
	Sources   []string          `json:"sources,omitempty"`
	Facts     []string          `json:"facts,omitempty"`
	Record    map[string]string `json:"record,omitempty"`
	Draft     *Draft            `json:"draft,omitempty"`
	Handoff   *Packet           `json:"handoff,omitempty"`
	Notes     []string          `json:"notes,omitempty"`
	Retrieved []string          `json:"retrieved,omitempty"`
}

var (
	ErrBadKind    = errors.New("unknown_kind")
	ErrForbidden  = errors.New("forbidden")
	ErrNeedAuth   = errors.New("unauthenticated")
	ErrNoOrder    = errors.New("order_not_found")
	ErrClosed     = errors.New("order_closed")
	ErrBadPlan    = errors.New("bad_plan")
	ErrNoDraft    = errors.New("no_draft")
	ErrStaleToken = errors.New("stale_confirmation")
	ErrAlready    = errors.New("already_submitted")
	ErrHandedOff  = errors.New("already_handed_off")
	ErrBadClaim   = errors.New("unsupported_claim")
	ErrBadProduct = errors.New("unknown_product")
)

type Clarify struct {
	Question string
	Options  []string
}

func (c *Clarify) Error() string { return "clarify: " + c.Question }

type Store struct {
	Orders map[string]Order
	Seq    int
}

func NewStore() *Store {
	m := map[string]Order{}
	for k, v := range Orders {
		m[k] = v
	}
	return &Store{Orders: m}
}

func (s *Store) NextID(prefix string) string {
	s.Seq++
	return fmt.Sprintf("%s-%d", prefix, s.Seq)
}

// Ask 是一次完整的问询：系统校验后按职责执行，不让模型直接调用业务接口或宣布成功。
func Ask(in Intent, who Principal, sess *Session, store *Store) Answer {
	if sess.Handoff != nil {
		return Answer{Outcome: "handed_off", Reason: ErrHandedOff.Error(), Handoff: sess.Handoff,
			Notes: []string{"人工已接手，机器人不再继续处理"}}
	}
	if in.WantHuman || in.Kind == "handoff" {
		return doHandoff(in, who, sess, "user_request")
	}
	switch in.Kind {
	case "knowledge":
		return doKnowledge(in, who, sess)
	case "record":
		return doRecord(in, who, sess, store)
	case "action":
		return doAction(in, who, sess, store)
	default:
		return Answer{Outcome: "invalid", Reason: ErrBadKind.Error()}
	}
}

func doKnowledge(in Intent, who Principal, sess *Session) Answer {
	product, version, err := resolveScope(in, who, sess)
	if err != nil {
		return refusal(err)
	}
	hits := Retrieve(in.Question, who, product, version)
	a := knowledgeFromHits(in, hits)
	if a.Outcome == "answered" && version != "" {
		a.Notes = append(a.Notes, "回答范围：产品 "+product+"，版本 "+version)
	}
	if a.Outcome == "answered" && product != "" {
		sess.Product, sess.Version = product, version
	}
	return a
}

func doRecord(in Intent, who Principal, sess *Session, store *Store) Answer {
	if !who.Authenticated() {
		return Answer{Outcome: "denied", Reason: ErrNeedAuth.Error()}
	}
	id, err := resolveOrder(in, who, sess, store)
	if err != nil {
		return refusal(err)
	}
	o := store.Orders[id]
	// 记录只来自业务存储，不查文档。
	sess.OrderID, sess.Product, sess.Version = o.ID, o.Product, o.Version
	rec := map[string]string{
		"order_id": o.ID, "product": o.Product, "version": o.Version,
		"plan": Plans[o.Plan].Title, "expires": o.Expires, "status": o.Status,
	}
	text := fmt.Sprintf("订单 %s 为%s，%s，到期日 %s。", o.ID, rec["plan"], statusText(o.Status), o.Expires)
	notes := []string{"数据来自业务记录，不是文档检索"}
	if o.Status == "closed" {
		notes = append(notes, "该订单已关闭")
	}
	return Answer{Outcome: "answered", Kind: "record", Text: text, Record: rec, Notes: notes}
}

func doAction(in Intent, who Principal, sess *Session, store *Store) Answer {
	if who.Role != "customer" {
		if !who.Authenticated() {
			return Answer{Outcome: "denied", Reason: ErrNeedAuth.Error()}
		}
		return Answer{Outcome: "denied", Reason: ErrForbidden.Error() + ": employee_cannot_submit"}
	}
	id, err := resolveOrder(in, who, sess, store)
	if err != nil {
		return refusal(err)
	}
	o := store.Orders[id]
	if o.Status != "active" {
		return Answer{Outcome: "invalid", Reason: ErrClosed.Error()}
	}
	if in.ToPlan == "" && sess.Draft == nil {
		return Answer{Outcome: "invalid", Reason: ErrBadPlan.Error() + ": missing"}
	}
	if in.ToPlan != "" {
		if _, ok := Plans[in.ToPlan]; !ok {
			return Answer{Outcome: "invalid", Reason: ErrBadPlan.Error() + ": " + in.ToPlan}
		}
		if in.ToPlan == o.Plan {
			return Answer{Outcome: "invalid", Reason: ErrBadPlan.Error() + ": same_plan"}
		}
		ver := 1
		did := store.NextID("dr")
		if sess.Draft != nil && sess.Draft.OrderID == o.ID && !sess.Draft.Submitted {
			ver = sess.Draft.Version + 1
			did = sess.Draft.ID
		}
		sess.Draft = &Draft{
			ID: did, Version: ver, OrderID: o.ID,
			FromPlan: o.Plan, ToPlan: in.ToPlan, Effective: nextMonthStart(Today),
			Token: store.NextID("cfm"),
		}
		sess.OrderID, sess.Product, sess.Version = o.ID, o.Product, o.Version
		d := *sess.Draft
		return Answer{Outcome: "pending_confirm", Kind: "action", Draft: &d,
			Text: fmt.Sprintf("将把订单 %s 从%s改为%s，于 %s 生效。确认后才会提交。",
				o.ID, Plans[o.Plan].Title, Plans[in.ToPlan].Title, d.Effective),
			Notes: []string{"确认令牌绑定这一份草稿版本"}}
	}
	// 提交：确认令牌必须与当前草稿一致
	if sess.Draft == nil {
		return Answer{Outcome: "invalid", Reason: ErrNoDraft.Error()}
	}
	d := sess.Draft
	if d.Submitted {
		return Answer{Outcome: "invalid", Reason: ErrAlready.Error()}
	}
	if in.Confirm != d.Token {
		return Answer{Outcome: "invalid", Reason: ErrStaleToken.Error()}
	}
	cur := store.Orders[d.OrderID]
	if cur.Status != "active" || cur.Plan != d.FromPlan {
		return Answer{Outcome: "invalid", Reason: "conditions_changed"}
	}
	cur.Plan = d.ToPlan
	store.Orders[d.OrderID] = cur
	d.Submitted = true
	sess.Draft = d
	cp := *d
	return Answer{Outcome: "submitted", Kind: "action", Draft: &cp,
		Text:   fmt.Sprintf("已提交：订单 %s 将于 %s 起为%s。", cur.ID, d.Effective, Plans[cur.Plan].Title),
		Record: map[string]string{"order_id": cur.ID, "plan": Plans[cur.Plan].Title, "effective": d.Effective, "status": cur.Status},
		Notes:  []string{"结果按业务记录核对，不是按模型声明"}}
}

func doHandoff(in Intent, who Principal, sess *Session, reason string) Answer {
	obs := []string{"用户：" + who.Name + "（" + who.Role + "）"}
	if sess.Product != "" {
		obs = append(obs, "已确认产品 "+sess.Product+" "+sess.Version)
	}
	if sess.OrderID != "" {
		obs = append(obs, "已确认订单 "+sess.OrderID)
	}
	if sess.Draft != nil {
		obs = append(obs, fmt.Sprintf("有未提交草稿 %s v%d", sess.Draft.ID, sess.Draft.Version))
	}
	var hyp []string
	if in.Hypothesis != "" {
		hyp = append(hyp, in.Hypothesis)
	}
	p := &Packet{Reason: reason, UserSaid: in.Question, Observations: obs, Hypotheses: hyp, Tried: append([]string{}, sess.Tried...), Assignee: "human-queue"}
	sess.Handoff = p
	return Answer{Outcome: "handed_off", Kind: "handoff", Handoff: p, Text: "已转交人工处理。"}
}

func resolveScope(in Intent, who Principal, sess *Session) (string, string, error) {
	product := first(in.Product, sess.Product)
	if product == "" {
		// 客户若只有一种在用产品，采用订单上的产品并在回答中注明
		if who.Role == "customer" {
			seen := map[string]string{}
			for _, id := range who.Orders {
				if o, ok := Orders[id]; ok && o.Status == "active" {
					seen[o.Product] = o.Version
				}
			}
			if len(seen) == 1 {
				for p, v := range seen {
					return p, first(in.Version, sess.Version, v), nil
				}
			}
			return "", "", &Clarify{Question: "请确认产品", Options: knownProducts()}
		}
		if who.Role == "employee" {
			// 不绑定产品时只检索未标注产品的通用政策，见 Retrieve
			return "", first(in.Version, sess.Version), nil
		}
		// 访客在产品无法确定时先列出可选项，不得带着空范围去检索
		return "", "", &Clarify{Question: "请确认产品", Options: knownProducts()}
	}
	if !productKnown(product) {
		return "", "", fmt.Errorf("%w: %s", ErrBadProduct, product)
	}
	version := first(in.Version, sess.Version)
	if version == "" && who.Role == "customer" {
		var vs []string
		for _, id := range who.Orders {
			if o, ok := Orders[id]; ok && o.Status == "active" && o.Product == product {
				vs = appendUnique(vs, o.Version)
			}
		}
		if len(vs) == 1 {
			version = vs[0]
		}
	}
	vers := versionsFor(product)
	if version == "" && len(vers) > 0 {
		return product, "", &Clarify{Question: "请确认产品版本", Options: vers}
	}
	return product, version, nil
}

func resolveOrder(in Intent, who Principal, sess *Session, store *Store) (string, error) {
	id := in.OrderID
	if id == "" {
		id = sess.OrderID
	}
	if id == "" {
		var active []string
		for _, oid := range who.Orders {
			if o, ok := store.Orders[oid]; ok && o.Status == "active" {
				active = append(active, oid)
			}
		}
		if len(active) == 1 {
			return active[0], nil
		}
		if len(active) == 0 {
			return "", ErrNoOrder
		}
		return "", &Clarify{Question: "请确认要查询的订单", Options: active}
	}
	o, ok := store.Orders[id]
	if !ok {
		return "", ErrNoOrder
	}
	if !who.Owns(id) {
		return "", fmt.Errorf("%w: order", ErrForbidden)
	}
	_ = o
	return id, nil
}

// Retrieve 按关键词重叠召回，先按权限、产品、版本过滤，再排序。
func Retrieve(q string, who Principal, product, version string) []Doc {
	var hits []Doc
	for _, d := range Docs {
		if d.Access == "internal" && !who.Internal {
			continue
		}
		if product == "" && d.Product != "" {
			continue
		}
		if d.Product != "" && product != "" && d.Product != product {
			continue
		}
		if d.Version != "" && version != "" && d.Version != version {
			continue
		}
		score := 0
		ql := []rune(q)
		_ = ql
		for _, k := range d.Keywords {
			if strings.Contains(q, k) {
				score++
			}
		}
		if score == 0 {
			continue
		}
		hits = append(hits, d)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].ID < hits[j].ID })
	return hits
}

func refusal(err error) Answer {
	if c, ok := err.(*Clarify); ok {
		return Answer{Outcome: "clarify", Question: c.Question, Options: c.Options}
	}
	a := Answer{Reason: err.Error()}
	if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNeedAuth) {
		a.Outcome = "denied"
	} else {
		a.Outcome = "invalid"
	}
	return a
}

func first(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func appendUnique(xs []string, x string) []string {
	for _, v := range xs {
		if v == x {
			return xs
		}
	}
	return append(xs, x)
}

func statusText(s string) string {
	if s == "closed" {
		return "已关闭"
	}
	return "有效"
}

func nextMonthStart(day string) string {
	var y, m, d int
	fmt.Sscanf(day, "%d-%d-%d", &y, &m, &d)
	m++
	if m == 13 {
		y++
		m = 1
	}
	return fmt.Sprintf("%04d-%02d-01", y, m)
}

// Reconcile 用于提交结果不明：先查业务记录，已变更则记为已提交；仍是原套餐且订单有效则可用同一令牌重试；无法判断时转人工。
func Reconcile(sess *Session, store *Store) Answer {
	if sess.Handoff != nil {
		return Answer{Outcome: "handed_off", Handoff: sess.Handoff}
	}
	if sess.Draft == nil {
		return Answer{Outcome: "invalid", Reason: ErrNoDraft.Error()}
	}
	d := sess.Draft
	cur, ok := store.Orders[d.OrderID]
	if !ok {
		return doHandoff(Intent{Question: "提交结果不明"}, Principal{}, sess, "submit_unknown")
	}
	if cur.Plan == d.ToPlan {
		d.Submitted = true
		sess.Draft = d
		cp := *d
		return Answer{Outcome: "submitted", Kind: "action", Draft: &cp,
			Text:   fmt.Sprintf("核对后确认：订单 %s 已为%s，于 %s 生效。", cur.ID, Plans[cur.Plan].Title, d.Effective),
			Record: map[string]string{"order_id": cur.ID, "plan": Plans[cur.Plan].Title, "effective": d.Effective},
			Notes:  []string{"超时后按业务记录核对，没有重复提交"}}
	}
	if cur.Plan == d.FromPlan && cur.Status == "active" {
		cp := *d
		return Answer{Outcome: "pending_confirm", Kind: "action", Draft: &cp,
			Notes: []string{"记录仍是原套餐，可用同一确认令牌重试"}}
	}
	return doHandoff(Intent{Question: "提交结果不明"}, Principal{Name: cur.Owner, Role: "customer", Orders: []string{cur.ID}}, sess, "submit_unknown")
}

func knownProducts() []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range Docs {
		if d.Product != "" && !seen[d.Product] {
			seen[d.Product] = true
			out = append(out, d.Product)
		}
	}
	sort.Strings(out)
	return out
}

func productKnown(p string) bool {
	for _, name := range knownProducts() {
		if name == p {
			return true
		}
	}
	return false
}

func versionsFor(product string) []string {
	var out []string
	for _, d := range Docs {
		if d.Product == product && d.Version != "" {
			out = appendUnique(out, d.Version)
		}
	}
	sort.Strings(out)
	return out
}

// citedScopeConflict 报告引用是否跨越了不同产品或不同版本。
func citedScopeConflict(claims []Claim) bool {
	products, versions := map[string]bool{}, map[string]bool{}
	for _, c := range claims {
		_, doc, ok := FactByID(c.Fact)
		if !ok {
			continue
		}
		if doc.Product != "" {
			products[doc.Product] = true
		}
		if doc.Version != "" {
			versions[doc.Version] = true
		}
	}
	return len(products) > 1 || len(versions) > 1
}

// knowledgeFromHits 在已经给定的检索集上做引用校验，供测试覆盖“异源事实不得同答”。
func knowledgeFromHits(in Intent, hits []Doc) Answer {
	ids := make([]string, 0, len(hits))
	allowed := map[string]Fact{}
	for _, d := range hits {
		ids = append(ids, d.ID)
		for _, f := range d.Facts {
			allowed[f.ID] = f
		}
	}
	if len(in.Claims) == 0 {
		if len(allowed) == 0 {
			return Answer{Outcome: "insufficient", Kind: "knowledge", Retrieved: ids,
				Notes: []string{"没有找到适用依据，不能据此给出确定的政策结论"}}
		}
		return Answer{Outcome: "insufficient", Kind: "knowledge", Retrieved: ids,
			Notes: []string{"已检索到材料，但回答没有引用适用事实"}}
	}
	if citedScopeConflict(in.Claims) {
		return Answer{Outcome: "invalid", Kind: "knowledge", Reason: ErrBadClaim.Error() + ": conflicting_scope", Retrieved: ids}
	}
	var texts, sources, factIDs []string
	seenSrc := map[string]bool{}
	for _, c := range in.Claims {
		f, ok := allowed[c.Fact]
		if !ok {
			return Answer{Outcome: "invalid", Kind: "knowledge", Reason: ErrBadClaim.Error() + ": " + c.Fact, Retrieved: ids}
		}
		factIDs = append(factIDs, f.ID)
		texts = append(texts, f.Text)
		_, doc, _ := FactByID(f.ID)
		if !seenSrc[doc.ID] {
			sources = append(sources, doc.Title+"（"+doc.ID+"）")
			seenSrc[doc.ID] = true
		}
	}
	return Answer{Outcome: "answered", Kind: "knowledge", Text: strings.Join(texts, "。") + "。",
		Sources: sources, Facts: factIDs, Retrieved: ids}
}
