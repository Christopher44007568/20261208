package expr

import "testing"

func TestEvaluateArithmeticAndLogic(t *testing.T) {
	vars := map[string]Value{
		"amount": Number(1200),
		"vip":    Bool(true),
	}
	cases := []struct {
		src  string
		want string
	}{
		{"amount >= 1000", "true"},
		{"amount < 1000", "false"},
		{"vip == true && amount >= 1000", "true"},
		{"vip == false || amount >= 500", "true"},
		{"amount * 0.2", "240"},
		{"!(amount < 1000)", "true"},
		{"amount - 200", "1000"},
		{"amount / 2", "600"},
	}
	for _, tc := range cases {
		got, err := EvaluateString(tc.src, vars)
		if err != nil {
			t.Fatalf("%s 求值失败: %v", tc.src, err)
		}
		if got.Display() != tc.want {
			t.Fatalf("%s = %s, 期望 %s", tc.src, got.Display(), tc.want)
		}
	}
}

func TestUnknownVariable(t *testing.T) {
	if _, err := EvaluateString("missing + 1", map[string]Value{}); err == nil {
		t.Fatal("未定义变量应当报错")
	}
}

func TestDivideByZero(t *testing.T) {
	if _, err := EvaluateString("1 / 0", map[string]Value{}); err == nil {
		t.Fatal("除零应当报错")
	}
}

func TestTypeMismatch(t *testing.T) {
	vars := map[string]Value{"a": Number(1), "b": String("x")}
	if _, err := EvaluateString("a == b", vars); err == nil {
		t.Fatal("类型不匹配的比较应当报错")
	}
}

func TestSyntaxError(t *testing.T) {
	if _, err := Parse("amount >="); err == nil {
		t.Fatal("残缺表达式应当报语法错误")
	}
}
