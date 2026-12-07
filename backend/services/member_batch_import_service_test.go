package services

import (
	"base-backend/database"
	"base-backend/models"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// buildMemberCSV 按列清单造一个客户档案导入 CSV（首行为表头）。
func buildMemberCSV(rows ...string) []byte {
	columns := GetMemberBatchColumns()
	headers := make([]string, 0, len(columns))
	for _, col := range columns {
		headers = append(headers, col.Header)
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // 与模板一致的 UTF-8 BOM
	buf.WriteString(strings.Join(headers, ",") + "\n")
	for _, r := range rows {
		buf.WriteString(r + "\n")
	}
	return buf.Bytes()
}

// seedMemberImportAccount 造一个存量账户（模拟库中已有手机号）。
func seedMemberImportAccount(t *testing.T, phone string) uint {
	t.Helper()
	account := models.BarberAccount{
		Phone:  phone,
		Title:  "存量账户",
		Level:  models.MemberLevelNormal,
		Status: models.AccountStatusNormal,
	}
	if err := database.DB.Create(&account).Error; err != nil {
		t.Fatalf("造存量账户失败: %v", err)
	}
	return account.ID
}

// countMemberImportRows 统计表行数。
func countMemberImportRows(t *testing.T, model interface{}) int64 {
	t.Helper()
	var n int64
	if err := database.DB.Model(model).Count(&n).Error; err != nil {
		t.Fatalf("统计行数失败: %v", err)
	}
	return n
}

// findPreviewRowByRowNo 按行号取逐行结果。
func findPreviewRowByRowNo(t *testing.T, rows []models.BarberImportRow, rowNo int) models.BarberImportRow {
	t.Helper()
	for _, row := range rows {
		if row.RowNo == rowNo {
			return row
		}
	}
	t.Fatalf("逐行结果中没有第 %d 行", rowNo)
	return models.BarberImportRow{}
}

// findPreviewRowByPhone 按手机号取逐行结果。
func findPreviewRowByPhone(t *testing.T, rows []models.BarberImportRow, phone string) models.BarberImportRow {
	t.Helper()
	for _, row := range rows {
		if row.Phone == phone {
			return row
		}
	}
	t.Fatalf("逐行结果中没有手机号 %q 的行（共 %d 行）", phone, len(rows))
	return models.BarberImportRow{}
}

// ==================== 上传预览 ====================

// Test_MemberBatchPreview_PrecheckBeforeFormat
// 场景「预查重先于格式校验」：已存在号 → 跳过；格式非法 → 失败；合法 → 可导入。
func Test_MemberBatchPreview_PrecheckBeforeFormat(t *testing.T) {
	setupBarberTestDB(t)
	seedMemberImportAccount(t, "13800000000")

	data := buildMemberCSV(
		"13800000000,王姐,王姐,1,1,1990-01-01,已存在",
		"1234567890,错误,错误,1,1,,",
		"13900000001,李家,李二,2,3,1985-05-20,合法",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	if preview.Batch.BizType != models.ImportBizTypeMember {
		t.Fatalf("客户档案导入批次 biz_type 应为 1，实际 %d", preview.Batch.BizType)
	}
	if preview.Batch.Status != models.ImportStatusPreview {
		t.Fatalf("批次状态应为预览，实际 %d", preview.Batch.Status)
	}
	if preview.Batch.TotalRows != 3 || len(preview.Rows) != 3 {
		t.Fatalf("应为 3 行，实际 total=%d len=%d", preview.Batch.TotalRows, len(preview.Rows))
	}
	if preview.Batch.SkippedRows != 1 {
		t.Fatalf("跳过计数应为 1，实际 %d", preview.Batch.SkippedRows)
	}
	if preview.Batch.FailedRows != 1 {
		t.Fatalf("失败计数应为 1，实际 %d", preview.Batch.FailedRows)
	}
	if preview.Batch.SuccessRows != 1 {
		t.Fatalf("可导入行数应为 1，实际 %d", preview.Batch.SuccessRows)
	}

	first := findPreviewRowByRowNo(t, preview.Rows, 1)
	if first.Result != models.ImportRowResultSkipped || first.ErrorMsg != memberImportMsgPhoneExists {
		t.Fatalf("第 1 行应为跳过「%s」，实际 result=%d msg=%q",
			memberImportMsgPhoneExists, first.Result, first.ErrorMsg)
	}

	second := findPreviewRowByRowNo(t, preview.Rows, 2)
	if second.Result != models.ImportRowResultFailed || second.ErrorMsg != memberImportMsgPhoneInvalid {
		t.Fatalf("第 2 行应为失败「%s」，实际 result=%d msg=%q",
			memberImportMsgPhoneInvalid, second.Result, second.ErrorMsg)
	}

	third := findPreviewRowByRowNo(t, preview.Rows, 3)
	if third.Result != models.ImportRowResultPending {
		t.Fatalf("第 3 行应为可导入，实际 result=%d msg=%q", third.Result, third.ErrorMsg)
	}
}

// Test_MemberBatchPreview_RowFailureDoesNotRejectRequest
// 场景「行级格式失败不构成请求级 400」：行级失败时 MUST 返回预览且 err == nil。
func Test_MemberBatchPreview_RowFailureDoesNotRejectRequest(t *testing.T) {
	setupBarberTestDB(t)

	data := buildMemberCSV("1234567890,错误,错误,1,1,,")
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("行级失败 MUST NOT 让预览返回错误，实际 %v", err)
	}
	if preview == nil || preview.Batch.ID == 0 {
		t.Fatal("行级失败时 MUST 返回预览与已落库的批次")
	}
	if preview.Batch.FailedRows != 1 {
		t.Fatalf("失败计数应为 1，实际 %d", preview.Batch.FailedRows)
	}
	if row := findPreviewRowByRowNo(t, preview.Rows, 1); row.ErrorMsg != memberImportMsgPhoneInvalid {
		t.Fatalf("失败原因应为「%s」，实际 %q", memberImportMsgPhoneInvalid, row.ErrorMsg)
	}
}

// Test_MemberBatchPreview_SeparatorPhoneHitsExistingAccount
// 场景「带分隔符的合法号命中存量账户」：证明预查重用 normalized 值查库。
func Test_MemberBatchPreview_SeparatorPhoneHitsExistingAccount(t *testing.T) {
	setupBarberTestDB(t)
	seedMemberImportAccount(t, "13800000000")

	data := buildMemberCSV("138 0000 0000,王姐,王姐,1,1,,")
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	row := findPreviewRowByRowNo(t, preview.Rows, 1)
	if row.Result != models.ImportRowResultSkipped {
		t.Fatalf("带分隔符的已存在号 MUST 判为跳过，实际 result=%d", row.Result)
	}
	if row.ErrorMsg != memberImportMsgPhoneExists {
		t.Fatalf("跳过原因应为「%s」，实际 %q", memberImportMsgPhoneExists, row.ErrorMsg)
	}
	if row.Phone != "13800000000" {
		t.Fatalf("行记录手机号应为 normalized 值 13800000000，实际 %q", row.Phone)
	}
	if preview.Batch.SuccessRows != 0 {
		t.Fatalf("可导入行数应为 0，实际 %d", preview.Batch.SuccessRows)
	}
}

// Test_MemberBatchPreview_NormalizedDuplicateUsesLastRow
// 场景「文件内重复号按 normalized 判重取最后一行」。
func Test_MemberBatchPreview_NormalizedDuplicateUsesLastRow(t *testing.T) {
	setupBarberTestDB(t)
	// 第 2、3 行造为存量账户，便于断言「可导入行数」只由目标号决定。
	seedMemberImportAccount(t, "13800000002")
	seedMemberImportAccount(t, "13800000003")

	data := buildMemberCSV(
		"13800000001,王姐,王姐,1,1,,",
		"13800000002,甲,甲,1,1,,",
		"13800000003,乙,乙,1,1,,",
		"138-0000-0001,王姐,王姐,1,1,,",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	first := findPreviewRowByRowNo(t, preview.Rows, 1)
	if first.Result != models.ImportRowResultSkipped || first.ErrorMsg != memberImportMsgPhoneDuplicate {
		t.Fatalf("第 1 行应为跳过「%s」，实际 result=%d msg=%q",
			memberImportMsgPhoneDuplicate, first.Result, first.ErrorMsg)
	}

	last := findPreviewRowByRowNo(t, preview.Rows, 4)
	if last.Result != models.ImportRowResultPending {
		t.Fatalf("第 4 行应为可导入，实际 result=%d msg=%q", last.Result, last.ErrorMsg)
	}
	if last.Phone != "13800000001" {
		t.Fatalf("第 4 行手机号应为 13800000001，实际 %q", last.Phone)
	}
	if preview.Batch.SuccessRows != 1 {
		t.Fatalf("可导入行数 MUST 为 1（MUST NOT 判成两个号都进库），实际 %d", preview.Batch.SuccessRows)
	}
}

// Test_MemberBatchPreview_StoresNormalizedPhone
// 场景「行结果按 normalized 手机号落库」：不得保留空格。
func Test_MemberBatchPreview_StoresNormalizedPhone(t *testing.T) {
	setupBarberTestDB(t)

	data := buildMemberCSV("138 0000 0002,王姐,王姐,1,1,,")
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	row := findPreviewRowByRowNo(t, preview.Rows, 1)
	if row.Phone != "13800000002" {
		t.Fatalf("行记录 phone MUST 为 normalized 值 13800000002，实际 %q", row.Phone)
	}
	if strings.Contains(row.Phone, " ") {
		t.Fatal("行记录 phone MUST NOT 保留空格")
	}

	// 数据库中的行同样存 normalized 值。
	var stored models.BarberImportRow
	if err := database.DB.Where("batch_id = ? AND row_no = ?", preview.Batch.ID, 1).First(&stored).Error; err != nil {
		t.Fatalf("查询批次行失败: %v", err)
	}
	if stored.Phone != "13800000002" {
		t.Fatalf("落库 phone MUST 为 13800000002，实际 %q", stored.Phone)
	}
}

// Test_MemberBatchPreview_WritesNoAccountOrMember
// 场景「预览不写入任何账户与成员」。
func Test_MemberBatchPreview_WritesNoAccountOrMember(t *testing.T) {
	setupBarberTestDB(t)

	accountsBefore := countMemberImportRows(t, &models.BarberAccount{})
	membersBefore := countMemberImportRows(t, &models.BarberMember{})

	data := buildMemberCSV(
		"13800000041,王姐,王姐,1,1,1990-01-01,备注一",
		"13800000042,李家,李二,2,3,1985-05-20,备注二",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if preview.Batch.SuccessRows != 2 {
		t.Fatalf("应有两个可导入行，实际 %d", preview.Batch.SuccessRows)
	}

	if got := countMemberImportRows(t, &models.BarberAccount{}); got != accountsBefore {
		t.Fatalf("预览 MUST NOT 新建账户：前 %d 后 %d", accountsBefore, got)
	}
	if got := countMemberImportRows(t, &models.BarberMember{}); got != membersBefore {
		t.Fatalf("预览 MUST NOT 新建成员：前 %d 后 %d", membersBefore, got)
	}
}

// Test_MemberBatchPreview_AcceptsExcelSerialBirthday
// 生日列 MUST 同时接受 xlsx 日期序列号（Excel 把日期存成数字，读回来是 "32874" 这类串）。
func Test_MemberBatchPreview_AcceptsExcelSerialBirthday(t *testing.T) {
	setupBarberTestDB(t)

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	columns := GetMemberBatchColumns()
	for i, col := range columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, col.Header); err != nil {
			t.Fatalf("写表头失败: %v", err)
		}
	}
	// 32874 = 1990-01-01（1900 纪元）。
	sample := []interface{}{"13800000071", "王姐", "王姐", "1", "1", "32874", ""}
	for i, v := range sample {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		if err := f.SetCellValue(sheet, cell, v); err != nil {
			t.Fatalf("写数据行失败: %v", err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("生成 xlsx 失败: %v", err)
	}

	preview, err := PreviewMemberImport("member.xlsx", buf.Bytes(), 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	row := findPreviewRowByRowNo(t, preview.Rows, 1)
	if row.Result != models.ImportRowResultPending {
		t.Fatalf("日期序列号应被接受，实际 result=%d msg=%q", row.Result, row.ErrorMsg)
	}
	want := time.Date(1990, 1, 1, 0, 0, 0, 0, time.Local)
	if row.Birthday == nil || !row.Birthday.Equal(want) {
		t.Fatalf("序列号 32874 应换算为 1990-01-01，实际 %v", row.Birthday)
	}
}

// Test_MemberBatchPreview_SameFileReusesPreviewBatch
// 文件级幂等：预览态同哈希复用既有预览（不新建批次、不翻倍行数）；
// 已确认后同文件再上传 MUST 被拒「该文件已导入过」。
func Test_MemberBatchPreview_SameFileReusesPreviewBatch(t *testing.T) {
	setupBarberTestDB(t)

	data := buildMemberCSV(
		"13800000081,王姐,王姐,1,1,1990-01-01,备注一",
		"13800000082,李家,李二,2,3,",
	)
	first, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("首次预览失败: %v", err)
	}

	second, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("同文件重复预览 MUST 复用既有批次而不是报错，实际 %v", err)
	}
	if second.Batch.ID != first.Batch.ID {
		t.Fatalf("复用应返回同一批次：首次 %d，再次 %d", first.Batch.ID, second.Batch.ID)
	}
	if second.Batch.BatchNo != first.Batch.BatchNo {
		t.Fatalf("复用应返回同一批次号：首次 %q，再次 %q", first.Batch.BatchNo, second.Batch.BatchNo)
	}
	if second.Batch.TotalRows != first.Batch.TotalRows ||
		second.Batch.SuccessRows != first.Batch.SuccessRows ||
		second.Batch.FailedRows != first.Batch.FailedRows ||
		second.Batch.SkippedRows != first.Batch.SkippedRows {
		t.Fatalf("复用返回的计数 MUST 与首次一致：首次 %+v，再次 %+v", first.Batch, second.Batch)
	}
	if len(second.Rows) != len(first.Rows) {
		t.Fatalf("复用返回的行数 MUST 与首次一致：首次 %d，再次 %d", len(first.Rows), len(second.Rows))
	}

	// 批次与行都不得翻倍。
	var batchCount int64
	if err := database.DB.Model(&models.BarberImportBatch{}).Count(&batchCount).Error; err != nil {
		t.Fatalf("统计批次失败: %v", err)
	}
	if batchCount != 1 {
		t.Fatalf("同文件复用 MUST NOT 新建批次，实际批次表 %d 条", batchCount)
	}
	var storedRowCount int64
	if err := database.DB.Model(&models.BarberImportRow{}).
		Where("batch_id = ?", first.Batch.ID).Count(&storedRowCount).Error; err != nil {
		t.Fatalf("统计批次行失败: %v", err)
	}
	if int(storedRowCount) != len(first.Rows) {
		t.Fatalf("复用 MUST NOT 重复写行：批次内 %d 行，首次返回 %d 行", storedRowCount, len(first.Rows))
	}

	// 确认后再上传同一文件 → 拒绝。
	if _, err := ConfirmMemberImport(first.Batch.ID, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	if _, err := PreviewMemberImport("member.csv", data, 1); err == nil ||
		!strings.Contains(err.Error(), "该文件已导入过") {
		t.Fatalf("已确认批次的同文件再上传 MUST 被拒「该文件已导入过」，实际 %v", err)
	}
	if err := database.DB.Model(&models.BarberImportBatch{}).Count(&batchCount).Error; err != nil {
		t.Fatalf("统计批次失败: %v", err)
	}
	if batchCount != 1 {
		t.Fatalf("被拒时 MUST NOT 新建批次，实际批次表 %d 条", batchCount)
	}
}

// Test_MemberBatchPreview_RejectsOverMaxRows 场景「单次超过 1000 行被拒」。
func Test_MemberBatchPreview_RejectsOverMaxRows(t *testing.T) {
	setupBarberTestDB(t)

	rows := make([]string, 0, models.ImportMaxRows+1)
	for i := 0; i <= models.ImportMaxRows; i++ {
		rows = append(rows, fmt.Sprintf("138%08d,王姐,王姐,1,1,,", i))
	}
	data := buildMemberCSV(rows...)

	_, err := PreviewMemberImport("member.csv", data, 1)
	if err == nil || !strings.Contains(err.Error(), "单次导入不能超过 1000 行") {
		t.Fatalf("超过 1000 行 MUST 被拒且提示行数上限，实际 %v", err)
	}
}

// Test_MemberBatchPreview_RejectsOversizeFile 场景「文件超过 10MB 被拒」。
func Test_MemberBatchPreview_RejectsOversizeFile(t *testing.T) {
	setupBarberTestDB(t)

	data := bytes.Repeat([]byte("a"), MaxImportFileBytes+1)
	_, err := PreviewMemberImport("member.csv", data, 1)
	if err == nil || !strings.Contains(err.Error(), "上传文件过大") {
		t.Fatalf("超过 10MB 的文件 MUST 被拒，实际 %v", err)
	}
}

// Test_MemberBatchPreview_RejectsUnsupportedFormat 场景「非 Excel/CSV 文件被拒」。
func Test_MemberBatchPreview_RejectsUnsupportedFormat(t *testing.T) {
	setupBarberTestDB(t)

	data := []byte("13800000051,王姐,王姐,1,1,,\n")
	_, err := PreviewMemberImport("member.txt", data, 1)
	if err == nil || !strings.Contains(err.Error(), "仅支持 Excel 或 CSV 文件") {
		t.Fatalf(".txt 文件 MUST 被拒，实际 %v", err)
	}
}

// ==================== 确认导入 ====================

// Test_MemberBatchConfirm_CreatesAccountAndMember
// 场景「确认后新建账户与成员并落库七列」。
func Test_MemberBatchConfirm_CreatesAccountAndMember(t *testing.T) {
	setupBarberTestDB(t)

	data := buildMemberCSV(
		"13800000011,王家,王大,2,3,1990-01-01,老客推荐",
		"138-0000-0012,李家,李二,1,1,1985-12-31,备注二",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	confirmed, err := ConfirmMemberImport(preview.Batch.ID, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	if confirmed.Batch.Status != models.ImportStatusConfirmed {
		t.Fatalf("批次状态应为已确认，实际 %d", confirmed.Batch.Status)
	}
	if confirmed.Batch.ConfirmedAt == nil {
		t.Fatal("确认后 MUST 记录确认时间")
	}
	if confirmed.Batch.SuccessRows != 2 {
		t.Fatalf("成功行数应为 2，实际 %d", confirmed.Batch.SuccessRows)
	}

	if got := countMemberImportRows(t, &models.BarberAccount{}); got != 2 {
		t.Fatalf("MUST 新增 2 个账户，实际 %d", got)
	}
	if got := countMemberImportRows(t, &models.BarberMember{}); got != 2 {
		t.Fatalf("MUST 新增 2 个成员，实际 %d", got)
	}

	// 第 1 行：账户手机号 normalized、七列与文件一致。
	var account1 models.BarberAccount
	if err := database.DB.Where("phone = ?", "13800000011").First(&account1).Error; err != nil {
		t.Fatalf("账户 13800000011 未创建: %v", err)
	}
	if account1.Title != "王家" {
		t.Fatalf("账户称呼应为「王家」，实际 %q", account1.Title)
	}
	if account1.Status != models.AccountStatusNormal || account1.Level != models.MemberLevelNormal {
		t.Fatalf("账户状态/等级应为既有常量，实际 status=%d level=%d", account1.Status, account1.Level)
	}

	var member1 models.BarberMember
	if err := database.DB.Where("account_id = ?", account1.ID).First(&member1).Error; err != nil {
		t.Fatalf("账户 13800000011 的首位成员未创建: %v", err)
	}
	if member1.Name != "王大" || member1.Relation != models.MemberRelationSpouse ||
		member1.SourceChannel != models.MemberSourceMeituan {
		t.Fatalf("成员姓名/关系/渠道与文件不一致：%q %d %d",
			member1.Name, member1.Relation, member1.SourceChannel)
	}
	wantBirthday := time.Date(1990, 1, 1, 0, 0, 0, 0, time.Local)
	if member1.Birthday == nil || !member1.Birthday.Equal(wantBirthday) {
		t.Fatalf("成员生日应为 1990-01-01，实际 %v", member1.Birthday)
	}
	if member1.Remark != "老客推荐" {
		t.Fatalf("成员备注应为「老客推荐」，实际 %q", member1.Remark)
	}
	if member1.FirstVisitAt.IsZero() {
		t.Fatal("成员首次到店时间 MUST 为创建时间")
	}
	if member1.Status != models.MemberStatusNormal {
		t.Fatalf("成员状态应为正常，实际 %d", member1.Status)
	}

	// 第 2 行：带分隔符的手机号落库为 normalized 值。
	var account2 models.BarberAccount
	if err := database.DB.Where("phone = ?", "13800000012").First(&account2).Error; err != nil {
		t.Fatalf("账户 13800000012（normalized）未创建: %v", err)
	}
	if account2.Title != "李家" {
		t.Fatalf("账户称呼应为「李家」，实际 %q", account2.Title)
	}
}

// Test_MemberBatchConfirm_EmptyTitleDefaultsToMemberName
// 场景「账户称呼为空默认取成员姓名」。
func Test_MemberBatchConfirm_EmptyTitleDefaultsToMemberName(t *testing.T) {
	setupBarberTestDB(t)

	preview, err := PreviewMemberImport("member.csv", buildMemberCSV("13800000013,,王姐,1,1,,"), 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmMemberImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	var account models.BarberAccount
	if err := database.DB.Where("phone = ?", "13800000013").First(&account).Error; err != nil {
		t.Fatalf("账户未创建: %v", err)
	}
	if account.Title != "王姐" {
		t.Fatalf("账户称呼留空时 MUST 取成员姓名「王姐」，实际 %q", account.Title)
	}
}

// Test_MemberBatchConfirm_SkipsFailedAndSkippedRows
// 场景「失败行与跳过行不写入」。
func Test_MemberBatchConfirm_SkipsFailedAndSkippedRows(t *testing.T) {
	setupBarberTestDB(t)
	seedMemberImportAccount(t, "13800000021")

	data := buildMemberCSV(
		"13800000021,已存在,已存在,1,1,,",
		"1234567890,错误,错误,1,1,,",
		"13800000022,王姐,王姐,1,1,,",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmMemberImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	// 存量账户 1 个 + 可导入行新建 1 个 = 2；失败行与跳过行 MUST NOT 新建账户。
	if got := countMemberImportRows(t, &models.BarberAccount{}); got != 2 {
		t.Fatalf("账户总数应为 2，实际 %d", got)
	}
	if got := countMemberImportRows(t, &models.BarberMember{}); got != 1 {
		t.Fatalf("成员总数应为 1，实际 %d", got)
	}

	var badCount int64
	if err := database.DB.Model(&models.BarberAccount{}).
		Where("phone IN ?", []string{"1234567890", "13800000021"}).Count(&badCount).Error; err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	// 13800000021 是测试预置的存量账户，故只为 1（1234567890 未被创建）。
	if badCount != 1 {
		t.Fatalf("失败行 MUST NOT 新建账户，实际命中 %d 个", badCount)
	}
}

// Test_MemberBatchConfirm_RowFailsWhenPhoneTakenBeforeConfirm
// 场景「确认时手机号已被占用则该行失败其余成功」。
func Test_MemberBatchConfirm_RowFailsWhenPhoneTakenBeforeConfirm(t *testing.T) {
	setupBarberTestDB(t)

	data := buildMemberCSV(
		"13800000031,王家,王大,1,1,,",
		"13800000032,李家,李二,1,1,,",
	)
	preview, err := PreviewMemberImport("member.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	// 预览后、确认前，同号被其他入口登记。
	seedMemberImportAccount(t, "13800000031")

	confirmed, err := ConfirmMemberImport(preview.Batch.ID, 1)
	if err != nil {
		t.Fatalf("确认导入 MUST NOT 因单行手机号被占用而整批失败，实际 %v", err)
	}
	if confirmed.Batch.Status != models.ImportStatusConfirmed {
		t.Fatalf("批次状态 MUST 为已确认，实际 %d", confirmed.Batch.Status)
	}
	if confirmed.Batch.FailedRows != 1 || confirmed.Batch.SuccessRows != 1 {
		t.Fatalf("失败/成功计数应为 1/1，实际 %d/%d",
			confirmed.Batch.FailedRows, confirmed.Batch.SuccessRows)
	}

	taken := findPreviewRowByPhone(t, confirmed.Rows, "13800000031")
	if taken.Result != models.ImportRowResultFailed || taken.ErrorMsg != memberImportMsgPhoneExists {
		t.Fatalf("被占用行应为失败「%s」，实际 result=%d msg=%q",
			memberImportMsgPhoneExists, taken.Result, taken.ErrorMsg)
	}
	created := findPreviewRowByPhone(t, confirmed.Rows, "13800000032")
	if created.Result != models.ImportRowResultSuccess {
		t.Fatalf("其余行 MUST 正常写入，实际 result=%d msg=%q", created.Result, created.ErrorMsg)
	}

	var memberCount int64
	if err := database.DB.Model(&models.BarberMember{}).Count(&memberCount).Error; err != nil {
		t.Fatalf("统计成员失败: %v", err)
	}
	if memberCount != 1 {
		t.Fatalf("只有 1 个可导入行应写入成员，实际 %d", memberCount)
	}
}

// Test_MemberBatchConfirm_BatchNotFound 场景「确认不存在的批次」。
func Test_MemberBatchConfirm_BatchNotFound(t *testing.T) {
	setupBarberTestDB(t)

	if _, err := ConfirmMemberImport(9999, 1); err != ErrImportBatchNotFound {
		t.Fatalf("不存在的批次应返回 ErrImportBatchNotFound，实际 %v", err)
	}
}

// Test_MemberBatchConfirm_RejectsDuplicateConfirm 场景「已确认批次不可重复确认」。
func Test_MemberBatchConfirm_RejectsDuplicateConfirm(t *testing.T) {
	setupBarberTestDB(t)

	preview, err := PreviewMemberImport("member.csv", buildMemberCSV("13800000061,王姐,王姐,1,1,,"), 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmMemberImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}
	accountsAfterFirst := countMemberImportRows(t, &models.BarberAccount{})

	_, err = ConfirmMemberImport(preview.Batch.ID, 1)
	if err == nil || !strings.Contains(err.Error(), "该批次已确认导入") {
		t.Fatalf("重复确认 MUST 被拒，实际 %v", err)
	}
	if got := countMemberImportRows(t, &models.BarberAccount{}); got != accountsAfterFirst {
		t.Fatalf("重复确认 MUST NOT 新建账户：前 %d 后 %d", accountsAfterFirst, got)
	}
}
