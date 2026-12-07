package utils

import (
	"testing"
	"time"
)

// Test_BuildSerialNo 单据号格式：前缀 + YYYYMMDD + 6 位序列。
func Test_BuildSerialNo(t *testing.T) {
	day := time.Date(2026, 12, 7, 10, 30, 0, 0, time.Local)

	cases := []struct {
		prefix string
		seq    int64
		want   string
	}{
		{SerialPrefixOrder, 1, "ORD20261207000001"},
		{SerialPrefixRecharge, 42, "RCH20261207000042"},
		{SerialPrefixCard, 999999, "CRD20261207999999"},
		{SerialPrefixImport, 1, "IMP20261207000001"},
	}
	for _, c := range cases {
		if got := BuildSerialNo(c.prefix, day, c.seq); got != c.want {
			t.Errorf("BuildSerialNo(%s, %v, %d) = %q，期望 %q", c.prefix, day, c.seq, got, c.want)
		}
	}
}

// Test_SerialDayRange 当日区间必须是半开区间 [00:00, 次日 00:00)。
func Test_SerialDayRange(t *testing.T) {
	// 用当天任意时刻（含 23:59:59）验证都落在同一自然日区间内。
	for _, hour := range []int{0, 10, 23} {
		probe := time.Date(2026, 12, 7, hour, 59, 59, 0, time.Local)
		start, end := SerialDayRange(probe)

		if start.Hour() != 0 || start.Minute() != 0 || start.Second() != 0 {
			t.Errorf("起点应为 00:00:00，实际 %v", start)
		}
		if !end.Equal(start.AddDate(0, 0, 1)) {
			t.Errorf("终点应为次日 00:00:00，实际 %v", end)
		}
		if probe.Before(start) || !probe.Before(end) {
			t.Errorf("探测时间 %v 必须落在 [%v, %v) 内", probe, start, end)
		}
	}
}

// Test_BuildSerialNo_DifferentDays 不同日期的同日序列互不干扰（序列由 service 层按日重置）。
func Test_BuildSerialNo_DifferentDays(t *testing.T) {
	d1 := time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 12, 8, 0, 0, 0, 0, time.Local)

	a := BuildSerialNo(SerialPrefixOrder, d1, 1)
	b := BuildSerialNo(SerialPrefixOrder, d2, 1)
	if a == b {
		t.Fatalf("不同日期的同序列单据号必须不同，实际都是 %q", a)
	}
}
