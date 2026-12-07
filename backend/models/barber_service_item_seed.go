package models

// 理发店业务模型：服务项目系统默认种子定义。

// ServiceItemSeedDef 系统默认服务项目定义。
//
// 本类型是 14 项默认项目的单一来源：系统初始化种子
// （database.seedDefaultServiceItems）与演示数据脚本（cmd/seed-demo）
// 都从这里取值，MUST NOT 再维护第二份清单。
type ServiceItemSeedDef struct {
	Name            string
	Category        string
	PriceCents      int64
	DurationMinutes int
	Sort            int
}

// DefaultServiceItems 14 项系统默认服务项目，顺序即 Sort（1..14）。
// 价格口径为「分」，与 BarberServiceItem.PriceCents 完全一致；
// 分类沿用 seed-demo 原值，可被 CategoryToInterval 命中。
var DefaultServiceItems = []ServiceItemSeedDef{
	{Name: "男士精剪", Category: "剪发", PriceCents: 6800, DurationMinutes: 45, Sort: 1},
	{Name: "女士剪发", Category: "剪发", PriceCents: 9800, DurationMinutes: 60, Sort: 2},
	{Name: "儿童剪发", Category: "剪发", PriceCents: 4800, DurationMinutes: 30, Sort: 3},
	{Name: "刘海修剪", Category: "剪发", PriceCents: 2800, DurationMinutes: 15, Sort: 4},
	{Name: "数码烫", Category: "烫染", PriceCents: 59800, DurationMinutes: 180, Sort: 5},
	{Name: "气垫烫", Category: "烫染", PriceCents: 69800, DurationMinutes: 180, Sort: 6},
	{Name: "全染", Category: "烫染", PriceCents: 39800, DurationMinutes: 120, Sort: 7},
	{Name: "挑染", Category: "烫染", PriceCents: 49800, DurationMinutes: 150, Sort: 8},
	{Name: "深层护理", Category: "护理", PriceCents: 26800, DurationMinutes: 60, Sort: 9},
	{Name: "头皮养护", Category: "护理", PriceCents: 19800, DurationMinutes: 45, Sort: 10},
	{Name: "蛋白矫正", Category: "护理", PriceCents: 88800, DurationMinutes: 180, Sort: 11},
	{Name: "洗吹造型", Category: "造型", PriceCents: 3800, DurationMinutes: 30, Sort: 12},
	{Name: "盘发造型", Category: "造型", PriceCents: 16800, DurationMinutes: 60, Sort: 13},
	{Name: "修眉", Category: "造型", PriceCents: 2800, DurationMinutes: 15, Sort: 14},
}
