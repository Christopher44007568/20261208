package facet

// mockRecords is the deterministic catalog fixture. Slice order is the
// original stable result order; Record.ID is the stable identity that survives
// any filter/clear/checkpoint round trip. The overlaps below are intentional:
//
//   - weather has no overseas record (weather+overseas count is 0),
//   - every monthly record is CSV (exclude csv empties freq=monthly),
//   - weather never uses xlsx while finance has an xlsx+mit record,
//   - transport realtime lives only in north/east; south realtime exists
//     only for weather.
func mockRecords() []Record {
	return []Record{
		rec("ds-001", "华北地面气象观测站网", srcWeather, vals(
			"domain", "weather", "format", "csv|json", "license", "ccby",
			"region", "north", "freq", "realtime", "status", "published")),
		rec("ds-002", "华东降水格点产品", srcWeather, vals(
			"domain", "weather", "format", "json", "license", "cc0",
			"region", "east", "freq", "daily", "status", "published")),
		rec("ds-003", "华南台风路径实时", srcWeather, vals(
			"domain", "weather", "format", "api", "license", "ccby",
			"region", "south", "freq", "realtime", "status", "published")),
		rec("ds-004", "西南山地气候周报", srcWeather, vals(
			"domain", "weather", "format", "parquet", "license", "ccby",
			"region", "west", "freq", "weekly", "status", "published")),
		rec("ds-005", "华北空气质量气象联动", srcWeather, vals(
			"domain", "weather", "format", "csv", "license", "mit",
			"region", "north", "freq", "daily", "status", "review")),
		rec("ds-006", "全国气象灾害预警", srcWeather, vals(
			"domain", "weather", "format", "api|json", "license", "ccby",
			"region", "north", "freq", "realtime", "status", "published")),
		rec("ds-007", "城市交通月度流量报表", srcTraffic, vals(
			"domain", "transport", "format", "csv", "license", "ccby",
			"region", "north", "freq", "monthly", "status", "published")),
		rec("ds-008", "教育事业月度统计", srcEdu, vals(
			"domain", "education", "format", "csv|xlsx", "license", "custom",
			"region", "east", "freq", "monthly", "status", "published")),
		rec("ds-009", "金融经济季度 Excel 月报", srcStats, vals(
			"domain", "finance", "format", "xlsx", "license", "mit",
			"region", "east", "freq", "quarterly", "status", "published")),
		rec("ds-010", "城市公交实时到站", srcTraffic, vals(
			"domain", "transport", "format", "api", "license", "ccby",
			"region", "north", "freq", "realtime", "status", "published")),
		rec("ds-011", "高速公路实时路况", srcTraffic, vals(
			"domain", "transport", "format", "api", "license", "ccby",
			"region", "east", "freq", "realtime", "status", "published")),
		rec("ds-012", "交通拥堵指数周报", srcTraffic, vals(
			"domain", "transport", "format", "csv", "license", "ccby",
			"region", "north", "freq", "weekly", "status", "published")),
		rec("ds-013", "地铁每日客流", srcTraffic, vals(
			"domain", "transport", "format", "json", "license", "cc0",
			"region", "east", "freq", "daily", "status", "published")),
		rec("ds-014", "医院门诊量日报", srcHealth, vals(
			"domain", "health", "format", "csv", "license", "ccby",
			"region", "north", "freq", "daily", "status", "published")),
		rec("ds-015", "公共卫生监测周报", srcHealth, vals(
			"domain", "health", "format", "json|parquet", "license", "cc0",
			"region", "west", "freq", "weekly", "status", "published")),
		rec("ds-016", "医保结算月度数据", srcHealth, vals(
			"domain", "health", "format", "csv", "license", "custom",
			"region", "south", "freq", "monthly", "status", "review")),
		rec("ds-017", "宏观经济季度指标", srcStats, vals(
			"domain", "finance", "format", "csv|json", "license", "ccby",
			"region", "east", "freq", "quarterly", "status", "published")),
		rec("ds-018", "金融市场实时行情", srcStats, vals(
			"domain", "finance", "format", "api", "license", "mit",
			"region", "east", "freq", "realtime", "status", "published")),
		rec("ds-019", "高校科研经费年报", srcEdu, vals(
			"domain", "education", "format", "xlsx", "license", "cc0",
			"region", "north", "freq", "quarterly", "status", "published")),
		rec("ds-020", "在线课程开放资源目录", srcEdu, vals(
			"domain", "education", "format", "api|json", "license", "ccby",
			"region", "south", "freq", "daily", "status", "published")),
		rec("ds-021", "海外贸易伙伴统计", srcStats, vals(
			"domain", "finance", "format", "csv", "license", "ccby",
			"region", "overseas", "freq", "quarterly", "status", "published")),
		rec("ds-022", "国际教育合作项目", srcEdu, vals(
			"domain", "education", "format", "json", "license", "custom",
			"region", "overseas", "freq", "weekly", "status", "published")),
		rec("ds-023", "西南交通货运周报", srcTraffic, vals(
			"domain", "transport", "format", "parquet", "license", "ccby",
			"region", "west", "freq", "weekly", "status", "offline")),
		rec("ds-024", "华北医疗资源分布", srcHealth, vals(
			"domain", "health", "format", "json", "license", "ccby",
			"region", "north", "freq", "weekly", "status", "published")),
		rec("ds-025", "气象历史归档数据集", srcWeather, vals(
			"domain", "weather", "format", "parquet|csv", "license", "cc0",
			"region", "west", "freq", "quarterly", "status", "offline")),
		rec("ds-026", "区域经济实时看板", srcStats, vals(
			"domain", "finance", "format", "api", "license", "ccby",
			"region", "north", "freq", "realtime", "status", "published")),
	}
}
