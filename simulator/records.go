package main

import (
	"fmt"
	"time"
)

// Record is a mock business record keyed by BizKey.
type Record struct {
	BizKey    string    `json:"bizKey"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	Kind      string    `json:"kind"`
	Payload   string    `json:"payload"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// seedRecords is the deterministic fixture set served by the simulator.
var seedRecords = []Record{
	{
		BizKey:  "cust-1001",
		Name:    "华东区客户档案",
		Summary: "高优先级客户，含两个待跟进商机。",
		Kind:    "customer",
		Payload: "region=east; opportunities=2; owner=zhao.li",
	},
	{
		BizKey:  "cust-1002",
		Name:    "华南区客户档案",
		Summary: "续约谈判中，合同月底到期。",
		Kind:    "customer",
		Payload: "region=south; renewal=2026-12-31; owner=mei.sun",
	},
	{
		BizKey:  "order-2001",
		Name:    "订单 #2001",
		Summary: "三行明细，等待仓库确认。",
		Kind:    "order",
		Payload: "lines=3; status=awaiting-warehouse",
	},
	{
		BizKey:  "order-2002",
		Name:    "订单 #2002",
		Summary: "已发货，物流单号 SF-55667788。",
		Kind:    "order",
		Payload: "lines=1; status=shipped; tracking=SF-55667788",
	},
	{
		BizKey:  "notice-3001",
		Name:    "系统维护公告",
		Summary: "本周日 02:00-04:00 例行维护。",
		Kind:    "notice",
		Payload: "window=Sun 02:00-04:00; impact=read-only",
	},
}

// recordIndex maps business keys to records.
var recordIndex = func() map[string]Record {
	index := make(map[string]Record, len(seedRecords))
	now := time.Now().UTC()
	for idx, rec := range seedRecords {
		rec.UpdatedAt = now.Add(-time.Duration(idx) * time.Hour)
		index[rec.BizKey] = rec
	}
	return index
}()

// lookupRecord returns the record for a business key.
func lookupRecord(bizKey string) (Record, error) {
	rec, ok := recordIndex[bizKey]
	if !ok {
		return Record{}, fmt.Errorf("record not found for business key %q", bizKey)
	}
	return rec, nil
}
