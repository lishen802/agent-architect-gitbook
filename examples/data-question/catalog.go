package main

// 指标目录、术语表与维度：受控问数的“口径”全部登记在这里。
// 模型只能引用这里的标识；目录之外的指标、维度和取值一律由系统校验拒绝。

// Metric 是一个已登记的指标。比率指标按分组分别累计分子与分母，最后相除，
// 不对下级分组的比率求平均。
type Metric struct {
	ID         string
	Name       string
	Version    string
	Definition string
	Unit       string // yuan | count | ratio
	Ratio      bool
	Include    func(Order) bool
	Num        func(Order) int64
	Den        func(Order) int64 // 仅比率指标使用
	Dims       []string          // 允许的分组维度
}

func notCancelled(o Order) bool { return o.Status != "cancelled" }

var stdDims = []string{"region", "store", "channel", "month", "day"}

// Metrics 是指标目录。金额以分为单位累计，展示时再换算为元。
var Metrics = map[string]*Metric{
	"net_revenue": {
		ID: "net_revenue", Name: "净收入", Version: "v2", Unit: "yuan",
		Definition: "未取消订单的金额减去退款金额；按下单时间（北京时间）归属日期",
		Include:    notCancelled,
		Num:        func(o Order) int64 { return o.Amount - o.Refunded },
		Dims:       stdDims,
	},
	"gross_sales": {
		ID: "gross_sales", Name: "销售总额", Version: "v1", Unit: "yuan",
		Definition: "未取消订单的金额，不扣退款；按下单时间（北京时间）归属日期",
		Include:    notCancelled,
		Num:        func(o Order) int64 { return o.Amount },
		Dims:       stdDims,
	},
	"order_count": {
		ID: "order_count", Name: "订单数", Version: "v1", Unit: "count",
		Definition: "未取消订单的笔数",
		Include:    notCancelled,
		Num:        func(o Order) int64 { return 1 },
		Dims:       stdDims,
	},
	"refund_rate": {
		ID: "refund_rate", Name: "退款率", Version: "v1", Unit: "ratio", Ratio: true,
		Definition: "有退款的未取消订单数除以未取消订单数；分组内分别累计后相除",
		Include:    notCancelled,
		Num: func(o Order) int64 {
			if o.Refunded > 0 {
				return 1
			}
			return 0
		},
		Den:  func(o Order) int64 { return 1 },
		Dims: stdDims,
	},
}

// Glossary 把业务说法映射到候选指标。候选多于一个时，必须由用户选择。
var Glossary = map[string][]string{
	"收入":  {"net_revenue"},
	"净收入": {"net_revenue"},
	"销售额": {"gross_sales", "net_revenue"},
	"订单数": {"order_count"},
	"退款率": {"refund_rate"},
	"表现":  {"net_revenue", "order_count", "refund_rate"},
}

// Dimension 描述一个维度怎样从订单取值。
type Dimension struct {
	ID       string
	Name     string
	Relation string // own：订单自身字段；many_to_one：经门店取唯一值；one_to_many：一个门店对应多个值；time：时间
	Detail   bool   // 明细级维度（如顾客），只允许在受控的明细流程中使用
	Filter   bool   // 能否作为过滤条件
}

var Dimensions = map[string]*Dimension{
	"region":   {ID: "region", Name: "区域", Relation: "many_to_one", Filter: true},
	"store":    {ID: "store", Name: "门店", Relation: "own", Filter: true},
	"channel":  {ID: "channel", Name: "渠道", Relation: "own", Filter: true},
	"month":    {ID: "month", Name: "月份", Relation: "time"},
	"day":      {ID: "day", Name: "日期", Relation: "time"},
	"manager":  {ID: "manager", Name: "店长", Relation: "one_to_many"},
	"customer": {ID: "customer", Name: "顾客", Relation: "own", Detail: true},
}

// Unassigned 是区域为空的门店在结果中的分组名。空值单独成组，不并入任何区域，也不丢弃。
const Unassigned = "未分配"
