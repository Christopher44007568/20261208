package server

import (
	"strconv"
	"strings"
)

type Rule struct {
	ID          string
	Name        string
	Description string
	Apply       func(value string) string
}

// Rules 是工作台内置的可批量套用规则集合。
var Rules = map[string]Rule{
	"trim_whitespace": {
		ID: "trim_whitespace", Name: "去除首尾空格",
		Description: "去除文本字段首尾的空白字符",
		Apply:       strings.TrimSpace,
	},
	"normalize_number": {
		ID: "normalize_number", Name: "金额数值化",
		Description: "去除金额中的千分位逗号，保留小数",
		Apply: func(value string) string {
			return strings.ReplaceAll(value, ",", "")
		},
	},
	"fix_email": {
		ID: "fix_email", Name: "修复邮箱格式",
		Description: "把 # 等误写符号替换为 @",
		Apply: func(value string) string {
			fixed := strings.ReplaceAll(value, "#", "@")
			fixed = strings.ReplaceAll(fixed, " ", "")
			return fixed
		},
	},
	"lowercase": {
		ID: "lowercase", Name: "统一为小写",
		Description: "把字段值整体转为小写",
		Apply:       strings.ToLower,
	},
	"uppercase": {
		ID: "uppercase", Name: "统一为大写",
		Description: "把字段值整体转为大写",
		Apply:       strings.ToUpper,
	},
	"abs_number": {
		ID: "abs_number", Name: "负数转正数",
		Description: "把负金额取绝对值",
		Apply: func(value string) string {
			number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return strings.TrimPrefix(value, "-")
			}
			if number < 0 {
				number = -number
			}
			return strconv.FormatFloat(number, 'f', -1, 64)
		},
	},
	"normalize_phone": {
		ID: "normalize_phone", Name: "手机号去格式符",
		Description: "去除手机号中的空格与连字符",
		Apply: func(value string) string {
			cleaned := strings.ReplaceAll(value, " ", "")
			return strings.ReplaceAll(cleaned, "-", "")
		},
	},
}

// ruleForAnomaly 根据异常类型与字段选择规则；同一异常类型在不同字段可走不同规则。
func ruleForAnomaly(an Anomaly) (Rule, string, bool) {
	switch an.AnomalyType {
	case "whitespace":
		return Rules["trim_whitespace"], "检测到首尾多余空格，按 trim 规则去除", true
	case "non_numeric":
		return Rules["normalize_number"], "金额包含千分位分隔符，按数值化规则清理", true
	case "invalid_email":
		return Rules["fix_email"], "邮箱缺少 @，按邮箱修复规则替换误写符号", true
	case "negative":
		return Rules["abs_number"], "金额为负数，按取绝对值规则修正符号", true
	case "invalid_phone":
		return Rules["normalize_phone"], "手机号含空格/连字符，按手机号标准化规则清理", true
	case "case":
		if an.Field == "code" {
			return Rules["uppercase"], "客户编码应统一为大写", true
		}
		return Rules["lowercase"], "订单号应统一为小写", true
	}
	return Rule{}, "", false
}

func findRecord(sc *Scenario, recordID string) *Record {
	for _, rec := range sc.Records {
		if rec.ID == recordID {
			return rec
		}
	}
	return nil
}

func findAnomaly(rec *Record, anomalyID string) *Anomaly {
	for idx := range rec.Anomalies {
		if rec.Anomalies[idx].ID == anomalyID {
			return &rec.Anomalies[idx]
		}
	}
	return nil
}
