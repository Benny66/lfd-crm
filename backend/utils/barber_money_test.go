package utils

import "testing"

// Test_ValidateCents_RejectsNegative 金额为负必须报错，且错误信息带字段名。
func Test_ValidateCents_RejectsNegative(t *testing.T) {
	if err := ValidateCents("充值本金", -1); err == nil {
		t.Fatal("负数金额必须被拒绝")
	}
	if err := ValidateCents("充值本金", 0); err != nil {
		t.Fatalf("0 元是合法金额，不应报错: %v", err)
	}
	if err := ValidateCents("充值本金", 50000); err != nil {
		t.Fatalf("50000 分是合法金额，不应报错: %v", err)
	}
}

// Test_ValidateYuanToCents 覆盖元到分的换算：两位小数合法、超过两位小数被拒、负数被拒。
func Test_ValidateYuanToCents(t *testing.T) {
	cases := []struct {
		name    string
		yuan    float64
		want    int64
		wantErr bool
	}{
		{"整数元", 500, 50000, false},
		{"一位小数", 12.5, 1250, false},
		{"两位小数", 128.5, 12850, false},
		{"三位小数被拒", 12.345, 0, true},
		{"负数被拒", -1, 0, true},
		{"零", 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateYuanToCents("金额", c.yuan)
			if c.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if got != c.want {
				t.Fatalf("期望 %d 分，实际 %d 分", c.want, got)
			}
		})
	}
}

// Test_CentsToYuanString 分转元字符串必须固定两位小数，且负数带负号。
func Test_CentsToYuanString(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{12850, "128.50"},
		{100000, "1000.00"},
		{-1250, "-12.50"},
	}
	for _, c := range cases {
		if got := CentsToYuanString(c.cents); got != c.want {
			t.Errorf("CentsToYuanString(%d) = %q，期望 %q", c.cents, got, c.want)
		}
	}
}

// Test_FormatYuan 展示串必须带「元」后缀。
func Test_FormatYuan(t *testing.T) {
	if got := FormatYuan(50000); got != "500.00 元" {
		t.Fatalf("FormatYuan(50000) = %q，期望 \"500.00 元\"", got)
	}
}
