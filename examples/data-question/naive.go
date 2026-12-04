package main

import "fmt"

// 常见错误做法的对照计算，只用于报告与测试中的比较，不参与正式问数。

// NaiveUTCMonth：直接按 UTC 截取月份。
func NaiveUTCMonth(snap *Snapshot, m *Metric, month string) string {
	var n int64
	for _, o := range snap.Orders {
		if m.Include(o) && o.At.Format("2006-01") == month {
			n += m.Num(o)
		}
	}
	return format(m, n, 0)
}

// NaiveInnerJoinTotal：与区域表内连接，区域为空的门店被悄悄丢掉。
func NaiveInnerJoinTotal(snap *Snapshot, m *Metric, p *Plan) string {
	var n int64
	for _, o := range snap.Orders {
		at := o.At.In(CST)
		if at.Before(p.Start) || !at.Before(p.End) || !m.Include(o) || snap.Stores[o.Store].Region == "" {
			continue
		}
		n += m.Num(o)
	}
	return format(m, n, 0)
}

// NaiveAvgOfRatios：先算各门店的比率，再对门店取平均。
func NaiveAvgOfRatios(snap *Snapshot, m *Metric, p *Plan, region string) string {
	num, den := map[string]int64{}, map[string]int64{}
	for _, o := range snap.Orders {
		at := o.At.In(CST)
		if at.Before(p.Start) || !at.Before(p.End) || !m.Include(o) || snap.Stores[o.Store].Region != region {
			continue
		}
		num[o.Store] += m.Num(o)
		den[o.Store] += m.Den(o)
	}
	// 以千分之一个百分点累计，避免浮点
	var sum int64
	for s := range den {
		sum += num[s] * 100000 / den[s]
	}
	avg := sum / int64(len(den))
	t := (avg + 50) / 100 // 0.1 个百分点
	return fmt.Sprintf("%d.%d%%", t/10, t%10)
}

// NaiveFanoutByRegion：经“门店—店长”一对多关系联表后再按区域求和，有多位店长的门店被重复计数。
func NaiveFanoutByRegion(snap *Snapshot, m *Metric, p *Plan, region string) string {
	var n int64
	for _, o := range snap.Orders {
		at := o.At.In(CST)
		if at.Before(p.Start) || !at.Before(p.End) || !m.Include(o) || snap.Stores[o.Store].Region != region {
			continue
		}
		for range snap.Managers[o.Store] {
			n += m.Num(o)
		}
	}
	return format(m, n, 0)
}
