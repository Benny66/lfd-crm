package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"strings"
	"testing"
)

// mustRecharge 充值并断言成功。
func mustRecharge(t *testing.T, accountID, memberID uint, principal, gift int64) *models.BarberRecharge {
	t.Helper()
	r, err := CreateRecharge(CreateRechargeInput{
		AccountID:      accountID,
		MemberID:       memberID,
		PrincipalCents: principal,
		GiftCents:      gift,
		PayMethod:      models.RechargePayMethodWechat,
		ShareNotified:  true,
		OperatorID:     1,
	})
	if err != nil {
		t.Fatalf("充值失败: %v", err)
	}
	return r
}

// Test_CreateRecharge_SplitsPrincipalAndGift 充值后余额分账、置会员、累计充值本金增加。
func Test_CreateRecharge_SplitsPrincipalAndGift(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000001", "王姐")

	mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != 50000 {
		t.Fatalf("本金余额应为 50000，实际 %d", got.PrincipalBalanceCents)
	}
	if got.GiftBalanceCents != 10000 {
		t.Fatalf("赠送金余额应为 10000，实际 %d", got.GiftBalanceCents)
	}
	if !got.IsMember {
		t.Fatal("充值后 is_member MUST 置为 true")
	}
	if got.TotalRechargedCents != 50000 {
		t.Fatalf("累计充值本金应为 50000，实际 %d", got.TotalRechargedCents)
	}
}

// Test_CreateRecharge_LedgerKeepsShareNotice 充值时勾选的共享告知 MUST 留痕到该笔余额流水。
//
// 之前流水 notified_customer 恒为 false：店员当场已告知，流水却显示「未告知」，
// 只能靠事后补登记，H5 走查暴露。
func Test_CreateRecharge_LedgerKeepsShareNotice(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000009", "王姐")

	mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	var ledger models.BarberBalanceLedger
	if err := database.DB.Where("account_id = ? AND change_type = ?", acc.ID, models.BalanceChangeRecharge).
		First(&ledger).Error; err != nil {
		t.Fatalf("应写入充值流水: %v", err)
	}
	if !ledger.NotifiedCustomer {
		t.Fatal("充值时已勾选共享告知，流水 notified_customer MUST 为 true")
	}
}

// Test_CreateRecharge_ZeroGiftAllowed 赠送金额为 0 可提交且赠送金余额不变。
func Test_CreateRecharge_ZeroGiftAllowed(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000002", "李哥")

	mustRecharge(t, acc.ID, mem.ID, 50000, 0)

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.GiftBalanceCents != 0 {
		t.Fatalf("赠送金余额 MUST NOT 变动，实际 %d", got.GiftBalanceCents)
	}
}

// Test_CreateRecharge_NegativeRejected 负金额被拒且不产生余额变动。
func Test_CreateRecharge_NegativeRejected(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000003", "张姐")

	_, err := CreateRecharge(CreateRechargeInput{
		AccountID: acc.ID, MemberID: mem.ID,
		PrincipalCents: -100, GiftCents: 0,
		PayMethod: models.RechargePayMethodCash, ShareNotified: true, OperatorID: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "充值金额必须为非负整数") {
		t.Fatalf("负金额必须被拒并给出明确信息，实际 %v", err)
	}

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != 0 || got.IsMember {
		t.Fatal("被拒充值 MUST NOT 产生任何余额变动")
	}
}

// Test_CreateRecharge_RequiresShareNotice 未勾选共享告知被拒。
func Test_CreateRecharge_RequiresShareNotice(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000004", "陈姐")

	_, err := CreateRecharge(CreateRechargeInput{
		AccountID: acc.ID, MemberID: mem.ID,
		PrincipalCents: 50000, PayMethod: models.RechargePayMethodCash,
		ShareNotified: false, OperatorID: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "必须告知客户储值与积分由账户下全部成员共享") {
		t.Fatalf("未勾选共享告知必须被拒，实际 %v", err)
	}
}

// Test_CreateRecharge_EnterpriseRequiresPurchaser 企业法人主体缺购卡人信息返回 400 且余额不变。
func Test_CreateRecharge_EnterpriseRequiresPurchaser(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000005", "赵总")

	enterprise := models.SubjectTypeEnterprise
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{SubjectType: &enterprise}, 1); err != nil {
		t.Fatalf("切换主体类型失败: %v", err)
	}

	_, err := CreateRecharge(CreateRechargeInput{
		AccountID: acc.ID, MemberID: mem.ID,
		PrincipalCents: 50000, PayMethod: models.RechargePayMethodCash,
		ShareNotified: true, OperatorID: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "企业法人主体必须登记购卡人信息") {
		t.Fatalf("企业法人缺购卡人必须被拒，实际 %v", err)
	}

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != 0 {
		t.Fatal("被拒充值 MUST NOT 产生余额变动")
	}

	// 补齐购卡人信息后可成功
	if _, err := CreateRecharge(CreateRechargeInput{
		AccountID: acc.ID, MemberID: mem.ID,
		PrincipalCents: 50000, PayMethod: models.RechargePayMethodCash,
		ShareNotified: true, OperatorID: 1,
		PurchaserName: "赵总", PurchaserIDType: "身份证", PurchaserIDNo: "440301199001011234",
		PurchaserPhone: "13800000005",
	}); err != nil {
		t.Fatalf("补齐购卡人后应可充值: %v", err)
	}
}

// Test_CreateRecharge_WritesLedger 充值写入余额流水（含变动后快照与关联单号）。
func Test_CreateRecharge_WritesLedger(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000006", "周姐")

	r := mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	var ledgers []models.BarberBalanceLedger
	database.DB.Where("account_id = ?", acc.ID).Find(&ledgers)
	if len(ledgers) != 1 {
		t.Fatalf("应写入 1 条余额流水，实际 %d", len(ledgers))
	}
	l := ledgers[0]
	if l.ChangeType != models.BalanceChangeRecharge {
		t.Fatalf("变动类型应为充值，实际 %d", l.ChangeType)
	}
	if l.PrincipalChangeCents != 50000 || l.GiftChangeCents != 10000 {
		t.Fatalf("流水变动金额不符: %d / %d", l.PrincipalChangeCents, l.GiftChangeCents)
	}
	if l.PrincipalAfterCents != 50000 || l.GiftAfterCents != 10000 {
		t.Fatalf("流水余额快照不符: %d / %d", l.PrincipalAfterCents, l.GiftAfterCents)
	}
	if l.RefNo != r.RechargeNo {
		t.Fatalf("关联单号应为充值单号 %s，实际 %s", r.RechargeNo, l.RefNo)
	}
}

// Test_BalanceEqualsLedgerSum 余额恒等于流水合计。
func Test_BalanceEqualsLedgerSum(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000007", "吴姐")

	mustRecharge(t, acc.ID, mem.ID, 50000, 10000)
	if _, err := AdjustBalance(AdjustBalanceInput{
		AccountID: acc.ID, PrincipalChangeCents: -15000, Reason: "储值消费模拟", OperatorID: 1,
	}); err != nil {
		t.Fatalf("调整失败: %v", err)
	}

	var principalSum, giftSum int64
	database.DB.Model(&models.BarberBalanceLedger{}).
		Where("account_id = ?", acc.ID).
		Select("COALESCE(SUM(principal_change_cents),0)").
		Scan(&principalSum)
	database.DB.Model(&models.BarberBalanceLedger{}).
		Where("account_id = ?", acc.ID).
		Select("COALESCE(SUM(gift_change_cents),0)").
		Scan(&giftSum)

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != principalSum {
		t.Fatalf("本金余额 %d MUST 等于流水合计 %d", got.PrincipalBalanceCents, principalSum)
	}
	if got.GiftBalanceCents != giftSum {
		t.Fatalf("赠送金余额 %d MUST 等于流水合计 %d", got.GiftBalanceCents, giftSum)
	}
	if got.PrincipalBalanceCents != 35000 {
		t.Fatalf("50000 − 15000 应为 35000，实际 %d", got.PrincipalBalanceCents)
	}
}

// Test_MemberLevel_UpgradeOnlyByRecharge 等级按累计充值本金升级，且不因消费降级。
func Test_MemberLevel_UpgradeOnlyByRecharge(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000008", "郑姐")

	// 默认阈值：银卡 50000 / 金卡 100000 / 黑卡 300000
	mustRecharge(t, acc.ID, mem.ID, 80000, 0)
	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.Level != models.MemberLevelSilver {
		t.Fatalf("累计 80000 应为银卡，实际 %d", got.Level)
	}

	mustRecharge(t, acc.ID, mem.ID, 40000, 0) // 累计 120000
	database.DB.First(&got, acc.ID)
	if got.Level != models.MemberLevelGold {
		t.Fatalf("累计 120000 应为金卡，实际 %d", got.Level)
	}

	// 消费至本金余额为 0，等级不变
	if _, err := AdjustBalance(AdjustBalanceInput{
		AccountID: acc.ID, PrincipalChangeCents: -120000, Reason: "消费至零", OperatorID: 1,
	}); err != nil {
		t.Fatalf("调整失败: %v", err)
	}
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != 0 {
		t.Fatalf("本金余额应为 0，实际 %d", got.PrincipalBalanceCents)
	}
	if got.Level != models.MemberLevelGold {
		t.Fatalf("等级 MUST 不因消费降级，实际 %d", got.Level)
	}
}

// Test_AdjustBalance_RequiresReason 手工调整未填原因被拒。
func Test_AdjustBalance_RequiresReason(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13800000009", "孙姐")

	_, err := AdjustBalance(AdjustBalanceInput{
		AccountID: acc.ID, PrincipalChangeCents: 1000, Reason: "   ", OperatorID: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "手工调整必须填写原因") {
		t.Fatalf("未填原因必须被拒，实际 %v", err)
	}
}

// Test_AdjustBalance_RejectsNegativeResult 调整后余额为负被拒且余额不变。
func Test_AdjustBalance_RejectsNegativeResult(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000010", "钱姐")
	mustRecharge(t, acc.ID, mem.ID, 1000, 0)

	_, err := AdjustBalance(AdjustBalanceInput{
		AccountID: acc.ID, PrincipalChangeCents: -2000, Reason: "测试", OperatorID: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "调整后余额不能为负") {
		t.Fatalf("调整后为负必须被拒，实际 %v", err)
	}

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PrincipalBalanceCents != 1000 {
		t.Fatal("被拒调整 MUST NOT 改变余额")
	}
}

// Test_AdjustBalance_WritesLedgerAndAudit 手工调整写流水与审计日志。
func Test_AdjustBalance_WritesLedgerAndAudit(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000011", "冯姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)
	database.DB.Create(&models.User{Username: "admin", Password: "x", Status: 1})

	if _, err := AdjustBalance(AdjustBalanceInput{
		AccountID: acc.ID, PrincipalChangeCents: -1000, Reason: "纸质账核对差异", OperatorID: 1,
	}); err != nil {
		t.Fatalf("调整失败: %v", err)
	}

	var ledgerCount int64
	database.DB.Model(&models.BarberBalanceLedger{}).
		Where("account_id = ? AND change_type = ?", acc.ID, models.BalanceChangeManual).
		Count(&ledgerCount)
	if ledgerCount != 1 {
		t.Fatalf("应写入 1 条手工调整流水，实际 %d", ledgerCount)
	}

	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionBalanceAdjust).Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("应写入 1 条审计日志，实际 %d", len(audits))
	}
	if audits[0].Reason != "纸质账核对差异" {
		t.Fatalf("审计原因不符: %q", audits[0].Reason)
	}
	if audits[0].BeforeValue == "" || audits[0].AfterValue == "" {
		t.Fatal("审计 MUST 记录调整前后值")
	}

	// 手工调整 MUST NOT 改动累计充值本金
	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.TotalRechargedCents != 50000 {
		t.Fatalf("累计充值本金 MUST NOT 被手工调整改动，实际 %d", got.TotalRechargedCents)
	}
}

// Test_MarkLedgerNotified_DoesNotChangeBalance 登记告知后余额不变且记录登记人与时间。
//
// 充值流水在充值时已随「共享告知」勾选留痕为已告知，所以补登记场景改用
// 手工调整流水（默认未告知）来验证。
func Test_MarkLedgerNotified_DoesNotChangeBalance(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000012", "褚姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	adjusted, err := AdjustBalance(AdjustBalanceInput{
		AccountID:            acc.ID,
		PrincipalChangeCents: 1000,
		Reason:               "走查补登记用",
		OperatorID:           1,
	})
	if err != nil {
		t.Fatalf("手工调整失败: %v", err)
	}

	var ledger models.BarberBalanceLedger
	if err := database.DB.First(&ledger, adjusted.ID).Error; err != nil {
		t.Fatalf("读取流水失败: %v", err)
	}
	if ledger.NotifiedCustomer {
		t.Fatal("手工调整流水初始应未登记告知")
	}

	if err := MarkLedgerNotified(ledger.ID, 7); err != nil {
		t.Fatalf("登记告知失败: %v", err)
	}

	var got models.BarberBalanceLedger
	database.DB.First(&got, ledger.ID)
	if !got.NotifiedCustomer || got.NotifiedBy != 7 || got.NotifiedAt == nil {
		t.Fatalf("告知登记不完整: %+v", got)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 51000 || account.GiftBalanceCents != 10000 {
		t.Fatal("登记告知 MUST NOT 改变任何余额")
	}

	// 幂等：重复登记不重复写审计
	if err := MarkLedgerNotified(ledger.ID, 7); err != nil {
		t.Fatalf("重复登记应幂等成功: %v", err)
	}
	var auditCount int64
	database.DB.Model(&models.BarberAuditLog{}).
		Where("action = ?", models.BarberAuditActionNotifyCustomer).Count(&auditCount)
	if auditCount != 1 {
		t.Fatalf("重复登记不应重复写审计，实际 %d 条", auditCount)
	}
}

// Test_CreateCard_RecordsTimesAndLedger 购买次卡记录次数、写流水且不计入储值余额。
func Test_CreateCard_RecordsTimesAndLedger(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000013", "卫姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)
	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: 12800})

	card, err := CreateCard(CreateCardInput{
		AccountID: acc.ID, MemberID: mem.ID, ItemID: item.ID,
		TotalTimes: 10, PriceCents: 30000, OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("购买次卡失败: %v", err)
	}
	if card.RemainingTimes != 10 || card.TotalTimes != 10 {
		t.Fatalf("次卡次数不符: %d/%d", card.RemainingTimes, card.TotalTimes)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 50000 || account.GiftBalanceCents != 0 {
		t.Fatal("次卡购买 MUST NOT 计入储值余额")
	}

	var ledger models.BarberBalanceLedger
	if err := database.DB.Where("account_id = ? AND change_type = ?",
		acc.ID, models.BalanceChangeCardPurchase).First(&ledger).Error; err != nil {
		t.Fatalf("次卡购买 MUST 写一条余额流水: %v", err)
	}
	if ledger.PrincipalChangeCents != 0 || ledger.GiftChangeCents != 0 {
		t.Fatal("次卡购买流水的余额变动 MUST 为 0")
	}
}

// Test_CreateCard_InvalidInput 总次数为 0 或售价为负被拒。
func Test_CreateCard_InvalidInput(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13800000014", "蒋姐")
	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: 12800})

	_, err := CreateCard(CreateCardInput{AccountID: acc.ID, ItemID: item.ID, TotalTimes: 0, PriceCents: 30000, OperatorID: 1})
	if err == nil || !strings.Contains(err.Error(), "次卡总次数须为正整数且售价不能为负") {
		t.Fatalf("总次数 0 必须被拒，实际 %v", err)
	}
	_, err = CreateCard(CreateCardInput{AccountID: acc.ID, ItemID: item.ID, TotalTimes: 10, PriceCents: -1, OperatorID: 1})
	if err == nil || !strings.Contains(err.Error(), "次卡总次数须为正整数且售价不能为负") {
		t.Fatalf("负售价必须被拒，实际 %v", err)
	}
}

// Test_CreateCard_RejectsOffShelfItem 次卡只能绑定上架中的项目。
func Test_CreateCard_RejectsOffShelfItem(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13800000015", "沈姐")
	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "烫发", PriceCents: 39800})
	off := models.ServiceItemStatusOff
	if err := UpdateServiceItem(item.ID, UpdateServiceItemInput{Status: &off}); err != nil {
		t.Fatalf("下架失败: %v", err)
	}

	_, err := CreateCard(CreateCardInput{AccountID: acc.ID, ItemID: item.ID, TotalTimes: 5, PriceCents: 10000, OperatorID: 1})
	if err == nil || !strings.Contains(err.Error(), "次卡只能绑定上架中的服务项目") {
		t.Fatalf("绑定下架项目必须被拒，实际 %v", err)
	}
}

// Test_GetCardList_ByAccount 次卡列表只含该账户的次卡。
func Test_GetCardList_ByAccount(t *testing.T) {
	setupBarberTestDB(t)
	accA, _ := mustCreateAccount(t, "13800000016", "韩姐")
	accB, _ := mustCreateAccount(t, "13800000017", "杨姐")
	item, _ := CreateServiceItem(CreateServiceItemInput{Name: "剪发", PriceCents: 12800})

	if _, err := CreateCard(CreateCardInput{AccountID: accA.ID, ItemID: item.ID, TotalTimes: 10, PriceCents: 30000, OperatorID: 1}); err != nil {
		t.Fatalf("A 购卡失败: %v", err)
	}
	if _, err := CreateCard(CreateCardInput{AccountID: accB.ID, ItemID: item.ID, TotalTimes: 5, PriceCents: 15000, OperatorID: 1}); err != nil {
		t.Fatalf("B 购卡失败: %v", err)
	}

	all := &models.DataScope{All: true}
	list, total, err := GetCardList(1, 10, CardListFilter{AccountID: accA.ID}, all)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("应只返回 A 的 1 张次卡，实际 %d", total)
	}
	if list[0].ItemName != "剪发" || list[0].RemainingTimes != 10 {
		t.Fatalf("次卡字段不符: %+v", list[0])
	}
}

// Test_ListScope_NilIsEmptySet 漏传 scope 时列表必须为空集（fail-closed），不得静默全量。
func Test_ListScope_NilIsEmptySet(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000018", "朱姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)

	_, total, err := GetRechargeList(1, 10, RechargeListFilter{}, nil)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 0 {
		t.Fatalf("scope 为 nil 时 MUST 返回空集（fail-closed），实际 %d 条", total)
	}

	// self 档只看到本人经手的记录
	_, selfTotal, err := GetRechargeList(1, 10, RechargeListFilter{}, &models.DataScope{SelfID: 1})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if selfTotal != 1 {
		t.Fatalf("self 档应看到本人经手的 1 条，实际 %d", selfTotal)
	}
	_, otherTotal, err := GetRechargeList(1, 10, RechargeListFilter{}, &models.DataScope{SelfID: 999})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if otherTotal != 0 {
		t.Fatalf("self 档不应看到他人记录，实际 %d", otherTotal)
	}
}

// Test_VerifyOperatorPassword 二次验证校验登录密码。
func Test_VerifyOperatorPassword(t *testing.T) {
	setupBarberTestDB(t)

	hashed, err := utils.HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	// setup 已预建 id = 1 的默认员工，故此处用显式 id 建店主账号。
	database.DB.Create(&models.User{
		BaseModel: models.BaseModel{ID: 5},
		Username:  "owner",
		Password:  hashed,
		Status:    1,
	})

	if !VerifyOperatorPassword(5, "correct-horse") {
		t.Fatal("正确密码应通过二次验证")
	}
	if VerifyOperatorPassword(5, "wrong") {
		t.Fatal("错误密码 MUST NOT 通过")
	}
	if VerifyOperatorPassword(5, "") {
		t.Fatal("空密码 MUST NOT 通过")
	}
	if VerifyOperatorPassword(999, "correct-horse") {
		t.Fatal("不存在的用户 MUST NOT 通过")
	}
}

// Test_ExportAccountBalance_WritesAudit 导出返回 CSV 并写审计日志。
func Test_ExportAccountBalance_WritesAudit(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13800000019", "秦姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 10000)
	database.DB.Create(&models.User{Username: "owner", Password: "x", Status: 1})

	content, filename, err := ExportAccountBalance(acc.ID, 1)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if len(content) == 0 {
		t.Fatal("导出内容不能为空")
	}
	if !strings.HasSuffix(filename, ".csv") {
		t.Fatalf("文件名应以 .csv 结尾，实际 %q", filename)
	}
	if strings.Contains(string(content), "13800000019") {
		t.Fatal("导出内容 MUST NOT 包含明文手机号")
	}

	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionExport).Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("导出 MUST 写 1 条审计日志，实际 %d", len(audits))
	}
	if audits[0].TargetID != acc.ID {
		t.Fatalf("审计应记录导出账户，实际 %d", audits[0].TargetID)
	}
}

// ==================== 充值退款（barber-gap-order-refund 第 5 组） ====================

// Test_RefundRecharge_PrincipalOnly 充值退款只减本金、赠送金不动。
func Test_RefundRecharge_PrincipalOnly(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900004001", "退款客户")
	r := mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	got, err := RefundRecharge(r.ID, 20000, "客户要求退还部分本金", 1)
	if err != nil {
		t.Fatalf("充值退款失败: %v", err)
	}
	if got.RefundedCents != 20000 || got.RefundReason != "客户要求退还部分本金" || got.RefundedAt == nil {
		t.Fatalf("充值记录退款字段未更新：%+v", got)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 30000 || account.GiftBalanceCents != 10000 {
		t.Fatalf("应只减本金 20000，实际 本金 %d / 赠送 %d",
			account.PrincipalBalanceCents, account.GiftBalanceCents)
	}

	var ledger models.BarberBalanceLedger
	if err := database.DB.Where("ref_no = ? AND change_type = ?", r.RechargeNo, models.BalanceChangeRefund).
		First(&ledger).Error; err != nil {
		t.Fatalf("应写一条退款余额流水: %v", err)
	}
	if ledger.PrincipalChangeCents != -20000 || ledger.GiftChangeCents != 0 {
		t.Fatalf("流水应为 本金 -20000 / 赠送 0，实际 %d / %d",
			ledger.PrincipalChangeCents, ledger.GiftChangeCents)
	}

	var logs []models.BarberAuditLog
	database.DB.Where("action = ? AND target_type = ?", models.BarberAuditActionRefund, models.BarberAuditTargetRecharge).
		Find(&logs)
	if len(logs) != 1 || logs[0].TargetNo != r.RechargeNo {
		t.Fatalf("应写 1 条充值退款审计日志，实际 %+v", logs)
	}
}

// Test_RefundRecharge_RejectsInvalid 金额非法、重复退款、余额不足、原因缺失均被拒且零副作用。
func Test_RefundRecharge_RejectsInvalid(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900004002", "校验客户")
	r := mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	var before models.BarberAccount
	database.DB.First(&before, acc.ID)

	// 金额 > 本金 / <= 0
	for _, amount := range []int64{0, -100, 50001} {
		if _, err := RefundRecharge(r.ID, amount, "金额非法", 1); err == nil ||
			!strings.Contains(err.Error(), "退款金额必须大于 0 且不超过充值本金") {
			t.Fatalf("金额 %d 必须被拒，实际 %v", amount, err)
		}
	}
	// 原因缺失
	if _, err := RefundRecharge(r.ID, 1000, "  ", 1); err == nil ||
		!strings.Contains(err.Error(), "退款必须填写原因") {
		t.Fatalf("空原因必须被拒，实际 %v", err)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if after.PrincipalBalanceCents != before.PrincipalBalanceCents ||
		after.GiftBalanceCents != before.GiftBalanceCents {
		t.Fatalf("被拒的退款 MUST NOT 产生余额变动")
	}

	// 正常退一次后，不可重复退款
	if _, err := RefundRecharge(r.ID, 10000, "第一次", 1); err != nil {
		t.Fatalf("首次退款失败: %v", err)
	}
	if _, err := RefundRecharge(r.ID, 1000, "第二次", 1); err == nil ||
		!strings.Contains(err.Error(), "不可重复退款") {
		t.Fatalf("重复退款必须被拒，实际 %v", err)
	}
}

// Test_RefundRecharge_MemberStatusAndLevel 退空后会员状态更新，等级不下调。
func Test_RefundRecharge_MemberStatusAndLevel(t *testing.T) {
	setupBarberTestDB(t)
	// 门店配置默认：银卡 50000 / 金卡 100000
	acc, mem := mustCreateAccount(t, "13900004003", "等级客户")
	r := mustRecharge(t, acc.ID, mem.ID, 100000, 0)

	var before models.BarberAccount
	database.DB.First(&before, acc.ID)
	if before.Level != models.MemberLevelGold {
		t.Fatalf("充值 100000 应达金卡，实际等级 %d", before.Level)
	}

	if _, err := RefundRecharge(r.ID, 100000, "全额退本金", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if after.PrincipalBalanceCents != 0 || after.GiftBalanceCents != 0 {
		t.Fatalf("余额应退空，实际 %d / %d", after.PrincipalBalanceCents, after.GiftBalanceCents)
	}
	if after.IsMember {
		t.Fatal("余额退空且无有效次卡时 MUST NOT 仍是会员")
	}
	if after.Level != before.Level {
		t.Fatalf("等级 MUST NOT 因退款下调，实际 %d → %d", before.Level, after.Level)
	}
	if after.TotalRechargedCents != before.TotalRechargedCents {
		t.Fatalf("累计充值本金 MUST NOT 因退款回退，实际 %d → %d",
			before.TotalRechargedCents, after.TotalRechargedCents)
	}
}

// Test_RefundRecharge_GiftKeepsMembership 赠送金仍在时保持会员。
func Test_RefundRecharge_GiftKeepsMembership(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900004004", "赠送金客户")
	r := mustRecharge(t, acc.ID, mem.ID, 50000, 10000)

	if _, err := RefundRecharge(r.ID, 50000, "全额退本金", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if !after.IsMember {
		t.Fatal("赠送金余额仍大于 0 时 MUST 保持会员")
	}
}

// Test_RefundRecharge_InsufficientPrincipal 账户本金余额不足时拒绝退款。
func Test_RefundRecharge_InsufficientPrincipal(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900004005", "余额不足客户")
	r := mustRecharge(t, acc.ID, mem.ID, 50000, 10000)
	item := mustItem(t, "剪发", 40000)

	// 把本金消费掉大部分（先扣赠送金 10000，再扣本金 30000）
	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 40000}},
	); err != nil {
		t.Fatalf("消费失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 20000 {
		t.Fatalf("消费后本金应为 20000，实际 %d", account.PrincipalBalanceCents)
	}

	if _, err := RefundRecharge(r.ID, 30000, "退太多", 1); err == nil ||
		!strings.Contains(err.Error(), "本金余额不足") {
		t.Fatalf("本金余额不足必须被拒，实际 %v", err)
	}
}
