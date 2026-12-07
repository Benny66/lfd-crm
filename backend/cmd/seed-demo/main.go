// Package main 为「统计报表」生成一套可复现、可清理的示例数据。
//
// 为什么要直接写库而不是调接口：报表读的是订单、明细、支付拆分、充值、
// 余额流水、积分流水、理发记录这七八张表，走接口要穿越同意门禁、余额扣减、
// 单据号并发等一整套业务校验，既慢又容易在中间状态中断；而示例数据的价值
// 只在于「让报表有料且数字对得上」，所以这里按模型的合法取值直接落库，
// 并保证三条不变式：支付拆分合计 = 实收、账户余额 = 流水累计、成员统计 = 订单汇总。
//
// 用法（在 backend/ 目录下执行）：
//
//	go run ./cmd/seed-demo            # 造数据；已有示例数据则直接提示并退出
//	go run ./cmd/seed-demo -force     # 先清掉旧示例数据再重造
//	go run ./cmd/seed-demo -reset     # 只清理示例数据，不造新数据
//
// 也可以从仓库根目录：make seed-demo
//
// 示例数据的识别方式是手机号前缀 138000060 与发型师账号前缀 demo_stylist_，
// 不会误删真实数据。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"time"

	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	// phonePrefix 示例账户手机号前缀：12 个账户 13800006001–13800006012。
	phonePrefix = "138000060"
	// stylistPrefix 示例发型师账号前缀。
	stylistPrefix = "demo_stylist_"
	// seedRandSeed 固定随机种子：同样的日期跑两次，产出的数据完全一致。
	seedRandSeed = 20261207
)

// itemDef 服务项目定义。类别名必须能被 CategoryToInterval 命中：
// 含「剪」→ 45 天，含「烫/染」→ 90 天，含「护理/头皮」→ 60 天。
type itemDef struct {
	Name    string
	Cat     string
	Price   int64 // 分
	Minutes int
}

// itemDefs 从系统默认种子定义派生，MUST NOT 保留第二份 14 项清单。
// itemDef 的四个字段全部来自 models.DefaultServiceItems；seedItems 的 Sort
// 仍按本地 i+1 生成，与该定义的 Sort（1..14）同序。
var itemDefs = func() []itemDef {
	out := make([]itemDef, 0, len(models.DefaultServiceItems))
	for _, d := range models.DefaultServiceItems {
		out = append(out, itemDef{
			Name:    d.Name,
			Cat:     d.Category,
			Price:   d.PriceCents,
			Minutes: d.DurationMinutes,
		})
	}
	return out
}()

// rechargeDef 一笔充值：发生在多少天前、本金与赠送金各多少。
type rechargeDef struct {
	Days      int
	Principal int64
	Gift      int64
}

// accountDef 示例账户。Recharges 为空表示非储值客户。
type accountDef struct {
	Phone     string
	Title     string
	Recharges []rechargeDef
}

// memberDef 示例成员画像。
//
// FirstDays/LastDays 是「距今天数」的窗口，Cadence 是两次到店的自然日间隔；
// 三者的组合决定了这个人在报表里被判定成新客、活跃、沉睡还是流失：
//   - 活跃：LastDays ≤ 10，Cadence 30–45（剪发）或 40–55（烫染/护理）
//   - 沉睡：LastDays 100–130（阈值 = max(1.5×间隔, 60)）
//   - 流失：LastDays 200–260（阈值 = max(3×间隔, 180)）
//   - 新客：FirstDays 20–52，LastDays 3–30
type memberDef struct {
	AccountIdx int
	Name       string
	Relation   int
	Source     int
	Birthday   string // MM-DD，空串表示未填
	FirstDays  int
	LastDays   int
	Cadence    int
	Category   string // 主消费类别，决定预测间隔与订单结构
}

var accountDefs = []accountDef{
	// 王家一年内充了两次：年初办卡，本月初续充，所以本月储值支付有余额可用。
	{"13800006001", "王家", []rechargeDef{{360, 300000, 30000}, {2, 200000, 20000}}},
	{"13800006002", "陈家", []rechargeDef{{330, 200000, 20000}}},
	{"13800006003", "刘家", []rechargeDef{{300, 100000, 10000}}},
	{"13800006004", "张家", []rechargeDef{{340, 80000, 8000}}},
	{"13800006005", "黄家", nil},
	{"13800006006", "周家", nil},
	{"13800006007", "吴家", nil},
	{"13800006008", "郑家", nil},
	{"13800006009", "孙家", nil},
	{"13800006010", "马家", nil},
	{"13800006011", "何家", nil},
	{"13800006012", "林家", nil},
	// 以下 3 个账户是「本月新客」，让新客报表在默认区间（本月）就有数。
	{"13800006013", "郑家（新客）", []rechargeDef{{4, 50000, 5000}}},
	{"13800006014", "何家（新客）", nil},
	{"13800006015", "唐家（新客）", nil},
}

var memberDefs = []memberDef{
	{0, "王建国", models.MemberRelationSelf, models.MemberSourceWalkIn, "1985-03-12", 350, 6, 38, "剪发"},
	{0, "李梅", models.MemberRelationSpouse, models.MemberSourceReferral, "1987-07-21", 340, 4, 45, "烫染"},
	{0, "王小宝", models.MemberRelationChild, models.MemberSourceWalkIn, "2014-09-08", 200, 8, 30, "剪发"},

	{1, "陈志强", models.MemberRelationSelf, models.MemberSourceMeituan, "1990-01-15", 360, 2, 35, "剪发"},
	{1, "陈太", models.MemberRelationSpouse, models.MemberSourceMeituan, "1991-11-03", 330, 110, 50, "护理"},

	{2, "刘敏", models.MemberRelationSelf, models.MemberSourceXiaohongshu, "1993-05-19", 355, 9, 42, "烫染"},

	{3, "张伟", models.MemberRelationSelf, models.MemberSourceDianping, "1988-08-30", 348, 5, 40, "剪发"},
	{3, "张父", models.MemberRelationParent, models.MemberSourceWalkIn, "1958-02-14", 340, 240, 60, "剪发"},

	{4, "黄晓", models.MemberRelationSelf, models.MemberSourceDouyin, "1995-12-01", 320, 3, 33, "护理"},

	{5, "周杰", models.MemberRelationSelf, models.MemberSourceWalkIn, "1992-06-06", 350, 7, 37, "剪发"},
	{5, "周太", models.MemberRelationSpouse, models.MemberSourceReferral, "1994-04-18", 45, 10, 28, "烫染"},

	{6, "吴芳", models.MemberRelationSelf, models.MemberSourceXiaohongshu, "1989-10-25", 300, 120, 45, "烫染"},

	{7, "郑凯", models.MemberRelationSelf, models.MemberSourceDouyin, "1997-03-03", 52, 30, 20, "剪发"},

	{8, "孙丽", models.MemberRelationSelf, models.MemberSourceWechat, "1986-09-14", 345, 210, 50, "护理"},

	{9, "马超", models.MemberRelationSelf, models.MemberSourceWalkIn, "1999-01-09", 20, 3, 15, "剪发"},

	{10, "何静", models.MemberRelationSelf, models.MemberSourceMeituan, "1991-07-07", 320, 100, 55, "剪发"},

	{11, "林峰", models.MemberRelationSelf, models.MemberSourceReferral, "1993-11-11", 35, 12, 22, "剪发"},

	// 本月首访：郑小雨 6 天前首访、3 天后二访；何俊 3 天前；唐糖 1 天前。
	{12, "郑小雨", models.MemberRelationSelf, models.MemberSourceXiaohongshu, "1998-05-06", 6, 2, 3, "剪发"},
	{13, "何俊", models.MemberRelationSelf, models.MemberSourceDouyin, "1996-08-22", 3, 3, 20, "剪发"},
	{14, "唐糖", models.MemberRelationSelf, models.MemberSourceReferral, "2000-02-14", 1, 1, 20, "剪发"},
}

// stylistDef 示例发型师（用户表记录，供订单与理发记录的 stylist_id 关联）。
type stylistDef struct {
	Username string
	RealName string
	Weight   int // 分配订单的权重，让业绩有明显高低差
}

var stylistDefs = []stylistDef{
	{"demo_stylist_alan", "阿伦", 5},
	{"demo_stylist_mia", "米娅", 3},
	{"demo_stylist_kevin", "凯文", 2},
}

// seed 汇总本次实际写入的行数，最后打印。
type seed struct {
	accounts, members, items, stylists int
	orders, orderItems, payments       int
	refunds, recharges, balLedgers     int
	pointLedgers, haircuts             int
}

func main() {
	reset := flag.Bool("reset", false, "只清理示例数据，不生成新数据")
	force := flag.Bool("force", false, "清理已有示例数据后重新生成")
	flag.Parse()

	// database 依赖 config 包：其 init 会自动加载当前目录的 config.yaml，再连库建表。
	database.Init()
	// Init 内部按 BASE_BACKEND_DB_LOG 决定日志级别，脚本入口会设成 silent；
	// 这里再兜一层，防止有人直接 go run 时忘了带环境变量。
	database.DB.Logger = logger.Default.LogMode(logger.Warn)
	db := database.DB

	exist, err := hasSeedData(db)
	if err != nil {
		log.Fatalf("检查示例数据失败: %v", err)
	}

	switch {
	case *reset:
		n, err := cleanup(db)
		if err != nil {
			log.Fatalf("清理失败: %v", err)
		}
		fmt.Printf("已清理示例数据：删除账户 %d 个、成员 %d 个\n", n.accounts, n.members)
		return
	case exist && !*force:
		fmt.Println("检测到示例数据已存在，未做任何改动。")
		fmt.Println("  重建：go run ./cmd/seed-demo -force")
		fmt.Println("  清理：go run ./cmd/seed-demo -reset")
		return
	case exist && *force:
		if _, err := cleanup(db); err != nil {
			log.Fatalf("清理旧示例数据失败: %v", err)
		}
		fmt.Println("已清理旧示例数据，开始重新生成…")
	}

	st, err := run(db)
	if err != nil {
		log.Fatalf("生成示例数据失败: %v", err)
	}
	report(st)
}

// hasSeedData 判断示例账户是否已存在。
func hasSeedData(db *gorm.DB) (bool, error) {
	var n int64
	err := db.Model(&models.BarberAccount{}).Where("phone LIKE ?", phonePrefix+"%").Count(&n).Error
	return n > 0, err
}

// run 在一个事务里生成全部示例数据。
func run(db *gorm.DB) (*seed, error) {
	st := &seed{}
	today := time.Now()
	rnd := rand.New(rand.NewSource(seedRandSeed))

	err := db.Transaction(func(tx *gorm.DB) error {
		items, err := seedItems(tx, st)
		if err != nil {
			return err
		}
		stylists, err := seedStylists(tx, st)
		if err != nil {
			return err
		}
		accounts, err := seedAccounts(tx, today, st)
		if err != nil {
			return err
		}
		members, err := seedMembers(tx, accounts, today, st)
		if err != nil {
			return err
		}
		return seedBusiness(tx, rnd, today, accounts, members, items, stylists, st)
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}

// seedItems 建服务项目：同名已存在则复用，不覆盖店主改过的价格。
func seedItems(tx *gorm.DB, st *seed) ([]models.BarberServiceItem, error) {
	out := make([]models.BarberServiceItem, 0, len(itemDefs))
	for i, d := range itemDefs {
		var it models.BarberServiceItem
		res := tx.Where("name = ?", d.Name).Limit(1).Find(&it)
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected > 0 {
			out = append(out, it)
			continue
		}
		it = models.BarberServiceItem{
			Name:            d.Name,
			Category:        d.Cat,
			PriceCents:      d.Price,
			DurationMinutes: d.Minutes,
			Status:          models.ServiceItemStatusOn,
			Sort:            i + 1,
		}
		if err := tx.Create(&it).Error; err != nil {
			return nil, err
		}
		st.items++
		out = append(out, it)
	}
	return out, nil
}

// seedStylists 建示例发型师用户及其员工记录，返回员工 id 集合（与 stylistDefs 同序）。
//
// 订单 / 理发记录的 stylist_id 指向员工 id；示例数据 MUST 直接建员工并用 staff.id
// 写单，不依赖历史迁移兜底（design D3）。工号按用户名生成，-force 重建用户后
// 会同步刷新关联 user_id。
func seedStylists(tx *gorm.DB, st *seed) ([]models.BarberStaff, error) {
	var userRole models.Role
	_ = tx.Where("code = ?", "user").First(&userRole).Error

	hash, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	out := make([]models.BarberStaff, 0, len(stylistDefs))
	for i, d := range stylistDefs {
		var u models.User
		res := tx.Where("username = ?", d.Username).Limit(1).Find(&u)
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 0 {
			u = models.User{
				Username: d.Username,
				Password: string(hash),
				RealName: d.RealName,
				Status:   1,
				Remark:   "seed-demo 示例发型师",
			}
			if err := tx.Create(&u).Error; err != nil {
				return nil, err
			}
			if userRole.ID > 0 {
				if err := tx.Exec("INSERT OR IGNORE INTO user_roles (user_id, role_id) VALUES (?, ?)", u.ID, userRole.ID).Error; err != nil {
					return nil, err
				}
			}
			st.stylists++
		}

		staffNo := fmt.Sprintf("SEED-%s", d.Username)
		var staff models.BarberStaff
		sres := tx.Where("staff_no = ?", staffNo).Limit(1).Find(&staff)
		if sres.Error != nil {
			return nil, sres.Error
		}
		if sres.RowsAffected == 0 {
			userID := u.ID
			staff = models.BarberStaff{
				StaffNo:   staffNo,
				Name:      d.RealName,
				StaffType: models.StaffTypeBarber,
				UserID:    &userID,
				Status:    models.StaffStatusOn,
				Sort:      i + 1,
			}
			if err := tx.Create(&staff).Error; err != nil {
				return nil, err
			}
		} else if staff.UserID == nil || *staff.UserID != u.ID {
			// -force 会重建示例用户（user.id 变化），保持员工关联指向现有账号。
			userID := u.ID
			if err := tx.Model(&models.BarberStaff{}).Where("id = ?", staff.ID).
				Update("user_id", userID).Error; err != nil {
				return nil, err
			}
			staff.UserID = &userID
		}
		out = append(out, staff)
	}
	return out, nil
}

// seedAccounts 建示例账户。
func seedAccounts(tx *gorm.DB, today time.Time, st *seed) ([]models.BarberAccount, error) {
	out := make([]models.BarberAccount, 0, len(accountDefs))
	for i, d := range accountDefs {
		var total int64
		for _, r := range d.Recharges {
			total += r.Principal
		}
		ac := models.BarberAccount{
			Phone:                 d.Phone,
			Title:                 d.Title,
			IsMember:              total > 0,
			Level:                 levelOf(total),
			TotalRechargedCents:   total,
			PrepaidContractNo:     "DEMO-" + d.Phone,
			Status:                models.AccountStatusNormal,
			PrincipalBalanceCents: 0,
			GiftBalanceCents:      0,
			PointsBalance:         0,
		}
		// 账户建档时间 = 其成员里最早的首访时间。
		earliest := 400
		for _, md := range memberDefs {
			if md.AccountIdx == i && md.FirstDays < earliest {
				earliest = md.FirstDays
			}
		}
		if earliest < 400 {
			ac.CreatedAt, ac.UpdatedAt = daysAgo(today, earliest), daysAgo(today, earliest)
		}
		if err := tx.Create(&ac).Error; err != nil {
			return nil, err
		}
		st.accounts++
		out = append(out, ac)
	}
	return out, nil
}

// seedMembers 建示例成员，首次到店时间按画像回填。
func seedMembers(tx *gorm.DB, accounts []models.BarberAccount, today time.Time, st *seed) ([]models.BarberMember, error) {
	out := make([]models.BarberMember, 0, len(memberDefs))
	for _, d := range memberDefs {
		first := daysAgo(today, d.FirstDays)
		m := models.BarberMember{
			AccountID:     accounts[d.AccountIdx].ID,
			Name:          d.Name,
			Relation:      d.Relation,
			SourceChannel: d.Source,
			FirstVisitAt:  first,
			Status:        models.MemberStatusNormal,
			Remark:        "seed-demo 示例成员",
		}
		// 建档时间必须等于首访：报表的「周期新增成员」按 created_at 过滤，
		// 留空会被 GORM 填成今天，导致 17 个人全部算本月新增。
		m.CreatedAt, m.UpdatedAt = first, first
		if d.Birthday != "" {
			if bd, err := time.ParseInLocation("2006-01-02", yearOf(today, d.Birthday), time.Local); err == nil {
				m.Birthday = &bd
			}
		}
		if err := tx.Create(&m).Error; err != nil {
			return nil, err
		}
		st.members++
		out = append(out, m)
	}
	return out, nil
}

// seeds 之后写业务：订单、充值、流水、理发记录。
func seedBusiness(tx *gorm.DB, rnd *rand.Rand, today time.Time, accounts []models.BarberAccount,
	members []models.BarberMember, items []models.BarberServiceItem, stylists []models.BarberStaff, st *seed) error {

	byCat := map[string][]models.BarberServiceItem{}
	for _, it := range items {
		byCat[it.Category] = append(byCat[it.Category], it)
	}

	plans := buildPlans(rnd, today, members, byCat)
	sort.Slice(plans, func(i, j int) bool { return plans[i].At.Before(plans[j].At) })

	// 账户状态：余额与积分沿时间线推演，保证「余额 = 流水累计」。
	state := map[uint]*acctState{}
	for _, a := range accounts {
		state[a.ID] = &acctState{}
	}

	// 充值事件先入时间线。
	type event struct {
		at    time.Time
		kind  int // 0 充值 1 订单
		acc   int
		ord   int
		rcIdx int
	}
	events := make([]event, 0, len(plans)+len(accountDefs))
	for i, d := range accountDefs {
		for k, r := range d.Recharges {
			events = append(events, event{at: daysAgo(today, r.Days), kind: 0, acc: i, rcIdx: k})
		}
	}
	for i := range plans {
		events = append(events, event{at: plans[i].At, kind: 1, acc: accountIdxOf(memberDefs, plans[i].MemberIdx), ord: i})
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })

	seqByDay := map[string]int64{}
	for _, ev := range events {
		switch ev.kind {
		case 0:
			def := accountDefs[ev.acc]
			if err := doRecharge(tx, today, accounts, members, ev.acc, def.Recharges[ev.rcIdx], state, seqByDay, st); err != nil {
				return err
			}
		case 1:
			if err := doOrder(tx, rnd, plans[ev.ord], accounts, members, stylists, state, seqByDay, st); err != nil {
				return err
			}
		}
	}

	// 回写账户最终余额、等级、积分。
	for i := range accounts {
		s := state[accounts[i].ID]
		updates := map[string]interface{}{
			"principal_balance_cents": s.principal,
			"gift_balance_cents":      s.gift,
			"points_balance":          s.points,
		}
		accounts[i].PrincipalBalanceCents = s.principal
		accounts[i].GiftBalanceCents = s.gift
		accounts[i].PointsBalance = s.points
		accounts[i].Level = levelOf(accounts[i].TotalRechargedCents)
		updates["level"] = accounts[i].Level
		if err := tx.Model(&models.BarberAccount{}).Where("id = ?", accounts[i].ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return backfillMembers(tx, members)
}

// acctState 账户在时间线上的运行状态（分 / 分 / 积分）。
type acctState struct {
	principal, gift int64
	points          int
}

// orderPlan 一单的完整计划。
type orderPlan struct {
	MemberIdx  int
	At         time.Time
	Lines      []orderLine
	PartRefund int64 // >0 表示这一单有部分退款（分）
}

type orderLine struct {
	Item models.BarberServiceItem
	Qty  int
}

// buildPlans 按画像生成订单计划：历史按 cadence 走，本月补足每天 2 单。
func buildPlans(rnd *rand.Rand, today time.Time, members []models.BarberMember, byCat map[string][]models.BarberServiceItem) []*orderPlan {
	plans := make([]*orderPlan, 0, 160)
	seenDay := map[string]bool{}

	appendPlan := func(mi int, at time.Time) {
		key := fmt.Sprintf("%d-%s", members[mi].ID, at.Format("2006-01-02"))
		if seenDay[key] {
			return
		}
		seenDay[key] = true
		plans = append(plans, newPlan(rnd, mi, at, memberDefs[mi].Category, byCat))
	}

	for i, d := range memberDefs {
		start := daysAgo(today, d.FirstDays)
		end := daysAgo(today, d.LastDays)
		// 本月首访的新客用固定步长：±3 天的抖动会让「6 天前首访 + 3 天二访」
		// 直接越过窗口，二访率就永远是 0，新客报表看不出转化。
		step := func() int {
			if d.FirstDays <= 10 {
				return d.Cadence
			}
			return d.Cadence + jitter(rnd, 3)
		}
		for cur := start; !cur.After(end); {
			at := time.Date(cur.Year(), cur.Month(), cur.Day(), 10+rnd.Intn(10), rnd.Intn(60), 0, 0, time.Local)
			appendPlan(i, at)
			n := step()
			if n < 1 {
				n = 1
			}
			cur = cur.AddDate(0, 0, n)
		}
	}

	// 本月（1 号到今天）每天补 2 单，只从「活跃且最近到店」的成员里抽，
	// 否则会把本该沉睡/流失的人又拉回活跃，报表就看不出分层了。
	// 分成「储值会员」与「普通会员」两池交替出单：否则本月可能全是微信支付，
	// 店铺报表的储值占比会低到看不出东西。
	stored, others := make([]int, 0, 6), make([]int, 0, 8)
	for i, d := range memberDefs {
		if d.FirstDays < 300 || d.LastDays > 12 {
			continue
		}
		if d.AccountIdx < 4 {
			stored = append(stored, i)
		} else {
			others = append(others, i)
		}
	}
	if len(stored) > 0 || len(others) > 0 {
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.Local)
		ks, ko := 0, 0
		for day := first; !day.After(today); day = day.AddDate(0, 0, 1) {
			for n := 0; n < 2; n++ {
				var mi int
				if n == 0 && len(stored) > 0 {
					mi = stored[ks%len(stored)]
					ks++
				} else if len(others) > 0 {
					mi = others[ko%len(others)]
					ko++
				} else {
					mi = stored[ks%len(stored)]
					ks++
				}
				at := time.Date(day.Year(), day.Month(), day.Day(), 10+rnd.Intn(10), rnd.Intn(60), 0, 0, time.Local)
				if at.After(today) {
					at = today.Add(-time.Duration(rnd.Intn(180)) * time.Minute)
				}
				appendPlan(mi, at)
			}
		}
	}

	// 挑两单历史非储值订单做部分退款，让「退款」在报表里不是 0。
	refunded := 0
	for i := len(plans) - 1; i >= 0 && refunded < 2; i-- {
		p := plans[i]
		if p.At.After(today.AddDate(0, 0, -45)) {
			continue
		}
		total := planTotal(p)
		p.PartRefund = total * 30 / 100
		refunded++
	}
	return plans
}

// newPlan 组一单：主项目按成员主类别选，20% 加一个洗吹造型。
func newPlan(rnd *rand.Rand, memberIdx int, at time.Time, category string, byCat map[string][]models.BarberServiceItem) *orderPlan {
	p := &orderPlan{MemberIdx: memberIdx, At: at}
	pool := byCat[category]
	if len(pool) == 0 {
		pool = byCat["剪发"]
	}
	main := pick(rnd, pool)
	p.Lines = append(p.Lines, orderLine{Item: main, Qty: 1})
	if rnd.Intn(100) < 20 {
		if extra, ok := byCat["造型"]; ok && len(extra) > 0 {
			p.Lines = append(p.Lines, orderLine{Item: pick(rnd, extra), Qty: 1})
		}
	}
	return p
}

func planTotal(p *orderPlan) int64 {
	var total int64
	for _, l := range p.Lines {
		total += l.Item.PriceCents * int64(l.Qty)
	}
	return total
}

// doRecharge 写充值记录 + 余额流水，并推进账户状态。
func doRecharge(tx *gorm.DB, today time.Time, accounts []models.BarberAccount,
	members []models.BarberMember, accIdx int, def rechargeDef, state map[uint]*acctState,
	seqByDay map[string]int64, st *seed) error {

	// 找到该账户下的第一位成员作为经办人。
	var memberID uint
	for i, m := range memberDefs {
		if m.AccountIdx == accIdx {
			memberID = members[i].ID
			break
		}
	}
	acc := accounts[accIdx]
	s := state[acc.ID]
	s.principal += def.Principal
	s.gift += def.Gift

	at := daysAgo(today, def.Days)
	no := nextSerial(seqByDay, utils.SerialPrefixRecharge, at)
	rec := models.BarberRecharge{
		RechargeNo:          no,
		AccountID:           acc.ID,
		MemberID:            memberID,
		PrincipalCents:      def.Principal,
		GiftCents:           def.Gift,
		PrincipalAfterCents: s.principal,
		GiftAfterCents:      s.gift,
		PayMethod:           models.RechargePayMethodWechat,
		ActivityName:        "seed-demo 充值活动",
		PrepaidContractNo:   "DEMO-" + accountDefs[accIdx].Phone,
		ShareNotified:       true,
		OperatorID:          1,
		RechargedAt:         at,
	}
	rec.CreatedAt = at
	rec.UpdatedAt = at
	if err := tx.Create(&rec).Error; err != nil {
		return err
	}
	st.recharges++

	ledger := models.BarberBalanceLedger{
		LedgerNo:             nextSerial(seqByDay, utils.SerialPrefixLedger, at),
		AccountID:            acc.ID,
		MemberID:             memberID,
		ChangeType:           models.BalanceChangeRecharge,
		PrincipalChangeCents: def.Principal,
		GiftChangeCents:      def.Gift,
		PrincipalAfterCents:  s.principal,
		GiftAfterCents:       s.gift,
		RefType:              models.LedgerRefTypeRecharge,
		RefNo:                no,
		OperatorID:           1,
		NotifiedCustomer:     true,
		NotifiedAt:           &at,
		NotifiedBy:           1,
		Remark:               "seed-demo 示例充值",
	}
	ledger.CreatedAt = at
	ledger.UpdatedAt = at
	if err := tx.Create(&ledger).Error; err != nil {
		return err
	}
	st.balLedgers++
	return nil
}

// doOrder 写订单 + 明细 + 支付 + 退款 + 流水 + 理发记录。
func doOrder(tx *gorm.DB, rnd *rand.Rand, p *orderPlan, accounts []models.BarberAccount,
	members []models.BarberMember, stylists []models.BarberStaff, state map[uint]*acctState,
	seqByDay map[string]int64, st *seed) error {

	m := members[p.MemberIdx]
	acc := accounts[memberDefs[p.MemberIdx].AccountIdx]
	s := state[acc.ID]

	total := planTotal(p)
	paid := total

	// 支付方式：储值账户且余额够时七成走储值，其余走微信/支付宝/现金。
	method := pickPayMethod(rnd)
	useBalance := false
	if s.principal+s.gift >= paid && paid > 0 && rnd.Intn(100) < 70 {
		useBalance = true
	}

	at := p.At
	no := nextSerial(seqByDay, utils.SerialPrefixOrder, at)
	status := models.OrderStatusPaid
	if p.PartRefund > 0 {
		status = models.OrderStatusPartialRefund
	}
	staff := pickStylist(rnd, stylists)

	order := models.BarberOrder{
		OrderNo:         no,
		MemberID:        m.ID,
		AccountID:       acc.ID,
		StylistID:       staff.ID,
		OrderSource:     models.OrderSourceWalkIn,
		ReceivableCents: total,
		DiscountCents:   0,
		PaidCents:       paid,
		PointsEarned:    int(paid / 100),
		Status:          status,
		OperatorID:      1,
		PaidAt:          &at,
		RefundedCents:   p.PartRefund,
		Remark:          "seed-demo 示例订单",
	}
	if p.PartRefund > 0 {
		order.RefundReason = "客户对发型不满意，协商部分退款"
		refundAt := at.AddDate(0, 0, 2)
		order.RefundedAt = &refundAt
		order.RefundOperatorID = 1
	}
	order.CreatedAt = at
	order.UpdatedAt = at
	if err := tx.Create(&order).Error; err != nil {
		return err
	}
	st.orders++

	for _, l := range p.Lines {
		row := models.BarberOrderItem{
			OrderID:        order.ID,
			ItemID:         l.Item.ID,
			ItemName:       l.Item.Name,
			Qty:            l.Qty,
			UnitPriceCents: l.Item.PriceCents,
			SubtotalCents:  l.Item.PriceCents * int64(l.Qty),
		}
		row.CreatedAt, row.UpdatedAt = at, at
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		st.orderItems++
	}

	if useBalance {
		method = models.PayMethodPrincipal
	}

	pay := models.BarberOrderPayment{OrderID: order.ID, Method: method, AmountCents: paid}
	pay.CreatedAt, pay.UpdatedAt = at, at
	if err := tx.Create(&pay).Error; err != nil {
		return err
	}
	st.payments++

	if p.PartRefund > 0 {
		rf := models.BarberOrderRefund{
			RefundNo:     nextSerial(seqByDay, utils.SerialPrefixRefund, at.AddDate(0, 0, 2)),
			OrderID:      order.ID,
			AmountCents:  p.PartRefund,
			Reason:       "客户对发型不满意，协商部分退款",
			RefundMode:   models.RefundModeAmount,
			PointsRolled: 0,
			OperatorID:   1,
			RefundedAt:   at.AddDate(0, 0, 2),
		}
		rf.CreatedAt, rf.UpdatedAt = rf.RefundedAt, rf.RefundedAt
		if err := tx.Create(&rf).Error; err != nil {
			return err
		}
		st.refunds++
	}

	// 储值支付：先扣赠送金再扣本金（与门店默认扣减顺序一致），并写消费流水。
	if useBalance {
		giftUse := int64(0)
		if s.gift > 0 {
			giftUse = min64(s.gift, paid)
		}
		principalUse := paid - giftUse
		s.gift -= giftUse
		s.principal -= principalUse

		ledger := models.BarberBalanceLedger{
			LedgerNo:             nextSerial(seqByDay, utils.SerialPrefixLedger, at),
			AccountID:            acc.ID,
			MemberID:             m.ID,
			ChangeType:           models.BalanceChangeConsume,
			PrincipalChangeCents: -principalUse,
			GiftChangeCents:      -giftUse,
			PrincipalAfterCents:  s.principal,
			GiftAfterCents:       s.gift,
			RefType:              models.LedgerRefTypeOrder,
			RefNo:                no,
			OperatorID:           1,
			NotifiedCustomer:     true,
			NotifiedAt:           &at,
			NotifiedBy:           1,
		}
		ledger.CreatedAt, ledger.UpdatedAt = at, at
		if err := tx.Create(&ledger).Error; err != nil {
			return err
		}
		st.balLedgers++
	}

	// 积分：消费获取 + 首单奖励（规则默认 1 元 1 分、首单 50 分）。
	if order.PointsEarned > 0 {
		s.points += order.PointsEarned
		pl := models.BarberPointsLedger{
			LedgerNo:       nextSerial(seqByDay, utils.SerialPrefixPointsFlow, at),
			AccountID:      acc.ID,
			MemberID:       m.ID,
			ChangeType:     models.PointsChangeEarn,
			Amount:         order.PointsEarned,
			BalanceAfter:   s.points,
			Source:         models.PointsSourceConsume,
			RuleKey:        "consume",
			RefNo:          no,
			IdempotencyKey: "seed:consume:" + no,
			OperatorID:     1,
		}
		pl.CreatedAt, pl.UpdatedAt = at, at
		if err := tx.Create(&pl).Error; err != nil {
			return err
		}
		st.pointLedgers++
	}
	if isFirstOrder(tx, m.ID, order.ID) {
		s.points += 50
		pl := models.BarberPointsLedger{
			LedgerNo:       nextSerial(seqByDay, utils.SerialPrefixPointsFlow, at),
			AccountID:      acc.ID,
			MemberID:       m.ID,
			ChangeType:     models.PointsChangeEarn,
			Amount:         50,
			BalanceAfter:   s.points,
			Source:         models.PointsSourceFirstVisit,
			RuleKey:        "first_visit",
			RefNo:          no,
			IdempotencyKey: fmt.Sprintf("seed:first:%d", m.ID),
			OperatorID:     1,
		}
		pl.CreatedAt, pl.UpdatedAt = at, at
		if err := tx.Create(&pl).Error; err != nil {
			return err
		}
		st.pointLedgers++
	}

	// 理发记录：约六成订单留档，关联订单与发型师，便于「理发记录」页有内容。
	if rnd.Intn(100) < 60 {
		ids := make([]uint, 0, len(p.Lines))
		dur := 0
		for _, l := range p.Lines {
			ids = append(ids, l.Item.ID)
			dur += l.Item.DurationMinutes
		}
		raw, _ := json.Marshal(ids)
		tags, _ := json.Marshal([]string{"日常修剪"})
		rec := models.BarberHaircutRecord{
			MemberID:        m.ID,
			AccountID:       acc.ID,
			OrderID:         order.ID,
			ServiceDate:     at,
			StylistID:       staff.ID,
			ServiceItemIDs:  string(raw),
			StyleTags:       string(tags),
			DurationMinutes: dur,
			Satisfaction:    4 + rnd.Intn(2),
			Remark:          "seed-demo 示例理发记录",
			OperatorID:      1,
		}
		rec.CreatedAt, rec.UpdatedAt = at, at
		if err := tx.Create(&rec).Error; err != nil {
			return err
		}
		st.haircuts++
	}
	return nil
}

// backfillMembers 用订单汇总回填成员统计，保证列表与报表口径一致。
func backfillMembers(tx *gorm.DB, members []models.BarberMember) error {
	statuses := []int{models.OrderStatusPaid, models.OrderStatusPartialRefund}
	for i := range members {
		var cnt int64
		if err := tx.Model(&models.BarberOrder{}).
			Where("member_id = ? AND status IN ?", members[i].ID, statuses).
			Count(&cnt).Error; err != nil {
			return err
		}
		var spent int64
		if err := tx.Model(&models.BarberOrder{}).
			Select("COALESCE(SUM(paid_cents - refunded_cents), 0)").
			Where("member_id = ? AND status IN ?", members[i].ID, statuses).
			Scan(&spent).Error; err != nil {
			return err
		}
		// 不聚合时间列：SQLite 会把 MAX(time) 退化成字符串，驱动扫不回 *time.Time。
		var last *time.Time
		var lastOrder models.BarberOrder
		if err := tx.Where("member_id = ? AND status IN ?", members[i].ID, statuses).
			Order("paid_at desc").First(&lastOrder).Error; err == nil {
			last = lastOrder.PaidAt
		}
		updates := map[string]interface{}{
			"visit_count":       cnt,
			"total_spent_cents": spent,
			"last_visit_at":     last,
		}
		if err := tx.Model(&models.BarberMember{}).Where("id = ?", members[i].ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}

// cleanup 物理删除全部示例数据（含软删除的理发记录），返回删除量。
func cleanup(db *gorm.DB) (seed, error) {
	var st seed
	err := db.Transaction(func(tx *gorm.DB) error {
		var accounts []models.BarberAccount
		if err := tx.Where("phone LIKE ?", phonePrefix+"%").Find(&accounts).Error; err != nil {
			return err
		}
		if len(accounts) == 0 {
			// 没有账户也要清掉可能残留的项目与账号，保持可重跑。
			return cleanupOrphans(tx)
		}
		accIDs := make([]uint, 0, len(accounts))
		for _, a := range accounts {
			accIDs = append(accIDs, a.ID)
		}
		var members []models.BarberMember
		if err := tx.Where("account_id IN ?", accIDs).Find(&members).Error; err != nil {
			return err
		}
		memIDs := make([]uint, 0, len(members))
		for _, m := range members {
			memIDs = append(memIDs, m.ID)
		}

		var orders []models.BarberOrder
		if err := tx.Where("account_id IN ?", accIDs).Find(&orders).Error; err != nil {
			return err
		}
		ordIDs := make([]uint, 0, len(orders))
		for _, o := range orders {
			ordIDs = append(ordIDs, o.ID)
		}

		var records []models.BarberHaircutRecord
		if err := tx.Unscoped().Where("account_id IN ?", accIDs).Find(&records).Error; err != nil {
			return err
		}
		recIDs := make([]uint, 0, len(records))
		for _, r := range records {
			recIDs = append(recIDs, r.ID)
		}

		if len(recIDs) > 0 {
			if err := tx.Unscoped().Where("record_id IN ?", recIDs).Delete(&models.BarberHaircutPhoto{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("id IN ?", recIDs).Delete(&models.BarberHaircutRecord{}).Error; err != nil {
				return err
			}
		}
		if len(ordIDs) > 0 {
			for _, m := range []interface{}{
				&models.BarberOrderPayment{}, &models.BarberOrderRefund{}, &models.BarberOrderItem{},
			} {
				if err := tx.Where("order_id IN ?", ordIDs).Delete(m).Error; err != nil {
					return err
				}
			}
			if err := tx.Where("id IN ?", ordIDs).Delete(&models.BarberOrder{}).Error; err != nil {
				return err
			}
		}
		for _, m := range []interface{}{
			&models.BarberBalanceLedger{}, &models.BarberPointsLedger{}, &models.BarberRecharge{},
			&models.BarberConsentLog{},
		} {
			if err := tx.Where("account_id IN ?", accIDs).Delete(m).Error; err != nil {
				return err
			}
		}
		if len(memIDs) > 0 {
			if err := tx.Where("member_id IN ?", memIDs).Delete(&models.BarberMemberPreference{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", memIDs).Delete(&models.BarberMember{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("id IN ?", accIDs).Delete(&models.BarberAccount{}).Error; err != nil {
			return err
		}
		st.accounts, st.members = len(accIDs), len(memIDs)
		return cleanupOrphans(tx)
	})
	return st, err
}

// cleanupOrphans 删掉示例项目与示例发型师账号。
func cleanupOrphans(tx *gorm.DB) error {
	names := make([]string, 0, len(itemDefs))
	for _, d := range itemDefs {
		names = append(names, d.Name)
	}
	if err := tx.Where("name IN ? AND id NOT IN (?)", names,
		tx.Model(&models.BarberOrderItem{}).Select("item_id")).Delete(&models.BarberServiceItem{}).Error; err != nil {
		return err
	}

	var stylists []models.User
	if err := tx.Where("username LIKE ?", stylistPrefix+"%").Find(&stylists).Error; err != nil {
		return err
	}
	for _, u := range stylists {
		if err := tx.Exec("DELETE FROM user_roles WHERE user_id = ?", u.ID).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.User{}, u.ID).Error; err != nil {
			return err
		}
	}
	return nil
}

// report 打印本次写入量与报表看点。
func report(st *seed) {
	fmt.Println()
	fmt.Println("示例数据已生成：")
	fmt.Printf("  账户 %d 个 / 成员 %d 人 / 服务项目 %d 个 / 发型师 %d 个\n",
		st.accounts, st.members, st.items, st.stylists)
	fmt.Printf("  订单 %d 单 / 明细 %d 行 / 支付 %d 笔 / 退款 %d 笔\n",
		st.orders, st.orderItems, st.payments, st.refunds)
	fmt.Printf("  充值 %d 笔 / 余额流水 %d 条 / 积分流水 %d 条 / 理发记录 %d 条\n",
		st.recharges, st.balLedgers, st.pointLedgers, st.haircuts)
	fmt.Println()
	fmt.Println("打开「数据」分组下的报表即可查看：")
	fmt.Println("  客户报表：活跃 / 沉睡 / 流失三层都有人，首访二访与留存率有数")
	fmt.Println("  店铺报表：本月每天都有单，储值 / 微信 / 支付宝 / 现金四种支付方式都有")
	fmt.Println("  新客报表：本月新增 3 位新客（1 位已二访、1 位当天办卡），另有 4 位近 60 天新客")
	fmt.Println("  流失报表：张父、孙丽超过 3 个预测周期未到店，可看到流失金额")
	fmt.Println("  预测报表：活跃成员按 45/60/90 天周期给出下次到店预测")
	fmt.Println()
	fmt.Println("清理：make seed-demo ARGS=-reset（或 backend/scripts/seed-demo.sh -reset）")
	fmt.Println("重建：make seed-demo ARGS=-force")
}

// ---------- 小工具 ----------

func levelOf(recharged int64) int {
	switch {
	case recharged >= 300000:
		return models.MemberLevelBlack
	case recharged >= 100000:
		return models.MemberLevelGold
	case recharged >= 50000:
		return models.MemberLevelSilver
	default:
		return models.MemberLevelNormal
	}
}

func daysAgo(today time.Time, days int) time.Time {
	d := today.AddDate(0, 0, -days)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
}

func yearOf(today time.Time, mmdd string) string {
	return fmt.Sprintf("%d-%s", today.Year()-25, mmdd)
}

func jitter(rnd *rand.Rand, n int) int {
	return rnd.Intn(2*n+1) - n
}

func pick(rnd *rand.Rand, pool []models.BarberServiceItem) models.BarberServiceItem {
	return pool[rnd.Intn(len(pool))]
}

func pickPayMethod(rnd *rand.Rand) int {
	switch n := rnd.Intn(100); {
	case n < 45:
		return models.PayMethodWechat
	case n < 70:
		return models.PayMethodAlipay
	default:
		return models.PayMethodCash
	}
}

func pickStylist(rnd *rand.Rand, stylists []models.BarberStaff) models.BarberStaff {
	total := 0
	for _, s := range stylistDefs {
		total += s.Weight
	}
	n := rnd.Intn(total)
	for i, s := range stylistDefs {
		if n < s.Weight {
			return stylists[i]
		}
		n -= s.Weight
	}
	return stylists[0]
}

func nextSerial(seqByDay map[string]int64, prefix string, day time.Time) string {
	key := prefix + day.Format("20060102")
	seqByDay[key]++
	return utils.BuildSerialNo(prefix, day, seqByDay[key])
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func accountIdxOf(defs []memberDef, memberIdx int) int { return defs[memberIdx].AccountIdx }

func accountIdxIn(defs []accountDef, phone string) int {
	for i := range defs {
		if defs[i].Phone == phone {
			return i
		}
	}
	return 0
}

// isFirstOrder 判断这单是否为该成员的首个已支付订单。
func isFirstOrder(tx *gorm.DB, memberID, orderID uint) bool {
	var first models.BarberOrder
	err := tx.Where("member_id = ? AND status IN ?", memberID,
		[]int{models.OrderStatusPaid, models.OrderStatusPartialRefund}).
		Order("paid_at asc").First(&first).Error
	return err == nil && first.ID == orderID
}
