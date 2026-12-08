package services

import (
	"base-backend/database"
	"base-backend/models"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// buildServiceItemCSV 按列清单造服务项目导入 CSV（UTF-8 BOM + 表头 + 数据行）。
func buildServiceItemCSV(rows ...string) []byte {
	columns := GetServiceItemBatchColumns()
	headers := make([]string, 0, len(columns))
	for _, col := range columns {
		headers = append(headers, col.Header)
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	buf.WriteString(strings.Join(headers, ",") + "\n")
	for _, r := range rows {
		buf.WriteString(r + "\n")
	}
	return buf.Bytes()
}

// seedServiceItemForImport 造一个库中已有服务项目（模拟同名命中）。
func seedServiceItemForImport(t *testing.T, name, category string, priceCents int64, minutes int) models.BarberServiceItem {
	t.Helper()
	item := models.BarberServiceItem{
		Name: name, Category: category, PriceCents: priceCents,
		DurationMinutes: minutes, Status: models.ServiceItemStatusOn,
	}
	if err := database.DB.Create(&item).Error; err != nil {
		t.Fatalf("造服务项目失败: %v", err)
	}
	return item
}

// findServiceItemPreviewRow 按行号取逐行结果。
func findServiceItemPreviewRow(t *testing.T, rows []models.BarberImportRow, rowNo int) models.BarberImportRow {
	t.Helper()
	for _, row := range rows {
		if row.RowNo == rowNo {
			return row
		}
	}
	t.Fatalf("逐行结果中没有第 %d 行（共 %d 行）", rowNo, len(rows))
	return models.BarberImportRow{}
}

// countServiceItems 统计服务项目行数（预览不写入的断言依据）。
func countServiceItems(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := database.DB.Model(&models.BarberServiceItem{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// ==================== 预览核心（3.2）====================

// Test_ServiceItemBatchPreview_RowFailureDoesNotRejectRequest
// 场景「行级失败不构成请求级 400」：5 行 → 成功 2 / 失败 3，逐行回显 row_no 与 error_msg。
func Test_ServiceItemBatchPreview_RowFailureDoesNotRejectRequest(t *testing.T) {
	setupBarberTestDB(t)
	target := seedServiceItemForImport(t, "男士精剪", "剪发", 6800, 45)

	data := buildServiceItemCSV(
		"男士精剪,剪发,75.00,45,上架,1",  // 可更新
		",剪发,58.00,30,上架,2",      // 失败：项目名称不能为空
		"全新项目,剪发,58.00,30,上架,3",  // 可新建
		"负价项目,剪发,-1,30,上架,4",     // 失败：价格非负数且最多两位小数
		"半天项目,剪发,38.00,1.5,上架,5", // 失败：时长必须为整数
	)
	preview, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("行级失败 MUST NOT 让预览返回错误，实际 %v", err)
	}
	if preview == nil || preview.Batch.ID == 0 {
		t.Fatal("行级失败时 MUST 返回预览与已落库的批次")
	}
	if preview.Batch.BizType != models.ImportBizTypeServiceItem {
		t.Fatalf("批次 biz_type 应为 2，实际 %d", preview.Batch.BizType)
	}
	if preview.Batch.Status != models.ImportStatusPreview {
		t.Fatalf("批次状态应为预览，实际 %d", preview.Batch.Status)
	}
	if preview.Batch.TotalRows != 5 || len(preview.Rows) != 5 {
		t.Fatalf("应为 5 行，实际 total=%d len=%d", preview.Batch.TotalRows, len(preview.Rows))
	}
	if preview.Batch.SuccessRows != 2 || preview.Batch.FailedRows != 3 {
		t.Fatalf("成功/失败计数应为 2/3，实际 %d/%d", preview.Batch.SuccessRows, preview.Batch.FailedRows)
	}

	cases := []struct {
		rowNo  int
		result int
		msg    string
	}{
		{1, models.ImportRowResultPending, ""},
		{2, models.ImportRowResultFailed, "项目名称不能为空"},
		{3, models.ImportRowResultPending, ""},
		{4, models.ImportRowResultFailed, "价格必须为非负且最多两位小数"},
		{5, models.ImportRowResultFailed, "时长必须为整数"},
	}
	for _, c := range cases {
		row := findServiceItemPreviewRow(t, preview.Rows, c.rowNo)
		if row.RowNo != c.rowNo {
			t.Errorf("第 %d 行回显 row_no = %d", c.rowNo, row.RowNo)
		}
		if row.Result != c.result || row.ErrorMsg != c.msg {
			t.Errorf("第 %d 行 result=%d msg=%q，期望 %d/%q", c.rowNo, row.Result, row.ErrorMsg, c.result, c.msg)
		}
	}

	// 可更新行记下库内目标 id 且价格换算正确；空名行 MUST 不写项目字段。
	updatable := findServiceItemPreviewRow(t, preview.Rows, 1)
	if updatable.AccountID != target.ID {
		t.Fatalf("可更新行应记下目标 id %d，实际 %d", target.ID, updatable.AccountID)
	}
	if updatable.ItemPriceCents != 7500 {
		t.Fatalf("75.00 元应换算为 7500 分，实际 %d", updatable.ItemPriceCents)
	}
	if updatable.Phone != "" {
		t.Fatalf("服务项目行 phone  MUST 为空串，实际 %q", updatable.Phone)
	}
}

// Test_ServiceItemBatchPreview_DuplicateNames
// 场景「文件内重复取最后一行 + 库中同名多条判失败」。
func Test_ServiceItemBatchPreview_DuplicateNames(t *testing.T) {
	setupBarberTestDB(t)
	seedServiceItemForImport(t, "重名项目", "剪发", 4800, 30)
	seedServiceItemForImport(t, "重名项目", "剪发", 5800, 40)

	data := buildServiceItemCSV(
		"文件内重复,剪发,38.00,30,上架,1", // 早先行 → 跳过
		"重名项目,剪发,48.00,30,上架,2",  // 库中多条 → 失败
		"文件内重复,造型,58.00,40,上架,3", // 最后一行 → 可导入
	)
	preview, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}

	first := findServiceItemPreviewRow(t, preview.Rows, 1)
	if first.Result != models.ImportRowResultSkipped || first.ErrorMsg != "项目名称在文件内重复，采用最后一行" {
		t.Fatalf("第 1 行应为跳过「文件内重复」，实际 result=%d msg=%q", first.Result, first.ErrorMsg)
	}
	second := findServiceItemPreviewRow(t, preview.Rows, 2)
	if second.Result != models.ImportRowResultFailed || second.ErrorMsg != "项目名称存在多条，无法确定更新目标" {
		t.Fatalf("第 2 行应为失败「库中多条」，实际 result=%d msg=%q", second.Result, second.ErrorMsg)
	}
	third := findServiceItemPreviewRow(t, preview.Rows, 3)
	if third.Result != models.ImportRowResultPending {
		t.Fatalf("第 3 行（最后一行）应为可导入，实际 result=%d msg=%q", third.Result, third.ErrorMsg)
	}
	if third.ItemCategory != "造型" || third.ItemPriceCents != 5800 || third.ItemDurationMinutes != 40 {
		t.Fatalf("最后一行应参与判定并落库，实际 %q/%d/%d", third.ItemCategory, third.ItemPriceCents, third.ItemDurationMinutes)
	}
	if preview.Batch.SuccessRows != 1 || preview.Batch.SkippedRows != 1 || preview.Batch.FailedRows != 1 {
		t.Fatalf("成功/跳过/失败计数应为 1/1/1，实际 %d/%d/%d",
			preview.Batch.SuccessRows, preview.Batch.SkippedRows, preview.Batch.FailedRows)
	}
}

// Test_ServiceItemBatchPreview_PriceDecimalExact
// 场景「价格十进制精确换算」：68.00 → 6800 分、68.05 → 6805 分（MUST NOT 用 float64）。
func Test_ServiceItemBatchPreview_PriceDecimalExact(t *testing.T) {
	setupBarberTestDB(t)

	data := buildServiceItemCSV(
		"六十八元,剪发,68.00,30,上架,1",
		"六十八元零五,剪发,68.05,30,上架,2",
	)
	preview, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if got := findServiceItemPreviewRow(t, preview.Rows, 1).ItemPriceCents; got != 6800 {
		t.Fatalf("68.00 元应为 6800 分，实际 %d", got)
	}
	if got := findServiceItemPreviewRow(t, preview.Rows, 2).ItemPriceCents; got != 6805 {
		t.Fatalf("68.05 元应为 6805 分（浮点乘法会得 6804），实际 %d", got)
	}
}

// Test_ServiceItemBatchPreview_WritesNoServiceItem
// 场景「预览不写服务项目」：预览前后服务项目表行数不变。
func Test_ServiceItemBatchPreview_WritesNoServiceItem(t *testing.T) {
	setupBarberTestDB(t)
	before := countServiceItems(t)

	data := buildServiceItemCSV(
		"新项目A,剪发,58.00,30,上架,1",
		"新项目B,烫染,158.00,60,上架,2",
	)
	preview, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if preview.Batch.SuccessRows != 2 {
		t.Fatalf("应有两个可导入行，实际 %d", preview.Batch.SuccessRows)
	}
	if got := countServiceItems(t); got != before {
		t.Fatalf("预览 MUST NOT 新建/更新服务项目：前 %d 后 %d", before, got)
	}
}

// ==================== 请求级边界与幂等（3.3）====================

// Test_ServiceItemBatchPreview_RejectsRequestLevelErrors
// 场景「请求级边界被拒」：1001 行 / >10MB / .txt 三类分别给出固定文案。
func Test_ServiceItemBatchPreview_RejectsRequestLevelErrors(t *testing.T) {
	setupBarberTestDB(t)

	// 1001 行
	rows := make([]string, 0, models.ImportMaxRows+1)
	for i := 0; i <= models.ImportMaxRows; i++ {
		rows = append(rows, fmt.Sprintf("项目%d,剪发,38.00,30,上架,%d", i, i+1))
	}
	_, err := PreviewServiceItemImport("service_items.csv", buildServiceItemCSV(rows...), 1)
	if err == nil || !strings.Contains(err.Error(), "单次导入不能超过 1000 行") {
		t.Fatalf("超过 1000 行 MUST 被拒且提示行数上限，实际 %v", err)
	}

	// 超过 10MB
	oversize := bytes.Repeat([]byte("a"), MaxImportFileBytes+1)
	_, err = PreviewServiceItemImport("service_items.csv", oversize, 1)
	if err == nil || !strings.Contains(err.Error(), "上传文件过大") {
		t.Fatalf("超过 10MB 的文件 MUST 被拒，实际 %v", err)
	}

	// 非 Excel/CSV
	_, err = PreviewServiceItemImport("service_items.txt", buildServiceItemCSV("项目,剪发,38.00,30,上架,1"), 1)
	if err == nil || !strings.Contains(err.Error(), "仅支持 Excel 或 CSV 文件") {
		t.Fatalf(".txt 文件 MUST 被拒，实际 %v", err)
	}
}

// Test_ServiceItemBatchPreview_SameFileReusesPreviewBatch
// 场景「同文件哈希幂等」：预览态复用同一批次；置为已确认后再传被拒且不新建批次。
func Test_ServiceItemBatchPreview_SameFileReusesPreviewBatch(t *testing.T) {
	setupBarberTestDB(t)

	data := buildServiceItemCSV(
		"项目A,剪发,38.00,30,上架,1",
		"项目B,烫染,158.00,60,上架,2",
	)
	first, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("首次预览失败: %v", err)
	}
	second, err := PreviewServiceItemImport("service_items.csv", data, 1)
	if err != nil {
		t.Fatalf("同文件重复预览 MUST 复用既有批次而不是报错，实际 %v", err)
	}
	if second.Batch.ID != first.Batch.ID || second.Batch.BatchNo != first.Batch.BatchNo {
		t.Fatalf("复用应返回同一批次：首次 %d/%q，再次 %d/%q",
			first.Batch.ID, first.Batch.BatchNo, second.Batch.ID, second.Batch.BatchNo)
	}
	if second.Batch.TotalRows != first.Batch.TotalRows ||
		second.Batch.SuccessRows != first.Batch.SuccessRows ||
		second.Batch.FailedRows != first.Batch.FailedRows ||
		second.Batch.SkippedRows != first.Batch.SkippedRows {
		t.Fatalf("复用计数 MUST 与首次一致：首次 %+v，再次 %+v", first.Batch, second.Batch)
	}
	if len(second.Rows) != len(first.Rows) {
		t.Fatalf("复用行数 MUST 与首次一致：首次 %d，再次 %d", len(first.Rows), len(second.Rows))
	}

	var batchCount int64
	if err := database.DB.Model(&models.BarberImportBatch{}).Count(&batchCount).Error; err != nil {
		t.Fatalf("统计批次失败: %v", err)
	}
	if batchCount != 1 {
		t.Fatalf("同文件复用 MUST NOT 新建批次，实际 %d 条", batchCount)
	}
	var storedRowCount int64
	if err := database.DB.Model(&models.BarberImportRow{}).
		Where("batch_id = ?", first.Batch.ID).Count(&storedRowCount).Error; err != nil {
		t.Fatalf("统计批次行失败: %v", err)
	}
	if int(storedRowCount) != len(first.Rows) {
		t.Fatalf("复用 MUST NOT 重复写行：批次内 %d 行，首次 %d 行", storedRowCount, len(first.Rows))
	}

	// 置为已确认后同文件再传 → 拒绝（本批尚未实现确认服务，直接改状态模拟）。
	if err := database.DB.Model(&models.BarberImportBatch{}).Where("id = ?", first.Batch.ID).
		Update("status", models.ImportStatusConfirmed).Error; err != nil {
		t.Fatalf("置为已确认失败: %v", err)
	}
	_, err = PreviewServiceItemImport("service_items.csv", data, 1)
	if err == nil || !strings.Contains(err.Error(), "该文件已导入过") {
		t.Fatalf("已确认批次的同文件再上传 MUST 被拒「该文件已导入过」，实际 %v", err)
	}
	if err := database.DB.Model(&models.BarberImportBatch{}).Count(&batchCount).Error; err != nil {
		t.Fatalf("统计批次失败: %v", err)
	}
	if batchCount != 1 {
		t.Fatalf("被拒时 MUST NOT 新建批次，实际 %d 条", batchCount)
	}
}

// 确保 xlsx 路径也被覆盖：模板表头行数与列定义一致（避免 xlsx 解析误跳表头）。
func Test_ServiceItemBatchPreview_AcceptsXlsx(t *testing.T) {
	setupBarberTestDB(t)

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for i, col := range GetServiceItemBatchColumns() {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, col.Header)
	}
	for i, v := range []interface{}{"精剪项目", "剪发", "68.05", "45", "上架", "1"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("生成 xlsx 失败: %v", err)
	}

	preview, err := PreviewServiceItemImport("service_items.xlsx", buf.Bytes(), 1)
	if err != nil {
		t.Fatalf("xlsx 预览失败: %v", err)
	}
	if preview.Batch.TotalRows != 1 {
		t.Fatalf("xlsx 应解析出 1 行（表头 MUST 被跳过），实际 %d", preview.Batch.TotalRows)
	}
	if got := findServiceItemPreviewRow(t, preview.Rows, 1); got.ItemPriceCents != 6805 {
		t.Fatalf("xlsx 68.05 元应为 6805 分，实际 %d", got.ItemPriceCents)
	}
}

// ==================== 确认导入（4.1）====================

// Test_ServiceItemBatchConfirm_CreatesAndUpdatesBy_Name 1 新建 + 1 改价，六列与目标行正确。
func Test_ServiceItemBatchConfirm_CreatesAndUpdatesBy_Name(t *testing.T) {
	setupBarberTestDB(t)
	target := seedServiceItemForImport(t, "男士精剪", "剪发", 6800, 45)

	data := buildServiceItemCSV(
		"男士精剪,剪发,75.00,50,下架,9",
		"全新项目,造型,58.00,30,上架,3",
	)
	preview, err := PreviewServiceItemImport("confirm.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if preview.Batch.SuccessRows != 2 {
		t.Fatalf("预览应 2 行可导入，实际 success=%d rows=%+v", preview.Batch.SuccessRows, preview.Rows)
	}

	confirmed, err := ConfirmServiceItemImport(preview.Batch.ID, 1)
	if err != nil {
		t.Fatalf("确认导入失败: %v", err)
	}
	if confirmed.Batch.Status != models.ImportStatusConfirmed {
		t.Fatalf("批次状态应为已确认，实际 %d", confirmed.Batch.Status)
	}

	var updated models.BarberServiceItem
	if err := database.DB.First(&updated, target.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Name != "男士精剪" || updated.Category != "剪发" || updated.PriceCents != 7500 ||
		updated.DurationMinutes != 50 || updated.Status != models.ServiceItemStatusOff || updated.Sort != 9 {
		t.Fatalf("同名行应整行更新，实际 %+v", updated)
	}

	var created models.BarberServiceItem
	if err := database.DB.Where("name = ?", "全新项目").First(&created).Error; err != nil {
		t.Fatalf("新项目未创建: %v", err)
	}
	if created.Category != "造型" || created.PriceCents != 5800 || created.DurationMinutes != 30 ||
		created.Status != models.ServiceItemStatusOn || created.Sort != 3 {
		t.Fatalf("新项目字段不符，实际 %+v", created)
	}
	if got := countServiceItems(t); got != 2 {
		t.Fatalf("确认后服务项目应为 2 条，实际 %d", got)
	}
}

// Test_ServiceItemBatchConfirm_EmptyColumnsKeepOriginal 四列留空只改价，原值保持不变。
func Test_ServiceItemBatchConfirm_EmptyColumnsKeepOriginal(t *testing.T) {
	setupBarberTestDB(t)
	target := seedServiceItemForImport(t, "女士剪发", "剪发", 9800, 60)
	if err := database.DB.Model(&models.BarberServiceItem{}).Where("id = ?", target.ID).
		Updates(map[string]interface{}{"status": models.ServiceItemStatusOff, "sort": 7}).Error; err != nil {
		t.Fatal(err)
	}

	// 分类 / 时长 / 状态 / 排序全部留空，只填名称与价格（名称已存在即更新价格）。
	data := buildServiceItemCSV("女士剪发,,128.00,,,")
	preview, err := PreviewServiceItemImport("empty-cols.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmServiceItemImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("确认失败: %v", err)
	}

	var got models.BarberServiceItem
	if err := database.DB.First(&got, target.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.PriceCents != 12800 {
		t.Fatalf("价格应更新为 12800，实际 %d", got.PriceCents)
	}
	if got.Category != "剪发" || got.DurationMinutes != 60 || got.Status != models.ServiceItemStatusOff || got.Sort != 7 {
		t.Fatalf("留空列应保持原值，实际 %+v", got)
	}
	if n := countServiceItems(t); n != 1 {
		t.Fatalf("只改价不应新增行，实际 %d 条", n)
	}
}

// Test_ServiceItemBatchConfirm_SkipsFailedAndSkippedRows 失败行与文件内重复的跳过行都不写入。
func Test_ServiceItemBatchConfirm_SkipsFailedAndSkippedRows(t *testing.T) {
	setupBarberTestDB(t)
	seedServiceItemForImport(t, "男士精剪", "剪发", 6800, 45)

	data := buildServiceItemCSV(
		"改价项目,剪发,20.00,30,上架,1",
		",剪发,58.00,30,上架,2",     // 失败：名称为空
		"改价项目,剪发,66.00,30,上架,3", // 文件内重复：前一行跳过、本行生效
		"负价项目,剪发,-1,30,上架,4",    // 失败：价格非法
	)
	preview, err := PreviewServiceItemImport("skip.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmServiceItemImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("确认失败: %v", err)
	}

	var created models.BarberServiceItem
	if err := database.DB.Where("name = ?", "改价项目").First(&created).Error; err != nil {
		t.Fatalf("有效行未写入: %v", err)
	}
	if created.PriceCents != 6600 {
		t.Fatalf("文件内重复应取最后一行 66.00，实际 %d", created.PriceCents)
	}
	var failedCount int64
	if err := database.DB.Model(&models.BarberServiceItem{}).
		Where("name IN ?", []string{"负价项目"}).Count(&failedCount).Error; err != nil {
		t.Fatal(err)
	}
	if failedCount != 0 {
		t.Fatalf("失败行 MUST NOT 写入，实际存在 %d 条", failedCount)
	}
	if n := countServiceItems(t); n != 2 {
		t.Fatalf("应只有默认项目 + 改价项目 2 条，实际 %d", n)
	}
}

// Test_ServiceItemBatchConfirm_BatchNotFoundAndDuplicateConfirm 批次不存在与重复确认都报错。
func Test_ServiceItemBatchConfirm_BatchNotFoundAndDuplicateConfirm(t *testing.T) {
	setupBarberTestDB(t)

	if _, err := ConfirmServiceItemImport(999, 1); err != ErrImportBatchNotFound {
		t.Fatalf("批次不存在应返回 ErrImportBatchNotFound，实际 %v", err)
	}

	data := buildServiceItemCSV("一次性项目,剪发,30.00,20,上架,1")
	preview, err := PreviewServiceItemImport("once.csv", data, 1)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if _, err := ConfirmServiceItemImport(preview.Batch.ID, 1); err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}
	_, err = ConfirmServiceItemImport(preview.Batch.ID, 1)
	if err == nil || !strings.Contains(err.Error(), "已确认") {
		t.Fatalf("重复确认应报「该批次已确认导入」，实际 %v", err)
	}
	if n := countServiceItems(t); n != 1 {
		t.Fatalf("重复确认 MUST NOT 再写，实际 %d 条", n)
	}
}
