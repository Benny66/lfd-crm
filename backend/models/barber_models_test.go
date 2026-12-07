package models

import (
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupModelsTestDB 用临时 SQLite 建出全部理发店模型，供唯一索引与默认值验证。
//
// models 包不能 import database（database 已 import models，会成环），故此处自行开库。
func setupModelsTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := filepath.Join(t.TempDir(), "models_test.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(
		&BarberAccount{}, &BarberMember{}, &BarberMemberPreference{}, &BarberConsentLog{},
		&BarberServiceItem{}, &BarberStoreConfig{}, &BarberPointsRule{},
		&BarberOrder{}, &BarberOrderItem{}, &BarberOrderPayment{},
		&BarberRecharge{}, &BarberBalanceLedger{}, &BarberPointsLedger{},
		&BarberCard{}, &BarberCardUsage{},
		&BarberImportBatch{}, &BarberImportRow{}, &BarberAuditLog{},
		&BarberHaircutRecord{}, &BarberHaircutPhoto{},
	); err != nil {
		t.Fatalf("迁移临时库失败: %v", err)
	}
	return db
}

// Test_AccountPhoneUniqueIndex 手机号唯一性 MUST 由数据库唯一索引保证（spec 明确要求
// 不得仅依赖前端校验），故并发/重试写入时第二条必须失败。
func Test_AccountPhoneUniqueIndex(t *testing.T) {
	db := setupModelsTestDB(t)

	if err := db.Create(&BarberAccount{Phone: "13800000000"}).Error; err != nil {
		t.Fatalf("首条账户应创建成功: %v", err)
	}
	err := db.Create(&BarberAccount{Phone: "13800000000"}).Error
	if err == nil {
		t.Fatal("重复手机号必须被唯一索引拒绝（这是并发场景下唯一的兜底）")
	}
}

// Test_PointsLedgerIdempotencyKeyUnique 积分发放幂等键必须唯一，
// 且手工调整类（IdempotencyKey 为空）必须允许多条——依赖 default:null 落 NULL。
func Test_PointsLedgerIdempotencyKeyUnique(t *testing.T) {
	db := setupModelsTestDB(t)

	first := BarberPointsLedger{
		LedgerNo: "PLG20261207000001", AccountID: 1, ChangeType: PointsChangeEarn,
		Amount: 128, BalanceAfter: 128, Source: PointsSourceConsume,
		IdempotencyKey: "consume:ORD20261207000001:consume:5", OperatorID: 1,
	}
	if err := db.Create(&first).Error; err != nil {
		t.Fatalf("首条积分流水应创建成功: %v", err)
	}

	dup := first
	dup.LedgerNo = "PLG20261207000002"
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("相同幂等键必须被唯一索引拒绝")
	}

	// 手工调整：IdempotencyKey 留空，多条必须都能写入。
	for i := 0; i < 3; i++ {
		manual := BarberPointsLedger{
			LedgerNo: "PLG2026120700001" + string(rune('0'+i)), AccountID: 1,
			ChangeType: PointsChangeManual, Amount: 10, BalanceAfter: 10,
			Source: PointsSourceManual, OperatorID: 1,
		}
		if err := db.Create(&manual).Error; err != nil {
			t.Fatalf("手工调整流水（空幂等键）第 %d 条应可写入: %v", i+1, err)
		}
	}
}

// Test_ImportRowBatchPhoneRowUnique 导入行唯一索引为（批次号 + 手机号 + 行号）：
// 同批次同手机号的不同行必须允许（重复手机号的早期行要留痕为跳过），
// 同批次同手机号同行号必须被拒（防止同一条被写两次）；不同批次同手机号必须允许。
func Test_ImportRowBatchPhoneRowUnique(t *testing.T) {
	db := setupModelsTestDB(t)

	row := BarberImportRow{BatchID: 1, BatchNo: "IMP20261207000001", Phone: "13800000000", RowNo: 1}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("首行应创建成功: %v", err)
	}

	samePhoneOtherRow := BarberImportRow{BatchID: 1, BatchNo: "IMP20261207000001", Phone: "13800000000", RowNo: 4}
	if err := db.Create(&samePhoneOtherRow).Error; err != nil {
		t.Fatalf("同批次同手机号的不同行必须允许（重复行留痕为跳过）: %v", err)
	}

	dup := BarberImportRow{BatchID: 1, BatchNo: "IMP20261207000001", Phone: "13800000000", RowNo: 1}
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("同批次同手机号同行号必须被唯一索引拒绝")
	}

	other := BarberImportRow{BatchID: 2, BatchNo: "IMP20261207000002", Phone: "13800000000", RowNo: 1}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("不同批次同手机号必须允许（不同批次可累加期初余额）: %v", err)
	}
}

// Test_ImportBatchFileHashUnique 相同文件哈希必须被识别为重复导入。
func Test_ImportBatchFileHashUnique(t *testing.T) {
	db := setupModelsTestDB(t)

	batch := BarberImportBatch{
		BatchNo: "IMP20261207000001", FileName: "a.csv",
		FileHash: "abc123", Status: ImportStatusPreview, OperatorID: 1,
	}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatalf("首批次应创建成功: %v", err)
	}
	dup := batch
	dup.BatchNo = "IMP20261207000002"
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("相同文件哈希必须被唯一索引拒绝")
	}
}

// Test_OrderNoUnique 订单号必须全局唯一。
func Test_OrderNoUnique(t *testing.T) {
	db := setupModelsTestDB(t)

	o := BarberOrder{OrderNo: "ORD20261207000001", MemberID: 1, AccountID: 1, StylistID: 1, OperatorID: 1}
	if err := db.Create(&o).Error; err != nil {
		t.Fatalf("首单应创建成功: %v", err)
	}
	dup := o
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("重复订单号必须被唯一索引拒绝")
	}
}

// Test_AccountBalanceDefaults 余额与积分字段默认必须为 0，不得落 NULL 或随机值。
func Test_AccountBalanceDefaults(t *testing.T) {
	db := setupModelsTestDB(t)

	acc := BarberAccount{Phone: "13900000000"}
	if err := db.Create(&acc).Error; err != nil {
		t.Fatalf("创建账户失败: %v", err)
	}

	var got BarberAccount
	if err := db.First(&got, acc.ID).Error; err != nil {
		t.Fatalf("回读账户失败: %v", err)
	}
	if got.PrincipalBalanceCents != 0 || got.GiftBalanceCents != 0 ||
		got.PointsBalance != 0 || got.TotalRechargedCents != 0 {
		t.Fatalf("余额类字段必须默认 0，实际 本金=%d 赠送=%d 积分=%d 累计=%d",
			got.PrincipalBalanceCents, got.GiftBalanceCents, got.PointsBalance, got.TotalRechargedCents)
	}
	if got.IsMember {
		t.Fatal("新账户默认不应是充值会员")
	}
	if got.Level != MemberLevelNormal {
		t.Fatalf("新账户默认等级应为普通(1)，实际 %d", got.Level)
	}
	if got.Status != AccountStatusNormal {
		t.Fatalf("新账户默认状态应为正常(1)，实际 %d", got.Status)
	}
}

// Test_BarberModelsJSONTagsAreSnakeCase 全部理发店模型的 JSON tag MUST 为 snake_case
// （AGENTS.md 第 1 条跨端铁律）。用反射逐字段检查，避免新增字段漏改。
func Test_BarberModelsJSONTagsAreSnakeCase(t *testing.T) {
	snakeCase := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

	models := []interface{}{
		BarberAccount{}, BarberMember{}, BarberMemberPreference{}, BarberConsentLog{},
		BarberServiceItem{}, BarberStoreConfig{}, BarberPointsRule{},
		BarberOrder{}, BarberOrderItem{}, BarberOrderPayment{}, BarberOrderRefund{},
		BarberRecharge{}, BarberBalanceLedger{}, BarberPointsLedger{},
		BarberCard{}, BarberCardUsage{},
		BarberImportBatch{}, BarberImportRow{}, BarberAuditLog{},
	}

	for _, m := range models {
		rt := reflect.TypeOf(m)
		for i := 0; i < rt.NumField(); i++ {
			field := rt.Field(i)
			if field.Anonymous {
				continue // BaseModel 内嵌字段由基座保证
			}
			tag := field.Tag.Get("json")
			if tag == "" || tag == "-" {
				continue
			}
			// 允许 `json:"name,omitempty"` 形式，取逗号前的名字
			name := tag
			if idx := indexComma(tag); idx >= 0 {
				name = tag[:idx]
			}
			if !snakeCase.MatchString(name) {
				t.Errorf("%s.%s 的 json tag %q 不是 snake_case", rt.Name(), field.Name, tag)
			}
		}
	}
}

func indexComma(s string) int {
	for i, r := range s {
		if r == ',' {
			return i
		}
	}
	return -1
}

// Test_HaircutModels_JSONTags 理发记录与照片的 JSON 字段必须是 snake_case，
// 且回收站字段不得出现在 API 响应里（deleted_at 由 DeletedAt 专用字段承载并标记 json:"-"）。
func Test_HaircutModels_JSONTags(t *testing.T) {
	snake := regexp.MustCompile(`^[a-z0-9_]+$`)
	cases := []struct {
		typ  interface{}
		want map[string]string
	}{
		{BarberHaircutRecord{}, map[string]string{
			"MemberID": "member_id", "AccountID": "account_id", "OrderID": "order_id",
			"ServiceDate": "service_date", "StylistID": "stylist_id",
			"ServiceItemIDs": "service_item_ids", "StyleTags": "style_tags",
			"DurationMinutes": "duration_minutes", "CoverPhotoID": "cover_photo_id",
			"PhotoCount": "photo_count",
		}},
		{BarberHaircutPhoto{}, map[string]string{
			"RecordID": "record_id", "MimeType": "mime_type", "SizeBytes": "size_bytes",
			"Angle": "angle", "SortNo": "sort_no", "UploaderID": "uploader_id",
		}},
	}
	for _, c := range cases {
		rt := reflect.TypeOf(c.typ)
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if f.Anonymous {
				continue // 内嵌 BaseModel 以扁平字段输出，无需 json tag
			}
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name := tag
			for j := 0; j < len(tag); j++ {
				if tag[j] == ',' {
					name = tag[:j]
					break
				}
			}
			if name == "" {
				t.Fatalf("%s.%s 缺 json tag", rt.Name(), f.Name)
			}
			if !snake.MatchString(name) {
				t.Fatalf("%s.%s 的 json tag 必须 snake_case，实际 %q", rt.Name(), f.Name, name)
			}
			if want, ok := c.want[f.Name]; ok && want != name {
				t.Fatalf("%s.%s 的 json tag 应为 %q，实际 %q", rt.Name(), f.Name, want, name)
			}
		}
	}
}

// Test_HaircutEnums 角度/满意度/耗时/MIME 的边界值。
func Test_HaircutEnums(t *testing.T) {
	if !ValidateHaircutPhotoAngle(1) || !ValidateHaircutPhotoAngle(6) {
		t.Fatal("角度 1-6 应合法")
	}
	if ValidateHaircutPhotoAngle(0) || ValidateHaircutPhotoAngle(7) {
		t.Fatal("角度 0 与 7 应非法")
	}
	if !ValidateSatisfaction(0) || !ValidateSatisfaction(5) || ValidateSatisfaction(6) {
		t.Fatal("满意度只允许 0 或 1-5")
	}
	if !ValidateHaircutDuration(0) || !ValidateHaircutDuration(600) || ValidateHaircutDuration(601) {
		t.Fatal("耗时只允许 0 或 1-600")
	}
	if !IsAllowedHaircutPhotoMime(MimeJPEG) || IsAllowedHaircutPhotoMime("application/pdf") {
		t.Fatal("照片 MIME 白名单判断错误")
	}
}
