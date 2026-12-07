package expr

import "fmt"

// Value is the immutable runtime value used by condition expressions.
type Value struct {
	num float64
	str string
	boo bool
	typ valueType
}

type valueType int

const (
	vNum valueType = iota
	vStr
	vBool
)

func Number(n float64) Value { return Value{typ: vNum, num: n} }
func String(s string) Value  { return Value{typ: vStr, str: s} }
func Bool(b bool) Value      { return Value{typ: vBool, boo: b} }

func (v Value) IsNumber() bool { return v.typ == vNum }
func (v Value) IsString() bool { return v.typ == vStr }
func (v Value) IsBool() bool   { return v.typ == vBool }

func (v Value) Number() (float64, error) {
	if v.typ != vNum {
		return 0, fmt.Errorf("期望数字，得到 %s", v.typeName())
	}
	return v.num, nil
}

func (v Value) StringVal() (string, error) {
	if v.typ != vStr {
		return "", fmt.Errorf("期望字符串，得到 %s", v.typeName())
	}
	return v.str, nil
}

func (v Value) BoolVal() (bool, error) {
	if v.typ != vBool {
		return false, fmt.Errorf("期望布尔值，得到 %s", v.typeName())
	}
	return v.boo, nil
}

func (v Value) truthy() bool {
	switch v.typ {
	case vBool:
		return v.boo
	case vNum:
		return v.num != 0
	case vStr:
		return v.str != ""
	}
	return false
}

func (v Value) typeName() string {
	switch v.typ {
	case vNum:
		return "数字"
	case vStr:
		return "字符串"
	case vBool:
		return "布尔值"
	}
	return "未知"
}

// Display renders a value for trace and UI output.
func (v Value) Display() string {
	switch v.typ {
	case vBool:
		if v.boo {
			return "true"
		}
		return "false"
	case vStr:
		return v.str
	case vNum:
		return formatNum(v.num)
	}
	return ""
}

func formatNum(n float64) string {
	if n == float64(int64(n)) {
		return fmt.Sprintf("%d", int64(n))
	}
	return fmt.Sprintf("%g", n)
}
