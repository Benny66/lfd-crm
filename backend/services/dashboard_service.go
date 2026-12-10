package services

import (
	"time"

	"base-backend/database"
	"base-backend/models"
)

// 仪表盘概览（openspec/changes/dashboard-landing）。
//
// 为什么不复用报表接口：报表返回的是「区间汇总卡 + sections 映射」，没有逐日序列；
// 且它要 reports:view，前台没有该权限。仪表盘给全店三种岗位看，必须自带一个
// 只做「今日 + 近 7 日」的轻接口。

// DashboardTrendPoint 趋势图上的一个点。
type DashboardTrendPoint struct {
	Date       string `json:"date"` // yyyy-MM-dd（服务端本地时区）
	OrderCount int64  `json:"order_count"`
	PaidCents  int64  `json:"paid_cents"`
}

// DashboardOverview 仪表盘一次请求的全部数据。
type DashboardOverview struct {
	Today TodaySummary          `json:"today"`
	Trend []DashboardTrendPoint `json:"trend"`
}

// dashboardTrendDays 趋势窗口：今天往前 6 天 + 今天。
const dashboardTrendDays = 7

// GetDashboardOverview 返回今日汇总与近 7 日趋势。
//
// 口径 MUST 与 GetTodaySummary 完全一致：paid_at 落在区间、状态属于
// 「已支付 / 部分退款」、累加 paid_cents（不减退款）。
// 不一致的后果是「今日卡 1200、趋势末点 1100」，用户第一眼就会发现。
func GetDashboardOverview(scope *models.DataScope) (DashboardOverview, error) {
	today, err := GetTodaySummary(scope)
	if err != nil {
		return DashboardOverview{}, err
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := todayStart.AddDate(0, 0, -(dashboardTrendDays - 1))
	end := todayStart.AddDate(0, 0, 1)

	// 只取两列：7 天订单量在门店量级上远小于报表快照，进内存聚合换来零方言分支
	// （SQLite 的 date() 与 MySQL 的 DATE() 不能共用一条 SQL）。
	var rows []models.BarberOrder
	if err := ApplyDataScope(database.DB.Model(&models.BarberOrder{}), scope, ScopeColumns{Owner: "stylist_id"}).
		Where("barber_orders.paid_at >= ? AND barber_orders.paid_at < ?", start, end).
		Where("barber_orders.status IN ?", []int{models.OrderStatusPaid, models.OrderStatusPartialRefund}).
		Select("paid_at, paid_cents").
		Find(&rows).Error; err != nil {
		return DashboardOverview{}, err
	}

	// 先把 7 个桶按日期铺满（缺失日期补 0），再往桶里累加，
	// 保证前端拿到的一定是连续 7 个点，折线不会断。
	points := make([]DashboardTrendPoint, dashboardTrendDays)
	bucket := make(map[string]int, dashboardTrendDays)
	for i := 0; i < dashboardTrendDays; i++ {
		key := start.AddDate(0, 0, i).Format("2006-01-02")
		points[i] = DashboardTrendPoint{Date: key}
		bucket[key] = i
	}

	for _, o := range rows {
		if o.PaidAt == nil {
			continue
		}
		key := o.PaidAt.In(now.Location()).Format("2006-01-02")
		i, ok := bucket[key]
		if !ok {
			continue // 边界跨时区的异常行，宁可丢掉也不能落错桶
		}
		points[i].OrderCount++
		points[i].PaidCents += o.PaidCents
	}

	return DashboardOverview{Today: today, Trend: points}, nil
}
