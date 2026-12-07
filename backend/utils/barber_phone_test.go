package utils

import "testing"

// Test_IsMainlandPhone 大陆 11 位格式校验：第二位必须 3-9。
func Test_IsMainlandPhone(t *testing.T) {
	valid := []string{"13800000000", "15912345678", "19900000000"}
	for _, p := range valid {
		if !IsMainlandPhone(p) {
			t.Errorf("%s 应判定为大陆手机号", p)
		}
	}
	invalid := []string{"12345678901", "12800000000", "1380000000", "138000000001", "abc", ""}
	for _, p := range invalid {
		if IsMainlandPhone(p) {
			t.Errorf("%s 不应判定为大陆手机号", p)
		}
	}
}

// Test_NormalizePhone 去除空格、短横线、括号后应得到纯数字串。
func Test_NormalizePhone(t *testing.T) {
	cases := map[string]string{
		"138 0000 0000":  "13800000000",
		"138-0000-0000":  "13800000000",
		" 13800000000 ":  "13800000000",
		"(138)00000000":  "13800000000",
		"（138）00000000": "13800000000",
	}
	for in, want := range cases {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// Test_MaskPhone 脱敏必须保留前 3 后 4，且任何长度都不得原样返回。
func Test_MaskPhone(t *testing.T) {
	cases := map[string]string{
		"13800000000": "138****0000",
		"13812345678": "138****5678",
		"":            "",
	}
	for in, want := range cases {
		if got := MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q，期望 %q", in, got, want)
		}
	}

	// 非 11 位号码也必须脱敏，MUST NOT 原样返回。
	for _, p := range []string{"1380000", "138000", "13", "1"} {
		got := MaskPhone(p)
		if got == p {
			t.Errorf("MaskPhone(%q) 原样返回了明文，必须脱敏", p)
		}
		if got == "" {
			t.Errorf("MaskPhone(%q) 返回空串", p)
		}
	}
}

// Test_PhoneLastFour 后四位提取，短号返回原串。
func Test_PhoneLastFour(t *testing.T) {
	if got := PhoneLastFour("13800001234"); got != "1234" {
		t.Errorf("期望 1234，实际 %q", got)
	}
	if got := PhoneLastFour("138 0000 1234"); got != "1234" {
		t.Errorf("带空格也应提取后四位，实际 %q", got)
	}
	if got := PhoneLastFour("123"); got != "123" {
		t.Errorf("短号应返回原串，实际 %q", got)
	}
}
