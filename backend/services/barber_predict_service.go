// 下次到店预测 V1 规则引擎（PRD 3.9.1，P0）。
//
// 本文件为纯函数实现：不访问数据库，入参是「该成员已支付订单的到店日期」。
// 预测报表、客户流失统计、客户统计的「预测下次到店」列 MUST 共用这里的实现，
// 不允许各写一套间隔算法（否则同一成员在三张报表里会出现三个预测日期）。
package services

import (
	"base-backend/models"
	"math"
	"sort"
	"strings"
	"time"
)

// 项目基准间隔（天）。门店可用自身数据覆盖，当前按 PRD 初始经验值。
const (
	IntervalHaircut  = 45 // 剪发类
	IntervalPerm     = 90 // 烫染类
	IntervalCare     = 60 // 护理类
	DefaultInterval  = 45 // 未命中类别
	PredictionModelV = "v1-rule"
)

// Prediction 单个成员的预测结果。
type Prediction struct {
	MemberID        uint    `json:"member_id"`
	VisitCount      int     `json:"visit_count"`       // 到店次数（去重自然日）
	SampleCount     int     `json:"sample_count"`      // 间隔样本数 n_i
	PersonalInterval float64 `json:"personal_interval"` // d_i
	CategoryInterval float64 `json:"category_interval"` // D_s
	Interval        float64 `json:"interval"`          // 融合后的预测间隔
	LastVisit       string  `json:"last_visit,omitempty"`
	PredictDate     string  `json:"predict_date,omitempty"`
	RangeStart      string  `json:"range_start,omitempty"`
	RangeEnd        string  `json:"range_end,omitempty"`
	Prob30          float64 `json:"prob_30"`
	Confidence      string  `json:"confidence"`
	Basis           string  `json:"basis"`
}

// CategoryToInterval 把服务项目分类映射为基准间隔。
func CategoryToInterval(category string) int {
	c := strings.TrimSpace(category)
	switch {
	case c == "":
		return DefaultInterval
	case strings.Contains(c, "烫"), strings.Contains(c, "染"):
		return IntervalPerm
	case strings.Contains(c, "护理"), strings.Contains(c, "头皮"):
		return IntervalCare
	case strings.Contains(c, "剪"):
		return IntervalHaircut
	default:
		return DefaultInterval
	}
}

// normalizeVisitDays 把到店时间按自然日去重并升序排列。
func normalizeVisitDays(visits []time.Time) []time.Time {
	seen := make(map[string]struct{}, len(visits))
	days := make([]time.Time, 0, len(visits))
	for _, v := range visits {
		if v.IsZero() {
			continue
		}
		d := time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, v.Location())
		key := d.Format("2006-01-02")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		days = append(days, d)
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	return days
}

// PredictForMember 按 PRD 3.9.1 计算成员的下次到店预测。
//
// now 用于计算「距上次到店天数」时的当前时间基准（测试可注入）。
func PredictForMember(memberID uint, visits []time.Time, categoryDefault int) Prediction {
	days := normalizeVisitDays(visits)
	p := Prediction{MemberID: memberID, VisitCount: len(days)}

	if categoryDefault <= 0 {
		categoryDefault = DefaultInterval
	}
	p.CategoryInterval = float64(categoryDefault)
	p.Interval = p.CategoryInterval
	p.Basis = "category"
	p.Confidence = "low"

	if len(days) == 0 {
		// 无历史：按项目基准间隔折算 30 天到店概率（PRD 3.9.1）
		p.Prob30 = math.Min(30/p.CategoryInterval, 1)
		return p
	}
	last := days[len(days)-1]
	p.LastVisit = last.Format("2006-01-02")

	// 个人平均间隔 d_i
	var sum float64
	for i := 1; i < len(days); i++ {
		sum += days[i].Sub(days[i-1]).Hours() / 24
	}
	p.SampleCount = len(days) - 1
	if p.SampleCount > 0 {
		p.PersonalInterval = sum / float64(p.SampleCount)
	}

	// 权重 w = min(n_i - 1, 5) / 5
	w := 0.0
	if p.SampleCount > 1 {
		w = math.Min(float64(p.SampleCount-1), 5) / 5
	}
	p.Interval = w*p.PersonalInterval + (1-w)*p.CategoryInterval
	if p.Interval <= 0 {
		p.Interval = p.CategoryInterval
	}
	switch {
	case w >= 1:
		p.Basis = "personal"
	case w > 0:
		p.Basis = "blended"
	default:
		p.Basis = "category"
	}

	// 置信度
	switch {
	case p.SampleCount >= 6:
		p.Confidence = "high"
	case p.SampleCount >= 3:
		p.Confidence = "medium"
	default:
		p.Confidence = "low"
	}

	predict := last.AddDate(0, 0, int(math.Round(p.Interval)))
	half := math.Max(7, 0.3*p.Interval)
	p.PredictDate = predict.Format("2006-01-02")
	p.RangeStart = predict.AddDate(0, 0, -int(math.Round(half))).Format("2006-01-02")
	p.RangeEnd = predict.AddDate(0, 0, int(math.Round(half))).Format("2006-01-02")

	// 30 天内到店概率
	if p.SampleCount > 0 {
		hit := 0
		for i := 1; i < len(days); i++ {
			gap := days[i].Sub(days[i-1]).Hours() / 24
			if gap <= 30 {
				hit++
			}
		}
		p.Prob30 = float64(hit) / float64(p.SampleCount)
	} else {
		p.Prob30 = math.Min(30/p.CategoryInterval, 1)
	}
	return p
}

// ClassifyLifecycle 按附录 A 口径判定成员生命周期（沉睡/流失/正常）。
//
// daysSinceLast 为距上次到店天数；interval 为预测间隔。
func ClassifyLifecycle(daysSinceLast, interval float64) string {
	if interval <= 0 {
		interval = DefaultInterval
	}
	sleepingFrom := math.Max(1.5*interval, 60)
	lostFrom := math.Max(3*interval, 180)
	switch {
	case daysSinceLast > lostFrom:
		return "lost"
	case daysSinceLast > sleepingFrom:
		return "sleeping"
	default:
		return "normal"
	}
}

// LifecycleLabel 中文标签。
func LifecycleLabel(v string) string {
	switch v {
	case "lost":
		return "已流失"
	case "sleeping":
		return "沉睡"
	case "normal":
		return "正常"
	default:
		return "未到店"
	}
}

// StylistCategoryOfOrder 从成员最近订单的项目分类推导基准间隔（调用方负责取分类）。
func StylistCategoryOfOrder(category string) int { return CategoryToInterval(category) }

// 编译期断言：模型常量在本文件被引用（避免误删 import）。
var _ = models.OrderStatusPaid
