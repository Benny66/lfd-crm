// 统计报表（PRD 3.8，五张表）与统一响应信封。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 口径统一约定（PRD 附录 A）：
//   - 「客户数」默认指成员数；会员、储值、积分相关指标按账户口径；到店行为按成员口径
//   - 「营业额」= 已支付订单实收 − 已退款；「已支付」含部分退款状态
//   - 「到店」的唯一时间锚点是订单 paid_at（系统没有单独的到店时间字段）
//   - 到店人次 = 订单数；到店人数 = 去重 member_id
package services

import (
	"base-backend/database"
	"base-backend/models"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ==================== 统一信封 ====================

// ReportCard 卡片指标。
type ReportCard struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Value       *float64 `json:"value"`
	Unit        string   `json:"unit"`
	CompareRate *float64 `json:"compare_rate,omitempty"`
	Definition  string   `json:"definition"`
	Note        string   `json:"note,omitempty"`
}

// ReportList 明细分页。
type ReportList struct {
	Items    []interface{} `json:"items"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

// ReportMeta 报表元信息。
type ReportMeta struct {
	Range        string `json:"range"`
	From         string `json:"from"`
	To           string `json:"to"`
	Compare      string `json:"compare"`
	GeneratedAt  string `json:"generated_at"`
	ModelVersion string `json:"model_version,omitempty"`
}

// ReportEnvelope 报表统一响应。
type ReportEnvelope struct {
	Summary  []ReportCard           `json:"summary"`
	Sections map[string]interface{} `json:"sections"`
	List     ReportList             `json:"list"`
	Meta     ReportMeta             `json:"meta"`
}

// ReportFilter 报表筛选条件。
type ReportFilter struct {
	Range    string
	From     string
	To       string
	Compare  string
	Refresh  bool
	Page     int
	PageSize int
	// OnlyUnfollowed 仅看未联系：名单类报表的用途是「今天该打给谁」，
	// 已联系过的行不该继续占位置。
	OnlyUnfollowed bool
}

func floatPtr(v float64) *float64 { return &v }

func card(key, label string, value float64, unit, definition string) ReportCard {
	return ReportCard{Key: key, Label: label, Value: floatPtr(value), Unit: unit, Definition: definition}
}

func cardInt(key, label string, value int64, unit, definition string) ReportCard {
	return card(key, label, float64(value), unit, definition)
}

func nullCard(key, label, definition, note string) ReportCard {
	return ReportCard{Key: key, Label: label, Value: nil, Definition: definition, Note: note}
}

// ==================== 区间与缓存 ====================

// resolveRange 解析时间区间，返回含首尾的自然日边界。
func resolveRange(f ReportFilter, now time.Time) (start, end, prevStart, prevEnd time.Time, err error) {
	dayStart := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
	dayEnd := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
	}
	switch f.Range {
	case "", "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		end = dayEnd(now)
		prevStart = start.AddDate(0, -1, 0)
		prevEnd = dayEnd(start.AddDate(0, 0, -1))
	case "today":
		start, end = dayStart(now), dayEnd(now)
		prevStart, prevEnd = start.AddDate(0, 0, -1), dayEnd(start.AddDate(0, 0, -1))
	case "week":
		// 周一为一周起点
		offset := (int(now.Weekday()) + 6) % 7
		start = dayStart(now.AddDate(0, 0, -offset))
		end = dayEnd(now)
		prevStart = start.AddDate(0, 0, -7)
		prevEnd = dayEnd(start.AddDate(0, 0, -1))
	case "last_month":
		firstThisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		start = firstThisMonth.AddDate(0, -1, 0)
		end = dayEnd(firstThisMonth.AddDate(0, 0, -1))
		prevStart = start.AddDate(0, -1, 0)
		prevEnd = dayEnd(start.AddDate(0, 0, -1))
	case "custom":
		start, err = time.ParseInLocation("2006-01-02", strings.TrimSpace(f.From), time.Local)
		if err != nil {
			return start, end, prevStart, prevEnd, fmt.Errorf("开始日期格式应为 YYYY-MM-DD")
		}
		end, err = time.ParseInLocation("2006-01-02", strings.TrimSpace(f.To), time.Local)
		if err != nil {
			return start, end, prevStart, prevEnd, fmt.Errorf("结束日期格式应为 YYYY-MM-DD")
		}
		end = dayEnd(end)
		days := int(end.Sub(start).Hours()/24) + 1
		prevEnd = dayEnd(start.AddDate(0, 0, -1))
		prevStart = prevEnd.AddDate(0, 0, -(days - 1))
	default:
		return start, end, prevStart, prevEnd, fmt.Errorf("不支持的时间区间: %s", f.Range)
	}
	if end.Before(start) {
		return start, end, prevStart, prevEnd, fmt.Errorf("结束日期不能早于开始日期")
	}
	return start, end, prevStart, prevEnd, nil
}

type cacheEntry struct {
	value    interface{}
	expireAt time.Time
}

var (
	reportCacheMu sync.Mutex
	reportCache   = map[string]cacheEntry{}
)

const reportCacheTTL = 60 * time.Second

// cacheKey 生成缓存键。
func cacheKey(report string, f ReportFilter, start, end time.Time) string {
	key := report + "|" + f.Range + "|" + start.Format("2006-01-02") + "|" + end.Format("2006-01-02") + "|" + f.Compare
	if f.OnlyUnfollowed {
		key += "|unfollowed"
	}
	return key
}

func cacheGet(key string) (interface{}, bool) {
	reportCacheMu.Lock()
	defer reportCacheMu.Unlock()
	item, ok := reportCache[key]
	if !ok || time.Now().After(item.expireAt) {
		return nil, false
	}
	return item.value, true
}

func cacheSet(key string, value interface{}) {
	reportCacheMu.Lock()
	defer reportCacheMu.Unlock()
	reportCache[key] = cacheEntry{value: value, expireAt: time.Now().Add(reportCacheTTL)}
}

func newMeta(f ReportFilter, start, end time.Time) ReportMeta {
	compare := f.Compare
	if compare == "" {
		compare = "none"
	}
	return ReportMeta{
		Range:       f.Range,
		From:        start.Format("2006-01-02"),
		To:          end.Format("2006-01-02"),
		Compare:     compare,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
}

// ==================== 数据快照 ====================

// reportVisit 一次到店（已支付订单的极简投影）。
type reportVisit struct {
	OrderID   uint
	MemberID  uint
	AccountID uint
	StylistID uint
	PaidCents int64
	Refunded  int64
	PaidAt    time.Time
	ItemNames []string
	Category  string
	Hour      int
	Weekday   time.Weekday
	Member    *models.BarberMember
}

// reportSnapshot 报表所需数据的只读快照。
type reportSnapshot struct {
	start, end           time.Time
	accounts             []models.BarberAccount
	members              []models.BarberMember
	memberByID           map[uint]*models.BarberMember
	accountByID          map[uint]*models.BarberAccount
	ordersInRange        []reportVisit
	visitsByMember       map[uint][]time.Time
	allVisitsByMember    map[uint][]time.Time
	lastCategoryByMember map[uint]string
	items                map[uint]models.BarberServiceItem
	rechargesInRange     []models.BarberRecharge
	consumeCentsInRange  int64
	haircutsInRange      []models.BarberHaircutRecord
	// 全量历史的最后一次到店与评价：流失特征看的是「流失前」，不能用区间内的数据。
	lastVisitByMember        map[uint]reportVisit
	lastSatisfactionByMember map[uint]int
}

// loadSnapshot 一次性取数，报表内部共享，避免每个指标各查一次库。
func loadSnapshot(start, end time.Time) (*reportSnapshot, error) {
	s := &reportSnapshot{
		start:                    start,
		end:                      end,
		memberByID:               map[uint]*models.BarberMember{},
		accountByID:              map[uint]*models.BarberAccount{},
		visitsByMember:           map[uint][]time.Time{},
		allVisitsByMember:        map[uint][]time.Time{},
		lastCategoryByMember:     map[uint]string{},
		items:                    map[uint]models.BarberServiceItem{},
		lastVisitByMember:        map[uint]reportVisit{},
		lastSatisfactionByMember: map[uint]int{},
	}

	if err := database.DB.Find(&s.accounts).Error; err != nil {
		return nil, err
	}
	for i := range s.accounts {
		s.accountByID[s.accounts[i].ID] = &s.accounts[i]
	}
	if err := database.DB.Find(&s.members).Error; err != nil {
		return nil, err
	}
	for i := range s.members {
		s.memberByID[s.members[i].ID] = &s.members[i]
	}
	var items []models.BarberServiceItem
	if err := database.DB.Find(&items).Error; err != nil {
		return nil, err
	}
	for _, it := range items {
		s.items[it.ID] = it
	}

	// 全部已支付订单（含部分退款），用于预测与流失判定（需要完整到店历史）
	var paidOrders []models.BarberOrder
	if err := database.DB.
		Where("status IN ?", []int{models.OrderStatusPaid, models.OrderStatusPartialRefund}).
		Order("paid_at asc").Find(&paidOrders).Error; err != nil {
		return nil, err
	}
	if len(paidOrders) > 0 {
		orderIDs := make([]uint, 0, len(paidOrders))
		for _, o := range paidOrders {
			orderIDs = append(orderIDs, o.ID)
		}
		var orderItems []models.BarberOrderItem
		if err := database.DB.Where("order_id IN ?", orderIDs).Find(&orderItems).Error; err != nil {
			return nil, err
		}
		itemsByOrder := map[uint][]models.BarberOrderItem{}
		for _, it := range orderItems {
			itemsByOrder[it.OrderID] = append(itemsByOrder[it.OrderID], it)
		}

		for _, o := range paidOrders {
			if o.PaidAt == nil {
				continue
			}
			paid := *o.PaidAt
			s.allVisitsByMember[o.MemberID] = append(s.allVisitsByMember[o.MemberID], paid)

			rows := itemsByOrder[o.ID]
			names := make([]string, 0, len(rows))
			category := ""
			for _, r := range rows {
				names = append(names, r.ItemName)
				if category == "" {
					if it, ok := s.items[r.ItemID]; ok {
						category = it.Category
					}
				}
			}
			// 最近一次的类别即 D_s 依据（订单按 paid_at 升序遍历，后写覆盖前写）
			s.lastCategoryByMember[o.MemberID] = category
			s.lastVisitByMember[o.MemberID] = reportVisit{
				OrderID:   o.ID,
				MemberID:  o.MemberID,
				AccountID: o.AccountID,
				StylistID: o.StylistID,
				PaidCents: o.PaidCents,
				Refunded:  o.RefundedCents,
				PaidAt:    paid,
				ItemNames: names,
				Category:  category,
			}

			if paid.Before(start) || paid.After(end) {
				continue
			}
			s.ordersInRange = append(s.ordersInRange, reportVisit{
				OrderID:   o.ID,
				MemberID:  o.MemberID,
				AccountID: o.AccountID,
				StylistID: o.StylistID,
				PaidCents: o.PaidCents,
				Refunded:  o.RefundedCents,
				PaidAt:    paid,
				ItemNames: names,
				Category:  category,
				Hour:      paid.Hour(),
				Weekday:   paid.Weekday(),
				Member:    s.memberByID[o.MemberID],
			})
			s.visitsByMember[o.MemberID] = append(s.visitsByMember[o.MemberID], paid)
		}
	}

	if err := database.DB.Where("created_at BETWEEN ? AND ?", start, end).
		Find(&s.rechargesInRange).Error; err != nil {
		return nil, err
	}

	var consumed int64
	if err := database.DB.Model(&models.BarberBalanceLedger{}).
		Select("COALESCE(SUM(principal_change_cents + gift_change_cents), 0)").
		Where("change_type = ? AND created_at BETWEEN ? AND ?", models.BalanceChangeConsume, start, end).
		Scan(&consumed).Error; err != nil {
		return nil, err
	}
	s.consumeCentsInRange = -consumed

	if err := database.DB.Where("service_date BETWEEN ? AND ?", start, end).
		Find(&s.haircutsInRange).Error; err != nil {
		return nil, err
	}

	// 历史最近一次评价（服务日期升序遍历，后写覆盖）：流失成员的满意度同样要取「流失前」那次。
	var satHistory []models.BarberHaircutRecord
	if err := database.DB.
		Select("member_id", "satisfaction", "service_date").
		Where("satisfaction > 0").
		Order("service_date asc").Find(&satHistory).Error; err != nil {
		return nil, err
	}
	for _, h := range satHistory {
		s.lastSatisfactionByMember[h.MemberID] = h.Satisfaction
	}
	return s, nil
}

// predict 计算成员预测（用完整到店历史）。
func (s *reportSnapshot) predict(memberID uint) Prediction {
	cat := DefaultInterval
	if c, ok := s.lastCategoryByMember[memberID]; ok {
		cat = CategoryToInterval(c)
	}
	return PredictForMember(memberID, s.allVisitsByMember[memberID], cat)
}

// today 当前时间（测试可注入时替换）。
var reportNow = time.Now

// listPage 归一化分页并切片。
func listPage(total int, f ReportFilter) (page, pageSize int, from, to int) {
	page = f.Page
	if page <= 0 {
		page = 1
	}
	pageSize = f.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	from = (page - 1) * pageSize
	to = from + pageSize
	if from > total {
		from = total
	}
	if to > total {
		to = total
	}
	return page, pageSize, from, to
}

// ==================== 1. 客户统计 ====================

// CustomerReport 客户统计报表。
func CustomerReport(f ReportFilter) (*ReportEnvelope, error) {
	now := reportNow()
	start, end, _, _, err := resolveRange(f, now)
	if err != nil {
		return nil, err
	}
	key := cacheKey("customers", f, start, end)
	if !f.Refresh {
		if v, ok := cacheGet(key); ok {
			return v.(*ReportEnvelope), nil
		}
	}
	s, err := loadSnapshot(start, end)
	if err != nil {
		return nil, err
	}

	totalMembers := 0
	var newMembers int64
	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		totalMembers++
		if !m.CreatedAt.Before(start) && !m.CreatedAt.After(end) {
			newMembers++
		}
	}
	activeSet := map[uint]struct{}{}
	var revenue int64
	var paidCount int64
	for _, o := range s.ordersInRange {
		activeSet[o.MemberID] = struct{}{}
		revenue += o.PaidCents - o.Refunded
		paidCount++
	}

	accountsTotal := 0
	memberAccounts := 0
	var principal, gift float64
	var points float64
	for _, a := range s.accounts {
		if a.Status != models.AccountStatusNormal {
			continue
		}
		accountsTotal++
		if a.IsMember {
			memberAccounts++
		}
		principal += float64(a.PrincipalBalanceCents) / 100
		gift += float64(a.GiftBalanceCents) / 100
		points += float64(a.PointsBalance)
	}
	penetrationAccount := 0.0
	if accountsTotal > 0 {
		penetrationAccount = float64(memberAccounts) / float64(accountsTotal) * 100
	}
	membersUnderMember := 0
	for _, m := range s.members {
		if m.Status == models.MemberStatusNormal {
			if a, ok := s.accountByID[m.AccountID]; ok && a.IsMember {
				membersUnderMember++
			}
		}
	}
	penetrationMember := 0.0
	if totalMembers > 0 {
		penetrationMember = float64(membersUnderMember) / float64(totalMembers) * 100
	}

	aov := 0.0
	if paidCount > 0 {
		aov = float64(revenue) / float64(paidCount) / 100
	}

	// 生命周期分布（实时推导，不落库）
	lifecycle := map[string]int{"normal": 0, "sleeping": 0, "lost": 0, "never": 0}
	intervals := make([]float64, 0, totalMembers)
	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		visits := s.allVisitsByMember[m.ID]
		if len(visits) == 0 {
			lifecycle["never"]++
			continue
		}
		p := s.predict(m.ID)
		days := end.Sub(visits[len(visits)-1]).Hours() / 24
		lifecycle[ClassifyLifecycle(days, p.Interval)]++
		if p.SampleCount > 0 {
			intervals = append(intervals, p.Interval)
		}
	}
	avgInterval := 0.0
	for _, v := range intervals {
		avgInterval += v
	}
	if len(intervals) > 0 {
		avgInterval /= float64(len(intervals))
	}

	// 来源渠道与会员等级分布
	source := map[int]int{}
	level := map[int]int{}
	household := map[string]int{"single": 0, "multi": 0}
	for _, m := range s.members {
		if m.Status == models.MemberStatusNormal {
			source[m.SourceChannel]++
		}
	}
	memberCountByAccount := map[uint]int{}
	for _, m := range s.members {
		memberCountByAccount[m.AccountID]++
	}
	for _, a := range s.accounts {
		if a.Status != models.AccountStatusNormal {
			continue
		}
		level[a.Level]++
		if memberCountByAccount[a.ID] > 1 {
			household["multi"]++
		} else {
			household["single"]++
		}
	}

	// 消费总额（周期内）与 Top20 占比
	spentByMember := map[uint]int64{}
	var totalSpent int64
	for _, o := range s.ordersInRange {
		spentByMember[o.MemberID] += o.PaidCents - o.Refunded
		totalSpent += o.PaidCents - o.Refunded
	}
	top20Share := 0.0
	if totalSpent > 0 && len(spentByMember) > 0 {
		amounts := make([]int64, 0, len(spentByMember))
		for _, v := range spentByMember {
			amounts = append(amounts, v)
		}
		sort.Slice(amounts, func(i, j int) bool { return amounts[i] > amounts[j] })
		n := len(amounts) / 5
		if n == 0 {
			n = 1
		}
		var top int64
		for i := 0; i < n; i++ {
			top += amounts[i]
		}
		top20Share = float64(top) / float64(totalSpent) * 100
	}

	// 时段 / 星期 / 项目 Top10
	hourDist := make([]int, 24)
	weekdayDist := make([]int, 7)
	itemAmount := map[string]int64{}
	itemCount := map[string]int{}
	for _, o := range s.ordersInRange {
		hourDist[o.Hour]++
		weekdayDist[int(o.Weekday)]++
		for _, name := range o.ItemNames {
			itemAmount[name] += o.PaidCents - o.Refunded
			itemCount[name]++
		}
	}
	type kv struct {
		Name   string `json:"name"`
		Amount int64  `json:"amount_cents"`
		Count  int    `json:"count"`
	}
	topItems := make([]kv, 0, len(itemAmount))
	for name, amount := range itemAmount {
		topItems = append(topItems, kv{Name: name, Amount: amount, Count: itemCount[name]})
	}
	sort.Slice(topItems, func(i, j int) bool { return topItems[i].Amount > topItems[j].Amount })
	if len(topItems) > 10 {
		topItems = topItems[:10]
	}

	// 明细：成员 + 所属账户 + 上次到店 + 预测 + 累计消费
	list := make([]interface{}, 0, len(s.members))
	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		p := s.predict(m.ID)
		life := "never"
		daysSince := 0.0
		if p.LastVisit != "" {
			if t, err := time.ParseInLocation("2006-01-02", p.LastVisit, time.Local); err == nil {
				daysSince = end.Sub(t).Hours() / 24
				life = ClassifyLifecycle(daysSince, p.Interval)
			}
		}
		accountTitle := ""
		if a, ok := s.accountByID[m.AccountID]; ok {
			accountTitle = a.Title
		}
		list = append(list, map[string]interface{}{
			"member_id":        m.ID,
			"name":             m.Name,
			"account_id":       m.AccountID,
			"account_title":    accountTitle,
			"lifecycle":        life,
			"lifecycle_label":  LifecycleLabel(life),
			"last_visit":       p.LastVisit,
			"predict_date":     p.PredictDate,
			"confidence":       p.Confidence,
			"total_spent_yuan": float64(m.TotalSpentCents) / 100,
			"visit_count":      m.VisitCount,
		})
	}
	page, pageSize, from, to := listPage(len(list), f)

	env := &ReportEnvelope{
		Summary: []ReportCard{
			cardInt("total_members", "累计客户数（成员）", int64(totalMembers), "人", "状态正常的成员总数"),
			cardInt("total_accounts", "累计账户数", int64(accountsTotal), "个", "手机号唯一标识的家庭账户数"),
			cardInt("new_members", "周期新增成员", newMembers, "人", "建档时间落在区间内的成员数"),
			cardInt("active_members", "活跃成员", int64(len(activeSet)), "人", "区间内有已支付订单的成员数"),
			cardInt("member_accounts", "会员账户数", int64(memberAccounts), "个", "发生过充值或办卡的账户数"),
			card("penetration_account", "会员渗透率（账户）", penetrationAccount, "%", "会员账户数 ÷ 账户数"),
			card("penetration_member", "会员渗透率（成员）", penetrationMember, "%", "会员账户下的成员数 ÷ 成员总数"),
			card("aov", "客单价", aov, "元", "已支付订单实收合计 ÷ 已支付订单数"),
			card("avg_spent", "客均累计消费", func() float64 {
				if totalMembers == 0 {
					return 0
				}
				var sum int64
				for _, m := range s.members {
					sum += m.TotalSpentCents
				}
				return float64(sum) / float64(totalMembers) / 100
			}(), "元", "成员累计消费合计 ÷ 累计客户数"),
			card("avg_freq", "客均到店频次", func() float64 {
				if len(activeSet) == 0 {
					return 0
				}
				return float64(paidCount) / float64(len(activeSet))
			}(), "次", "已支付订单数 ÷ 有订单成员数"),
			card("top20_share", "Top20 客户贡献占比", top20Share, "%", "消费额前 20% 成员合计 ÷ 全部成员合计"),
			card("avg_interval", "平均到店间隔", avgInterval, "天", "各成员个人平均到店间隔的均值"),
			card("deposit_principal", "账户储值本金沉淀", principal, "元", "全部正常账户本金余额合计"),
			card("deposit_gift", "账户赠送金沉淀", gift, "元", "全部正常账户赠送金余额合计"),
			card("points_stock", "账户积分沉淀", points, "分", "全部正常账户积分余额合计"),
			nullCard("rfm", "RFM 分层分布", "按 R/F/M 三维打分分层", "RFM 分层属 P1，本轮未实现"),
		},
		Sections: map[string]interface{}{
			"lifecycle":            lifecycle,
			"source_channel":       source,
			"member_level":         level,
			"household":            household,
			"hour_distribution":    hourDist,
			"weekday_distribution": weekdayDist,
			"top_items":            topItems,
		},
		List: ReportList{Items: list[from:to], Total: int64(len(list)), Page: page, PageSize: pageSize},
		Meta: newMeta(f, start, end),
	}
	cacheSet(key, env)
	return env, nil
}

// ==================== 2. 店铺统计 ====================

// StoreReport 店铺统计报表。
func StoreReport(f ReportFilter) (*ReportEnvelope, error) {
	now := reportNow()
	start, end, prevStart, prevEnd, err := resolveRange(f, now)
	if err != nil {
		return nil, err
	}
	key := cacheKey("store", f, start, end)
	if !f.Refresh {
		if v, ok := cacheGet(key); ok {
			return v.(*ReportEnvelope), nil
		}
	}
	s, err := loadSnapshot(start, end)
	if err != nil {
		return nil, err
	}
	prev, err := loadSnapshot(prevStart, prevEnd)
	if err != nil {
		return nil, err
	}

	var revenue, prevRevenue int64
	for _, o := range s.ordersInRange {
		revenue += o.PaidCents - o.Refunded
	}
	for _, o := range prev.ordersInRange {
		prevRevenue += o.PaidCents - o.Refunded
	}
	paidCount := int64(len(s.ordersInRange))
	prevPaidCount := int64(len(prev.ordersInRange))
	aov := 0.0
	if paidCount > 0 {
		aov = float64(revenue) / float64(paidCount) / 100
	}
	prevAov := 0.0
	if prevPaidCount > 0 {
		prevAov = float64(prevRevenue) / float64(prevPaidCount) / 100
	}

	var rechargeCents int64
	for _, r := range s.rechargesInRange {
		rechargeCents += r.PrincipalCents
	}
	consumeRate := 0.0
	if rechargeCents > 0 {
		consumeRate = float64(s.consumeCentsInRange) / float64(rechargeCents) * 100
	}

	// 支付方式结构
	orderIDs := make([]uint, 0, len(s.ordersInRange))
	for _, o := range s.ordersInRange {
		orderIDs = append(orderIDs, o.OrderID)
	}
	payMethod := map[int]int64{}
	cashLike := int64(0)
	storedLike := int64(0)
	if len(orderIDs) > 0 {
		var payments []models.BarberOrderPayment
		if err := database.DB.Where("order_id IN ?", orderIDs).Find(&payments).Error; err != nil {
			return nil, err
		}
		for _, p := range payments {
			payMethod[p.Method] += p.AmountCents
			switch p.Method {
			case models.PayMethodPrincipal, models.PayMethodGift, models.PayMethodCard:
				storedLike += p.AmountCents
			default:
				cashLike += p.AmountCents
			}
		}
	}

	// 项目结构
	itemAmount := map[string]int64{}
	prevItemAmount := map[string]int64{}
	for _, o := range s.ordersInRange {
		for _, name := range o.ItemNames {
			itemAmount[name] += o.PaidCents - o.Refunded
		}
	}
	for _, o := range prev.ordersInRange {
		for _, name := range o.ItemNames {
			prevItemAmount[name] += o.PaidCents - o.Refunded
		}
	}
	type itemShare struct {
		Name        string  `json:"name"`
		AmountCents int64   `json:"amount_cents"`
		Share       float64 `json:"share"`
		CompareRate float64 `json:"compare_rate"`
	}
	shares := make([]itemShare, 0, len(itemAmount))
	for name, amount := range itemAmount {
		share := 0.0
		if revenue > 0 {
			share = float64(amount) / float64(revenue) * 100
		}
		cmp := 0.0
		if prevItemAmount[name] > 0 {
			cmp = (float64(amount) - float64(prevItemAmount[name])) / float64(prevItemAmount[name]) * 100
		}
		shares = append(shares, itemShare{Name: name, AmountCents: amount, Share: share, CompareRate: cmp})
	}
	sort.Slice(shares, func(i, j int) bool { return shares[i].AmountCents > shares[j].AmountCents })

	// 发型师业绩
	type stylistRow struct {
		StylistID       uint     `json:"stylist_id"`
		StylistName     string   `json:"stylist_name"`
		RevenueYuan     float64  `json:"revenue_yuan"`
		OrderCount      int      `json:"order_count"`
		AovYuan         float64  `json:"aov_yuan"`
		RepeatRate      float64  `json:"repeat_rate"`
		AvgSatisfaction *float64 `json:"avg_satisfaction"`
	}
	stylistRevenue := map[uint]int64{}
	stylistOrders := map[uint]int{}
	stylistMembers := map[uint]map[uint]int{}
	for _, o := range s.ordersInRange {
		stylistRevenue[o.StylistID] += o.PaidCents - o.Refunded
		stylistOrders[o.StylistID]++
		if stylistMembers[o.StylistID] == nil {
			stylistMembers[o.StylistID] = map[uint]int{}
		}
		stylistMembers[o.StylistID][o.MemberID]++
	}
	satSum := map[uint]float64{}
	satCount := map[uint]int{}
	var durationSum int
	var durationCount int
	for _, h := range s.haircutsInRange {
		if h.Satisfaction > 0 {
			satSum[h.StylistID] += float64(h.Satisfaction)
			satCount[h.StylistID]++
		}
		if h.DurationMinutes > 0 {
			durationSum += h.DurationMinutes
			durationCount++
		}
	}
	stylists := make([]stylistRow, 0, len(stylistRevenue))
	// 只换取名源：stylist_id 已是 staff.id，按 users.id 取名会取错人或空（design D5）。
	// 下方营业额 / 客单 / 复购 / 满意度聚合公式一行不变。
	stylistIDs := make([]uint, 0, len(stylistRevenue))
	for id := range stylistRevenue {
		stylistIDs = append(stylistIDs, id)
	}
	userName := GetStaffDisplayNames(stylistIDs)
	for id, rev := range stylistRevenue {
		repeat := 0.0
		if len(stylistMembers[id]) > 0 {
			repeatMembers := 0
			for _, c := range stylistMembers[id] {
				if c >= 2 {
					repeatMembers++
				}
			}
			repeat = float64(repeatMembers) / float64(len(stylistMembers[id])) * 100
		}
		row := stylistRow{
			StylistID:   id,
			StylistName: userName[id],
			RevenueYuan: float64(rev) / 100,
			OrderCount:  stylistOrders[id],
			RepeatRate:  repeat,
		}
		if stylistOrders[id] > 0 {
			row.AovYuan = float64(rev) / float64(stylistOrders[id]) / 100
		}
		if satCount[id] > 0 {
			row.AvgSatisfaction = floatPtr(satSum[id] / float64(satCount[id]))
		}
		stylists = append(stylists, row)
	}
	sort.Slice(stylists, func(i, j int) bool { return stylists[i].RevenueYuan > stylists[j].RevenueYuan })

	// 趋势与时段
	dayTrend := map[string]float64{}
	hourRevenue := make([]int64, 24)
	weekdayRevenue := make([]int64, 7)
	for _, o := range s.ordersInRange {
		dayTrend[o.PaidAt.Format("2006-01-02")] += float64(o.PaidCents-o.Refunded) / 100
		hourRevenue[o.Hour] += o.PaidCents - o.Refunded
		weekdayRevenue[int(o.Weekday)] += o.PaidCents - o.Refunded
	}
	type dayPoint struct {
		Date   string  `json:"date"`
		Amount float64 `json:"amount"`
	}
	trend := make([]dayPoint, 0, len(dayTrend))
	for d, v := range dayTrend {
		trend = append(trend, dayPoint{Date: d, Amount: v})
	}
	sort.Slice(trend, func(i, j int) bool { return trend[i].Date < trend[j].Date })

	avgSatisfaction := (*float64)(nil)
	if satCountTotal := sumInts(satCount); satCountTotal > 0 {
		total := 0.0
		for _, v := range satSum {
			total += v
		}
		avgSatisfaction = floatPtr(total / float64(satCountTotal))
	}
	avgDuration := (*float64)(nil)
	if durationCount > 0 {
		avgDuration = floatPtr(float64(durationSum) / float64(durationCount))
	}

	prevActive := map[uint]struct{}{}
	for _, o := range prev.ordersInRange {
		prevActive[o.MemberID] = struct{}{}
	}
	curActive := map[uint]struct{}{}
	for _, o := range s.ordersInRange {
		curActive[o.MemberID] = struct{}{}
	}

	growth := func(cur, prev float64) *float64 {
		if prev == 0 {
			return nil
		}
		return floatPtr((cur - prev) / prev * 100)
	}

	env := &ReportEnvelope{
		Summary: []ReportCard{
			card("revenue", "营业额", float64(revenue)/100, "元", "已支付订单实收合计（扣除已退款）"),
			cardInt("orders", "订单数", paidCount, "单", "已支付订单数（含部分退款）"),
			card("aov", "客单价", aov, "元", "营业额 ÷ 订单数"),
			card("recharge", "储值充值额", float64(rechargeCents)/100, "元", "区间内充值本金合计"),
			card("consume", "储值消耗额", float64(s.consumeCentsInRange)/100, "元", "区间内储值消费扣减合计"),
			card("consume_rate", "储值消耗率", consumeRate, "%", "储值消耗额 ÷ 储值充值额"),
			{Key: "cash_stored", Label: "现金类/储值类占比", Value: floatPtr(func() float64 {
				total := cashLike + storedLike
				if total == 0 {
					return 0
				}
				return float64(storedLike) / float64(total) * 100
			}()), Unit: "%", Definition: "储值类（本金/赠送金/次卡）占比"},
			{Key: "avg_satisfaction", Label: "平均满意度", Value: avgSatisfaction, Unit: "星", Definition: "区间内理发记录满意度均值", Note: noteIfNil(avgSatisfaction, "区间内暂无理发记录")},
			{Key: "avg_duration", Label: "平均服务耗时", Value: avgDuration, Unit: "分钟", Definition: "区间内理发记录耗时均值", Note: noteIfNil(avgDuration, "区间内暂无理发记录")},
			nullCard("appointment_rate", "预约到店率", "已核销预约数 ÷ 已确认预约数", "预约模块未上线"),
			nullCard("no_show_rate", "爽约率", "爽约预约数 ÷ 已确认预约数", "预约模块未上线"),
			nullCard("appointment_convert", "预约转化率", "预约后到店数 ÷ 预约数", "预约模块未上线"),
		},
		Sections: map[string]interface{}{
			"trend":             trend,
			"item_structure":    shares,
			"pay_method":        payMethod,
			"cash_like_cents":   cashLike,
			"stored_like_cents": storedLike,
			"stylists":          stylists,
			"hour_revenue":      hourRevenue,
			"weekday_revenue":   weekdayRevenue,
			"compare": map[string]interface{}{
				"prev_revenue": float64(prevRevenue) / 100,
				"revenue_rate": growth(float64(revenue), float64(prevRevenue)),
				"prev_orders":  prevPaidCount,
				"orders_rate":  growth(float64(paidCount), float64(prevPaidCount)),
				"prev_aov":     prevAov,
				"aov_rate":     growth(aov, prevAov),
				"prev_active":  len(prevActive),
				"active_rate":  growth(float64(len(curActive)), float64(len(prevActive))),
			},
		},
		List: ReportList{Items: []interface{}{}, Total: 0, Page: 1, PageSize: 0},
		Meta: newMeta(f, start, end),
	}
	cacheSet(key, env)
	return env, nil
}

func sumInts(m map[uint]int) int {
	total := 0
	for _, v := range m {
		total += v
	}
	return total
}

func noteIfNil(v *float64, note string) string {
	if v == nil {
		return note
	}
	return ""
}

// ==================== 3. 新用户统计 ====================

// NewCustomerReport 新用户统计报表。
func NewCustomerReport(f ReportFilter) (*ReportEnvelope, error) {
	now := reportNow()
	start, end, _, _, err := resolveRange(f, now)
	if err != nil {
		return nil, err
	}
	key := cacheKey("new-customers", f, start, end)
	if !f.Refresh {
		if v, ok := cacheGet(key); ok {
			return v.(*ReportEnvelope), nil
		}
	}
	s, err := loadSnapshot(start, end)
	if err != nil {
		return nil, err
	}

	firstVisit := map[uint]time.Time{}
	for memberID, visits := range s.allVisitsByMember {
		if len(visits) == 0 {
			continue
		}
		firstVisit[memberID] = visits[0]
	}

	var newAccounts int64
	for _, a := range s.accounts {
		if !a.CreatedAt.Before(start) && !a.CreatedAt.After(end) {
			newAccounts++
		}
	}

	type newCustomer struct {
		member    models.BarberMember
		first     time.Time
		orders    []reportVisit
		familyNew bool
	}
	newCustomers := make([]newCustomer, 0)
	familyNewCount := 0
	accountCreated := map[uint]time.Time{}
	for _, a := range s.accounts {
		accountCreated[a.ID] = a.CreatedAt
	}
	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		if m.CreatedAt.Before(start) || m.CreatedAt.After(end) {
			continue
		}
		nc := newCustomer{member: m}
		if fv, ok := firstVisit[m.ID]; ok {
			if fv.Before(start) || fv.After(end) {
				continue // 首单不在本期，不算本期新客
			}
			nc.first = fv
		}
		// 家庭成员新增：账户建立时间早于成员建档时间
		if act, ok := accountCreated[m.AccountID]; ok && act.Before(m.CreatedAt.Add(-time.Minute)) {
			nc.familyNew = true
			familyNewCount++
		}
		for _, o := range s.ordersInRange {
			if o.MemberID == m.ID {
				nc.orders = append(nc.orders, o)
			}
		}
		newCustomers = append(newCustomers, nc)
	}

	// 新客订单占比
	newMemberSet := map[uint]struct{}{}
	for _, nc := range newCustomers {
		newMemberSet[nc.member.ID] = struct{}{}
	}
	newOrderCount := 0
	for _, o := range s.ordersInRange {
		if _, ok := newMemberSet[o.MemberID]; ok {
			newOrderCount++
		}
	}
	newOrderShare := 0.0
	if len(s.ordersInRange) > 0 {
		newOrderShare = float64(newOrderCount) / float64(len(s.ordersInRange)) * 100
	}

	// 渠道分布、首单客单价、二访转化
	type channelRow struct {
		Channel    int     `json:"channel"`
		Count      int     `json:"count"`
		Share      float64 `json:"share"`
		FirstAov   float64 `json:"first_aov_yuan"`
		SecondRate float64 `json:"second_visit_rate"`
	}
	channelCount := map[int]int{}
	channelAmount := map[int]int64{}
	channelSecondHit := map[int]int{}
	channelTotal := map[int]int{}
	for _, nc := range newCustomers {
		ch := nc.member.SourceChannel
		channelCount[ch]++
		channelTotal[ch]++
		if len(nc.orders) > 0 {
			channelAmount[ch] += nc.orders[0].PaidCents - nc.orders[0].Refunded
			// 首访后 90 天内是否有第二次到店
			visits := s.allVisitsByMember[nc.member.ID]
			if len(visits) >= 2 && visits[1].Sub(visits[0]).Hours() <= 90*24 {
				channelSecondHit[ch]++
			}
		}
	}
	channels := make([]channelRow, 0, len(channelCount))
	for ch, cnt := range channelCount {
		row := channelRow{Channel: ch, Count: cnt}
		if len(newCustomers) > 0 {
			row.Share = float64(cnt) / float64(len(newCustomers)) * 100
		}
		if cnt > 0 {
			row.FirstAov = float64(channelAmount[ch]) / float64(cnt) / 100
			row.SecondRate = float64(channelSecondHit[ch]) / float64(channelTotal[ch]) * 100
		}
		channels = append(channels, row)
	}
	sort.Slice(channels, func(i, j int) bool { return channels[i].Count > channels[j].Count })

	// 转化率：首访后 N 天留存 / 二访
	retention := func(days int) float64 {
		if len(newCustomers) == 0 {
			return 0
		}
		hit := 0
		for _, nc := range newCustomers {
			visits := s.allVisitsByMember[nc.member.ID]
			if len(visits) < 2 {
				continue
			}
			first := visits[0]
			for _, v := range visits[1:] {
				if v.Sub(first).Hours() <= float64(days*24) {
					hit++
					break
				}
			}
		}
		return float64(hit) / float64(len(newCustomers)) * 100
	}

	// 新客转会员：账户在首单后发生充值
	converted := 0
	for _, nc := range newCustomers {
		if len(nc.orders) == 0 {
			continue
		}
		var cnt int64
		database.DB.Model(&models.BarberRecharge{}).
			Where("account_id = ? AND created_at >= ?", nc.member.AccountID, nc.orders[0].PaidAt).
			Count(&cnt)
		if cnt > 0 {
			converted++
		}
	}
	memberRate := 0.0
	if len(newCustomers) > 0 {
		memberRate = float64(converted) / float64(len(newCustomers)) * 100
	}

	// 特征
	firstItem := map[string]int{}
	firstAmountBuckets := map[string]int{"0-50": 0, "50-100": 0, "100-200": 0, "200+": 0}
	firstHour := make([]int, 24)
	for _, nc := range newCustomers {
		if len(nc.orders) == 0 {
			continue
		}
		o := nc.orders[0]
		for _, name := range o.ItemNames {
			firstItem[name]++
		}
		yuan := float64(o.PaidCents-o.Refunded) / 100
		switch {
		case yuan < 50:
			firstAmountBuckets["0-50"]++
		case yuan < 100:
			firstAmountBuckets["50-100"]++
		case yuan < 200:
			firstAmountBuckets["100-200"]++
		default:
			firstAmountBuckets["200+"]++
		}
		firstHour[o.Hour]++
	}

	// 名单：首访后未二访
	list := make([]interface{}, 0, len(newCustomers))
	for _, nc := range newCustomers {
		visits := s.allVisitsByMember[nc.member.ID]
		flag := ""
		if len(visits) <= 1 {
			flag = "首访后未二访"
		}
		first := ""
		if len(visits) > 0 {
			first = visits[0].Format("2006-01-02")
		}
		list = append(list, map[string]interface{}{
			"member_id":         nc.member.ID,
			"account_id":        nc.member.AccountID,
			"name":              nc.member.Name,
			"source_channel":    nc.member.SourceChannel,
			"first_visit":       first,
			"family_new":        nc.familyNew,
			"risk_flag":         flag,
			"last_follow_up_at": fmtTimeOrEmpty(nc.member.LastFollowUpAt),
		})
	}
	if f.OnlyUnfollowed {
		picked := make([]interface{}, 0, len(list))
		for _, it := range list {
			if m, ok := it.(map[string]interface{}); ok && m["last_follow_up_at"] == "" {
				picked = append(picked, it)
			}
		}
		list = picked
	}
	page, pageSize, from, to := listPage(len(list), f)

	env := &ReportEnvelope{
		Summary: []ReportCard{
			cardInt("new_members", "新增成员数", int64(len(newCustomers)), "人", "建档时间在区间内且首单在本期的成员"),
			cardInt("new_accounts", "新增账户数", newAccounts, "个", "建档时间在区间内的账户数"),
			cardInt("family_new", "家庭成员新增", int64(familyNewCount), "人", "已有账户下新增的成员数"),
			card("new_order_share", "新客占比", newOrderShare, "%", "新客订单数 ÷ 总订单数"),
			card("second_30", "首访→二访（30 天）", retention(30), "%", "首访后 30 天内再次消费的新客占比"),
			card("second_60", "首访→二访（60 天）", retention(60), "%", "首访后 60 天内再次消费的新客占比"),
			card("second_90", "首访→二访（90 天）", retention(90), "%", "首访后 90 天内再次消费的新客占比"),
			card("retain_30", "30 天留存率", retention(30), "%", "首访后 30 天内仍有消费的新客占比"),
			card("retain_60", "60 天留存率", retention(60), "%", "首访后 60 天内仍有消费的新客占比"),
			card("retain_90", "90 天留存率", retention(90), "%", "首访后 90 天内仍有消费的新客占比"),
			card("member_rate", "新客转会员率", memberRate, "%", "首单后账户发生充值的新客占比"),
		},
		Sections: map[string]interface{}{
			"channels":             channels,
			"first_item":           firstItem,
			"first_amount_buckets": firstAmountBuckets,
			"first_hour":           firstHour,
		},
		List: ReportList{Items: list[from:to], Total: int64(len(list)), Page: page, PageSize: pageSize},
		Meta: newMeta(f, start, end),
	}
	cacheSet(key, env)
	return env, nil
}

// ==================== 4. 客户流失统计 ====================

// ChurnReport 客户流失统计报表。
func ChurnReport(f ReportFilter) (*ReportEnvelope, error) {
	now := reportNow()
	start, end, _, _, err := resolveRange(f, now)
	if err != nil {
		return nil, err
	}
	key := cacheKey("churn", f, start, end)
	if !f.Refresh {
		if v, ok := cacheGet(key); ok {
			return v.(*ReportEnvelope), nil
		}
	}
	s, err := loadSnapshot(start, end)
	if err != nil {
		return nil, err
	}

	// 期初活跃：期初时点距上次到店未达流失阈值的成员
	beginActive := 0
	newLost := 0
	lostTotal := 0
	var lostValueCents int64
	lostCountForValue := 0
	accountsAllLost := map[uint]int{}
	accountsMemberTotal := map[uint]int{}
	memberLifecycle := map[uint]string{}

	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		visits := s.allVisitsByMember[m.ID]
		if len(visits) == 0 {
			memberLifecycle[m.ID] = "never"
			continue
		}
		p := s.predict(m.ID)
		atEnd := end.Sub(visits[len(visits)-1]).Hours() / 24
		atStart := start.Sub(visits[len(visits)-1]).Hours() / 24
		lifeEnd := ClassifyLifecycle(atEnd, p.Interval)
		lifeStart := ClassifyLifecycle(atStart, p.Interval)
		memberLifecycle[m.ID] = lifeEnd
		accountsMemberTotal[m.AccountID]++
		if lifeStart != "lost" {
			beginActive++
		}
		if lifeStart != "lost" && lifeEnd == "lost" {
			newLost++
		}
		if lifeEnd == "lost" {
			lostTotal++
			lostValueCents += m.TotalSpentCents
			lostCountForValue++
			accountsAllLost[m.AccountID]++
		}
	}

	churnRate := 0.0
	if beginActive > 0 {
		churnRate = float64(newLost) / float64(beginActive) * 100
	}
	avgLostValue := 0.0
	if lostCountForValue > 0 {
		avgLostValue = float64(lostValueCents) / float64(lostCountForValue) / 100
	}

	sleeping := 0
	for _, life := range memberLifecycle {
		if life == "sleeping" {
			sleeping++
		}
	}
	accountLost := 0
	for acc, lost := range accountsAllLost {
		if accountsMemberTotal[acc] > 0 && lost == accountsMemberTotal[acc] {
			accountLost++
		}
	}

	// 特征：流失前最后项目 / 满意度 / 渠道 / 会员占比
	lastItemDist := map[string]int{}
	satDist := map[int]int{}
	sourceDist := map[int]int{}
	memberAccountIsMember := 0
	lostMemberCount := 0
	// 流失前最后项目与满意度都取全量历史：流失成员当期通常已经不下单，
	// 用区间内订单会把这块图表算成空的。
	lastOrderByMember := s.lastVisitByMember
	memberSatisfaction := s.lastSatisfactionByMember
	for _, m := range s.members {
		if memberLifecycle[m.ID] != "lost" {
			continue
		}
		lostMemberCount++
		if o, ok := lastOrderByMember[m.ID]; ok {
			for _, name := range o.ItemNames {
				lastItemDist[name]++
			}
		}
		sourceDist[m.SourceChannel]++
		satDist[memberSatisfaction[m.ID]]++
		if a, ok := s.accountByID[m.AccountID]; ok && a.IsMember {
			memberAccountIsMember++
		}
	}
	memberShare := 0.0
	if lostMemberCount > 0 {
		memberShare = float64(memberAccountIsMember) / float64(lostMemberCount) * 100
	}

	// 名单：按账户去重、按风险排序（流失优先，其次沉睡）
	type riskRow struct {
		AccountID     uint     `json:"account_id"`
		AccountTitle  string   `json:"account_title"`
		Members       []string `json:"members"`
		MemberIDs     []uint   `json:"member_ids"`
		Level         string   `json:"level"`
		DaysSinceLast float64  `json:"days_since_last"`
		// LastFollowUpAt 该账户下这些流失成员里最近一次主动联系时间（空表示都没联系过）
		LastFollowUpAt string `json:"last_follow_up_at"`
	}
	rowsByAccount := map[uint]*riskRow{}
	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		life := memberLifecycle[m.ID]
		if life != "lost" && life != "sleeping" {
			continue
		}
		visits := s.allVisitsByMember[m.ID]
		if len(visits) == 0 {
			continue
		}
		days := end.Sub(visits[len(visits)-1]).Hours() / 24
		row, ok := rowsByAccount[m.AccountID]
		if !ok {
			title := ""
			if a, exists := s.accountByID[m.AccountID]; exists {
				title = a.Title
			}
			row = &riskRow{AccountID: m.AccountID, AccountTitle: title}
			rowsByAccount[m.AccountID] = row
		}
		row.Members = append(row.Members, m.Name)
		row.MemberIDs = append(row.MemberIDs, m.ID)
		if at := fmtTimeOrEmpty(m.LastFollowUpAt); at > row.LastFollowUpAt {
			row.LastFollowUpAt = at
		}
		row.Level = life
		if days > row.DaysSinceLast {
			row.DaysSinceLast = days
		}
	}
	riskList := make([]riskRow, 0, len(rowsByAccount))
	for _, r := range rowsByAccount {
		riskList = append(riskList, *r)
	}
	sort.Slice(riskList, func(i, j int) bool {
		if riskList[i].Level != riskList[j].Level {
			return riskList[i].Level == "lost"
		}
		return riskList[i].DaysSinceLast > riskList[j].DaysSinceLast
	})
	if f.OnlyUnfollowed {
		picked := make([]riskRow, 0, len(riskList))
		for _, r := range riskList {
			if r.LastFollowUpAt == "" {
				picked = append(picked, r)
			}
		}
		riskList = picked
	}
	list := make([]interface{}, 0, len(riskList))
	for _, r := range riskList {
		list = append(list, r)
	}
	page, pageSize, from, to := listPage(len(list), f)

	env := &ReportEnvelope{
		Summary: []ReportCard{
			cardInt("begin_active", "期初活跃成员", int64(beginActive), "人", "期初时点距上次到店未达流失阈值的成员数"),
			cardInt("new_lost", "当期新增流失", int64(newLost), "人", "本期跨过流失阈值的成员数"),
			card("churn_rate", "流失率（月）", churnRate, "%", "当期新增流失 ÷ 期初活跃"),
			cardInt("lost_total", "累计流失成员", int64(lostTotal), "人", "当前判定为已流失的成员数"),
			cardInt("account_lost", "账户级流失数", int64(accountLost), "个", "账户下全部成员均流失的账户数"),
			card("lost_value", "流失成员历史消费", float64(lostValueCents)/100, "元", "流失成员累计消费合计"),
			card("lost_avg", "流失成员客均价值", avgLostValue, "元", "流失成员累计消费 ÷ 流失成员数"),
			card("lost_annual", "预估年化损失", avgLostValue*float64(newLost)*12, "元", "流失成员客均价值 × 当期新增流失 × 12（粗估）"),
			cardInt("sleeping", "沉睡成员（可唤醒）", int64(sleeping), "人", "距上次到店超过 1.5 倍预测间隔且未达流失阈值"),
			card("member_share", "流失成员会员占比", memberShare, "%", "流失成员中属于会员账户的占比"),
			nullCard("outreach", "唤醒触达数", "触达后 30 天内到店 ÷ 触达成员", "触达模块未上线"),
			nullCard("wake_rate", "唤醒率", "唤醒到店数 ÷ 触达成员数", "触达模块未上线"),
			nullCard("wake_revenue", "唤醒带来的营收", "唤醒到店订单实收合计", "触达模块未上线"),
		},
		Sections: map[string]interface{}{
			"last_item":      lastItemDist,
			"satisfaction":   satDist,
			"source_channel": sourceDist,
			"lifecycle":      memberLifecycle,
		},
		List: ReportList{Items: list[from:to], Total: int64(len(list)), Page: page, PageSize: pageSize},
		Meta: newMeta(f, start, end),
	}
	cacheSet(key, env)
	return env, nil
}

// ==================== 5. 预测下次到店 ====================

// PredictionReport 预测下次到店统计。
func PredictionReport(f ReportFilter) (*ReportEnvelope, error) {
	now := reportNow()
	start, end, _, _, err := resolveRange(f, now)
	if err != nil {
		return nil, err
	}
	key := cacheKey("predictions", f, start, end)
	if !f.Refresh {
		if v, ok := cacheGet(key); ok {
			return v.(*ReportEnvelope), nil
		}
	}
	s, err := loadSnapshot(start, end)
	if err != nil {
		return nil, err
	}

	type predRow struct {
		MemberID    uint    `json:"member_id"`
		Name        string  `json:"name"`
		AccountID   uint    `json:"account_id"`
		LastVisit   string  `json:"last_visit"`
		PredictDate string  `json:"predict_date"`
		RangeStart  string  `json:"range_start"`
		RangeEnd    string  `json:"range_end"`
		Prob30      float64 `json:"prob_30"`
		Confidence  string  `json:"confidence"`
		Basis       string  `json:"basis"`
		SampleCount int     `json:"sample_count"`
		Interval    float64 `json:"interval"`
		// LastFollowUpAt 最近一次主动联系时间（空表示从未联系）：报表行要能区分
		// 「没来」和「根本没联系过」，否则名单没法当待办用。
		LastFollowUpAt string `json:"last_follow_up_at"`
	}
	rows := make([]predRow, 0)
	in7, in14, in30 := 0, 0, 0
	account7, account14, account30 := map[uint]struct{}{}, map[uint]struct{}{}, map[uint]struct{}{}
	highConf := 0
	var expectedRevenue float64
	stylistDist := map[uint]int{}
	itemDist := map[string]int{}

	for _, m := range s.members {
		if m.Status != models.MemberStatusNormal {
			continue
		}
		visits := s.allVisitsByMember[m.ID]
		if len(visits) == 0 {
			continue
		}
		p := s.predict(m.ID)
		pd, err := time.ParseInLocation("2006-01-02", p.PredictDate, time.Local)
		if err != nil {
			continue
		}
		daysAhead := pd.Sub(end).Hours() / 24
		if daysAhead < 0 {
			continue
		}
		rows = append(rows, predRow{
			MemberID:       m.ID,
			Name:           m.Name,
			AccountID:      m.AccountID,
			LastVisit:      p.LastVisit,
			PredictDate:    p.PredictDate,
			RangeStart:     p.RangeStart,
			RangeEnd:       p.RangeEnd,
			Prob30:         round2(p.Prob30 * 100),
			Confidence:     p.Confidence,
			Basis:          p.Basis,
			SampleCount:    p.SampleCount,
			Interval:       round2(p.Interval),
			LastFollowUpAt: fmtTimeOrEmpty(m.LastFollowUpAt),
		})
		if p.Confidence == "high" {
			highConf++
		}
		if daysAhead <= 7 {
			in7++
			account7[m.AccountID] = struct{}{}
		}
		if daysAhead <= 14 {
			in14++
			account14[m.AccountID] = struct{}{}
		}
		if daysAhead <= 30 {
			in30++
			account30[m.AccountID] = struct{}{}
		}
		// 预计营业额：按成员历史客单价粗估
		if len(visits) > 0 && m.VisitCount > 0 {
			avg := float64(m.TotalSpentCents) / float64(m.VisitCount) / 100
			if daysAhead <= 30 {
				expectedRevenue += avg
			}
		}
		if c, ok := s.lastCategoryByMember[m.ID]; ok {
			itemDist[c]++
		}
		// 按发型师：取该成员最近一单的发型师
		var lastStylist uint
		for _, o := range s.ordersInRange {
			if o.MemberID == m.ID {
				lastStylist = o.StylistID
			}
		}
		if lastStylist > 0 {
			stylistDist[lastStylist]++
		}
	}

	if f.OnlyUnfollowed {
		picked := make([]predRow, 0, len(rows))
		for _, r := range rows {
			if r.LastFollowUpAt == "" {
				picked = append(picked, r)
			}
		}
		rows = picked
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].PredictDate < rows[j].PredictDate })
	list := make([]interface{}, 0, len(rows))
	for _, r := range rows {
		list = append(list, r)
	}
	page, pageSize, from, to := listPage(len(list), f)

	env := &ReportEnvelope{
		Summary: []ReportCard{
			cardInt("in_7", "未来 7 天预计到店人次", int64(in7), "人次", "预测日期落在未来 7 天内的成员数"),
			cardInt("in_14", "未来 14 天预计到店人次", int64(in14), "人次", "预测日期落在未来 14 天内的成员数"),
			cardInt("in_30", "未来 30 天预计到店人次", int64(in30), "人次", "预测日期落在未来 30 天内的成员数"),
			cardInt("account_7", "未来 7 天预计到店账户", int64(len(account7)), "个", "按手机号去重，用于估算触达工作量"),
			card("expected_revenue", "预计营业额（30 天）", expectedRevenue, "元", "预计到店成员 × 各自历史客单价（粗估）"),
			nullCard("appointment_gap", "预计预约缺口", "预计到店人次 − 已有预约数", "预约模块未上线"),
			cardInt("covered", "参与预测成员数", int64(len(rows)), "人", "有到店历史且预测日期未过期的成员"),
			cardInt("high_conf", "高置信成员数", int64(highConf), "人", "间隔样本 ≥6 的成员"),
			nullCard("hit_rate", "预测命中率", "实际落在预测区间内 ÷ 已验证预测", "需连续两个周期数据，暂不可用"),
		},
		Sections: map[string]interface{}{
			"stylist_distribution": stylistDist,
			"item_distribution":    itemDist,
		},
		List: ReportList{Items: list[from:to], Total: int64(len(list)), Page: page, PageSize: pageSize},
		Meta: func() ReportMeta {
			m := newMeta(f, start, end)
			m.ModelVersion = PredictionModelV
			return m
		}(),
	}
	cacheSet(key, env)
	return env, nil
}

// fmtTimeOrEmpty 时间指针转字符串，空指针返回空串：报表 JSON 里统一用空串表示「从未」。
func fmtTimeOrEmpty(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
