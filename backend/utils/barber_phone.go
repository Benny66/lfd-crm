package utils

import (
	"regexp"
	"strings"
)

// 手机号相关工具（见 openspec/changes/barber-core/specs/barber-account/spec.md）。
//
// 本期只做格式校验与展示脱敏，MUST NOT 做字段级加密（用户已拍板）。
// 后续加密的迁移路径见 design 风险表：增加 phone_hash（唯一索引）+ phone_cipher（密文）。

// mainlandPhoneRe 大陆 11 位手机号：1 开头，第二位 3-9。
var mainlandPhoneRe = regexp.MustCompile(`^1[3-9]\d{9}$`)

// IsMainlandPhone 判断是否大陆 11 位手机号。
//
// PRD 3.1.5 要求「号码非大陆手机号允许录入，前端给出格式提示但不强制拦截」，
// 故本函数只用于「提示」与「严格场景校验」，是否拦截由调用方按场景决定。
func IsMainlandPhone(phone string) bool {
	return mainlandPhoneRe.MatchString(phone)
}

// NormalizePhone 去除首尾空格与常见分隔符（空格、短横线、括号），返回纯数字串。
func NormalizePhone(phone string) string {
	replacer := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "（", "", "）", "")
	return strings.TrimSpace(replacer.Replace(phone))
}

// MaskPhone 手机号脱敏：保留前 3 位与后 4 位，中间以 * 替代。
//
// 非 11 位号码（如海外号、短号）按长度分档兜底脱敏，保证任何长度的号码都
// 不会原样返回——7 位号码前 3 后 4 恰好占满，此时 MUST 额外补 1 个星号，
// 否则会退化成明文（该缺陷由 Test_MaskPhone 捕获）。
func MaskPhone(phone string) string {
	p := NormalizePhone(phone)
	n := len(p)
	switch {
	case n == 0:
		return ""
	case n >= 11:
		return p[:3] + "****" + p[n-4:]
	case n >= 7:
		mid := n - 7
		if mid < 1 {
			mid = 1
		}
		return p[:3] + strings.Repeat("*", mid) + p[n-4:]
	case n >= 3:
		return p[:1] + strings.Repeat("*", n-2) + p[n-1:]
	default:
		return strings.Repeat("*", n)
	}
}

// PhoneLastFour 取手机号后四位，用于列表按后四位检索。
//
// 号码不足 4 位时返回原串，避免检索条件把短号全部排除。
func PhoneLastFour(phone string) string {
	p := NormalizePhone(phone)
	if len(p) <= 4 {
		return p
	}
	return p[len(p)-4:]
}
