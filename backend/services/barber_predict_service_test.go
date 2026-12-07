package services

import (
	"math"
	"testing"
	"time"
)

func day(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	return t
}

// V1 规则逐条对照 PRD 3.9.1：无历史走项目基准间隔。
func Test_Predict_NoHistory(t *testing.T) {
	p := PredictForMember(1, nil, IntervalPerm)
	if p.VisitCount != 0 || p.PredictDate != "" {
		t.Fatalf("无到店历史不应给出预测日期: %+v", p)
	}
	if p.Interval != IntervalPerm || p.Basis != "category" || p.Confidence != "low" {
		t.Fatalf("无历史应回退项目间隔: %+v", p)
	}
	if math.Abs(p.Prob30-30.0/90.0) > 0.001 {
		t.Fatalf("无历史 30 天概率应为 min(30/D_s,1): %v", p.Prob30)
	}
}

// 只有一次到店：n_i=0 → w=0 → interval=D_s，置信度低。
func Test_Predict_SingleVisit(t *testing.T) {
	p := PredictForMember(1, []time.Time{day("2026-11-01")}, IntervalHaircut)
	if p.SampleCount != 0 || p.Interval != 45 {
		t.Fatalf("单次到店间隔应等于基准 45: %+v", p)
	}
	if p.PredictDate != "2026-12-16" {
		t.Fatalf("预测日期 = 2026-11-01 + 45 天: %s", p.PredictDate)
	}
	// 区间 = ±max(7, 0.3*45=13.5) → 13 天
	// math.Round(13.5)=14（四舍五入远离零）
	if p.RangeStart != "2026-12-02" || p.RangeEnd != "2026-12-30" {
		t.Fatalf("预测区间错误: %s ~ %s", p.RangeStart, p.RangeEnd)
	}
}

// 两次到店只有 1 个间隔样本：w=min(1-1,5)/5=0 → 完全采用基准间隔（PRD 公式原样）。
func Test_Predict_TwoVisits_Blend(t *testing.T) {
	p := PredictForMember(1, []time.Time{day("2026-10-01"), day("2026-10-31")}, IntervalHaircut)
	if p.SampleCount != 1 {
		t.Fatalf("样本数应为 1: %+v", p)
	}
	if math.Abs(p.PersonalInterval-30) > 0.001 {
		t.Fatalf("个人间隔应为 30，实际 %v", p.PersonalInterval)
	}
	if math.Abs(p.Interval-45) > 0.001 {
		t.Fatalf("单样本 w=0，间隔应回退 45，实际 %v", p.Interval)
	}
	if p.Basis != "category" || p.Confidence != "low" {
		t.Fatalf("单样本应为基准来源+低置信: %+v", p)
	}
}

// 七次到店（6 个样本）：w=min(5,5)/5=1 → 完全用个人间隔，置信度高。
func Test_Predict_FullPersonal(t *testing.T) {
	dates := []time.Time{
		day("2026-01-01"), day("2026-02-01"), day("2026-03-04"),
		day("2026-04-03"), day("2026-05-04"), day("2026-06-03"), day("2026-07-04"),
	}
	p := PredictForMember(1, dates, IntervalPerm)
	if p.SampleCount != 6 || p.Basis != "personal" || p.Confidence != "high" {
		t.Fatalf("6 样本应完全采用个人间隔且高置信: %+v", p)
	}
	if math.Abs(p.Interval-p.PersonalInterval) > 0.001 {
		t.Fatalf("interval 应等于 d_i: %v vs %v", p.Interval, p.PersonalInterval)
	}
	// 30 天概率 = 间隔 ≤30 天的样本占比
	expect := 0.0
	for i := 1; i < len(dates); i++ {
		if dates[i].Sub(dates[i-1]).Hours()/24 <= 30 {
			expect++
		}
	}
	expect /= 6
	if math.Abs(p.Prob30-expect) > 0.001 {
		t.Fatalf("30 天概率应为 %v，实际 %v", expect, p.Prob30)
	}
}

// 去重：同一天多次订单只算一次到店。
func Test_Predict_DedupSameDay(t *testing.T) {
	visits := []time.Time{day("2026-11-01"), day("2026-11-01"), day("2026-11-20")}
	p := PredictForMember(1, visits, IntervalHaircut)
	if p.VisitCount != 2 || p.SampleCount != 1 {
		t.Fatalf("同日订单应去重: %+v", p)
	}
}

// 生命周期阈值：沉睡 > max(1.5×间隔,60)，流失 > max(3×间隔,180)。
func Test_ClassifyLifecycle(t *testing.T) {
	cases := []struct {
		days, interval float64
		want           string
	}{
		{30, 45, "normal"},
		{68, 45, "sleeping"},   // 1.5*45=67.5
		{200, 45, "lost"},      // 3*45=135 → max(135,180)=180
		{61, 20, "sleeping"},   // max(30,60)=60
		{50, 20, "normal"},    // max(30,60)=60 之内
		{181, 20, "lost"},
	}
	for _, c := range cases {
		if got := ClassifyLifecycle(c.days, c.interval); got != c.want {
			t.Errorf("days=%v interval=%v 期望 %s 实际 %s", c.days, c.interval, c.want, got)
		}
	}
}

// 项目分类 → 基准间隔。
func Test_CategoryToInterval(t *testing.T) {
	cases := map[string]int{
		"剪发": IntervalHaircut,
		"男士剪发": IntervalHaircut,
		"烫染": IntervalPerm,
		"染发": IntervalPerm,
		"头皮护理": IntervalCare,
		"":     DefaultInterval,
		"洗吹": DefaultInterval,
	}
	for in, want := range cases {
		if got := CategoryToInterval(in); got != want {
			t.Errorf("分类 %q 期望 %d 实际 %d", in, want, got)
		}
	}
}
