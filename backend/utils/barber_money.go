package utils

import (
	"errors"
	"fmt"
)

// 金额统一以整数「分」存储与传输（见 openspec/changes/barber-core/design.md 第一节）。
// 本文件提供「分 ↔ 元」的换算与校验，MUST NOT 引入浮点累加。

// ErrAmountNegative 金额为负
var ErrAmountNegative = errors.New("金额不能为负")

// ErrAmountNotInteger 金额不是整数分
var ErrAmountNotInteger = errors.New("金额必须为非负整数（单位：分）")

// ValidateCents 校验金额（单位：分）是否为非负整数。
//
// 校验失败时返回带字段名的中文错误，便于 controller 直接转成业务码 400。
// 入参为 int64，天然是整数；这里防的是「调用方用浮点换算后截断」的误用，
// 故同时提供 ValidateYuan 供前端传元时校验小数位。
func ValidateCents(field string, cents int64) error {
	if cents < 0 {
		return fmt.Errorf("%s不能为负", field)
	}
	return nil
}

// ValidateYuanToCents 把「元」换算为「分」，并校验最多两位小数且非负。
//
// 用于导入模板等以「元」为单位的入口：先按 100 放大，再拒绝带小数的结果，
// 避免 12.5 元被静默截断成 1250 分或 12.50 元变成 1250 分之外的误差。
func ValidateYuanToCents(field string, yuan float64) (int64, error) {
	if yuan < 0 {
		return 0, fmt.Errorf("%s不能为负", field)
	}
	cents := yuan * 100
	rounded := float64(int64(cents + 0.5))
	if cents-rounded > 0.0001 || rounded-cents > 0.0001 {
		return 0, fmt.Errorf("%s最多保留两位小数", field)
	}
	return int64(rounded), nil
}

// CentsToYuanString 把「分」格式化为两位小数的「元」字符串，仅用于展示与导出。
//
// MUST NOT 用其结果再参与运算——字符串只进不出。
func CentsToYuanString(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// FormatYuan 把「分」格式化为带「元」后缀的展示串。
func FormatYuan(cents int64) string {
	return CentsToYuanString(cents) + " 元"
}
