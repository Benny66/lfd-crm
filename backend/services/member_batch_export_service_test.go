package services

import (
	"base-backend/database"
	"base-backend/models"
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// createMemberForExportTest 造「账户 + 成员」并返回两者 id。
func createMemberForExportTest(
	t *testing.T,
	phone, title, name string,
	relation, channel int,
	birthday *time.Time,
	remark string,
) (uint, uint) {
	t.Helper()

	account := models.BarberAccount{
		Phone:  phone,
		Title:  title,
		Level:  models.MemberLevelNormal,
		Status: models.AccountStatusNormal,
	}
	if err := database.DB.Create(&account).Error; err != nil {
		t.Fatalf("造账户失败: %v", err)
	}
	member := models.BarberMember{
		AccountID:     account.ID,
		Name:          name,
		Relation:      relation,
		SourceChannel: channel,
		Birthday:      birthday,
		FirstVisitAt:  time.Now(),
		Status:        models.MemberStatusNormal,
		Remark:        remark,
	}
	if err := database.DB.Create(&member).Error; err != nil {
		t.Fatalf("造成员失败: %v", err)
	}
	return account.ID, member.ID
}

// readExportRows 解析导出的 xlsx，返回逐行内容与文件名。
func readExportRows(t *testing.T, content []byte, filename string) ([][]string, string) {
	t.Helper()

	if len(content) == 0 {
		t.Fatal("导出内容 MUST 非空")
	}
	if !strings.HasPrefix(string(content[:2]), "PK") {
		t.Fatal("导出 MUST 为 xlsx（zip）文件流")
	}
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("导出内容无法被 excelize 解析: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		t.Fatal("导出 MUST 含工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		t.Fatalf("读取导出行失败: %v", err)
	}
	return rows, filename
}

// Test_MemberBatchExport_HeadersMatchTemplate
// 场景「导出成功且表头与模板一致」：首行 7 个表头文案与顺序与导入模板逐字相同。
func Test_MemberBatchExport_HeadersMatchTemplate(t *testing.T) {
	setupBarberTestDB(t)
	createMemberForExportTest(t, "13800000000", "王家", "王大", models.MemberRelationSelf,
		models.MemberSourceWalkIn, nil, "备注一")

	content, filename, err := ExportMembers(MemberListFilter{})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if !strings.HasSuffix(filename, ".xlsx") {
		t.Fatalf("导出文件名 MUST 为 .xlsx，实际 %q", filename)
	}
	// 文件名必须含日期（YYYYMMDD）。
	if !strings.Contains(filename, time.Now().Format("20060102")) {
		t.Fatalf("导出文件名 MUST 含日期，实际 %q", filename)
	}

	rows, _ := readExportRows(t, content, filename)
	if len(rows) != 2 {
		t.Fatalf("1 个成员导出应有表头 + 1 数据行，实际 %d 行", len(rows))
	}

	// 与导入模板的首行逐字比对（同一份列定义的两端产物）。
	templateRows, _ := readMemberTemplateRows(t)
	exportHeader := rows[0]
	templateHeader := templateRows[0]
	if len(exportHeader) != 7 || len(templateHeader) != 7 {
		t.Fatalf("导出与模板表头 MUST 各为 7 列，实际 %d / %d", len(exportHeader), len(templateHeader))
	}
	for i := range templateHeader {
		if exportHeader[i] != templateHeader[i] {
			t.Fatalf("第 %d 列表头不一致：导出 %q，模板 %q", i+1, exportHeader[i], templateHeader[i])
		}
	}

	// 导出列 MUST NOT 含资产与隐私字段。
	joined := strings.Join(exportHeader, ",")
	for _, forbidden := range []string{"余额", "积分", "微信", "头像", "状态", "等级"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("导出表头 MUST NOT 含 %q，实际 %q", forbidden, joined)
		}
	}
}

// Test_MemberBatchExport_MasksPhone 场景「手机号一律脱敏」。
func Test_MemberBatchExport_MasksPhone(t *testing.T) {
	setupBarberTestDB(t)
	createMemberForExportTest(t, "13800000000", "王家", "王大", models.MemberRelationSelf,
		models.MemberSourceWalkIn, nil, "")
	createMemberForExportTest(t, "1234567", "短号", "李二", models.MemberRelationSelf,
		models.MemberSourceWalkIn, nil, "")

	content, _, err := ExportMembers(MemberListFilter{})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("导出内容无法解析: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetList()[0])
	if err != nil {
		t.Fatalf("读取导出行失败: %v", err)
	}

	phoneCol := -1
	for i, h := range rows[0] {
		if h == "账户手机号" {
			phoneCol = i
		}
	}
	if phoneCol < 0 {
		t.Fatal("导出表头 MUST 含「账户手机号」列")
	}

	phones := make([]string, 0, len(rows)-1)
	for _, rec := range rows[1:] {
		if phoneCol < len(rec) {
			phones = append(phones, rec[phoneCol])
		}
	}
	if len(phones) != 2 {
		t.Fatalf("应有 2 行手机号，实际 %d：%v", len(phones), phones)
	}
	got := make(map[string]bool, 2)
	for _, p := range phones {
		got[p] = true
	}
	if !got["138****0000"] {
		t.Fatalf("11 位号码 MUST 脱敏为 138****0000，实际 %v", phones)
	}
	if !got["123*4567"] {
		t.Fatalf("7 位短号 MUST 脱敏为 123*4567，实际 %v", phones)
	}

	// 全文 MUST NOT 出现完整号码原文。
	allText := ""
	for _, rec := range rows {
		allText += strings.Join(rec, ",") + "\n"
	}
	for _, raw := range []string{"13800000000", "1234567"} {
		if strings.Contains(allText, raw) {
			t.Fatalf("导出内容 MUST NOT 含完整号 %q", raw)
		}
	}
}

// Test_MemberBatchExport_FollowsFilter 场景「导出跟随当前筛选条件」。
func Test_MemberBatchExport_FollowsFilter(t *testing.T) {
	setupBarberTestDB(t)
	createMemberForExportTest(t, "13800000011", "甲家", "甲", models.MemberRelationSpouse,
		models.MemberSourceMeituan, nil, "")
	createMemberForExportTest(t, "13800000012", "乙家", "乙", models.MemberRelationSpouse,
		models.MemberSourceWalkIn, nil, "")
	createMemberForExportTest(t, "13800000013", "丙家", "丙", models.MemberRelationSelf,
		models.MemberSourceMeituan, nil, "")

	filter := MemberListFilter{Relation: 2, SourceChannel: 3}
	content, filename, err := ExportMembers(filter)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	rows, _ := readExportRows(t, content, filename)

	_, total, err := GetMemberList(1, 10, filter)
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("同条件下列表 total 应为 1，实际 %d", total)
	}
	if dataRows := len(rows) - 1; int64(dataRows) != total {
		t.Fatalf("导出行数 MUST 等于同条件列表 total：导出 %d 行，total %d", dataRows, total)
	}
	if rows[1][2] != "甲" {
		t.Fatalf("导出行 MUST 命中 relation=2 且 channel=3 的成员「甲」，实际 %q", rows[1][2])
	}

	// 空筛选导出全部 3 行。
	allContent, allName, err := ExportMembers(MemberListFilter{})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	allRows, _ := readExportRows(t, allContent, allName)
	if dataRows := len(allRows) - 1; dataRows != 3 {
		t.Fatalf("空筛选应导出 3 行，实际 %d", dataRows)
	}
}

// seedExportMembers 造 1 个账户 + n 个成员（批量插入，供上限测试控时）。
func seedExportMembers(t *testing.T, n int) {
	t.Helper()

	account := models.BarberAccount{
		Phone:  "13900000000",
		Title:  "批量家",
		Level:  models.MemberLevelNormal,
		Status: models.AccountStatusNormal,
	}
	if err := database.DB.Create(&account).Error; err != nil {
		t.Fatalf("造账户失败: %v", err)
	}

	members := make([]models.BarberMember, 0, n)
	for i := 0; i < n; i++ {
		members = append(members, models.BarberMember{
			AccountID:    account.ID,
			Name:         "成员",
			Relation:     models.MemberRelationSelf,
			FirstVisitAt: time.Now(),
			Status:       models.MemberStatusNormal,
		})
	}
	if err := database.DB.CreateInBatches(&members, 500).Error; err != nil {
		t.Fatalf("批量造成员失败: %v", err)
	}
}

// Test_MemberBatchExport_RejectsOverMaxRows 场景「导出超过 10000 行被拒」。
func Test_MemberBatchExport_RejectsOverMaxRows(t *testing.T) {
	setupBarberTestDB(t)
	seedExportMembers(t, models.ExportMaxRows+1)

	content, filename, err := ExportMembers(MemberListFilter{})
	if err == nil {
		t.Fatalf("%d 行 MUST 被拒，实际导出成功（%d 字节）", models.ExportMaxRows+1, len(content))
	}
	if !errors.Is(err, ErrExportTooManyRows) {
		t.Fatalf("MUST 返回哨兵错误 ErrExportTooManyRows，实际 %v", err)
	}
	if err.Error() != "单次导出不能超过 10000 行，请缩小筛选范围" {
		t.Fatalf("错误文案 MUST 固定，实际 %q", err.Error())
	}
	if len(content) != 0 || filename != "" {
		t.Fatalf("超限时 MUST NOT 返回文件内容，实际内容 %d 字节、文件名 %q", len(content), filename)
	}
}

// Test_MemberBatchExport_AllowsExactlyMaxRows 场景「恰好 10000 行正常导出」。
func Test_MemberBatchExport_AllowsExactlyMaxRows(t *testing.T) {
	setupBarberTestDB(t)
	seedExportMembers(t, models.ExportMaxRows)

	content, filename, err := ExportMembers(MemberListFilter{})
	if err != nil {
		t.Fatalf("恰好 %d 行 MUST 允许导出，实际 %v", models.ExportMaxRows, err)
	}
	rows, _ := readExportRows(t, content, filename)
	if dataRows := len(rows) - 1; dataRows != models.ExportMaxRows {
		t.Fatalf("数据行数（不含表头）应为 %d，实际 %d", models.ExportMaxRows, dataRows)
	}
}
