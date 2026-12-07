package utils

import (
	"fmt"
	"time"
)

// 单据号生成（见 openspec/changes/barber-core/design.md 第八节）。
//
// 格式：<前缀><YYYYMMDD><6 位当日序列>，如 ORD20261207000001。
// 本文件只提供纯函数格式化；「当日序列」的取值由 service 层在事务内查询
// （当日该前缀的最大序号 + 1），并由各表的唯一索引兜底。
//
// 为什么不在这里查库：utils 层保持无状态、无 DB 依赖，序列查询需要事务上下文，
// 放在 service 层才能与单据创建同事务。

// 单据号前缀常量。前缀 MUST 与各表的唯一索引配套，改动需同步 spec。
const (
	SerialPrefixOrder      = "ORD" // 订单
	SerialPrefixRecharge   = "RCH" // 充值
	SerialPrefixCard       = "CRD" // 次卡
	SerialPrefixImport     = "IMP" // 导入批次
	SerialPrefixLedger     = "LDG" // 余额流水
	SerialPrefixPointsFlow = "PLG" // 积分流水
	SerialPrefixRedeem     = "RDM" // 兑换（预留，本次不产生）
	SerialPrefixRefund     = "RFD" // 订单退款记录
)

// BuildSerialNo 按前缀、日期与当日序列生成单据号。
//
// seq 从 1 开始；超过 6 位时自然溢出为 7 位，唯一索引仍保证不重复，
// 但同日 100 万单已远超单店场景（并发 ≤ 20），不额外拦截。
func BuildSerialNo(prefix string, day time.Time, seq int64) string {
	return fmt.Sprintf("%s%s%06d", prefix, day.Format("20060102"), seq)
}

// SerialDayRange 返回给定时间所在自然日的起止时间（本地时区），供 service 层查询当日最大序列。
//
// 用 [start, end) 半开区间，避免 BETWEEN 在边界上的重复与遗漏。
func SerialDayRange(t time.Time) (start, end time.Time) {
	start = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	end = start.AddDate(0, 0, 1)
	return start, end
}
