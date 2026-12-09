package services

import (
	"base-backend/database"
	"base-backend/models"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupBarberTestDB 建一个含理发店全部表与基座 users 表的临时库。
//
// 与生产保持同一驱动（glebarez/sqlite），故唯一索引、NOT NULL、默认值行为与真实库一致。
func setupBarberTestDB(t *testing.T) {
	t.Helper()

	dsn := filepath.Join(t.TempDir(), "barber_test.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.BarberAccount{}, &models.BarberMember{}, &models.BarberMemberPreference{},
		&models.BarberConsentLog{}, &models.BarberServiceItem{}, &models.BarberStoreConfig{},
		&models.BarberPointsRule{}, &models.BarberOrder{}, &models.BarberOrderItem{},
		&models.BarberOrderPayment{}, &models.BarberOrderRefund{},
		&models.BarberRecharge{}, &models.BarberBalanceLedger{},
		&models.BarberPointsLedger{}, &models.BarberCard{}, &models.BarberCardUsage{},
		&models.BarberImportBatch{}, &models.BarberImportRow{}, &models.BarberAuditLog{},
		&models.BarberHaircutRecord{}, &models.BarberHaircutPhoto{},
	); err != nil {
		t.Fatalf("迁移临时库失败: %v", err)
	}

	// 默认员工（id = 1）：开单自 barber-gap-order-refund 起强制校验发型师，
	// 既有测试统一用 stylistID = 1，故此处建一个启用状态的员工兜底。
	if err := db.Create(&models.User{
		BaseModel: models.BaseModel{ID: 1},
		Username:  "stylist1",
		Password:  "x",
		RealName:  "Tony",
		Status:    1,
	}).Error; err != nil {
		t.Fatalf("建默认员工失败: %v", err)
	}
	// 门店配置单例：与 initBarberBaseData 的默认值保持一致。
	db.Create(&models.BarberStoreConfig{
		SubjectType:            models.SubjectTypeIndividual,
		DeductionOrder:         models.DeductionOrderGiftFirst,
		PointsPerYuan:          1,
		PointsRedeemRate:       100,
		PointsDeductCapPercent: 20,
		PointsBalanceCap:       100000,
		MaxMembersPerAccount:   6,
		LevelSilverCents:       50000,
		LevelGoldCents:         100000,
		LevelBlackCents:        300000,
		CardEnabled:            true,
	})

	original := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = original
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

// mustStylist 建一个指定 id 的员工（开单强制校验发型师后，测试需显式准备发型师）。
func mustStylist(t *testing.T, id uint, realName string) *models.User {
	t.Helper()
	u := &models.User{
		BaseModel: models.BaseModel{ID: id},
		Username:  "stylist_" + strconv.FormatUint(uint64(id), 10),
		Password:  "x",
		RealName:  realName,
		Status:    1,
	}
	if err := database.DB.Create(u).Error; err != nil {
		t.Fatalf("建员工 %d 失败: %v", id, err)
	}
	return u
}

// mustStylistDisabled 建一个停用员工（GORM 的 default:1 会把零值 status 落成 1，故建后显式置 0）。
func mustStylistDisabled(t *testing.T, id uint, realName string) *models.User {
	t.Helper()
	u := mustStylist(t, id, realName)
	if err := database.DB.Model(&models.User{}).Where("id = ?", id).
		Update("status", 0).Error; err != nil {
		t.Fatalf("停用员工 %d 失败: %v", id, err)
	}
	return u
}

// mustCreateAccount 建账户 + 首位成员，返回两者。
func mustCreateAccount(t *testing.T, phone, memberName string) (*models.BarberAccount, *models.BarberMember) {
	t.Helper()
	acc, mem, err := CreateAccountWithMember(CreateAccountWithMemberInput{
		Phone:      phone,
		MemberName: memberName,
		OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("创建账户 %s 失败: %v", phone, err)
	}
	return acc, mem
}

// Test_CreateAccountWithMember_WritesConsentLog 首次登记 MUST 写入基本信息收集的同意留痕。
func Test_CreateAccountWithMember_WritesConsentLog(t *testing.T) {
	setupBarberTestDB(t)

	acc, mem := mustCreateAccount(t, "13800000000", "王姐")

	if acc.Phone != "13800000000" {
		t.Fatalf("手机号应规范化存储，实际 %q", acc.Phone)
	}
	// 账户称呼默认取首位成员姓名
	if acc.Title != "王姐" {
		t.Fatalf("账户称呼应默认取首位成员姓名，实际 %q", acc.Title)
	}
	if acc.Status != models.AccountStatusNormal {
		t.Fatalf("新账户状态应为正常，实际 %d", acc.Status)
	}
	if mem.FirstVisitAt.IsZero() {
		t.Fatal("首次到店时间 MUST 写入")
	}

	var logs []models.BarberConsentLog
	if err := database.DB.Where("member_id = ? AND consent_type = ?",
		mem.ID, models.ConsentTypeInfo).Find(&logs).Error; err != nil {
		t.Fatalf("查询同意留痕失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("首次登记 MUST 写入一条 info 类同意留痕，实际 %d 条", len(logs))
	}
	if logs[0].ConfirmedBy != 1 {
		t.Fatalf("留痕应记录操作店员，实际 %d", logs[0].ConfirmedBy)
	}
}

// Test_CreateAccountWithMember_RejectsEmptyName 姓名为空 MUST 拒绝。
func Test_CreateAccountWithMember_RejectsEmptyName(t *testing.T) {
	setupBarberTestDB(t)

	if _, _, err := CreateAccountWithMember(CreateAccountWithMemberInput{
		Phone: "13800000000", MemberName: "   ", OperatorID: 1,
	}); err == nil {
		t.Fatal("空白姓名必须被拒绝")
	}
}

// Test_CreateAccountWithMember_DuplicatePhone 同一手机号第二次登记 MUST 被唯一索引拒绝，
// 且错误信息是明确的业务文案（不是 500）。
func Test_CreateAccountWithMember_DuplicatePhone(t *testing.T) {
	setupBarberTestDB(t)

	mustCreateAccount(t, "13800000000", "王姐")

	_, _, err := CreateAccountWithMember(CreateAccountWithMemberInput{
		Phone: "13800000000", MemberName: "王哥", OperatorID: 1,
	})
	if err == nil {
		t.Fatal("重复手机号必须被拒绝")
	}
	if err.Error() != "该手机号已存在账户" {
		t.Fatalf("应转为明确业务错误，实际 %q", err.Error())
	}

	var count int64
	database.DB.Model(&models.BarberAccount{}).Where("phone = ?", "13800000000").Count(&count)
	if count != 1 {
		t.Fatalf("库中必须只有一条账户，实际 %d 条", count)
	}
}

// Test_CheckPhoneByPhone 未命中与命中两种返回结构。
func Test_CheckPhoneByPhone(t *testing.T) {
	setupBarberTestDB(t)

	// 未命中
	miss, err := CheckPhoneByPhone("13900000000")
	if err != nil {
		t.Fatalf("查重失败: %v", err)
	}
	if miss.Matched {
		t.Fatal("不存在的手机号不应命中")
	}
	if len(miss.Actions) != 1 || miss.Actions[0] != "create_account" {
		t.Fatalf("未命中应给出 create_account 动作，实际 %v", miss.Actions)
	}

	// 命中
	acc, _ := mustCreateAccount(t, "13800000000", "王姐")
	if _, _, err := CreateMember(CreateMemberInput{
		AccountID: acc.ID, Name: "小王", Relation: models.MemberRelationChild, OperatorID: 1,
	}); err != nil {
		t.Fatalf("新增家庭成员失败: %v", err)
	}

	hit, err := CheckPhoneByPhone("138 0000 0000") // 带空格也应规范化后命中
	if err != nil {
		t.Fatalf("查重失败: %v", err)
	}
	if !hit.Matched {
		t.Fatal("已存在手机号应命中")
	}
	if len(hit.Members) != 2 {
		t.Fatalf("命中应返回账户下全部 2 名成员，实际 %d", len(hit.Members))
	}
	if len(hit.Actions) != 2 {
		t.Fatalf("命中应给出两个可选动作，实际 %v", hit.Actions)
	}
	// 手机号必须脱敏
	if hit.Account.PhoneMasked == "13800000000" {
		t.Fatal("查重结果中的手机号必须脱敏，不得返回明文")
	}
	if hit.Account.PhoneMasked != "138****0000" {
		t.Fatalf("脱敏格式应为 138****0000，实际 %q", hit.Account.PhoneMasked)
	}
}

// Test_CreateMember_OnlyNameRequired 仅姓名必填，其余留空可提交。
func Test_CreateMember_OnlyNameRequired(t *testing.T) {
	setupBarberTestDB(t)

	acc, _ := mustCreateAccount(t, "13800000000", "王姐")

	mem, dup, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "小王", OperatorID: 1})
	if err != nil {
		t.Fatalf("仅填姓名应可提交: %v", err)
	}
	if dup {
		t.Fatal("不同名不应触发同名提示")
	}
	if mem.Name != "小王" || mem.AccountID != acc.ID {
		t.Fatalf("成员字段不正确: %+v", mem)
	}
}

// Test_CreateMember_DuplicateNameAllowedWithWarning 同账户同名 MUST 允许但提示。
func Test_CreateMember_DuplicateNameAllowedWithWarning(t *testing.T) {
	setupBarberTestDB(t)

	acc, _ := mustCreateAccount(t, "13800000000", "王姐")

	_, dup, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "王姐", OperatorID: 1})
	if err != nil {
		t.Fatalf("同名成员 MUST 允许提交: %v", err)
	}
	if !dup {
		t.Fatal("同账户已有同名成员时 MUST 返回重复提示")
	}
}

// Test_CreateMember_RespectsMaxMembers 成员数上限校验，超限不写库。
func Test_CreateMember_RespectsMaxMembers(t *testing.T) {
	setupBarberTestDB(t)

	// 把上限调成 2
	database.DB.Model(&models.BarberStoreConfig{}).Where("1 = 1").
		Update("max_members_per_account", 2)

	acc, _ := mustCreateAccount(t, "13800000000", "王姐")
	if _, _, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "小王", OperatorID: 1}); err != nil {
		t.Fatalf("第 2 名成员应可创建: %v", err)
	}

	_, _, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "王哥", OperatorID: 1})
	if err == nil {
		t.Fatal("超出成员数上限必须被拒绝")
	}

	var count int64
	database.DB.Model(&models.BarberMember{}).Where("account_id = ?", acc.ID).Count(&count)
	if count != 2 {
		t.Fatalf("超限后库中应仍为 2 名成员，实际 %d", count)
	}
}

// Test_GetMemberList_MasksPhoneAndFilters 列表检索：姓名、手机号后四位、脱敏。
func Test_GetMemberList_MasksPhoneAndFilters(t *testing.T) {
	setupBarberTestDB(t)

	mustCreateAccount(t, "13800001234", "王姐")
	mustCreateAccount(t, "13900005678", "李哥")

	// 按姓名模糊
	list, total, err := GetMemberList(1, 10, MemberListFilter{Keyword: "王"})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Name != "王姐" {
		t.Fatalf("按姓名检索应命中 1 条王姐，实际 total=%d list=%+v", total, list)
	}

	// 按手机号后四位
	list, total, err = GetMemberList(1, 10, MemberListFilter{PhoneLastFour: "5678"})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 1 || list[0].Name != "李哥" {
		t.Fatalf("按后四位检索应命中李哥，实际 total=%d list=%+v", total, list)
	}

	// 按账户过滤：跨账户成员 MUST NOT 混进同一账户的成员列表（H5 选经办成员依赖此过滤）
	list, total, err = GetMemberList(1, 10, MemberListFilter{AccountID: 1})
	if err != nil {
		t.Fatalf("按账户过滤失败: %v", err)
	}
	if total != 1 || list[0].AccountID != 1 {
		t.Fatalf("按账户过滤应只返回账户 1 的成员，实际 total=%d list=%+v", total, list)
	}
	list, total, err = GetMemberList(1, 10, MemberListFilter{AccountID: 2})
	if err != nil {
		t.Fatalf("按账户过滤失败: %v", err)
	}
	if total != 1 || list[0].Name != "李哥" {
		t.Fatalf("按账户过滤应只返回李哥，实际 total=%d list=%+v", total, list)
	}

	// 手机号必须脱敏
	if list[0].PhoneMasked == "13900005678" {
		t.Fatal("列表中的手机号必须脱敏")
	}
	if list[0].PhoneMasked != "139****5678" {
		t.Fatalf("脱敏格式错误，实际 %q", list[0].PhoneMasked)
	}
}

// Test_SavePreference_SensitiveTabooNeedsConsent 健康类禁忌 MUST 先有敏感信息单独同意。
func Test_SavePreference_SensitiveTabooNeedsConsent(t *testing.T) {
	setupBarberTestDB(t)

	acc, mem := mustCreateAccount(t, "13800000000", "王姐")

	err := SavePreference(SavePreferenceInput{
		MemberID: mem.ID, TabooTags: []string{"头皮敏感"},
	})
	if err == nil {
		t.Fatal("未取得敏感信息同意时保存健康类禁忌必须被拒绝")
	}
	if err.Error() != "需先取得敏感信息单独同意" {
		t.Fatalf("错误信息应明确，实际 %q", err.Error())
	}

	// 偏好 MUST NOT 被写入
	var count int64
	database.DB.Model(&models.BarberMemberPreference{}).Where("member_id = ?", mem.ID).Count(&count)
	if count != 0 {
		t.Fatal("被拒绝的偏好不得写入")
	}

	// 补同意后可保存
	if err := CreateConsentLog(mem.ID, acc.ID, models.ConsentTypeSensitive, "口头确认", 1); err != nil {
		t.Fatalf("写入敏感信息同意失败: %v", err)
	}
	if err := SavePreference(SavePreferenceInput{
		MemberID: mem.ID, TabooTags: []string{"头皮敏感"},
	}); err != nil {
		t.Fatalf("已同意后应可保存: %v", err)
	}
}

// Test_SavePreference_NonSensitiveTabooAllowed 非健康类禁忌无需敏感同意。
func Test_SavePreference_NonSensitiveTabooAllowed(t *testing.T) {
	setupBarberTestDB(t)

	_, mem := mustCreateAccount(t, "13800000000", "王姐")

	if err := SavePreference(SavePreferenceInput{
		MemberID: mem.ID, TabooTags: []string{"不要剪太短", "不剪刘海"},
	}); err != nil {
		t.Fatalf("非健康类禁忌应可直接保存: %v", err)
	}
}

// Test_SavePreference_IndependentPerMember 同账户成员偏好互不影响。
func Test_SavePreference_IndependentPerMember(t *testing.T) {
	setupBarberTestDB(t)

	acc, memA := mustCreateAccount(t, "13800000000", "王姐")
	memB, _, err := CreateMember(CreateMemberInput{AccountID: acc.ID, Name: "小王", OperatorID: 1})
	if err != nil {
		t.Fatalf("新增成员失败: %v", err)
	}

	if err := SavePreference(SavePreferenceInput{
		MemberID: memA.ID, TabooTags: []string{"不要剪太短"},
	}); err != nil {
		t.Fatalf("保存甲的偏好失败: %v", err)
	}

	var prefB models.BarberMemberPreference
	err = database.DB.Where("member_id = ?", memB.ID).First(&prefB).Error
	if err == nil && prefB.TabooTags != "" {
		t.Fatalf("乙的偏好不应受甲影响，实际禁忌=%q", prefB.TabooTags)
	}
}

// Test_SavePreference_ValidatesNoteLength 偏好备注超 300 字被拒。
func Test_SavePreference_ValidatesNoteLength(t *testing.T) {
	setupBarberTestDB(t)

	_, mem := mustCreateAccount(t, "13800000000", "王姐")

	long := make([]rune, 301)
	for i := range long {
		long[i] = '字'
	}
	if err := SavePreference(SavePreferenceInput{MemberID: mem.ID, Note: string(long)}); err == nil {
		t.Fatal("301 字备注必须被拒绝")
	}
}

// Test_SavePreference_RejectsUnknownStaff 偏好发型师必须是有效员工。
func Test_SavePreference_RejectsUnknownStaff(t *testing.T) {
	setupBarberTestDB(t)

	_, mem := mustCreateAccount(t, "13800000000", "王姐")

	err := SavePreference(SavePreferenceInput{MemberID: mem.ID, PreferredStaffID: 9999})
	if err == nil {
		t.Fatal("不存在的员工 id 必须被拒绝")
	}
	if err.Error() != "偏好发型师不存在" {
		t.Fatalf("错误信息应明确，实际 %q", err.Error())
	}
}

// Test_UpdateMember_RejectsFutureBirthday 生日不得晚于今天。
func Test_UpdateMember_RejectsFutureBirthday(t *testing.T) {
	setupBarberTestDB(t)

	_, mem := mustCreateAccount(t, "13800000000", "王姐")

	future := mem.FirstVisitAt.AddDate(1, 0, 0)
	if err := UpdateMember(mem.ID, UpdateMemberInput{Birthday: &future}); err == nil {
		t.Fatal("未来生日必须被拒绝")
	}
}

// Test_GetMemberDetail_MasksPhone 详情中的手机号必须脱敏。
func Test_GetMemberDetail_MasksPhone(t *testing.T) {
	setupBarberTestDB(t)

	_, mem := mustCreateAccount(t, "13800000000", "王姐")

	detail, err := GetMemberDetail(mem.ID)
	if err != nil {
		t.Fatalf("获取详情失败: %v", err)
	}
	if detail.Account.PhoneMasked == "13800000000" {
		t.Fatal("详情中的手机号必须脱敏")
	}
}

// Test_GetAccountPhonePlain 明文手机号只能通过专用方法取，供「查看完整号码」接口使用。
func Test_GetAccountPhonePlain(t *testing.T) {
	setupBarberTestDB(t)

	acc, _ := mustCreateAccount(t, "13800000000", "王姐")

	phone, err := GetAccountPhonePlain(acc.ID)
	if err != nil {
		t.Fatalf("取明文失败: %v", err)
	}
	if phone != "13800000000" {
		t.Fatalf("专用方法应返回明文，实际 %q", phone)
	}
}

// Test_WriteBarberAuditLog 审计日志必须记录操作人、对象与原因。
func Test_WriteBarberAuditLog(t *testing.T) {
	setupBarberTestDB(t)

	// setup 已预建 id = 1 的默认员工，故此处用显式 id 建审计操作人。
	database.DB.Create(&models.User{
		BaseModel: models.BaseModel{ID: 5},
		Username:  "admin",
		Password:  "x",
		Status:    1,
	})

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionViewFullPhone,
		TargetType: models.BarberAuditTargetAccount,
		TargetID:   7,
		Reason:     "店员查看完整手机号",
		OperatorID: 5,
	})

	var logs []models.BarberAuditLog
	if err := database.DB.Find(&logs).Error; err != nil {
		t.Fatalf("查询审计日志失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("应写入 1 条审计日志，实际 %d", len(logs))
	}
	if logs[0].Action != models.BarberAuditActionViewFullPhone {
		t.Fatalf("动作标识错误: %q", logs[0].Action)
	}
	if logs[0].OperatorName != "admin" {
		t.Fatalf("应记录操作人用户名，实际 %q", logs[0].OperatorName)
	}
	if logs[0].OperatedAt.IsZero() {
		t.Fatal("操作时间 MUST 写入")
	}
}

// Test_CreateAccountWithMember_PhoneFormat 手机号格式判定的五类输入。
//
// 前三类（8 位纯数字 / 10 位纯数字 / 含字母）正是旧守卫 `len(req.Phone) == 11`
// 的绕过路径：原始串长度不为 11 时旧条件短路为 false 直接放行入库。
// 判定改为基于归一化值后这四类 MUST 全部被拒且不写库，第五类（含空格）MUST 放行。
func Test_CreateAccountWithMember_PhoneFormat(t *testing.T) {
	setupBarberTestDB(t)

	rejected := []struct {
		name  string
		phone string
	}{
		{"8位纯数字", "13800000"},
		{"10位纯数字", "1353535333"},
		{"含字母", "138abc"},
		{"11位非大陆", "12345678901"},
	}
	for _, c := range rejected {
		_, _, err := CreateAccountWithMember(CreateAccountWithMemberInput{
			Phone: c.phone, MemberName: "王姐", OperatorID: 1,
		})
		if err == nil {
			t.Fatalf("%s：手机号 %q MUST 被拒绝", c.name, c.phone)
		}
		if err.Error() != "请输入 11 位手机号" {
			t.Fatalf("%s：错误文案应为「请输入 11 位手机号」，实际 %q", c.name, err.Error())
		}

		var accountCount, memberCount int64
		if err := database.DB.Model(&models.BarberAccount{}).Count(&accountCount).Error; err != nil {
			t.Fatalf("%s：统计账户数失败: %v", c.name, err)
		}
		if err := database.DB.Model(&models.BarberMember{}).Count(&memberCount).Error; err != nil {
			t.Fatalf("%s：统计成员数失败: %v", c.name, err)
		}
		if accountCount != 0 || memberCount != 0 {
			t.Fatalf("%s：被拒绝的登记 MUST NOT 写库，实际账户 %d 条、成员 %d 条",
				c.name, accountCount, memberCount)
		}
	}

	// 第五类：原始串含空格，归一化后为合法 11 位 → MUST 放行并以归一化值落库。
	acc, mem, err := CreateAccountWithMember(CreateAccountWithMemberInput{
		Phone: "138 0000 0000", MemberName: "王姐", OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("归一化后合法（含空格）的手机号 MUST 放行: %v", err)
	}
	if acc.Phone != "13800000000" {
		t.Fatalf("账户应以归一化值落库，实际 %q", acc.Phone)
	}

	var stored models.BarberAccount
	if err := database.DB.First(&stored, acc.ID).Error; err != nil {
		t.Fatalf("回查账户失败: %v", err)
	}
	if stored.Phone != "13800000000" {
		t.Fatalf("库中手机号应为归一化后的 13800000000，实际 %q", stored.Phone)
	}
	if mem.AccountID != acc.ID {
		t.Fatalf("首位成员应挂在新建账户下，实际 account_id=%d", mem.AccountID)
	}
}

// Test_LegacyShortPhoneAccountReadable 存量非 11 位（10 位纯数字）账户不受格式强制影响。
//
// 存量号直接落库（模拟格式强制上线前的老数据），断言查档、成员详情、按后四位检索、
// 新增家庭成员、编辑成员姓名与备注五条路径全部可用，且不被清洗。
func Test_LegacyShortPhoneAccountReadable(t *testing.T) {
	setupBarberTestDB(t)

	const legacyPhone = "1380000000" // 10 位纯数字，旧守卫的典型产物

	account := models.BarberAccount{
		Phone:  legacyPhone,
		Title:  "存量客户",
		Level:  models.MemberLevelNormal,
		Status: models.AccountStatusNormal,
	}
	if err := database.DB.Create(&account).Error; err != nil {
		t.Fatalf("插入存量账户失败: %v", err)
	}
	member := models.BarberMember{
		AccountID:    account.ID,
		Name:         "老王",
		Relation:     models.MemberRelationSelf,
		FirstVisitAt: time.Now(),
		Status:       models.MemberStatusNormal,
	}
	if err := database.DB.Create(&member).Error; err != nil {
		t.Fatalf("插入存量成员失败: %v", err)
	}

	// ① 账户详情：可查，手机号仍脱敏
	brief, err := GetAccount(account.ID)
	if err != nil {
		t.Fatalf("存量账户 MUST 可查详情: %v", err)
	}
	if brief.ID != account.ID {
		t.Fatalf("详情应返回该账户，实际 id=%d", brief.ID)
	}
	if brief.PhoneMasked == legacyPhone {
		t.Fatal("详情中的手机号必须脱敏")
	}

	// ② 成员详情：可查
	detail, err := GetMemberDetail(member.ID)
	if err != nil {
		t.Fatalf("存量账户的成员 MUST 可查详情: %v", err)
	}
	if detail.Account.ID != account.ID || detail.Member.Name != "老王" {
		t.Fatalf("详情内容不正确: account=%+v member=%+v", detail.Account, detail.Member)
	}

	// ③ 列表按后四位检索：存量号仍可被检出
	list, total, err := GetMemberList(1, 10, MemberListFilter{PhoneLastFour: "0000"})
	if err != nil {
		t.Fatalf("按后四位检索存量账户失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != member.ID {
		t.Fatalf("按后四位应命中存量成员，实际 total=%d list=%+v", total, list)
	}

	// ④ 新增家庭成员：不受该手机号格式影响（POST /members 不接收手机号）
	family, _, err := CreateMember(CreateMemberInput{
		AccountID: account.ID, Name: "小王", Relation: models.MemberRelationChild, OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("存量账户 MUST 可新增家庭成员: %v", err)
	}
	if family.AccountID != account.ID {
		t.Fatalf("新成员应挂在存量账户下，实际 account_id=%d", family.AccountID)
	}

	// ⑤ 编辑成员姓名与备注：不受影响
	newName := "老王（改名）"
	newRemark := "存量客户，长期未到店"
	if err := UpdateMember(member.ID, UpdateMemberInput{Name: &newName, Remark: &newRemark}); err != nil {
		t.Fatalf("存量账户成员 MUST 可编辑姓名与备注: %v", err)
	}
	var updated models.BarberMember
	if err := database.DB.First(&updated, member.ID).Error; err != nil {
		t.Fatalf("回查成员失败: %v", err)
	}
	if updated.Name != newName || updated.Remark != newRemark {
		t.Fatalf("成员资料未更新，实际 name=%q remark=%q", updated.Name, updated.Remark)
	}

	// 存量号 MUST NOT 被清洗
	var storedAccount models.BarberAccount
	if err := database.DB.First(&storedAccount, account.ID).Error; err != nil {
		t.Fatalf("回查账户失败: %v", err)
	}
	if storedAccount.Phone != legacyPhone {
		t.Fatalf("存量手机号 MUST NOT 被清洗，实际 %q", storedAccount.Phone)
	}
}

// Test_GetMemberDetail_PreferenceTagsAreArrays 偏好标签出参必须是数组而非 JSON 字符串：
// 保存接口收数组、页面按数组渲染，出参若回传字符串会让前端 .join() 崩溃（实机走查发现）。
func Test_GetMemberDetail_PreferenceTagsAreArrays(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000077", "标签出参")

	if err := CreateConsentLog(mem.ID, acc.ID, 2, "口头告知", 1); err != nil {
		t.Fatalf("登记同意失败: %v", err)
	}
	if err := SavePreference(SavePreferenceInput{
		MemberID:      mem.ID,
		HairstyleTags: []string{"短发", "纹理烫"},
		ColorTags:     []string{"黑茶色"},
		TabooTags:     []string{"头皮敏感"},
		TimePrefs:     []string{"周末上午"},
		ServicePrefs:  []string{"安静服务"},
	}); err != nil {
		t.Fatalf("保存偏好失败: %v", err)
	}

	detail, err := GetMemberDetail(mem.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if detail.Preference == nil {
		t.Fatal("详情应含偏好")
	}
	if len(detail.Preference.TabooTags) != 1 || detail.Preference.TabooTags[0] != "头皮敏感" {
		t.Fatalf("禁忌标签应为数组且内容正确，实际 %#v", detail.Preference.TabooTags)
	}
	if len(detail.Preference.HairstyleTags) != 2 {
		t.Fatalf("发型标签应还原为 2 项数组，实际 %#v", detail.Preference.HairstyleTags)
	}
}

// TestSavePreference_FiveTagFieldsRoundTrip 五类标签（各含默认项与临时输入项）保存后，
// GetMemberDetail MUST 把五个字段都还原为字符串数组且逐一与提交值相等。
// 含健康类禁忌，先写 ConsentTypeSensitive 留痕以避免门禁干扰本用例的回读断言。
func TestSavePreference_FiveTagFieldsRoundTrip(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000088", "五字段回读")

	if err := CreateConsentLog(mem.ID, acc.ID, models.ConsentTypeSensitive, "口头告知", 1); err != nil {
		t.Fatalf("登记健康类同意失败: %v", err)
	}

	in := SavePreferenceInput{
		MemberID:      mem.ID,
		HairstyleTags: []string{"短发", "特殊卷度"},
		ColorTags:     []string{"黑色", "雾感茶棕"},
		TabooTags:     []string{"头皮敏感", "不碰头皮"},
		TimePrefs:     []string{"周末", "临时有空"},
		ServicePrefs:  []string{"安静不闲聊", "轻音乐"},
	}
	if err := SavePreference(in); err != nil {
		t.Fatalf("保存五类偏好失败: %v", err)
	}

	detail, err := GetMemberDetail(mem.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if detail.Preference == nil {
		t.Fatal("详情应含偏好")
	}

	want := map[string][]string{
		"发型": in.HairstyleTags,
		"染发": in.ColorTags,
		"禁忌": in.TabooTags,
		"时间": in.TimePrefs,
		"服务": in.ServicePrefs,
	}
	got := map[string][]string{
		"发型": detail.Preference.HairstyleTags,
		"染发": detail.Preference.ColorTags,
		"禁忌": detail.Preference.TabooTags,
		"时间": detail.Preference.TimePrefs,
		"服务": detail.Preference.ServicePrefs,
	}
	for _, field := range []string{"发型", "染发", "禁忌", "时间", "服务"} {
		w, g := want[field], got[field]
		if len(g) != len(w) {
			t.Fatalf("%s标签应还原为 %d 项数组，实际 %d 项: %#v", field, len(w), len(g), g)
		}
		for i := range w {
			if g[i] != w[i] {
				t.Fatalf("%s标签第 %d 项应为 %q，实际 %q", field, i, w[i], g[i])
			}
		}
	}
}

// Test_SavePreference_ExtendedHealthTabooNeedsConsent 扩展词表后，「孕期哺乳期」「忌含氨染膏」
// 这两项清单内健康类禁忌 MUST 走既有敏感同意门禁：无留痕被拒且偏好未写入，补留痕后可保存。
func Test_SavePreference_ExtendedHealthTabooNeedsConsent(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000099", "扩展健康禁忌")

	for _, tag := range []string{"孕期哺乳期", "忌含氨染膏"} {
		err := SavePreference(SavePreferenceInput{MemberID: mem.ID, TabooTags: []string{tag}})
		if err == nil {
			t.Fatalf("无敏感同意时保存含「%s」的禁忌必须被拒绝", tag)
		}
		if err.Error() != "需先取得敏感信息单独同意" {
			t.Fatalf("「%s」错误文案应为「需先取得敏感信息单独同意」，实际 %q", tag, err.Error())
		}

		// 被拒时偏好 MUST NOT 写入
		var count int64
		database.DB.Model(&models.BarberMemberPreference{}).Where("member_id = ?", mem.ID).Count(&count)
		if count != 0 {
			t.Fatalf("「%s」被拒后偏好不得写入，实际 %d 条", tag, count)
		}
	}

	// 补一条 consent_type = 2 留痕后，同一标签可保存。
	if err := CreateConsentLog(mem.ID, acc.ID, models.ConsentTypeSensitive, "口头告知", 1); err != nil {
		t.Fatalf("登记敏感同意失败: %v", err)
	}
	for _, tag := range []string{"孕期哺乳期", "忌含氨染膏"} {
		if err := SavePreference(SavePreferenceInput{MemberID: mem.ID, TabooTags: []string{tag}}); err != nil {
			t.Fatalf("已同意后保存含「%s」的禁忌应成功: %v", tag, err)
		}
	}
}

// Test_UpdateMember_WritesAvatar 保存资料时随表单把头像稳定 URL 写入成员。
func Test_UpdateMember_WritesAvatar(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000101", "头像写入")

	const stableURL = "/api/member_avatars/YmFyYmVyX2F2YXRhci9hLnBuZw"
	avatar := stableURL
	if err := UpdateMember(mem.ID, UpdateMemberInput{Avatar: &avatar}); err != nil {
		t.Fatalf("写入头像失败: %v", err)
	}
	var updated models.BarberMember
	if err := database.DB.First(&updated, mem.ID).Error; err != nil {
		t.Fatalf("回读成员失败: %v", err)
	}
	if updated.Avatar != stableURL {
		t.Fatalf("头像应按传入值写入，期望 %q，实际 %q", stableURL, updated.Avatar)
	}
}

// Test_UpdateMember_ClearsAvatarWithEmptyString Avatar 为 nil 表示不改，空串指针表示清空。
func Test_UpdateMember_ClearsAvatarWithEmptyString(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000102", "头像清空")

	const stableURL = "/api/member_avatars/YmFyYmVyX2F2YXRhci9hLnBuZw"
	avatar := stableURL
	if err := UpdateMember(mem.ID, UpdateMemberInput{Avatar: &avatar}); err != nil {
		t.Fatalf("预置头像失败: %v", err)
	}

	// 未传 Avatar（nil）MUST NOT 改动头像。
	newName := "改名不清头像"
	if err := UpdateMember(mem.ID, UpdateMemberInput{Name: &newName}); err != nil {
		t.Fatalf("仅改名失败: %v", err)
	}
	var updated models.BarberMember
	if err := database.DB.First(&updated, mem.ID).Error; err != nil {
		t.Fatalf("回读成员失败: %v", err)
	}
	if updated.Avatar != stableURL {
		t.Fatalf("Avatar 为 nil 时不应改动，期望 %q，实际 %q", stableURL, updated.Avatar)
	}
	if updated.Name != newName {
		t.Fatalf("未传 Avatar 时姓名仍应更新，实际 %q", updated.Name)
	}

	// 传空串指针 MUST 清空头像。
	empty := ""
	if err := UpdateMember(mem.ID, UpdateMemberInput{Avatar: &empty}); err != nil {
		t.Fatalf("清空头像失败: %v", err)
	}
	updated = models.BarberMember{}
	if err := database.DB.First(&updated, mem.ID).Error; err != nil {
		t.Fatalf("回读成员失败: %v", err)
	}
	if updated.Avatar != "" {
		t.Fatalf("空串应清空头像，实际 %q", updated.Avatar)
	}
}

// Test_GetMemberList_AccountTitle 成员列表必须返回账户称呼：有 title 用 title，
// title 为空回落该账户首位成员姓名，绝不把 account_id 甩给前端。
func Test_GetMemberList_AccountTitle(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900003001", "唐糖")
	if _, _, err := CreateMember(CreateMemberInput{
		AccountID: acc.ID, Name: "唐妈", Relation: models.MemberRelationParent, OperatorID: 1,
	}); err != nil {
		t.Fatalf("加成员失败: %v", err)
	}

	// 1) title 为空 → 回落首位成员姓名
	list, _, err := GetMemberList(1, 10, MemberListFilter{AccountID: acc.ID})
	if err != nil {
		t.Fatalf("查成员列表失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 个成员，实际 %d", len(list))
	}
	for _, m := range list {
		if m.AccountTitle != "唐糖" {
			t.Fatalf("称呼应回落首位成员「唐糖」，成员 %s 实际 %q", m.Name, m.AccountTitle)
		}
	}

	// 2) 有 title → 用 title
	database.DB.Model(&models.BarberAccount{}).Where("id = ?", acc.ID).Update("title", "唐家（新客）")
	list, _, err = GetMemberList(1, 10, MemberListFilter{AccountID: acc.ID})
	if err != nil {
		t.Fatalf("查成员列表失败: %v", err)
	}
	if list[0].AccountTitle != "唐家（新客）" {
		t.Fatalf("应返回账户 title，实际 %q", list[0].AccountTitle)
	}

	// 3) 手机号始终脱敏
	if list[0].PhoneMasked == "13900003001" {
		t.Fatalf("列表不应返回完整手机号，实际 %q", list[0].PhoneMasked)
	}
	_ = mem
}

// Test_MarkMemberFollowUp 标记已回访：写入时间戳、幂等、不新增成员。
func Test_MarkMemberFollowUp(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900005001", "回访客户")

	first, err := MarkMemberFollowUp(mem.ID)
	if err != nil {
		t.Fatalf("首次标记失败: %v", err)
	}
	if first == nil {
		t.Fatal("应返回回访时间")
	}

	var stored models.BarberMember
	database.DB.First(&stored, mem.ID)
	if stored.LastFollowUpAt == nil {
		t.Fatal("last_follow_up_at 应被写入")
	}

	// 幂等：连续调用只刷新时间戳，成员表行数不变
	second, err := MarkMemberFollowUp(mem.ID)
	if err != nil {
		t.Fatalf("再次标记失败: %v", err)
	}
	if second.Before(*first) {
		t.Fatalf("第二次时间不应早于第一次，first=%v second=%v", first, second)
	}
	if n := consumeRowCount(&models.BarberMember{}); n != 1 {
		t.Fatalf("回访 MUST NOT 新增成员，实际 %d 条", n)
	}
}

// Test_MarkMemberFollowUp_NotFound 成员不存在返回 ErrMemberNotFound。
func Test_MarkMemberFollowUp_NotFound(t *testing.T) {
	setupBarberTestDB(t)
	if _, err := MarkMemberFollowUp(9999); err != ErrMemberNotFound {
		t.Fatalf("应返回 ErrMemberNotFound，实际 %v", err)
	}
}
