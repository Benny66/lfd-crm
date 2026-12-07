package services

import (
	"base-backend/database"
	"base-backend/models"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

// buildCSV 造一个 CSV 文件内容（首行为表头）。
func buildCSV(rows ...string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	buf.WriteString(strings.Join(importTemplateHeaders, ",") + "\n")
	for _, r := range rows {
		buf.WriteString(r + "\n")
	}
	return buf.Bytes()
}

// Test_ImportTemplate_ContainsHeaderAndSample 模板含表头、示例行与字段说明。
func Test_ImportTemplate_ContainsHeaderAndSample(t *testing.T) {
	content, filename := GetImportTemplate()
	if !strings.HasSuffix(filename, ".csv") {
		t.Fatalf("模板应为 CSV，实际 %q", filename)
	}
	text := string(content)
	if !strings.Contains(text, "账户手机号") || !strings.Contains(text, "储值本金余额(分)") {
		t.Fatal("模板 MUST 含表头")
	}
	if !strings.Contains(text, "13800000000") {
		t.Fatal("模板 MUST 含示例行")
	}
	if !strings.Contains(text, "# 字段说明") {
		t.Fatal("模板 MUST 含字段说明")
	}
}

// Test_UploadImport_ValidatesRowsAndKeepsPreviewOnly 逐行校验、预览不写账户与余额。
func Test_UploadImport_ValidatesRowsAndKeepsPreviewOnly(t *testing.T) {
	setupBarberTestDB(t)

	data := buildCSV(
		"13800100001,王家,50000,10000,300,备注一",
		"12345,错误行,1000,0,,",
		"13800100003,李家,-100,0,,",
		"13800100004,赵家,12.5,0,,",
	)
	preview, err := UploadImportFile("import.csv", data, 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}

	if preview.Batch.Status != models.ImportStatusPreview {
		t.Fatalf("批次状态应为预览，实际 %d", preview.Batch.Status)
	}
	if preview.Batch.TotalRows != 4 {
		t.Fatalf("总行数应为 4，实际 %d", preview.Batch.TotalRows)
	}
	if preview.Batch.SuccessRows != 1 || preview.Batch.FailedRows != 3 {
		t.Fatalf("成功/失败计数不符: %d / %d", preview.Batch.SuccessRows, preview.Batch.FailedRows)
	}

	// 失败原因准确
	var failed []models.BarberImportRow
	database.DB.Where("batch_id = ? AND result = ?", preview.Batch.ID, models.ImportRowResultFailed).
		Order("row_no ASC").Find(&failed)
	if len(failed) != 3 {
		t.Fatalf("应有 3 条失败行，实际 %d", len(failed))
	}
	if failed[0].ErrorMsg != "手机号格式错误" {
		t.Fatalf("第 2 行错误原因应为手机号格式错误，实际 %q", failed[0].ErrorMsg)
	}
	if failed[1].ErrorMsg != "金额必须为非负整数（单位：分）" {
		t.Fatalf("负金额错误原因不符: %q", failed[1].ErrorMsg)
	}
	if failed[2].ErrorMsg != "金额必须为非负整数（单位：分）" {
		t.Fatalf("小数金额错误原因不符: %q", failed[2].ErrorMsg)
	}

	// 预览 MUST NOT 触碰账户与余额
	var accountCount, ledgerCount, pointsCount int64
	database.DB.Model(&models.BarberAccount{}).Count(&accountCount)
	database.DB.Model(&models.BarberBalanceLedger{}).Count(&ledgerCount)
	database.DB.Model(&models.BarberPointsLedger{}).Count(&pointsCount)
	if accountCount != 0 || ledgerCount != 0 || pointsCount != 0 {
		t.Fatalf("预览 MUST NOT 写入账户/余额/流水，实际 %d / %d / %d", accountCount, ledgerCount, pointsCount)
	}
}

// Test_UploadImport_DuplicatePhoneUsesLastRow 文件内手机号重复只采用最后一行。
func Test_UploadImport_DuplicatePhoneUsesLastRow(t *testing.T) {
	setupBarberTestDB(t)

	data := buildCSV(
		"13800200001,旧称呼,10000,0,,",
		"13800200002,其他,20000,0,,",
		"13800200001,新称呼,30000,0,,",
	)
	preview, err := UploadImportFile("dup.csv", data, 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}

	var rows []models.BarberImportRow
	database.DB.Where("batch_id = ?", preview.Batch.ID).Order("row_no ASC").Find(&rows)
	if len(rows) != 3 {
		t.Fatalf("重复行也 MUST 落库留痕，实际 %d 行", len(rows))
	}
	if rows[0].Result != models.ImportRowResultSkipped {
		t.Fatalf("第 1 行应标记为跳过，实际 %d", rows[0].Result)
	}
	if rows[2].Result != models.ImportRowResultPending || rows[2].PrincipalCents != 30000 {
		t.Fatalf("最后一行应被采用且金额为 30000，实际 %d / %d", rows[2].Result, rows[2].PrincipalCents)
	}
	if preview.Batch.SkippedRows != 1 {
		t.Fatalf("跳过行数应为 1，实际 %d", preview.Batch.SkippedRows)
	}
}

// Test_UploadImport_RejectsOverMaxRows 超过 1000 行被拒。
func Test_UploadImport_RejectsOverMaxRows(t *testing.T) {
	setupBarberTestDB(t)

	rows := make([]string, 0, models.ImportMaxRows+1)
	for i := 0; i <= models.ImportMaxRows; i++ {
		rows = append(rows, fmt.Sprintf("139%08d,测试,1000,0,,", i))
	}
	_, err := UploadImportFile("big.csv", buildCSV(rows...), 1)
	if err == nil || !strings.Contains(err.Error(), "单次导入不能超过 1000 行") {
		t.Fatalf("超行数必须被拒，实际 %v", err)
	}
}

// Test_UploadImport_RejectsUnsupportedFormat 非 Excel/CSV 被拒。
func Test_UploadImport_RejectsUnsupportedFormat(t *testing.T) {
	setupBarberTestDB(t)

	_, err := UploadImportFile("data.txt", []byte("whatever"), 1)
	if err == nil || !strings.Contains(err.Error(), "仅支持 Excel 或 CSV 文件") {
		t.Fatalf("非法格式必须被拒，实际 %v", err)
	}
}

// Test_UploadImport_SameFileHashRejected 相同文件哈希被识别。
func Test_UploadImport_SameFileHashRejected(t *testing.T) {
	setupBarberTestDB(t)

	data := buildCSV("13800300001,王家,50000,0,,")
	if _, err := UploadImportFile("a.csv", data, 1); err != nil {
		t.Fatalf("首次上传失败: %v", err)
	}
	_, err := UploadImportFile("b.csv", data, 1)
	if err == nil || !strings.Contains(err.Error(), "该文件已导入过") {
		t.Fatalf("相同文件必须被识别，实际 %v", err)
	}
}

// Test_ConfirmImport_CreatesAccountWithOpeningLedgers 确认导入新建账户并写期初流水。
func Test_ConfirmImport_CreatesAccountWithOpeningLedgers(t *testing.T) {
	setupBarberTestDB(t)
	database.DB.Create(&models.User{Username: "owner", Password: "x", Status: 1})

	data := buildCSV("13800400001,王家,50000,10000,300,备注")
	preview, err := UploadImportFile("import.csv", data, 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}

	batch, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	if batch.Status != models.ImportStatusConfirmed || batch.ConfirmedAt == nil {
		t.Fatalf("批次状态与确认时间不符: %+v", batch)
	}
	if batch.SuccessRows != 1 {
		t.Fatalf("成功行数应为 1，实际 %d", batch.SuccessRows)
	}

	var account models.BarberAccount
	if err := database.DB.Where("phone = ?", "13800400001").First(&account).Error; err != nil {
		t.Fatalf("应新建账户: %v", err)
	}
	if account.PrincipalBalanceCents != 50000 || account.GiftBalanceCents != 10000 || account.PointsBalance != 300 {
		t.Fatalf("导入后余额不符: %+v", account)
	}
	if account.Title != "王家" {
		t.Fatalf("账户称呼应取导入值，实际 %q", account.Title)
	}

	var member models.BarberMember
	if err := database.DB.Where("account_id = ?", account.ID).First(&member).Error; err != nil {
		t.Fatalf("应创建首位成员: %v", err)
	}
	if member.Name != "待补充" {
		t.Fatalf("首位成员姓名应为「待补充」，实际 %q", member.Name)
	}

	// 期初流水与积分流水各一条，关联批次号
	var ledgers []models.BarberBalanceLedger
	database.DB.Where("account_id = ?", account.ID).Find(&ledgers)
	if len(ledgers) != 1 || ledgers[0].ChangeType != models.BalanceChangeOpening {
		t.Fatalf("应有一条期初余额流水: %+v", ledgers)
	}
	if ledgers[0].RefNo != batch.BatchNo {
		t.Fatalf("流水应关联批次号，实际 %q", ledgers[0].RefNo)
	}

	var pointsLedgers []models.BarberPointsLedger
	database.DB.Where("account_id = ?", account.ID).Find(&pointsLedgers)
	if len(pointsLedgers) != 1 || pointsLedgers[0].Source != models.PointsSourceImport {
		t.Fatalf("应有一条导入积分流水: %+v", pointsLedgers)
	}

	// 审计留痕
	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionImportConfirm).Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("确认导入 MUST 写审计日志，实际 %d 条", len(audits))
	}
}

// Test_ConfirmImport_EmptyTitleDefaultsToPlaceholder 账户称呼为空时默认取「待补充」。
func Test_ConfirmImport_EmptyTitleDefaultsToPlaceholder(t *testing.T) {
	setupBarberTestDB(t)

	preview, err := UploadImportFile("import.csv", buildCSV("13800500001,,1000,0,,"), 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	if _, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.Where("phone = ?", "13800500001").First(&account)
	if account.Title != "待补充" {
		t.Fatalf("称呼应默认为「待补充」，实际 %q", account.Title)
	}
}

// Test_ConfirmImport_OverwriteAccumulatesAndSkipKeepsBalance 覆盖累加期初、跳过不动余额。
func Test_ConfirmImport_OverwriteAccumulatesAndSkipKeepsBalance(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13800600001", "已有客户")

	// 覆盖：在已有余额基础上累加
	preview, err := UploadImportFile("over.csv", buildCSV("13800600001,,50000,0,,"), 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	if _, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 50000 {
		t.Fatalf("覆盖导入后余额应为 50000，实际 %d", account.PrincipalBalanceCents)
	}

	// 跳过：余额不动，行标记跳过
	preview2, err := UploadImportFile("skip.csv", buildCSV("13800600001,,20000,0,,"), 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	batch2, err := ConfirmImport(preview2.Batch.ID, models.ImportOverwriteSkip, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 50000 {
		t.Fatalf("跳过导入 MUST NOT 改变余额，实际 %d", account.PrincipalBalanceCents)
	}
	if batch2.SkippedRows != 1 {
		t.Fatalf("跳过行数应为 1，实际 %d", batch2.SkippedRows)
	}
}

// Test_ConfirmImport_RejectsDuplicateConfirm 已确认批次不可重复确认，余额不重复加。
func Test_ConfirmImport_RejectsDuplicateConfirm(t *testing.T) {
	setupBarberTestDB(t)

	preview, err := UploadImportFile("import.csv", buildCSV("13800700001,王家,50000,0,,"), 1)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	if _, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1); err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}

	_, err = ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)
	if err == nil || !strings.Contains(err.Error(), "该批次已确认导入") {
		t.Fatalf("重复确认必须被拒，实际 %v", err)
	}

	var account models.BarberAccount
	database.DB.Where("phone = ?", "13800700001").First(&account)
	if account.PrincipalBalanceCents != 50000 {
		t.Fatalf("余额 MUST 只反映一次导入，实际 %d", account.PrincipalBalanceCents)
	}
}

// Test_ConfirmImport_BatchNotFound 不存在的批次返回哨兵错误。
func Test_ConfirmImport_BatchNotFound(t *testing.T) {
	setupBarberTestDB(t)

	_, err := ConfirmImport(9999, models.ImportOverwriteOverwrite, 1)
	if err != ErrImportBatchNotFound {
		t.Fatalf("应返回 ErrImportBatchNotFound，实际 %v", err)
	}
}

// Test_Import_BalanceEqualsLedgerSum 导入后余额等于流水合计。
func Test_Import_BalanceEqualsLedgerSum(t *testing.T) {
	setupBarberTestDB(t)

	preview, _ := UploadImportFile("import.csv", buildCSV("13800800001,王家,50000,10000,300,"), 1)
	if _, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1); err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.Where("phone = ?", "13800800001").First(&account)

	var principalSum, giftSum int64
	database.DB.Model(&models.BarberBalanceLedger{}).Where("account_id = ?", account.ID).
		Select("COALESCE(SUM(principal_change_cents),0)").Scan(&principalSum)
	database.DB.Model(&models.BarberBalanceLedger{}).Where("account_id = ?", account.ID).
		Select("COALESCE(SUM(gift_change_cents),0)").Scan(&giftSum)

	if account.PrincipalBalanceCents != principalSum || account.GiftBalanceCents != giftSum {
		t.Fatalf("余额 MUST 等于流水合计: %d/%d vs %d/%d",
			account.PrincipalBalanceCents, account.GiftBalanceCents, principalSum, giftSum)
	}

	var pointsSum int
	database.DB.Model(&models.BarberPointsLedger{}).Where("account_id = ?", account.ID).
		Select("COALESCE(SUM(amount),0)").Scan(&pointsSum)
	if account.PointsBalance != pointsSum {
		t.Fatalf("积分余额 MUST 等于流水合计: %d vs %d", account.PointsBalance, pointsSum)
	}
}

// Test_RollbackImport_RestoresBalanceWithReverseLedgers 回滚生成反向流水并恢复余额。
func Test_RollbackImport_RestoresBalanceWithReverseLedgers(t *testing.T) {
	setupBarberTestDB(t)

	preview, _ := UploadImportFile("import.csv", buildCSV("13800900001,王家,50000,10000,300,"), 1)
	batch, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	rolled, err := RollbackImport(batch.ID, 1)
	if err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if rolled.Status != models.ImportStatusRolledBack || rolled.RolledBackAt == nil {
		t.Fatalf("批次状态应为已回滚: %+v", rolled)
	}

	var account models.BarberAccount
	database.DB.Where("phone = ?", "13800900001").First(&account)
	if account.PrincipalBalanceCents != 0 || account.GiftBalanceCents != 0 || account.PointsBalance != 0 {
		t.Fatalf("回滚后余额应归零: %+v", account)
	}

	var rollbackLedgers []models.BarberBalanceLedger
	database.DB.Where("account_id = ? AND change_type = ?", account.ID, models.BalanceChangeRollback).
		Find(&rollbackLedgers)
	if len(rollbackLedgers) != 1 || rollbackLedgers[0].PrincipalChangeCents != -50000 {
		t.Fatalf("应有一条反向余额流水: %+v", rollbackLedgers)
	}

	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionImportRollback).Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("回滚 MUST 写审计日志，实际 %d 条", len(audits))
	}
}

// Test_RollbackImport_RejectsAfter24Hours 超过 24 小时回滚被拒。
func Test_RollbackImport_RejectsAfter24Hours(t *testing.T) {
	setupBarberTestDB(t)

	preview, _ := UploadImportFile("import.csv", buildCSV("13801000001,王家,50000,0,,"), 1)
	batch, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	// 把确认时间推到 25 小时前
	old := time.Now().Add(-25 * time.Hour)
	database.DB.Model(&models.BarberImportBatch{}).Where("id = ?", batch.ID).
		Update("confirmed_at", old)

	_, err = RollbackImport(batch.ID, 1)
	if err == nil || !strings.Contains(err.Error(), "导入超过 24 小时不可回滚") {
		t.Fatalf("超 24 小时必须被拒，实际 %v", err)
	}
}

// Test_RollbackImport_RejectsWhenConsumed 期间发生消费时回滚被拒。
func Test_RollbackImport_RejectsWhenConsumed(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)

	preview, _ := UploadImportFile("import.csv", buildCSV("13801100001,王家,50000,0,,"), 1)
	batch, err := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.Where("phone = ?", "13801100001").First(&account)
	var member models.BarberMember
	database.DB.Where("account_id = ?", account.ID).First(&member)
	item := mustItem(t, "剪发", 12800)

	if _, err := CreateOrderAndPay(
		orderInput(member.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	_, err = RollbackImport(batch.ID, 1)
	if err == nil || !strings.Contains(err.Error(), "该批次存在已消费账户，不可回滚") {
		t.Fatalf("有消费时必须拒绝回滚，实际 %v", err)
	}

	database.DB.First(&account, account.ID)
	if account.PrincipalBalanceCents != 50000 {
		t.Fatal("被拒回滚 MUST NOT 改变任何账户余额")
	}
}

// Test_RollbackImport_RejectsDuplicate 已回滚批次不可重复回滚。
func Test_RollbackImport_RejectsDuplicate(t *testing.T) {
	setupBarberTestDB(t)

	preview, _ := UploadImportFile("import.csv", buildCSV("13801200001,王家,50000,0,,"), 1)
	batch, _ := ConfirmImport(preview.Batch.ID, models.ImportOverwriteOverwrite, 1)

	if _, err := RollbackImport(batch.ID, 1); err != nil {
		t.Fatalf("首次回滚失败: %v", err)
	}
	_, err := RollbackImport(batch.ID, 1)
	if err == nil || !strings.Contains(err.Error(), "该批次已回滚") {
		t.Fatalf("重复回滚必须被拒，实际 %v", err)
	}
}

// Test_GetImportBatchList_DescAndScope 批次列表倒序与数据范围。
func Test_GetImportBatchList_DescAndScope(t *testing.T) {
	setupBarberTestDB(t)

	if _, err := UploadImportFile("a.csv", buildCSV("13801300001,王家,1000,0,,"), 1); err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	if _, err := UploadImportFile("b.csv", buildCSV("13801300002,李家,2000,0,,"), 2); err != nil {
		t.Fatalf("上传失败: %v", err)
	}

	list, total, err := GetImportBatchList(1, 10, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("应返回 2 个批次，实际 %d", total)
	}
	if list[0].ID < list[1].ID {
		t.Fatal("批次列表 MUST 按时间倒序")
	}

	// self 档只看本人上传的批次
	_, selfTotal, err := GetImportBatchList(1, 10, &models.DataScope{SelfID: 1})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if selfTotal != 1 {
		t.Fatalf("self 档应看到 1 个批次，实际 %d", selfTotal)
	}

	// nil scope 必须空集
	_, nilTotal, err := GetImportBatchList(1, 10, nil)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if nilTotal != 0 {
		t.Fatalf("nil scope MUST 返回空集，实际 %d", nilTotal)
	}
}

// Test_GetImportBatchList_ExcludesMemberImportBatches
// 存量储值导入批次列表 MUST NOT 混入客户档案导入批次（biz_type 判别）。
func Test_GetImportBatchList_ExcludesMemberImportBatches(t *testing.T) {
	setupBarberTestDB(t)

	storedBatches := []models.BarberImportBatch{
		{
			BatchNo:    "IMP20260101000001",
			FileName:   "stored.csv",
			FileHash:   strings.Repeat("a", 64),
			TotalRows:  1,
			Status:     models.ImportStatusPreview,
			BizType:    models.ImportBizTypeStoredValue,
			OperatorID: 1,
		},
		{
			BatchNo:    "IMP20260101000002",
			FileName:   "member.xlsx",
			FileHash:   strings.Repeat("b", 64),
			TotalRows:  1,
			Status:     models.ImportStatusPreview,
			BizType:    models.ImportBizTypeMember,
			OperatorID: 1,
		},
	}
	for i := range storedBatches {
		if err := database.DB.Create(&storedBatches[i]).Error; err != nil {
			t.Fatalf("造批次失败: %v", err)
		}
	}

	list, total, err := GetImportBatchList(1, 10, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("列表只应含 1 个存量储值导入批次，实际 total=%d len=%d", total, len(list))
	}
	if list[0].BatchNo != "IMP20260101000001" {
		t.Fatalf("列表只应含存量储值导入批次，实际 %q", list[0].BatchNo)
	}
	if list[0].BizType != models.ImportBizTypeStoredValue {
		t.Fatalf("返回批次的 biz_type 应为 0，实际 %d", list[0].BizType)
	}
}

// Test_GetImportBatchDetail 批次详情含逐行结果。
func Test_GetImportBatchDetail(t *testing.T) {
	setupBarberTestDB(t)

	preview, _ := UploadImportFile("import.csv", buildCSV(
		"13801400001,王家,50000,0,,",
		"bad,错误行,0,0,,",
	), 1)

	detail, err := GetImportBatchDetail(preview.Batch.ID)
	if err != nil {
		t.Fatalf("查询详情失败: %v", err)
	}
	if len(detail.Rows) != 2 {
		t.Fatalf("详情应含 2 行，实际 %d", len(detail.Rows))
	}
	if detail.Batch.FileName != "import.csv" || detail.Batch.FileHash == "" {
		t.Fatal("批次记录 MUST 含文件名与文件哈希")
	}

	if _, err := GetImportBatchDetail(9999); err != ErrImportBatchNotFound {
		t.Fatalf("不存在的批次应返回 ErrImportBatchNotFound，实际 %v", err)
	}
}
