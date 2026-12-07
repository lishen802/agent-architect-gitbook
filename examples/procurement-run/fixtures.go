package main

// 教学构造的采购环境：服务目录、人员、项目预算、内部预算接口与供应商门户。全部为构造数据。

const (
	ApprovalTTL  = 24 * 60 // 批准有效期（分钟）
	SettleWindow = 10      // 供应商确认的查询窗口：提交后这么久仍查不到，才视为未创建
	MaxSubmits   = 2       // 同一操作号最多提交两次（首次加一次重试）
)

type Item struct {
	SKU      string
	Name     string
	Supplier string
	MaxQty   int
}

type User struct {
	Name          string
	Projects      []string
	ApprovalLimit int // 0 表示没有审批权限
}

func (u User) member(project string) bool {
	for _, p := range u.Projects {
		if p == project {
			return true
		}
	}
	return false
}

func catalog() map[string]Item {
	return map[string]Item{
		"MON-27-4K":  {SKU: "MON-27-4K", Name: "27 英寸显示器（4K）", Supplier: "华东办公供应", MaxQty: 20},
		"MON-27-QHD": {SKU: "MON-27-QHD", Name: "27 英寸显示器（2K）", Supplier: "华东办公供应", MaxQty: 20},
		"DOCK-USBC":  {SKU: "DOCK-USBC", Name: "USB-C 扩展坞", Supplier: "华东办公供应", MaxQty: 30},
	}
}

func users() map[string]User {
	return map[string]User{
		"chen": {Name: "chen", Projects: []string{"P-ALPHA"}},
		"wang": {Name: "wang", Projects: []string{"P-ALPHA"}, ApprovalLimit: 20000},
		"li":   {Name: "li", Projects: []string{"P-ALPHA"}, ApprovalLimit: 5000},
		"zhao": {Name: "zhao", Projects: []string{"P-BETA"}},
	}
}

func shipTo() map[string][]string {
	return map[string][]string{
		"P-ALPHA": {"上海张江 3 号楼收发室"},
		"P-BETA":  {"杭州滨江 B 座前台"},
	}
}

func listings() map[string]Listing {
	return map[string]Listing{
		"MON-27-4K":  {SKU: "MON-27-4K", Name: "27 英寸显示器（4K）", Price: 2399, Stock: 12},
		"MON-27-QHD": {SKU: "MON-27-QHD", Name: "27 英寸显示器（2K）", Price: 1599, Stock: 30},
		"DOCK-USBC":  {SKU: "DOCK-USBC", Name: "USB-C 扩展坞", Price: 499, Stock: 50},
	}
}

// NewEnv 返回一个全新的环境；每个场景独立使用。
func NewEnv() *Env {
	p := &Portal{
		Domain:   "supplier.example",
		Listings: listings(),
		Sessions: map[string]string{"sess-chen": "chen", "sess-zhao": "zhao"},
		Expired:  map[string]bool{},
	}
	return &Env{
		Now:      9 * 60,
		Catalog:  catalog(),
		Users:    users(),
		ShipTo:   shipTo(),
		Budget:   NewBudgetAPI(map[string]int{"P-ALPHA": 30000, "P-BETA": 2000}),
		Portal:   p,
		Sessions: map[string]string{"chen": "sess-chen", "zhao": "sess-zhao"},
		Store:    map[string][]byte{},
	}
}
