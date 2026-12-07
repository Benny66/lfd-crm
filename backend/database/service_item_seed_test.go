package database

import (
	"path/filepath"
	"testing"

	"base-backend/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupSeedDB 用只含 service_items 表的临时 SQLite 替换全局 DB。
// seedDefaultServiceItems 直接操作包级 DB，故测试须替换它；与
// staff_migration_test.go 的 setupMigrationDB 同一建库范式。
func setupSeedDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "service_item_seed.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(&models.BarberServiceItem{}); err != nil {
		t.Fatalf("迁移临时库失败: %v", err)
	}
	original := DB
	DB = db
	t.Cleanup(func() {
		DB = original
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func seedItemCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&models.BarberServiceItem{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func findSeedItem(t *testing.T, db *gorm.DB, name string) models.BarberServiceItem {
	t.Helper()
	var it models.BarberServiceItem
	if err := db.Where("name = ?", name).Limit(1).Find(&it).Error; err != nil {
		t.Fatalf("查询 %s 失败: %v", name, err)
	}
	return it
}

// seedDemoGolden 是提取前 cmd/seed-demo/main.go itemDefs 的 14 项黄金值。
// seed-demo 现已从 models.DefaultServiceItems 派生，而 database 包无法 import
// 那个 main 包，因此逐项校验 DefaultServiceItems == 黄金值 即等价于
// 「两份清单逐项一致且恰好 14 项」。
var seedDemoGolden = []models.ServiceItemSeedDef{
	{"男士精剪", "剪发", 6800, 45, 1},
	{"女士剪发", "剪发", 9800, 60, 2},
	{"儿童剪发", "剪发", 4800, 30, 3},
	{"刘海修剪", "剪发", 2800, 15, 4},
	{"数码烫", "烫染", 59800, 180, 5},
	{"气垫烫", "烫染", 69800, 180, 6},
	{"全染", "烫染", 39800, 120, 7},
	{"挑染", "烫染", 49800, 150, 8},
	{"深层护理", "护理", 26800, 60, 9},
	{"头皮养护", "护理", 19800, 45, 10},
	{"蛋白矫正", "护理", 88800, 180, 11},
	{"洗吹造型", "造型", 3800, 30, 12},
	{"盘发造型", "造型", 16800, 60, 13},
	{"修眉", "造型", 2800, 15, 14},
}

// Test_SeedDefaultServiceItems_DefinitionMatchesSeedDemo 单一来源提取正确：
// DefaultServiceItems 恰好 14 项，且与 seed-demo 原清单逐项一致。
func Test_SeedDefaultServiceItems_DefinitionMatchesSeedDemo(t *testing.T) {
	if len(models.DefaultServiceItems) != 14 {
		t.Fatalf("DefaultServiceItems 项数 = %d，期望 14", len(models.DefaultServiceItems))
	}
	if len(seedDemoGolden) != 14 {
		t.Fatalf("seed-demo 黄金清单项数 = %d，期望 14", len(seedDemoGolden))
	}
	for i, want := range seedDemoGolden {
		got := models.DefaultServiceItems[i]
		if got != want {
			t.Errorf("第 %d 项不一致：DefaultServiceItems=%+v，seed-demo 原值=%+v", i+1, got, want)
		}
	}
}

// Test_SeedDefaultServiceItems_Creates14 首次初始化写入 14 项，六字段落库正确。
func Test_SeedDefaultServiceItems_Creates14(t *testing.T) {
	db := setupSeedDB(t)
	seedDefaultServiceItems()

	if n := seedItemCount(t, db); n != 14 {
		t.Fatalf("首次初始化服务项目数 = %d，期望 14", n)
	}
	for i, def := range models.DefaultServiceItems {
		got := findSeedItem(t, db, def.Name)
		if got.Category != def.Category || got.PriceCents != def.PriceCents ||
			got.DurationMinutes != def.DurationMinutes || got.Sort != def.Sort ||
			got.Status != models.ServiceItemStatusOn {
			t.Errorf("第 %d 项 %s 落库不符：%+v（期望 %s/%d分/%d分钟/上架/sort=%d）",
				i+1, def.Name, got, def.Category, def.PriceCents, def.DurationMinutes, def.Sort)
		}
	}
}

// Test_SeedDefaultServiceItems_IdempotentOnRestart 连续初始化两次行数不变。
func Test_SeedDefaultServiceItems_IdempotentOnRestart(t *testing.T) {
	db := setupSeedDB(t)
	seedDefaultServiceItems()
	seedDefaultServiceItems()

	if n := seedItemCount(t, db); n != 14 {
		t.Fatalf("重复初始化后服务项目数 = %d，期望 14（不重复写入）", n)
	}
}

// Test_SeedDefaultServiceItems_DoesNotOverwriteManagerEdits 改价并下架后再初始化，
// 店长改动的价格与状态保持不变，也不新增重复行。
func Test_SeedDefaultServiceItems_DoesNotOverwriteManagerEdits(t *testing.T) {
	db := setupSeedDB(t)
	seedDefaultServiceItems()

	const editedPrice int64 = 12345
	if err := db.Model(&models.BarberServiceItem{}).Where("name = ?", "男士精剪").
		Updates(map[string]interface{}{
			"price_cents": editedPrice,
			"status":      models.ServiceItemStatusOff,
		}).Error; err != nil {
		t.Fatal(err)
	}

	seedDefaultServiceItems()

	got := findSeedItem(t, db, "男士精剪")
	if got.PriceCents != editedPrice || got.Status != models.ServiceItemStatusOff {
		t.Errorf("店长改动被种子覆盖：price=%d status=%d，期望 %d/%d",
			got.PriceCents, got.Status, editedPrice, models.ServiceItemStatusOff)
	}
	if n := seedItemCount(t, db); n != 14 {
		t.Errorf("重复初始化后服务项目数 = %d，期望 14", n)
	}
}

// Test_SeedDefaultServiceItems_RestoresDeletedDefault 删除「修眉」后再初始化，
// 按默认原值重建：造型 / 2800 分 / 15 分钟 / 上架 / 默认 sort。
func Test_SeedDefaultServiceItems_RestoresDeletedDefault(t *testing.T) {
	db := setupSeedDB(t)
	seedDefaultServiceItems()

	if err := db.Where("name = ?", "修眉").Delete(&models.BarberServiceItem{}).Error; err != nil {
		t.Fatal(err)
	}
	if n := seedItemCount(t, db); n != 13 {
		t.Fatalf("删除后服务项目数 = %d，期望 13", n)
	}

	seedDefaultServiceItems()

	var def models.ServiceItemSeedDef
	for _, d := range models.DefaultServiceItems {
		if d.Name == "修眉" {
			def = d
			break
		}
	}
	got := findSeedItem(t, db, "修眉")
	if got.Category != def.Category || got.PriceCents != def.PriceCents ||
		got.DurationMinutes != def.DurationMinutes || got.Status != models.ServiceItemStatusOn ||
		got.Sort != def.Sort {
		t.Errorf("删除的默认项未按原值重建：%+v，期望 %s/%d分/%d分钟/上架/sort=%d",
			got, def.Category, def.PriceCents, def.DurationMinutes, def.Sort)
	}
	if n := seedItemCount(t, db); n != 14 {
		t.Errorf("重建后服务项目数 = %d，期望 14", n)
	}
}
