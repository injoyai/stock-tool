package main

import (
	"sort"
	"time"

	"github.com/injoyai/logs"
	"github.com/injoyai/tdx"
	"github.com/injoyai/tdx/protocol"
)

// pullToday 拉取单只股票当天分时成交,失败重试
func pullToday(m *tdx.Manage, code string) ([]*Trade, error) {
	var err error
	for i := 1; i <= DefaultRetry; i++ {
		var trades []*Trade
		trades, err = getTodayTrades(m, code)
		if err == nil {
			return trades, nil
		}
		logs.Errorf("[%s] 拉取失败(%d/%d): %v", code, i, DefaultRetry, err)
		if i < DefaultRetry {
			time.Sleep(time.Second)
		}
	}
	return nil, err
}

// getTodayTrades 获取单只股票当天全部分时成交
func getTodayTrades(m *tdx.Manage, code string) ([]*Trade, error) {
	var resp *protocol.TradeResp
	err := m.Do(func(c *tdx.Client) error {
		var err error
		resp, err = c.GetTradeAll(code)
		return err
	})
	if err != nil {
		return nil, err
	}

	date, _ := FromTime(time.Now())
	trades := make([]*Trade, 0, len(resp.List))
	for _, v := range resp.List {
		_, minute := FromTime(v.Time)
		trades = append(trades, &Trade{
			Date:   date,
			Time:   minute,
			Price:  v.Price,
			Volume: v.Volume,
			Order:  v.Number,
			Status: v.Status,
		})
	}

	//接口分页数据是倒序的,按时间升序导出
	sort.Slice(trades, func(i, j int) bool {
		return trades[i].Time < trades[j].Time
	})

	return trades, nil
}
