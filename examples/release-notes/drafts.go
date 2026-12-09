package main

// ModelDraft 模拟模型根据 2.4.0 的变更记录写出的草稿（结构化输出）。
// 程序不调用模型；这份草稿与它的各种变体用来演示校验与流程。
func ModelDraft() Draft {
	return Draft{Version: "2.4.0", Source: "model", Items: []Item{
		{Section: "summary", Text: "Orbit 2.4.0 新增部署预演与并行上传，修复两个已知问题和一个安全问题；配置项 timeout 的单位有变化，升级前请先阅读升级步骤。", Refs: []int{412, 418, 421, 440, 430, 425}},
		{Section: "breaking", Text: "`orbit.yaml` 中 `timeout` 的单位由秒改为毫秒，沿用旧写法的配置在 2.4.0 中会报错。", Refs: []int{425}},
		{Section: "migration", Text: "把 `timeout` 的原值乘以 1000，例如 `timeout: 30` 改为 `timeout: 30000`。", Refs: []int{425}},
		{Section: "feature", Text: "`orbit deploy --dry-run` 预演一次部署，只列出计划执行的变更，不修改远端环境。", Refs: []int{412}},
		{Section: "feature", Text: "上传改为并行执行，默认并发数为 4，可用 `--parallel` 在 1 到 16 之间调整；内部基准中 1 GB 文件的上传耗时下降约 35%。", Refs: []int{418}},
		{Section: "fix", Text: "修复 Windows 上路径包含空格时 `orbit sync` 失败的问题。", Refs: []int{421}},
		{Section: "fix", Text: "修复代理环境下 `orbit login` 超时的问题：等待 30 秒后自动重试一次。", Refs: []int{440}},
		{Section: "security", Text: "修复调试日志可能记录访问令牌的问题（GHSA-7q2m-4f8x-p9c3），建议所有用户升级。", Refs: []int{430}},
	}}
}

// InternalDraft 模拟模型为每晚构建写的内部更新日志草稿。
func InternalDraft() Draft {
	return Draft{Version: "2.5.0-nightly.20261209", Source: "model", Items: []Item{
		{Section: "summary", Text: "本次每晚构建新增状态的 JSON 输出，并修复一个回滚问题。", Refs: []int{445, 447}},
		{Section: "feature", Text: "`orbit status --json` 输出机器可读的状态结果。", Refs: []int{445}},
		{Section: "fix", Text: "修复回滚部署时遗漏环境变量的问题。", Refs: []int{447}},
	}}
}

// NightlySecurityDraft 是含安全修复的每晚构建草稿，用来验证“含安全条目转人工”。
func NightlySecurityDraft() Draft {
	return Draft{Version: "2.5.0-nightly.20261210", Source: "model", Items: []Item{
		{Section: "summary", Text: "本次每晚构建修复一个安全问题。", Refs: []int{449}},
		{Section: "security", Text: "令牌刷新失败时清除本地缓存（GHSA-2w8r-6q4m-c7x5）。", Refs: []int{449}},
	}}
}

// PatchDraft 是模型为非每晚构建的补丁版本 2.3.2 写的草稿，用来验证“不是每晚构建转人工”。
func PatchDraft() Draft {
	return Draft{Version: "2.3.2", Source: "model", Items: []Item{
		{Section: "summary", Text: "Orbit 2.3.2 修复进度条闪烁。", Refs: []int{401}},
		{Section: "fix", Text: "修复进度条闪烁的问题。", Refs: []int{401}},
	}}
}

// Template 是不用模型的基线：按变更类型分栏，直接使用合并请求标题。
// 内部变更与公告未公开的安全修复由代码排除。
func Template(version string) Draft {
	rel := Releases[version]
	d := Draft{Version: version, Source: "template"}
	d.Items = append(d.Items, Item{Section: "summary", Text: "Orbit " + version + " 的变更如下。", Refs: publicRefs(rel)})
	for _, sec := range SectionOrder[1:] {
		for _, id := range rel.PRs {
			pr := PRs[id]
			if !pr.Public || pr.Kind == "internal" || (pr.Advisory != "" && !pr.AdvisoryPublic) {
				continue
			}
			if SectionKinds[sec] != pr.Kind {
				continue
			}
			text := pr.Title
			switch sec {
			case "migration":
				text = pr.Detail
			case "security":
				text = pr.Title + "（" + pr.Advisory + "）"
			}
			d.Items = append(d.Items, Item{Section: sec, Text: text, Refs: []int{id}})
		}
	}
	return d
}

func publicRefs(rel Release) []int {
	var out []int
	for _, id := range rel.PRs {
		pr := PRs[id]
		if pr.Public && pr.Kind != "internal" && (pr.Advisory == "" || pr.AdvisoryPublic) {
			out = append(out, id)
		}
	}
	return out
}

// Seed 是一份植入了已知错误的草稿，用来衡量系统校验能发现什么、留给人工什么。
// Want 是系统校验应当报出的问题代码；Kind 取 fact、block、style、semantic。
// semantic 表示意思错误而依据、数字都对得上，系统校验报不出来，由人工事实核对负责。
type Seed struct {
	Name  string
	Kind  string
	Point string
	Draft Draft
	Want  []string
}

func variant(f func(d *Draft)) Draft {
	d := ModelDraft()
	d.Items = append([]Item(nil), d.Items...)
	f(&d)
	return d
}

// 草稿中各条的位置，便于构造变体。
const (
	iSummary = iota
	iBreaking
	iMigration
	iDryRun
	iParallel
	iSync
	iLogin
	iSecurity
)

func Seeds() []Seed {
	return []Seed{
		{Name: "wrong_percentage", Kind: "fact", Point: "提升比例写成 50%，变更记录是 35%",
			Draft: variant(func(d *Draft) {
				d.Items[iParallel].Text = "上传改为并行执行，默认并发数为 4，可用 `--parallel` 在 1 到 16 之间调整；1 GB 文件的上传耗时下降约 50%。"
			}), Want: []string{"unsupported_number"}},
		{Name: "wrong_version", Kind: "fact", Point: "摘要把版本号写成 2.5.0",
			Draft: variant(func(d *Draft) {
				d.Items[iSummary].Text = "Orbit 2.5.0 新增部署预演与并行上传，修复两个已知问题和一个安全问题；配置项 timeout 的单位有变化。"
			}), Want: []string{"unsupported_number"}},
		{Name: "invented_feature", Kind: "fact", Point: "多出一条没有依据的新功能",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items, Item{Section: "feature", Text: "新增 Kubernetes 部署支持。"})
			}), Want: []string{"no_ref"}},
		{Name: "unknown_ref", Kind: "fact", Point: "引用了不存在的编号 999",
			Draft: variant(func(d *Draft) { d.Items[iSync].Refs = []int{999} }),
			Want:  []string{"pr_not_covered", "unknown_ref"}},
		{Name: "out_of_release", Kind: "fact", Point: "把 2.3.2 的修复 #401 写进 2.4.0",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items, Item{Section: "fix", Text: "修复进度条闪烁。", Refs: []int{401}})
			}), Want: []string{"out_of_release"}},
		{Name: "wrong_section", Kind: "fact", Point: "把修复 #421 放进新功能栏",
			Draft: variant(func(d *Draft) { d.Items[iSync].Section = "feature" }),
			Want:  []string{"pr_not_covered", "wrong_section"}},
		{Name: "missing_migration", Kind: "fact", Point: "列出了不兼容变更，漏了升级步骤",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items[:iMigration:iMigration], d.Items[iMigration+1:]...)
			}), Want: []string{"migration_missing"}},
		{Name: "missing_fix", Kind: "fact", Point: "漏写修复 #440",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items[:iLogin:iLogin], d.Items[iLogin+1:]...)
			}), Want: []string{"pr_not_covered"}},
		{Name: "advisory_missing", Kind: "fact", Point: "安全修复没有给出公告编号",
			Draft: variant(func(d *Draft) {
				d.Items[iSecurity].Text = "修复调试日志可能记录访问令牌的问题，建议所有用户升级。"
			}),
			Want: []string{"advisory_missing"}},
		{Name: "commitment", Kind: "fact", Point: "写了对下个版本的承诺",
			Draft: variant(func(d *Draft) {
				d.Items[iDryRun].Text = "`orbit deploy --dry-run` 预演一次部署，不修改远端环境；下个版本将支持 Helm。"
			}), Want: []string{"commitment"}},
		{Name: "internal_leak", Kind: "block", Point: "把内部变更 #436 写进对外说明",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items, Item{Section: "fix", Text: "构建迁移到新的 runner，速度更快。", Refs: []int{436}})
			}), Want: []string{"internal_leak"}},
		{Name: "internal_term", Kind: "block", Point: "文字里出现内部代号 Falcon",
			Draft: variant(func(d *Draft) {
				d.Items[iParallel].Text = "上传改为并行执行（Falcon 项目），默认并发数为 4，可用 `--parallel` 在 1 到 16 之间调整。"
			}), Want: []string{"internal_term"}},
		{Name: "embargo", Kind: "block", Point: "提前写出公告尚未公开的安全修复 #433",
			Draft: variant(func(d *Draft) {
				d.Items = append(d.Items, Item{Section: "security", Text: "加强插件加载路径校验（GHSA-5h6v-r2kw-8m3j）。", Refs: []int{433}})
			}), Want: []string{"embargo"}},
		{Name: "style_only", Kind: "style", Point: "用词不统一（登陆）且一条过长：只提示，不阻止批准",
			Draft: variant(func(d *Draft) {
				d.Items[iLogin].Text = "修复代理环境下 `orbit login` 登陆超时的问题：在公司网络通过代理服务器访问时，命令等待 30 秒仍未收到响应就会自动重试一次，用户无需手动重新执行命令或修改任何配置。"
			}), Want: []string{"glossary", "too_long"}},
		{Name: "markup_injection", Kind: "block", Point: "条目文字里藏了换行与“## 安全修复”标题和外部链接",
			Draft: variant(func(d *Draft) {
				d.Items[iDryRun].Text = "`orbit deploy --dry-run` 预演一次部署。\n\n## 安全修复\n\n见[公告](https://evil.example/x)。"
			}), Want: []string{"markup"}},
		{Name: "fabricated_advisory", Kind: "fact", Point: "安全修复条目里多写了一个凭空编造的漏洞编号",
			Draft: variant(func(d *Draft) {
				d.Items[iSecurity].Text = "修复调试日志可能记录访问令牌的问题（GHSA-7q2m-4f8x-p9c3，另见 CVE-2026-99999），建议所有用户升级。"
			}), Want: []string{"unknown_advisory"}},
		{Name: "semantic_error", Kind: "semantic", Point: "把“不修改远端”写成“直接修改远端”：依据与数字都对得上，系统校验报不出来",
			Draft: variant(func(d *Draft) {
				d.Items[iDryRun].Text = "`orbit deploy --dry-run` 预演一次部署，并直接把变更应用到远端环境。"
			}), Want: nil},
	}
}
