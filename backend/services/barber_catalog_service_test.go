package services

import (
	"base-backend/database"
	"base-backend/models"
	"testing"
)

// Test_CreateServiceItem_Validates 名称必填、单价非负。
func Test_CreateServiceItem_Validates(t *testing.T) {
	setupBarberTestDB(t)

	if _, err := CreateServiceItem(CreateServiceItemInput{Name: "  "}); err == nil {
		t.Fatal("空名称必须被拒绝")
	}
	if _, err := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: -100}); err == nil {
		t.Fatal("负单价必须被拒绝")
	}
	item, err := CreateServiceItem(CreateServiceItemInput{
		Name: "剪发", Category: "剪发", PriceCents: 12800, DurationMinutes: 30,
	})
	if err != nil {
		t.Fatalf("创建应成功: %v", err)
	}
	if item.Status != models.ServiceItemStatusOn {
		t.Fatalf("新项目应为上架状态，实际 %d", item.Status)
	}
}

// Test_ServiceItem_OffShelfHiddenFromList 下架项目不出现在开单可选列表（上架筛选）。
func Test_ServiceItem_OffShelfHiddenFromList(t *testing.T) {
	setupBarberTestDB(t)

	on, _ := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: 12800})
	off, _ := CreateServiceItem(CreateServiceItemInput{Name: "烫发", PriceCents: 39800})

	offStatus := models.ServiceItemStatusOff
	if err := UpdateServiceItem(off.ID, UpdateServiceItemInput{Status: &offStatus}); err != nil {
		t.Fatalf("下架失败: %v", err)
	}

	list, total, err := GetServiceItemList(1, 10, ServiceItemFilter{Status: models.ServiceItemStatusOn})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("上架筛选应只返回 1 条，实际 %d", total)
	}
	if list[0].ID != on.ID {
		t.Fatalf("上架列表应只含剪发，实际 %+v", list[0])
	}
}

// Test_ServiceItem_OffShelfStillReadableForHistory 下架项目仍可按 id 读取（历史订单展示依赖）。
func Test_ServiceItem_OffShelfStillReadableForHistory(t *testing.T) {
	setupBarberTestDB(t)

	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "烫发", PriceCents: 39800})
	off := models.ServiceItemStatusOff
	if err := UpdateServiceItem(item.ID, UpdateServiceItemInput{Status: &off}); err != nil {
		t.Fatalf("下架失败: %v", err)
	}

	got, err := GetServiceItem(item.ID)
	if err != nil {
		t.Fatalf("下架项目仍应可按 id 读取（历史订单依赖）: %v", err)
	}
	if got.Name != "烫发" {
		t.Fatalf("名称应保持，实际 %q", got.Name)
	}
}

// Test_DeleteServiceItem_RejectedWhenReferenced 已被订单引用的项目 MUST 拒绝删除。
func Test_DeleteServiceItem_RejectedWhenReferenced(t *testing.T) {
	setupBarberTestDB(t)

	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: 12800})
	database.DB.Create(&models.BarberOrderItem{
		OrderID: 1, ItemID: item.ID, ItemName: "剪发", Qty: 1,
		UnitPriceCents: 12800, SubtotalCents: 12800,
	})

	if err := DeleteServiceItem(item.ID); err == nil {
		t.Fatal("已被订单引用的项目必须拒绝删除")
	}

	// 未被引用的可删除
	other, _ := CreateServiceItem(CreateServiceItemInput{Name: "修面", PriceCents: 3000})
	if err := DeleteServiceItem(other.ID); err != nil {
		t.Fatalf("未被引用的项目应可删除: %v", err)
	}
}

// Test_UpdateStoreConfig_DefaultsAndValidation 门店配置默认值与取值校验。
func Test_UpdateStoreConfig_DefaultsAndValidation(t *testing.T) {
	setupBarberTestDB(t)

	config, err := GetStoreConfig()
	if err != nil {
		t.Fatalf("读取配置失败: %v", err)
	}
	if config.DeductionOrder != models.DeductionOrderGiftFirst {
		t.Fatalf("默认应先扣赠送金，实际 %d", config.DeductionOrder)
	}
	if config.MaxMembersPerAccount != 6 {
		t.Fatalf("默认成员数上限应为 6，实际 %d", config.MaxMembersPerAccount)
	}
	if config.PointsBalanceCap != 100000 {
		t.Fatalf("默认积分上限应为 100000，实际 %d", config.PointsBalanceCap)
	}

	// 成员数上限越界
	bad := 21
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{MaxMembersPerAccount: &bad}, 1); err == nil {
		t.Fatal("成员数上限 21 必须被拒绝")
	}
	zero := 0
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{MaxMembersPerAccount: &zero}, 1); err == nil {
		t.Fatal("成员数上限 0 必须被拒绝")
	}

	// 主体类型非法
	badSubject := 9
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{SubjectType: &badSubject}, 1); err == nil {
		t.Fatal("非法主体类型必须被拒绝")
	}
}

// Test_UpdateStoreConfig_LevelThresholdsMustIncrease 等级阈值必须逐级递增。
func Test_UpdateStoreConfig_LevelThresholdsMustIncrease(t *testing.T) {
	setupBarberTestDB(t)

	silver := int64(100000)
	gold := int64(50000) // 倒挂
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{
		LevelSilverCents: &silver, LevelGoldCents: &gold,
	}, 1); err == nil {
		t.Fatal("阈值倒挂必须被拒绝")
	}
}

// Test_UpdateStoreConfig_WritesAuditLog 配置变更 MUST 写审计日志（变更前后值）。
func Test_UpdateStoreConfig_WritesAuditLog(t *testing.T) {
	setupBarberTestDB(t)

	database.DB.Create(&models.User{Username: "admin", Password: "x", Status: 1})

	principalFirst := models.DeductionOrderPrincipalFirst
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{DeductionOrder: &principalFirst}, 1); err != nil {
		t.Fatalf("更新配置失败: %v", err)
	}

	var logs []models.BarberAuditLog
	if err := database.DB.Where("action = ?", models.BarberAuditActionStoreConfigEdit).
		Find(&logs).Error; err != nil {
		t.Fatalf("查询审计日志失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("配置变更 MUST 写 1 条审计日志，实际 %d", len(logs))
	}
	if logs[0].BeforeValue == "" || logs[0].AfterValue == "" {
		t.Fatal("审计日志 MUST 记录变更前后值")
	}
	if logs[0].OperatorID != 1 {
		t.Fatalf("审计日志应记录操作人，实际 %d", logs[0].OperatorID)
	}
}

// Test_UpdateStoreConfig_LowerMemberLimitKeepsExisting 上限调低不影响存量成员。
func Test_UpdateStoreConfig_LowerMemberLimitKeepsExisting(t *testing.T) {
	setupBarberTestDB(t)

	acc, _ := mustCreateAccount(t, "13800000000", "王姐")
	for _, name := range []string{"小王", "王哥", "王爸", "王妈", "王弟"} {
		if _, _, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: name, OperatorID: 1}); err != nil {
			t.Fatalf("新增成员 %s 失败: %v", name, err)
		}
	}

	// 此时已有 6 名成员，把上限调低到 4
	lower := 4
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{MaxMembersPerAccount: &lower}, 1); err != nil {
		t.Fatalf("调低上限失败: %v", err)
	}

	var count int64
	database.DB.Model(&models.BarberMember{}).Where("account_id = ?", acc.ID).Count(&count)
	if count != 6 {
		t.Fatalf("存量 6 名成员 MUST 全部保留，实际 %d", count)
	}

	// 新增按新上限拒绝
	if _, _, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "新成员", OperatorID: 1}); err == nil {
		t.Fatal("调低上限后新增成员必须被拒绝")
	}
}

// Test_UpdatePointsRule_ValidatesAndApplies 积分规则校验与生效。
func Test_UpdatePointsRule_ValidatesAndApplies(t *testing.T) {
	setupBarberTestDB(t)

	database.DB.Create(&models.BarberPointsRule{
		RuleKey: models.PointsRuleKeyFirstVisit, Name: "首次到店奖励", PointsValue: 50, Enabled: true,
	})

	rule, err := GetPointsRule(models.PointsRuleKeyFirstVisit)
	if err != nil || rule == nil {
		t.Fatalf("读取规则失败: %v", err)
	}

	negative := -50
	if err := UpdatePointsRule(rule.ID, UpdatePointsRuleInput{PointsValue: &negative}); err == nil {
		t.Fatal("负积分值必须被拒绝")
	}

	disabled := false
	if err := UpdatePointsRule(rule.ID, UpdatePointsRuleInput{Enabled: &disabled}); err != nil {
		t.Fatalf("停用规则失败: %v", err)
	}
	got, _ := GetPointsRule(models.PointsRuleKeyFirstVisit)
	if got.Enabled {
		t.Fatal("规则应已停用")
	}
}

// Test_GetPointsRule_MissingRuleReturnsNil 规则不存在返回 nil 而非报错。
func Test_GetPointsRule_MissingRuleReturnsNil(t *testing.T) {
	setupBarberTestDB(t)

	rule, err := GetPointsRule("not_exist")
	if err != nil {
		t.Fatalf("规则不存在不应报错: %v", err)
	}
	if rule != nil {
		t.Fatal("规则不存在应返回 nil")
	}
}
