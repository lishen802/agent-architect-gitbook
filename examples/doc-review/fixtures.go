package main

// 教学数据：供应商主数据、采购订单、已付发票台账、用户与发票的识别文本。全部为构造数据。

const Today = "2026-12-08"

// MinOCR 是识别置信度下限：依据所在行低于它时，字段要交人复核。
const MinOCR = 0.85

type Vendor struct {
	ID      string
	Name    string
	TaxID   string
	Account string
}

type PO struct {
	No       string
	Vendor   string // Vendor.ID
	Item     string
	Price    int64 // 分
	Qty      int
	Received int
	Currency string
}

type User struct {
	Name string
	Role string // ap_clerk | ap_approver
}

var Vendors = map[string]Vendor{
	"V-HD": {ID: "V-HD", Name: "华东精密零件有限公司", TaxID: "91310115MA1H000001", Account: "31001000000001111"},
	"V-BJ": {ID: "V-BJ", Name: "北辰包装材料有限公司", TaxID: "91110108MA0B000002", Account: "11001000000002222"},
	"V-GL": {ID: "V-GL", Name: "Global Sensor Ltd.", TaxID: "GS-US-00377", Account: "US-ACCT-3377"},
}

var POs = map[string]PO{
	"PO-2026-0101": {No: "PO-2026-0101", Vendor: "V-HD", Item: "轴承 6204", Price: 4500, Qty: 200, Received: 200, Currency: "CNY"},
	"PO-2026-0102": {No: "PO-2026-0102", Vendor: "V-BJ", Item: "纸箱 A3", Price: 200, Qty: 1000, Received: 1000, Currency: "CNY"},
	"PO-2026-0103": {No: "PO-2026-0103", Vendor: "V-HD", Item: "轴承 6205", Price: 6000, Qty: 100, Received: 80, Currency: "CNY"},
	"PO-2026-0104": {No: "PO-2026-0104", Vendor: "V-GL", Item: "温度传感器", Price: 50000, Qty: 3, Received: 3, Currency: "CNY"},
}

// Paid 是已付发票台账：键为“纳税人识别号|发票号码”。
var Paid = map[string]bool{
	"91310115MA1H000001|24310000000012000": true,
}

var (
	Li   = User{Name: "li", Role: "ap_clerk"}
	Zhou = User{Name: "zhou", Role: "ap_approver"}
	Wu   = User{Name: "wu", Role: "ap_approver"}
)

// AutoVendors 是第二阶段允许自动批准的供应商名单。
var AutoVendors = map[string]bool{"V-BJ": true}
