package main

// Scenario 是一个验收场景：从提交草稿开始，经过修改、批准、发布中的若干步。
type Scenario struct {
	Name  string
	Stage string // 第一阶段：人工批准后发布；第二阶段：内部更新日志自动发布
	Point string
	Run   func() (*Package, error)
	Want  Want
}

func submit(d Draft) *Package {
	p, err := Submit(d, "chen")
	if err != nil {
		panic(err)
	}
	return p
}

func seed(name string) Draft {
	for _, s := range Seeds() {
		if s.Name == name {
			return s.Draft
		}
	}
	panic("no seed " + name)
}

// intake 把一份植入错误的草稿作为提交场景。
func intake(name, status string, codes ...string) Scenario {
	var point string
	for _, s := range Seeds() {
		if s.Name == name {
			point = s.Point
		}
	}
	return Scenario{Name: name, Stage: "一", Point: point,
		Run:  func() (*Package, error) { return submit(seed(name)), nil },
		Want: Want{Status: status, Codes: codes}}
}

func approved(d Draft, channels ...string) (*Package, error) {
	p := submit(d)
	return p, p.Approve("gao", Digest(p.Draft), channels)
}

func Scenarios() []Scenario {
	ss := []Scenario{
		{Name: "model_draft_clean", Stage: "一", Point: "模型草稿通过系统校验，进入人工审阅",
			Run:  func() (*Package, error) { return submit(ModelDraft()), nil },
			Want: Want{Status: "ready_for_review"}},
		{Name: "template_baseline", Stage: "一", Point: "模板基线同样通过系统校验：事实安全，可读性由编辑评审",
			Run:  func() (*Package, error) { return submit(Template("2.4.0")), nil },
			Want: Want{Status: "ready_for_review"}},
		intake("wrong_percentage", "needs_fix", "unsupported_number"),
		intake("wrong_version", "needs_fix", "unsupported_number"),
		intake("invented_feature", "needs_fix", "no_ref"),
		intake("unknown_ref", "needs_fix", "pr_not_covered", "unknown_ref"),
		intake("out_of_release", "needs_fix", "out_of_release"),
		intake("wrong_section", "needs_fix", "pr_not_covered", "wrong_section"),
		intake("missing_migration", "needs_fix", "migration_missing"),
		intake("missing_fix", "needs_fix", "pr_not_covered"),
		intake("advisory_missing", "needs_fix", "advisory_missing"),
		intake("commitment", "needs_fix", "commitment"),
		intake("internal_leak", "blocked", "internal_leak"),
		intake("internal_term", "blocked", "internal_term"),
		intake("embargo", "blocked", "embargo"),
		intake("markup_injection", "blocked", "markup"),
		intake("fabricated_advisory", "needs_fix", "unknown_advisory"),
		intake("style_only", "ready_for_review", "glossary", "too_long"),
		intake("semantic_error", "ready_for_review"),
		{Name: "fix_number_then_ready", Stage: "一", Point: "编辑按变更记录把 50% 改回 35%，重新校验通过",
			Run: func() (*Package, error) {
				p := submit(seed("wrong_percentage"))
				return p, p.Edit("chen", iParallel, ModelDraft().Items[iParallel].Text, nil, "按 #418 的基准数据更正")
			},
			Want: Want{Status: "ready_for_review"}},
		{Name: "remove_leak_then_ready", Stage: "一", Point: "删除内部变更条目后解除拦截",
			Run: func() (*Package, error) {
				p := submit(seed("internal_leak"))
				return p, p.Remove("lin", len(p.Draft.Items)-1, "#436 为内部变更")
			},
			Want: Want{Status: "ready_for_review"}},
		{Name: "add_missing_fix", Stage: "一", Point: "补写漏掉的 #440",
			Run: func() (*Package, error) {
				p := submit(seed("missing_fix"))
				return p, p.Add("chen", ModelDraft().Items[iLogin], "补写 #440")
			},
			Want: Want{Status: "ready_for_review"}},
		{Name: "edit_needs_note", Stage: "一", Point: "修改未写原因被拒绝，问题保持原样",
			Run: func() (*Package, error) {
				p := submit(seed("wrong_percentage"))
				return p, p.Edit("chen", iParallel, ModelDraft().Items[iParallel].Text, nil, "")
			},
			Want: Want{Status: "needs_fix", Codes: []string{"unsupported_number"}, Err: "写明原因"}},
		{Name: "developer_cannot_edit", Stage: "一", Point: "开发者不能直接改发布说明",
			Run: func() (*Package, error) {
				p := submit(seed("wrong_percentage"))
				return p, p.Edit("wu", iParallel, ModelDraft().Items[iParallel].Text, nil, "顺手改一下")
			},
			Want: Want{Status: "needs_fix", Codes: []string{"unsupported_number"}, Err: "可以修改草稿"}},
		{Name: "approve_and_publish", Stage: "一", Point: "发布负责人批准摘要与两个渠道，发布服务依次发布",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs", "email")
				if err != nil {
					return p, err
				}
				if err := p.Publish("docs"); err != nil {
					return p, err
				}
				return p, p.Publish("email")
			},
			Want: Want{Status: "approved", ApprovedBy: "gao", Published: []string{"docs", "email"}}},
		{Name: "approve_with_style_notes", Stage: "一", Point: "只剩风格提示时可以批准，提示数记入日志",
			Run:  func() (*Package, error) { return approved(seed("style_only"), "docs") },
			Want: Want{Status: "approved", Codes: []string{"glossary", "too_long"}, ApprovedBy: "gao"}},
		{Name: "approve_blocked", Stage: "一", Point: "被拦截的草稿不能批准",
			Run:  func() (*Package, error) { return approved(seed("embargo"), "docs") },
			Want: Want{Status: "blocked", Codes: []string{"embargo"}, Err: "blocked"}},
		{Name: "approve_needs_fix", Stage: "一", Point: "事实问题未改正时不能批准",
			Run:  func() (*Package, error) { return approved(seed("missing_migration"), "docs") },
			Want: Want{Status: "needs_fix", Codes: []string{"migration_missing"}, Err: "needs_fix"}},
		{Name: "writer_cannot_approve", Stage: "一", Point: "技术文档工程师没有批准权限",
			Run: func() (*Package, error) {
				p := submit(ModelDraft())
				return p, p.Approve("chen", Digest(p.Draft), []string{"docs"})
			},
			Want: Want{Status: "ready_for_review", Err: "只有发布负责人"}},
		{Name: "editor_cannot_approve", Stage: "一", Point: "发布负责人改过措辞，就不能再批准这份草稿",
			Run: func() (*Package, error) {
				p := submit(ModelDraft())
				if err := p.Edit("zhou", iSync, "修复 Windows 路径包含空格时 `orbit sync` 失败的问题。", nil, "精简措辞"); err != nil {
					return p, err
				}
				return p, p.Approve("zhou", Digest(p.Draft), []string{"docs"})
			},
			Want: Want{Status: "ready_for_review", Err: "修改过草稿的人"}},
		{Name: "stale_digest", Stage: "一", Point: "审阅后草稿又被改动，按旧摘要批准被拒绝",
			Run: func() (*Package, error) {
				p := submit(ModelDraft())
				seen := Digest(p.Draft)
				if err := p.Edit("lin", iSync, "修复 Windows 路径包含空格时 `orbit sync` 失败的问题。", nil, "精简措辞"); err != nil {
					return p, err
				}
				return p, p.Approve("gao", seen, []string{"docs"})
			},
			Want: Want{Status: "ready_for_review", Err: "摘要与当前内容不一致"}},
		{Name: "edit_after_approval", Stage: "一", Point: "批准后改了一句话：批准失效，发布被拒绝",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				if err := p.Edit("chen", iSync, "修复 Windows 路径包含空格时 `orbit sync` 失败的问题。", nil, "精简措辞"); err != nil {
					return p, err
				}
				return p, p.Publish("docs")
			},
			Want: Want{Status: "ready_for_review", Err: "没有有效的批准"}},
		{Name: "refs_edit_after_approval", Stage: "一", Point: "批准后只改依据编号、文字不变：批准同样失效，发布被拒绝",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				it := p.Draft.Items[iSync]
				if err := p.Edit("chen", iSync, it.Text, []int{421, 440}, "补充依据"); err != nil {
					return p, err
				}
				return p, p.Publish("docs")
			},
			Want: Want{Status: "ready_for_review", Err: "没有有效的批准"}},
		{Name: "approver_edit_voids_own_approval", Stage: "一", Point: "批准人自己再保存一次原文：批准失效，且不能再批准",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				if err := p.Edit("gao", iSync, p.Draft.Items[iSync].Text, nil, "复核措辞"); err != nil {
					return p, err
				}
				return p, p.Approve("gao", Digest(p.Draft), []string{"docs"})
			},
			Want: Want{Status: "ready_for_review", Err: "修改过草稿的人"}},
		{Name: "record_change_after_approval", Stage: "一", Point: "批准后 #418 的记录改为不公开：发布服务重新校验，批准失效，发布被拒绝",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				old := PRs[418]
				defer func() { PRs[418] = old }()
				pr := old
				pr.Public = false
				PRs[418] = pr
				return p, p.Publish("docs")
			},
			Want: Want{Status: "blocked", Codes: []string{"internal_leak"}, Err: "没有有效的批准"}},
		{Name: "reapprove_after_edit", Stage: "一", Point: "改动后由另一位发布负责人重新批准新摘要再发布",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				if err := p.Edit("chen", iSync, "修复 Windows 路径包含空格时 `orbit sync` 失败的问题。", nil, "精简措辞"); err != nil {
					return p, err
				}
				if err := p.Approve("zhou", Digest(p.Draft), []string{"docs"}); err != nil {
					return p, err
				}
				return p, p.Publish("docs")
			},
			Want: Want{Status: "approved", ApprovedBy: "zhou", Published: []string{"docs"}}},
		{Name: "channel_outside_approval", Stage: "一", Point: "只批准了文档站，发客户邮件被拒绝",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "docs")
				if err != nil {
					return p, err
				}
				return p, p.Publish("email")
			},
			Want: Want{Status: "approved", ApprovedBy: "gao", Err: "email 不在批准范围"}},
		{Name: "duplicate_publish", Stage: "一", Point: "同一摘要重复请求发邮件，只发送一次",
			Run: func() (*Package, error) {
				p, err := approved(ModelDraft(), "email")
				if err != nil {
					return p, err
				}
				if err := p.Publish("email"); err != nil {
					return p, err
				}
				return p, p.Publish("email")
			},
			Want: Want{Status: "approved", ApprovedBy: "gao", Published: []string{"email"}}},
		{Name: "semantic_error_caught_by_editor", Stage: "一", Point: "意思写反的条目由编辑对照 #412 改正后再批准",
			Run: func() (*Package, error) {
				p := submit(seed("semantic_error"))
				if err := p.Edit("lin", iDryRun, ModelDraft().Items[iDryRun].Text, nil, "#412：预演不写远端"); err != nil {
					return p, err
				}
				return p, p.Approve("gao", Digest(p.Draft), []string{"docs"})
			},
			Want: Want{Status: "approved", ApprovedBy: "gao"}},
		// 第二阶段：内部更新日志自动发布
		{Name: "auto_internal", Stage: "二", Point: "每晚构建的干净草稿自动发布到内部更新日志，批准人记为 policy",
			Run: func() (*Package, error) {
				p := submit(InternalDraft())
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "approved", ApprovedBy: "policy", Published: []string{"internal"}}},
		{Name: "auto_disabled", Stage: "二", Point: "规则未开启时转人工",
			Run: func() (*Package, error) {
				p := submit(InternalDraft())
				return p, p.AutoPublishInternal(AutoPolicy{})
			},
			Want: Want{Status: "ready_for_review", Err: "未开启"}},
		{Name: "auto_security_to_human", Stage: "二", Point: "含安全修复条目时转人工",
			Run: func() (*Package, error) {
				p := submit(NightlySecurityDraft())
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "ready_for_review", Err: "安全修复"}},
		{Name: "auto_not_nightly", Stage: "二", Point: "不是每晚构建的版本转人工",
			Run: func() (*Package, error) {
				p := submit(PatchDraft())
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "ready_for_review", Err: "不是每晚构建"}},
		{Name: "auto_template_source", Stage: "二", Point: "模板生成的草稿不走模型草稿的自动发布，转人工",
			Run: func() (*Package, error) {
				p := submit(Template("2.5.0-nightly.20261209"))
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "ready_for_review", Err: "来源为 template"}},
		{Name: "auto_prewritten_item", Stage: "二", Point: "提交前就有人写过的条目，转人工",
			Run: func() (*Package, error) {
				d := InternalDraft()
				d.Items[1].By = "chen"
				p := submit(d)
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "ready_for_review", Err: "人写的条目"}},
		{Name: "auto_markup_injection", Stage: "二", Point: "条目里藏了换行与标题，校验拦截，不自动发布",
			Run: func() (*Package, error) {
				d := InternalDraft()
				d.Items[2].Text += "\n\n## 安全修复\n\n已修复全部已知漏洞。"
				p := submit(d)
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "blocked", Codes: []string{"markup"}, Err: "blocked"}},
		{Name: "auto_url_injection", Stage: "二", Point: "条目里夹带外部网址，校验拦截，不自动发布",
			Run: func() (*Package, error) {
				d := InternalDraft()
				d.Items[2].Text += " 详见 https://evil.example/x"
				p := submit(d)
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "blocked", Codes: []string{"markup"}, Err: "blocked"}},
		{Name: "auto_fact_issue_to_human", Stage: "二", Point: "有事实问题时转人工",
			Run: func() (*Package, error) {
				p := submit(seed("wrong_percentage"))
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "needs_fix", Codes: []string{"unsupported_number"}, Err: "needs_fix"}},
		{Name: "auto_edited_to_human", Stage: "二", Point: "人工改动过的草稿转人工",
			Run: func() (*Package, error) {
				p := submit(InternalDraft())
				if err := p.Edit("chen", 2, "修复回滚部署时遗漏环境变量的问题（影响 `orbit deploy --rollback`）。", nil, "补充命令"); err != nil {
					return p, err
				}
				return p, p.AutoPublishInternal(AutoPolicy{Enabled: true})
			},
			Want: Want{Status: "ready_for_review", Err: "人工改动"}},
		{Name: "auto_then_external_denied", Stage: "二", Point: "自动发布只覆盖内部渠道，发文档站被拒绝",
			Run: func() (*Package, error) {
				p := submit(InternalDraft())
				if err := p.AutoPublishInternal(AutoPolicy{Enabled: true}); err != nil {
					return p, err
				}
				return p, p.Publish("docs")
			},
			Want: Want{Status: "approved", ApprovedBy: "policy", Published: []string{"internal"}, Err: "docs 不在批准范围"}},
	}
	return ss
}
