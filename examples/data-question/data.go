package main

import "time"

// 固定的数据快照（教学构造）。时间以 UTC 存储，业务口径按北京时间归属日期。

var CST = time.FixedZone("CST", 8*3600)

type Order struct {
	ID       string
	Store    string
	Channel  string
	Customer string
	At       time.Time // UTC
	Amount   int64     // 分
	Refunded int64     // 分
	Status   string    // paid | refunded | cancelled
}

type Store struct {
	ID     string
	Region string // 空字符串表示尚未分配区域
}

type Snapshot struct {
	ID            string
	LoadedThrough time.Time // 数据已完整加载到这个时刻（不含）
	Stores        map[string]Store
	Managers      map[string][]string // 门店到店长：一个门店可以有多位店长
	Orders        []Order
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func o(id, store, ch, cust, at string, amount, refunded int64, status string) Order {
	return Order{ID: id, Store: store, Channel: ch, Customer: cust, At: utc(at), Amount: amount, Refunded: refunded, Status: status}
}

// Now 是全部场景使用的“当前时间”：2026-12-04 10:00（北京时间）。
var Now = time.Date(2026, 12, 4, 10, 0, 0, 0, CST)

func NewSnapshot() *Snapshot {
	return &Snapshot{
		ID:            "snap-20261204-0200",
		LoadedThrough: time.Date(2026, 12, 4, 0, 0, 0, 0, CST),
		Stores: map[string]Store{
			"S1": {"S1", "华东"}, "S2": {"S2", "华东"}, "S3": {"S3", "华东"},
			"S4": {"S4", "华南"}, "S5": {"S5", "华南"},
			"S6": {"S6", "华北"},
			"S9": {"S9", ""},
		},
		Managers: map[string][]string{
			"S1": {"M-01", "M-02"}, "S2": {"M-03"}, "S3": {"M-04"},
			"S4": {"M-05"}, "S5": {"M-06"}, "S6": {"M-07"}, "S9": {"M-08"},
		},
		Orders: []Order{
			// 10 月
			o("A01", "S1", "app", "C01", "2026-10-05T03:00:00Z", 120000, 0, "paid"),
			o("A02", "S4", "store", "C11", "2026-10-12T05:00:00Z", 80000, 0, "paid"),
			o("A03", "S6", "app", "C21", "2026-10-20T07:00:00Z", 50000, 0, "paid"),
			// 北京时间 11 月 1 日 00:30 下单；按 UTC 截取月份会误归 10 月
			o("A04", "S1", "app", "C02", "2026-10-31T16:30:00Z", 30000, 0, "paid"),
			// 11 月：华东 S1（单量大、退款少）
			o("B01", "S1", "app", "C01", "2026-11-02T02:00:00Z", 100000, 0, "paid"),
			o("B02", "S1", "store", "C03", "2026-11-03T04:00:00Z", 60000, 0, "paid"),
			o("B03", "S1", "app", "C04", "2026-11-08T06:00:00Z", 45000, 45000, "refunded"),
			o("B04", "S1", "store", "C05", "2026-11-15T08:00:00Z", 70000, 0, "paid"),
			o("B05", "S1", "app", "C06", "2026-11-21T09:00:00Z", 52000, 0, "paid"),
			o("B06", "S1", "app", "C07", "2026-11-28T10:00:00Z", 38000, 0, "paid"),
			// 华东 S2（单量小、退款多）
			o("B07", "S2", "app", "C08", "2026-11-04T03:00:00Z", 40000, 40000, "refunded"),
			o("B08", "S2", "store", "C09", "2026-11-10T05:00:00Z", 30000, 10000, "refunded"),
			o("B09", "S2", "app", "C10", "2026-11-19T07:00:00Z", 26000, 0, "paid"),
			o("B10", "S2", "app", "C08", "2026-11-25T02:00:00Z", 20000, 0, "cancelled"),
			// 华东 S3：只有两笔，按门店分组时低于最小分组
			o("B11", "S3", "store", "C12", "2026-11-06T06:00:00Z", 90000, 0, "paid"),
			o("B12", "S3", "app", "C13", "2026-11-22T06:00:00Z", 15000, 0, "paid"),
			// 华南
			o("B13", "S4", "app", "C14", "2026-11-05T04:00:00Z", 110000, 0, "paid"),
			o("B14", "S4", "store", "C15", "2026-11-12T04:00:00Z", 64000, 0, "paid"),
			o("B15", "S4", "app", "C16", "2026-11-26T04:00:00Z", 48000, 12000, "refunded"),
			o("B16", "S5", "store", "C17", "2026-11-09T04:00:00Z", 39000, 0, "paid"),
			o("B17", "S5", "app", "C18", "2026-11-17T04:00:00Z", 41000, 0, "paid"),
			o("B18", "S5", "app", "C19", "2026-11-29T04:00:00Z", 35000, 0, "paid"),
			// 华北
			o("B19", "S6", "app", "C20", "2026-11-07T04:00:00Z", 72000, 0, "paid"),
			o("B20", "S6", "store", "C21", "2026-11-14T04:00:00Z", 58000, 58000, "refunded"),
			o("B21", "S6", "app", "C22", "2026-11-23T04:00:00Z", 66000, 0, "paid"),
			// 新开门店 S9，尚未分配区域
			o("B22", "S9", "store", "C23", "2026-11-11T04:00:00Z", 27000, 0, "paid"),
			o("B23", "S9", "app", "C24", "2026-11-18T04:00:00Z", 33000, 0, "paid"),
			o("B24", "S9", "app", "C25", "2026-11-27T04:00:00Z", 30000, 0, "paid"),
			// 北京时间 11 月 30 日 23:30 下单（UTC 已是 15:30，同属 11 月）
			o("B25", "S4", "app", "C26", "2026-11-30T15:30:00Z", 25000, 0, "paid"),
			// 北京时间 12 月 1 日 07:00 下单；按 UTC 截取月份会误归 11 月
			o("C01", "S1", "app", "C27", "2026-11-30T23:00:00Z", 44000, 0, "paid"),
			o("C02", "S4", "store", "C28", "2026-12-02T05:00:00Z", 61000, 0, "paid"),
			o("C03", "S6", "app", "C29", "2026-12-03T09:00:00Z", 23000, 0, "paid"),
			// 北京时间 12 月 4 日 08:00：晚于数据加载时刻，不在快照的完整范围内
			o("C04", "S1", "app", "C30", "2026-12-04T00:00:00Z", 99000, 0, "paid"),
		},
	}
}
