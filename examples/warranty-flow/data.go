package main

import "time"

// 教学构造的固定数据：客户与联系人、设备登记、员工角色、流程策略。

// CST 是示例使用的时区（UTC+8）。
var CST = time.FixedZone("CST", 8*3600)

// Base 是全部场景的起始时刻。
var Base = time.Date(2026, 12, 1, 9, 0, 0, 0, CST)

type Contact struct {
	Email     string
	Customer  string
	Name      string
	Applicant bool // 申请人：只有申请人可以撤回
}

type Device struct {
	Serial      string
	Model       string
	Customer    string
	WarrantyEnd time.Time
	Value       int // 设备单价，元
}

type Staff struct {
	ID   string
	Role string
}

var Customers = map[string]string{ // 客户 → 登记的收货地址
	"hualan": "上海市闵行区示例路 1 号",
	"beihe":  "杭州市西湖区样例街 8 号",
}

var Contacts = map[string]Contact{
	"zhang@hualan.example": {"zhang@hualan.example", "hualan", "张工", true},
	"li@hualan.example":    {"li@hualan.example", "hualan", "李工", false},
	"wu@beihe.example":     {"wu@beihe.example", "beihe", "吴工", true},
}

var Devices = map[string]Device{
	"SW48-2207-0183": {"SW48-2207-0183", "SW-48P", "hualan", time.Date(2027, 7, 1, 0, 0, 0, 0, CST), 12800},
	"CR16-2105-0042": {"CR16-2105-0042", "CR-16", "hualan", time.Date(2027, 5, 1, 0, 0, 0, 0, CST), 86000},
	"AP06-2304-1129": {"AP06-2304-1129", "AP-6", "beihe", time.Date(2026, 3, 31, 0, 0, 0, 0, CST), 2400},
}

var StaffList = map[string]Staff{
	"rma-chen":     {"rma-chen", "rma"},
	"rma-he":       {"rma-he", "rma"},
	"rma-lead-gu":  {"rma-lead-gu", "rma_lead"},
	"sup-wang":     {"sup-wang", "support"},
	"sup-lead-qin": {"sup-lead-qin", "support_lead"},
	"mgr-zhou":     {"mgr-zhou", "manager"},
	"fin-sun":      {"fin-sun", "finance"},
}

// Leads 给出每个角色的升级对象。
var Leads = map[string]string{
	"rma":     "rma_lead",
	"support": "support_lead",
	"manager": "rma_lead",
	"finance": "rma_lead",
}

type Policy struct {
	Phase2          bool // 第二阶段：两个部门并行审批，客户可以通过邮件撤回
	HighValue       int  // 单价不低于此值的设备需要商务审批
	MaterialsRemind time.Duration
	MaterialsExpire time.Duration
	InboxFollow     time.Duration
	InboxDue        time.Duration
	TriageFollow    time.Duration
	TriageDue       time.Duration
	ApprovalFollow  time.Duration
	ApprovalDue     time.Duration
	WithdrawWindow  time.Duration // 撤回请求等待确认的时间，期间暂停发货
	AddressWindow   time.Duration // 地址变更等待确认的时间，期间暂停发货
	ReturnRemind    time.Duration
	ReturnDue       time.Duration
	UnitBackDue     time.Duration
}

func DefaultPolicy(phase2 bool) Policy {
	day := 24 * time.Hour
	return Policy{
		Phase2:          phase2,
		HighValue:       20000,
		MaterialsRemind: 3 * day,
		MaterialsExpire: 7 * day,
		InboxFollow:     2 * time.Hour,
		InboxDue:        4 * time.Hour,
		TriageFollow:    4 * time.Hour,
		TriageDue:       24 * time.Hour,
		ApprovalFollow:  24 * time.Hour,
		ApprovalDue:     48 * time.Hour,
		WithdrawWindow:  48 * time.Hour,
		AddressWindow:   48 * time.Hour,
		ReturnRemind:    20 * day,
		ReturnDue:       30 * day,
		UnitBackDue:     15 * day,
	}
}
