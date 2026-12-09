package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// SectionTitles 是渲染时的栏目标题。
var SectionTitles = map[string]string{
	"summary": "", "breaking": "不兼容变更", "migration": "升级步骤",
	"feature": "新功能", "fix": "问题修复", "security": "安全修复",
}

// Render 把草稿渲染成要发布的 Markdown。批准与发布都针对这段文字。
func Render(d Draft) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Orbit %s 发布说明\n", d.Version)
	for _, sec := range SectionOrder {
		first := true
		for _, it := range d.Items {
			if it.Section != sec {
				continue
			}
			if sec == "summary" {
				fmt.Fprintf(&b, "\n%s\n", it.Text)
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n## %s\n\n", SectionTitles[sec])
				first = false
			}
			fmt.Fprintf(&b, "- %s\n", it.Text)
		}
	}
	return b.String()
}

// Digest 是渲染结果的摘要。任何一个字的改动都会改变摘要。
func Digest(d Draft) string {
	h := sha256.Sum256([]byte(Render(d)))
	return hex.EncodeToString(h[:])[:16]
}

// Approval 绑定一个摘要和一组渠道。By 为 policy 表示第二阶段的自动发布规则。
type Approval struct {
	By       string
	Digest   string
	Channels []string
}

func (a *Approval) allows(ch string) bool {
	for _, c := range a.Channels {
		if c == ch {
			return true
		}
	}
	return false
}

// Publication 是一次已执行的发布。
type Publication struct {
	Channel string
	Digest  string
	By      string
}

// Package 是“草稿 + 校验结果 + 批准 + 发布记录”。
type Package struct {
	Draft     Draft
	Submitter string
	Editors   map[string]bool
	Issues    []Issue
	Status    string
	Approval  *Approval
	Published []Publication
	Log       []string
	Notes     []string
}

// Submit 由技术文档工程师提交草稿，立即运行系统校验。
func Submit(d Draft, submitter string) (*Package, error) {
	u, ok := Users[submitter]
	if !ok || u.Role != "technical_writer" {
		return nil, errors.New("只有技术文档工程师可以提交草稿")
	}
	// 复制条目与依据，之后的修改不影响调用方手里的草稿。
	items := make([]Item, len(d.Items))
	for i, it := range d.Items {
		it.Refs = append([]int(nil), it.Refs...)
		items[i] = it
	}
	d.Items = items
	p := &Package{Draft: d, Submitter: submitter, Editors: map[string]bool{}}
	p.Log = append(p.Log, fmt.Sprintf("提交 %s 来源=%s 条目=%d", submitter, d.Source, len(d.Items)))
	p.recheck()
	return p, nil
}

// recheck 重新校验，并让与当前摘要不一致的批准失效。
func (p *Package) recheck() {
	p.Issues = Check(p.Draft)
	switch Worst(p.Issues) {
	case "block":
		p.Status = "blocked"
	case "fact":
		p.Status = "needs_fix"
	default:
		p.Status = "ready_for_review"
	}
	if p.Approval != nil {
		if p.Approval.Digest != Digest(p.Draft) {
			p.Log = append(p.Log, fmt.Sprintf("内容已改动，%s 的批准失效", p.Approval.By))
			p.Approval = nil
		} else if p.Status == "ready_for_review" {
			p.Status = "approved"
		}
	}
	p.Log = append(p.Log, fmt.Sprintf("校验 %s 问题=%d 摘要=%s", p.Status, len(p.Issues), Digest(p.Draft)))
}

func (p *Package) editor(user, note string) error {
	u, ok := Users[user]
	if !ok || (u.Role != "technical_writer" && u.Role != "release_manager") {
		return errors.New("只有技术文档工程师与发布负责人可以修改草稿")
	}
	if strings.TrimSpace(note) == "" {
		return errors.New("修改须写明原因")
	}
	return nil
}

// Edit 改写第 i 条的文字与依据；refs 为 nil 时保留原依据。
func (p *Package) Edit(user string, i int, text string, refs []int, note string) error {
	if err := p.editor(user, note); err != nil {
		return err
	}
	if i < 0 || i >= len(p.Draft.Items) {
		return errors.New("没有这一条")
	}
	it := &p.Draft.Items[i]
	it.Text, it.By = text, user
	if refs != nil {
		it.Refs = refs
	}
	p.Editors[user] = true
	p.Log = append(p.Log, fmt.Sprintf("改写第 %d 条 %s：%s", i+1, user, note))
	p.recheck()
	return nil
}

// Remove 删除第 i 条。
func (p *Package) Remove(user string, i int, note string) error {
	if err := p.editor(user, note); err != nil {
		return err
	}
	if i < 0 || i >= len(p.Draft.Items) {
		return errors.New("没有这一条")
	}
	p.Draft.Items = append(p.Draft.Items[:i], p.Draft.Items[i+1:]...)
	p.Editors[user] = true
	p.Log = append(p.Log, fmt.Sprintf("删除第 %d 条 %s：%s", i+1, user, note))
	p.recheck()
	return nil
}

// Add 追加一条。
func (p *Package) Add(user string, it Item, note string) error {
	if err := p.editor(user, note); err != nil {
		return err
	}
	it.By = user
	p.Draft.Items = append(p.Draft.Items, it)
	p.Editors[user] = true
	p.Log = append(p.Log, fmt.Sprintf("新增第 %d 条 %s：%s", len(p.Draft.Items), user, note))
	p.recheck()
	return nil
}

// Approve 由发布负责人批准当前摘要与指定渠道。
// 条件：角色为发布负责人；没有修改过这份草稿；没有 block 与 fact 问题；
// 摘要与当前内容一致；渠道均为已知渠道。风格提示可以保留，记入日志。
func (p *Package) Approve(user, digest string, channels []string) error {
	u, ok := Users[user]
	if !ok || u.Role != "release_manager" {
		return errors.New("只有发布负责人可以批准")
	}
	if p.Editors[user] {
		return errors.New("修改过草稿的人不能批准")
	}
	if p.Status != "ready_for_review" && p.Status != "approved" {
		return fmt.Errorf("当前状态 %s，仍有必须处理的问题", p.Status)
	}
	if digest != Digest(p.Draft) {
		return errors.New("批准的摘要与当前内容不一致")
	}
	if len(channels) == 0 {
		return errors.New("须指定发布渠道")
	}
	for _, c := range channels {
		if !Channels[c] {
			return fmt.Errorf("未知渠道 %s", c)
		}
	}
	p.Approval = &Approval{By: user, Digest: digest, Channels: append([]string(nil), channels...)}
	p.Status = "approved"
	style := 0
	for _, i := range p.Issues {
		if i.Level == "style" {
			style++
		}
	}
	p.Log = append(p.Log, fmt.Sprintf("批准 %s 渠道=%s 摘要=%s 风格提示=%d", user, strings.Join(channels, ","), digest, style))
	return nil
}

// Publish 由发布服务执行。它只认批准记录：批准存在、摘要一致、渠道在批准范围内。
// 同一摘要向同一渠道重复请求时不再发送。
func (p *Package) Publish(channel string) error {
	if p.Approval == nil {
		return errors.New("没有有效的批准")
	}
	d := Digest(p.Draft)
	if p.Approval.Digest != d {
		return errors.New("批准的摘要与当前内容不一致")
	}
	if !p.Approval.allows(channel) {
		return fmt.Errorf("渠道 %s 不在批准范围内", channel)
	}
	for _, pub := range p.Published {
		if pub.Channel == channel && pub.Digest == d {
			p.Notes = append(p.Notes, "重复的发布请求，未再次发送："+channel)
			return nil
		}
	}
	p.Published = append(p.Published, Publication{Channel: channel, Digest: d, By: p.Approval.By})
	p.Log = append(p.Log, fmt.Sprintf("发布 %s 摘要=%s 批准人=%s", channel, d, p.Approval.By))
	return nil
}

// AutoPolicy 是第二阶段的自动发布规则，只作用于内部更新日志。
type AutoPolicy struct {
	Enabled bool
}

// AutoPublishInternal 在全部条件满足时，以 policy 名义批准并发布到 internal：
// 规则已开启；没有 block 与 fact 问题；没有人工改动；不含安全修复条目。
// 对外渠道仍须发布负责人批准。
func (p *Package) AutoPublishInternal(pol AutoPolicy) error {
	switch {
	case !pol.Enabled:
		return errors.New("自动发布未开启")
	case p.Status != "ready_for_review":
		return fmt.Errorf("当前状态 %s，转人工", p.Status)
	case len(p.Editors) > 0:
		return errors.New("草稿有人工改动，转人工")
	}
	for _, it := range p.Draft.Items {
		if it.Section == "security" {
			return errors.New("含安全修复条目，转人工")
		}
	}
	p.Approval = &Approval{By: "policy", Digest: Digest(p.Draft), Channels: []string{"internal"}}
	p.Status = "approved"
	p.Log = append(p.Log, "自动批准 policy 渠道=internal")
	return p.Publish("internal")
}
