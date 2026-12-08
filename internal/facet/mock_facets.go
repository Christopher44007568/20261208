package facet

// Mock facet catalog. Every option carries its own provenance so the explorer
// can answer "why is this unavailable / skipped" and "where does it come
// from" at every history checkpoint.

var (
	srcWeather = Source{Name: "国家气象数据中心", Feed: "weather-obs/v3", Detail: "地面观测与格点预报"}
	srcTraffic = Source{Name: "市交通委员会", Feed: "traffic-flow/v2", Detail: "道路与公交观测"}
	srcHealth  = Source{Name: "市卫生健康委", Feed: "health-open/v1", Detail: "公共卫生统计"}
	srcStats   = Source{Name: "市统计局", Feed: "econ-quarterly/v4", Detail: "季度经济核算"}
	srcEdu     = Source{Name: "市教育局", Feed: "edu-catalog/v2", Detail: "教育事业统计"}
	srcGrid    = Source{Name: "市电网公司", Feed: "grid-meter/v1", Detail: "用电采集"}
	srcFmt     = Source{Name: "开放数据平台格式登记", Feed: "fmt-registry/v1"}
	srcLicense = Source{Name: "许可协议登记处", Feed: "license-registry/v1"}
	srcRegion  = Source{Name: "行政区划字典 GB/T 2260", Feed: "region-gbt2260/v2"}
	srcM49     = Source{Name: "UN M49 区域字典", Feed: "region-m49/v1"}
	srcFreq    = Source{Name: "更新频率字典", Feed: "freq-dict/v1"}
	srcStatus  = Source{Name: "开放数据目录审批流", Feed: "catalog-status/v1"}
	srcLegal   = Source{Name: "市司法局合规审查", Feed: "license-review/restricted"}
)

func mockFacets() []Facet {
	return []Facet{
		{
			Key: "domain", Label: "数据领域", Description: "数据集所属业务领域",
			Options: []Option{
				{Value: "weather", Label: "气象监测", Source: srcWeather},
				{Value: "transport", Label: "交通出行", Source: srcTraffic},
				{Value: "health", Label: "医疗健康", Source: srcHealth},
				{Value: "finance", Label: "金融经济", Source: srcStats},
				{Value: "education", Label: "教育科研", Source: srcEdu},
				{
					Value: "energy", Label: "能源电力", Source: srcGrid, Skipped: true,
					SkipReason: "上游能源馈源在本快照窗口返回 403（采集授权未续期），同步任务跳过该分面值，未产生可计数记录；选项保留占位以便追溯。",
				},
			},
		},
		{
			Key: "format", Label: "数据格式", Description: "数据集的分发格式（可多选）",
			Options: []Option{
				{Value: "csv", Label: "CSV 表格", Source: srcFmt},
				{Value: "json", Label: "JSON", Source: srcFmt},
				{Value: "parquet", Label: "Parquet 列存", Source: srcFmt},
				{Value: "api", Label: "在线 API", Source: Source{Name: "各发布单位 API 网关", Feed: "api-gateway/v2"}},
				{Value: "xlsx", Label: "Excel 工作簿", Source: srcFmt},
			},
		},
		{
			Key: "license", Label: "许可协议", Description: "数据使用许可",
			Options: []Option{
				{Value: "ccby", Label: "CC-BY 4.0", Source: srcLicense},
				{Value: "cc0", Label: "CC0 1.0", Source: srcLicense},
				{Value: "mit", Label: "MIT", Source: srcLicense},
				{Value: "custom", Label: "自定义开放", Source: Source{Name: "各数据发布单位", Feed: "license-custom/v1"}},
				{
					Value: "restricted", Label: "受限使用", Source: srcLegal, Skipped: true,
					SkipReason: "法务审查尚未完成，上游跳过 restricted 许可值的索引与计数；在任何历史检查点中都可查看本原因与来源。",
				},
			},
		},
		{
			Key: "region", Label: "覆盖区域", Description: "数据覆盖的地理范围",
			Options: []Option{
				{Value: "north", Label: "华北", Source: srcRegion},
				{Value: "east", Label: "华东", Source: srcRegion},
				{Value: "south", Label: "华南", Source: srcRegion},
				{Value: "west", Label: "西南", Source: srcRegion},
				{Value: "overseas", Label: "海外", Source: srcM49},
			},
		},
		{
			Key: "freq", Label: "更新频率", Description: "数据更新节奏",
			Options: []Option{
				{Value: "realtime", Label: "实时", Source: srcFreq},
				{Value: "daily", Label: "每日", Source: srcFreq},
				{Value: "weekly", Label: "每周", Source: srcFreq},
				{Value: "monthly", Label: "每月", Source: srcFreq},
				{Value: "quarterly", Label: "季度", Source: srcFreq},
			},
		},
		{
			Key: "status", Label: "开放状态", Description: "目录审批与上线状态",
			Options: []Option{
				{Value: "published", Label: "已发布", Source: srcStatus},
				{Value: "review", Label: "待审核", Source: srcStatus},
				{Value: "offline", Label: "已下线", Source: srcStatus},
			},
		},
	}
}
