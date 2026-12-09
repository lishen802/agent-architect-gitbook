package main

// 本文件是教学构造的“事实来源”：一个命令行工具 Orbit 的版本、合并请求记录、
// 安全公告状态、发布渠道与人员角色。真实系统中这些数据来自代码托管平台、
// 问题跟踪系统与安全响应流程，生成环节只读不写。

// Release 是一个版本号及其包含的合并请求。
type Release struct {
	Version  string
	Previous string
	PRs      []int
	Nightly  bool // 每晚构建；第二阶段的自动发布只处理这类版本
}

// PR 是一条已合并的变更记录。Kind 取 feature、fix、breaking、security、internal。
// Public 为 false 的记录只供内部使用；Advisory 非空表示有对应的安全公告，
// AdvisoryPublic 表示公告是否已经公开。
type PR struct {
	ID             int
	Kind           string
	Title          string
	Detail         string
	Public         bool
	Advisory       string
	AdvisoryPublic bool
}

var PRs = map[int]PR{
	401: {ID: 401, Kind: "fix", Title: "progress: 修复进度条闪烁", Public: true},
	412: {ID: 412, Kind: "feature", Title: "deploy: 新增 --dry-run 预演模式", Detail: "只输出计划变更，不写远端", Public: true},
	418: {ID: 418, Kind: "feature", Title: "upload: 并行上传", Detail: "默认并发 4，--parallel 取值 1-16；基准：1 GB 文件耗时 -35%（内部测试机）", Public: true},
	421: {ID: 421, Kind: "fix", Title: "sync: 修复 Windows 路径含空格时失败", Public: true},
	425: {ID: 425, Kind: "breaking", Title: "config: timeout 单位改为毫秒", Detail: "破坏性变更；迁移：原值 ×1000，示例 timeout: 30 → 30000；旧值在 2.4.0 报错", Public: true},
	430: {ID: 430, Kind: "security", Title: "auth: 调试日志不再写入访问令牌", Public: true, Advisory: "GHSA-7q2m-4f8x-p9c3", AdvisoryPublic: true},
	433: {ID: 433, Kind: "security", Title: "plugin: 加强插件加载路径校验", Public: true, Advisory: "GHSA-5h6v-r2kw-8m3j", AdvisoryPublic: false},
	436: {ID: 436, Kind: "internal", Title: "ci: 构建迁移到 Falcon runner", Public: false},
	445: {ID: 445, Kind: "feature", Title: "status: 新增 --json 输出", Detail: "orbit status --json 输出机器可读结果", Public: true},
	447: {ID: 447, Kind: "fix", Title: "deploy: 修复回滚时遗漏环境变量", Public: true},
	449: {ID: 449, Kind: "security", Title: "auth: 令牌刷新失败时清除本地缓存", Public: true, Advisory: "GHSA-2w8r-6q4m-c7x5", AdvisoryPublic: true},
	440: {ID: 440, Kind: "fix", Title: "login: 代理环境下超时重试", Detail: "超时 30 秒后重试一次", Public: true},
}

var Releases = map[string]Release{
	"2.3.2": {Version: "2.3.2", Previous: "2.3.1", PRs: []int{401}},
	"2.4.0": {Version: "2.4.0", Previous: "2.3.2", PRs: []int{412, 418, 421, 425, 430, 433, 436, 440}},
	// 每晚构建，第二阶段的内部更新日志使用。
	"2.5.0-nightly.20261209": {Version: "2.5.0-nightly.20261209", Previous: "2.4.0", PRs: []int{445, 447}, Nightly: true},
	"2.5.0-nightly.20261210": {Version: "2.5.0-nightly.20261210", Previous: "2.5.0-nightly.20261209", PRs: []int{449}, Nightly: true},
}

// SectionKinds 规定每个栏目可以引用哪类变更。summary 可引用任何可公开的变更。
var SectionKinds = map[string]string{
	"breaking":  "breaking",
	"migration": "breaking",
	"feature":   "feature",
	"fix":       "fix",
	"security":  "security",
}

// SectionOrder 是渲染顺序。
var SectionOrder = []string{"summary", "breaking", "migration", "feature", "fix", "security"}

// InternalTerms 是对外文字中不得出现的内部代号、客户名称等。
var InternalTerms = []string{"Falcon", "华信银行", "内部工单"}

// CommitmentPhrases 是对未来作出承诺的说法；发布说明只陈述本版本已经发生的变化。
var CommitmentPhrases = []string{"即将", "下个版本", "下一版本", "将支持", "将会", "计划于", "保证", "承诺"}

// Glossary 是风格规范里的用词统一表：左边是不应出现的写法，右边是规范写法。
var Glossary = map[string]string{"登陆": "登录", "布署": "部署", "帐号": "账号"}

// 长度上限按字符计，摘要可以稍长。
const (
	MaxItemRunes    = 80
	MaxSummaryRunes = 120
)

// Channel 是发布渠道。internal 是内部更新日志页，docs 是对外文档站，email 是客户邮件。
var ExternalChannels = map[string]bool{"docs": true, "email": true}
var Channels = map[string]bool{"internal": true, "docs": true, "email": true}

// User 与角色：technical_writer 提交与修改；release_manager 可以修改措辞，也负责批准，
// 但不能批准自己改过的草稿；developer 只提供变更记录。发布由发布服务执行，它只认批准记录。
type User struct {
	Name string
	Role string
}

var Users = map[string]User{
	"chen": {Name: "chen", Role: "technical_writer"},
	"lin":  {Name: "lin", Role: "technical_writer"},
	"gao":  {Name: "gao", Role: "release_manager"},
	"zhou": {Name: "zhou", Role: "release_manager"},
	"wu":   {Name: "wu", Role: "developer"},
}
