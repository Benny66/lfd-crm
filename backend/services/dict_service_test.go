package services

import (
	"errors"
	"path/filepath"
	"testing"

	"base-backend/config"
	"base-backend/database"
	"base-backend/models"
)

// dictSeededCodes 五类偏好标签种子清单，顺序与 database.initMemberPreferenceDictTags 一致。
var dictSeededCodes = []struct {
	code   string
	values []string
}{
	{"hairstyle_tags", []string{"短发", "长发", "中长发", "刘海", "卷发", "寸头", "锁骨发", "蓬松感"}},
	{"color_tags", []string{"黑色", "深棕", "栗色", "亚麻色", "金色", "灰色", "酒红", "挑染"}},
	{"taboo_tags", []string{"头皮敏感", "染膏过敏", "孕期哺乳期", "不做漂染", "不剪短", "忌含氨染膏", "气味敏感", "忌拉扯"}},
	{"time_prefs", []string{"工作日白天", "工作日晚间", "周末", "上午", "下午", "晚上", "需预约", "不赶时间"}},
	{"service_prefs", []string{"安静不闲聊", "喜欢聊天", "指定发型师", "拒绝推销", "慢一点", "快一点", "重造型", "只洗剪"}},
}

// setupDictTestDB 在既有临时库基建上补迁移 DictType/DictItem。
// setupBarberTestDB 的迁移列表未含字典两张表，GetDictItemsByCode 必须依赖本步骤。
func setupDictTestDB(t *testing.T) {
	t.Helper()
	setupBarberTestDB(t)
	if err := database.DB.AutoMigrate(&models.DictType{}, &models.DictItem{}); err != nil {
		t.Fatalf("补迁移字典表失败: %v", err)
	}
}

// setupSeededDictDB 走真实 database.Init()（含 initBaseData 与五类标签 seed）建库。
// 与任务 1.1 联调：不在测试里复制清单写库，验证的是 seed 本身落库的结果。
func setupSeededDictDB(t *testing.T) {
	t.Helper()
	originalDB := database.DB
	originalCfg := config.GlobalConfig

	t.Setenv("BASE_BACKEND_DB_LOG", "silent")
	config.GlobalConfig.Database.Type = "sqlite"
	config.GlobalConfig.Database.SQLite.DSN = filepath.Join(t.TempDir(), "dict_seed_test.db")
	database.Init()

	db := database.DB
	t.Cleanup(func() {
		config.GlobalConfig = originalCfg
		database.DB = originalDB
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

// mustCreateDictItem 写入一条测试字典项；status=0 时显式 Update（GORM default:1 会把零值落成 1）。
func mustCreateDictItem(t *testing.T, typeID uint, label, value string, sort, status int) *models.DictItem {
	t.Helper()
	item := &models.DictItem{
		DictTypeID: typeID,
		Label:      label,
		Value:      value,
		Sort:       sort,
		Status:     status,
	}
	if err := database.DB.Create(item).Error; err != nil {
		t.Fatalf("建字典项 %s 失败: %v", label, err)
	}
	if status == 0 {
		if err := database.DB.Model(item).Update("status", 0).Error; err != nil {
			t.Fatalf("禁用字典项 %s 失败: %v", label, err)
		}
	}
	return item
}

// TestGetDictItemsByCode 仅返回启用项并按 sort ASC, id ASC 排序；不存在的 code 返回业务错误。
func TestGetDictItemsByCode(t *testing.T) {
	setupDictTestDB(t)

	dictType := &models.DictType{Name: "测试标签", Code: "test_tags", Status: 1, Sort: 1}
	if err := database.DB.Create(dictType).Error; err != nil {
		t.Fatalf("建测试字典类型失败: %v", err)
	}

	// 乱序插入三项：sort=1 的项被禁用，期望只剩 sort=2、3 两项且按 sort 升序。
	mustCreateDictItem(t, dictType.ID, "丙", "丙", 3, 1)
	mustCreateDictItem(t, dictType.ID, "甲-禁用", "甲禁用", 1, 0)
	mustCreateDictItem(t, dictType.ID, "乙", "乙", 2, 1)

	items, err := GetDictItemsByCode("test_tags")
	if err != nil {
		t.Fatalf("按 code 查询失败: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("应仅返回 2 个启用项，实际 %d 个: %+v", len(items), items)
	}
	wantLabels := []string{"乙", "丙"}
	for i, want := range wantLabels {
		if items[i].Label != want {
			t.Fatalf("第 %d 项应为 %q（sort 升序），实际 %q", i, want, items[i].Label)
		}
	}

	// sort 相同时按 id ASC：再建一个类型，同 sort 两项按插入顺序返回。
	tieType := &models.DictType{Name: "同序测试", Code: "tie_tags", Status: 1}
	if err := database.DB.Create(tieType).Error; err != nil {
		t.Fatalf("建同序测试类型失败: %v", err)
	}
	first := mustCreateDictItem(t, tieType.ID, "先", "先", 1, 1)
	second := mustCreateDictItem(t, tieType.ID, "后", "后", 1, 1)
	tieItems, err := GetDictItemsByCode("tie_tags")
	if err != nil {
		t.Fatalf("同序查询失败: %v", err)
	}
	if len(tieItems) != 2 || tieItems[0].ID != first.ID || tieItems[1].ID != second.ID {
		t.Fatalf("同 sort MUST 按 id ASC 返回，实际 %+v", tieItems)
	}

	// 不存在的 code
	wantErr := errors.New("字典类型不存在")
	if _, err := GetDictItemsByCode("not_exist"); err == nil {
		t.Fatal("不存在的 code 必须返回错误")
	} else if err.Error() != wantErr.Error() {
		t.Fatalf("错误文案应为 %q，实际 %q", wantErr, err.Error())
	}
}

// TestGetDictItemsByCode_SeedDefaults 与任务 1.1 联调：走真实初始化后逐个 code 断言清单。
func TestGetDictItemsByCode_SeedDefaults(t *testing.T) {
	setupSeededDictDB(t)

	for _, c := range dictSeededCodes {
		t.Run(c.code, func(t *testing.T) {
			items, err := GetDictItemsByCode(c.code)
			if err != nil {
				t.Fatalf("查询 %s 失败: %v", c.code, err)
			}
			if len(items) != 8 {
				t.Fatalf("%s 应返回 8 项，实际 %d 项", c.code, len(items))
			}
			for i, want := range c.values {
				if items[i].Label != want {
					t.Fatalf("%s 第 %d 项 label 应为 %q，实际 %q", c.code, i, want, items[i].Label)
				}
				if items[i].Value != want {
					t.Fatalf("%s 第 %d 项 value 应为 %q，实际 %q", c.code, i, want, items[i].Value)
				}
				if items[i].Status != 1 {
					t.Fatalf("%s 第 %d 项应启用，实际 status=%d", c.code, i, items[i].Status)
				}
				if items[i].Sort != i+1 {
					t.Fatalf("%s 第 %d 项 sort 应为 %d，实际 %d", c.code, i, i+1, items[i].Sort)
				}
			}
		})
	}
}
