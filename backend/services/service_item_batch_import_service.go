// 服务项目批量导入：上传预览（逐行判定）。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束（design D3 / D4 / D5 / D6）：
//   - 复用 barber_import_batches / barber_import_rows，以 biz_type = 2 判别；
//   - 逐行判定顺序固定 raw 判空 → TrimSpace → 文件内重复取最后一行 →
//     库内同名计数（一次 IN 查询，MUST NOT 逐行 SELECT）→ 字段校验；
//   - 价格(元) 用十进制字符串精确 ×100 换算成分，MUST NOT 用 float64；
//   - 预览只写批次与行，MUST NOT 新建或更新服务项目；
//   - 行级失败 MUST NOT 返回请求级错误（那会让 controller 吐 400）。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 行级原因文案（三条为 spec 逐字要求，其余为本实现自定义原因）。
const (
	serviceItemMsgNameEmpty     = "项目名称不能为空"
	serviceItemMsgNameTooLong   = "项目名称不能超过 50 字"
	serviceItemMsgCategoryLong  = "分类不能超过 20 字"
	serviceItemMsgPriceInvalid  = "价格必须为非负且最多两位小数"
	serviceItemMsgDurationInt   = "时长必须为整数"
	serviceItemMsgStatusInvalid = "状态取值应为 上架 / 下架 / 1 / 0"
	serviceItemMsgSortInt       = "排序必须为整数"
	serviceItemMsgFileDuplicate = "项目名称在文件内重复，采用最后一行"
	serviceItemMsgDBAmbiguous   = "项目名称存在多条，无法确定更新目标"
)

// 字段约束（与 spec / design D4 一致，集中定义避免魔法数）。
const (
	serviceItemMaxNameRunes     = 50
	serviceItemMaxCategoryRunes = 20
)

// serviceItemBlank 留空哨兵：状态 / 时长 / 排序在文件中留空时写 -1，
// 使确认阶段能区分「文件未填」（保持原值 / 新建取默认）与「文件填了 0」（下架 / 零时长 / 排最前）。
// 三类字段合法值均 >= 0，故 -1 不会与真实取值冲突。
const serviceItemBlank = -1

// ServiceItemRawImportRow 服务项目导入的原始行（未校验）。
type ServiceItemRawImportRow struct {
	RowNo    int
	Name     string // raw（未 TrimSpace）
	Category string
	Price    string // 元，最多两位小数
	Duration string
	Status   string
	Sort     string
}

// ParseServiceItemFile 内存解析服务项目上传文件（xlsx 走 excelize、csv 走标准库）。
//
// MUST NOT 落磁盘；非 Excel/CSV 一律拒绝；超体积与超行数按请求级错误返回。
// 空行与以 # 开头的说明行跳过；第一条非注释行若为表头则跳过（按表头文案定位列）。
func ParseServiceItemFile(fileName string, data []byte) ([]ServiceItemRawImportRow, error) {
	if len(data) == 0 {
		return nil, errors.New("上传文件为空")
	}
	if len(data) > MaxImportFileBytes {
		return nil, errors.New("上传文件过大（上限 10MB）")
	}

	ext := strings.ToLower(filepath.Ext(fileName))
	var records [][]string
	var err error
	switch ext {
	case ".csv":
		records, err = parseCSVRecords(data)
	case ".xlsx", ".xls":
		records, err = parseExcelRecords(data)
	default:
		return nil, errors.New("仅支持 Excel 或 CSV 文件")
	}
	if err != nil {
		return nil, err
	}

	columns := GetServiceItemBatchColumns()
	colIndex := defaultServiceItemColumnIndex(columns)

	rows := make([]ServiceItemRawImportRow, 0, len(records))
	rowNo := 0
	headerSkipped := false
	for _, rec := range records {
		if isBlankOrCommentServiceItemRecord(rec) {
			continue
		}
		if !headerSkipped {
			headerSkipped = true
			if idx, ok := matchServiceItemHeaderIndex(rec, columns); ok {
				colIndex = idx
				continue // 表头行：跳过
			}
		}
		rowNo++
		rows = append(rows, toServiceItemRawRow(rowNo, rec, colIndex))
	}

	if len(rows) > models.ImportMaxRows {
		return nil, fmt.Errorf("单次导入不能超过 %d 行", models.ImportMaxRows)
	}
	return rows, nil
}

// isBlankOrCommentServiceItemRecord 区分「空行 / # 说明行」与「项目名为空的数据行」。
//
// 不能复用 isBlankOrCommentRecord：后者把首列为空即当空行跳过，而服务项目导入
// MUST 把首列留空的行判为「项目名称不能为空」的失败行（design D5 第一步）。
func isBlankOrCommentServiceItemRecord(rec []string) bool {
	if len(rec) == 0 {
		return true
	}
	if strings.HasPrefix(strings.TrimSpace(rec[0]), "#") {
		return true
	}
	for _, cell := range rec {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// defaultServiceItemColumnIndex 按列清单顺序返回「列键 → 列下标」。
func defaultServiceItemColumnIndex(columns []ServiceItemColumn) map[string]int {
	idx := make(map[string]int, len(columns))
	for i, col := range columns {
		idx[col.Key] = i
	}
	return idx
}

// matchServiceItemHeaderIndex 首行表头匹配：6 列文案逐列一致时返回按文案定位的下标。
// 返回 false 表示该行不是本模板表头（按固定列顺序解析该行为数据行）。
func matchServiceItemHeaderIndex(rec []string, columns []ServiceItemColumn) (map[string]int, bool) {
	if len(rec) < len(columns) {
		return nil, false
	}
	idx := make(map[string]int, len(columns))
	for i, col := range columns {
		if strings.TrimSpace(rec[i]) != col.Header {
			return nil, false
		}
		idx[col.Key] = i
	}
	return idx, true
}

// toServiceItemRawRow 按列下标取一行的 6 个字段值。
func toServiceItemRawRow(rowNo int, rec []string, colIndex map[string]int) ServiceItemRawImportRow {
	get := func(key string) string {
		i, ok := colIndex[key]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	return ServiceItemRawImportRow{
		RowNo:    rowNo,
		Name:     get(ServiceItemColName),
		Category: get(ServiceItemColCategory),
		Price:    get(ServiceItemColPrice),
		Duration: get(ServiceItemColDuration),
		Status:   get(ServiceItemColStatus),
		Sort:     get(ServiceItemColSort),
	}
}

// PreviewServiceItemImport 上传预览：写批次（biz_type = 2、预览态）与逐行结果，
// MUST NOT 新建或更新服务项目。
//
// 行级失败与跳过 MUST NOT 让本函数返回错误。
func PreviewServiceItemImport(fileName string, data []byte, operatorID uint) (*ImportPreview, error) {
	rawRows, err := ParseServiceItemFile(fileName, data)
	if err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, errors.New("导入文件没有数据行")
	}

	sum := sha256.Sum256(data)
	fileHash := hex.EncodeToString(sum[:])

	// 文件级幂等（同 biz_type + 同文件哈希）：预览态复用、已确认拒绝。
	reused, err := findReusableServiceItemImportPreview(fileHash)
	if err != nil {
		return nil, err
	}
	if reused != nil {
		return reused, nil
	}

	// 文件内同一项目名称（TrimSpace 后）重复时只采用最后一行；空名不参与判重。
	lastRowNoByName := make(map[string]int, len(rawRows))
	for _, r := range rawRows {
		if name := strings.TrimSpace(r.Name); name != "" {
			lastRowNoByName[name] = r.RowNo
		}
	}
	names := make([]string, 0, len(lastRowNoByName))
	for name := range lastRowNoByName {
		names = append(names, name)
	}

	var batch models.BarberImportBatch
	var rows []models.BarberImportRow

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// 库内同名计数：一次 IN 查询批量取全部候选，MUST NOT 逐行 SELECT。
		nameCounts, targetIDs, err := loadExistingServiceItemNames(tx, names)
		if err != nil {
			return err
		}

		now := time.Now()
		batchNo, err := nextSerialNo(tx, "barber_import_batches", "batch_no", utils.SerialPrefixImport, now)
		if err != nil {
			return err
		}

		batch = models.BarberImportBatch{
			BatchNo:       batchNo,
			FileName:      fileName,
			FileHash:      fileHash,
			TotalRows:     len(rawRows),
			BizType:       models.ImportBizTypeServiceItem,
			Status:        models.ImportStatusPreview,
			OverwriteMode: models.ImportOverwriteOverwrite, // 可新建也可更新
			OperatorID:    operatorID,
		}
		if err := tx.Create(&batch).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.New("该文件已导入过")
			}
			return err
		}

		for _, raw := range rawRows {
			row := validateServiceItemImportRow(raw, nameCounts, targetIDs, lastRowNoByName)
			// Phone 写空串满足 not null；服务项目无手机号语义，MUST NOT 写项目名称。
			row.Phone = ""
			row.BatchID = batch.ID
			row.BatchNo = batch.BatchNo
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			rows = append(rows, row)
		}

		return recountBatch(tx, &batch, rows)
	})
	if err != nil {
		return nil, err
	}

	return &ImportPreview{Batch: batch, Rows: rows}, nil
}

// findReusableServiceItemImportPreview 按文件哈希查同 biz_type 的既有批次。
//   - 未命中：(nil, nil)
//   - 命中且预览态：返回既有批次与行（幂等复用，不改动行数据）
//   - 命中且已确认/已回滚：「该文件已导入过」
func findReusableServiceItemImportPreview(fileHash string) (*ImportPreview, error) {
	var existing models.BarberImportBatch
	err := database.DB.Where("file_hash = ? AND biz_type = ?", fileHash, models.ImportBizTypeServiceItem).
		First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if existing.Status != models.ImportStatusPreview {
		return nil, errors.New("该文件已导入过")
	}

	var rows []models.BarberImportRow
	if err := database.DB.Where("batch_id = ?", existing.ID).Order("row_no ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return &ImportPreview{Batch: existing, Rows: rows}, nil
}

// loadExistingServiceItemNames 一次 IN 查询返回「项目名称 → 命中条数」与「项目名称 → 唯一行 id」。
// 同名多条时 id 取最后一条，但计数 > 1 的行会判失败，不会用这个 id。
func loadExistingServiceItemNames(tx *gorm.DB, names []string) (map[string]int, map[string]uint, error) {
	counts := make(map[string]int, len(names))
	ids := make(map[string]uint, len(names))
	if len(names) == 0 {
		return counts, ids, nil
	}
	var items []models.BarberServiceItem
	if err := tx.Where("name IN ?", names).Find(&items).Error; err != nil {
		return nil, nil, err
	}
	for _, it := range items {
		counts[it.Name]++
		ids[it.Name] = it.ID
	}
	return counts, ids, nil
}

// validateServiceItemImportRow 逐行判定，顺序固定：
// raw 判空 → TrimSpace → 文件内重复取最后一行 → 库内同名计数 → 字段校验。
func validateServiceItemImportRow(raw ServiceItemRawImportRow, nameCounts map[string]int,
	targetIDs map[string]uint, lastRowNoByName map[string]int) models.BarberImportRow {

	row := models.BarberImportRow{
		RowNo:  raw.RowNo,
		Result: models.ImportRowResultPending,
	}

	// 1. raw 判空
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgNameEmpty
		return row
	}

	// 2. TrimSpace（后续字段与查重共用同一组值）
	category := strings.TrimSpace(raw.Category)
	price := strings.TrimSpace(raw.Price)
	duration := strings.TrimSpace(raw.Duration)
	status := strings.TrimSpace(raw.Status)
	sortText := strings.TrimSpace(raw.Sort)

	// 3. 文件内重复：早先行跳过，最后一行参与后续判定。
	if lastRowNoByName[name] != raw.RowNo {
		row.Result = models.ImportRowResultSkipped
		row.ErrorMsg = serviceItemMsgFileDuplicate
		return row
	}

	// 4. 库内同名计数（0 可新建 / 1 可更新并记目标 id / >1 判失败）
	switch nameCounts[name] {
	case 0:
		// 可新建
	case 1:
		// 复用 AccountID 列记下库内唯一目标 id，供确认阶段更新（服务项目无账户语义）。
		row.AccountID = targetIDs[name]
	default:
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgDBAmbiguous
		return row
	}

	// 5. 字段校验
	if len([]rune(name)) > serviceItemMaxNameRunes {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgNameTooLong
		return row
	}
	if len([]rune(category)) > serviceItemMaxCategoryRunes {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgCategoryLong
		return row
	}
	priceCents, ok := parseServiceItemPriceToCents(price)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgPriceInvalid
		return row
	}
	minutes, ok := parseServiceItemNonNegativeInt(duration, serviceItemBlank)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgDurationInt
		return row
	}
	itemStatus, ok := parseServiceItemStatus(status)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgStatusInvalid
		return row
	}
	sortValue, ok := parseServiceItemNonNegativeInt(sortText, serviceItemBlank)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = serviceItemMsgSortInt
		return row
	}

	row.ItemName = name
	row.ItemCategory = category
	row.ItemPriceCents = priceCents
	row.ItemDurationMinutes = minutes
	row.ItemStatus = itemStatus
	row.ItemSort = sortValue
	return row
}

// parseServiceItemPriceToCents 价格(元) → 整数分，按十进制字符串精确换算。
//
// 68.00 → 6800、68.05 → 6805；MUST NOT 用 float64*100（68.05 会变 6804）。
// 空值、负号、多于两位小数、非数字一律判失败（≥0 且最多两位小数）。
func parseServiceItemPriceToCents(s string) (int64, bool) {
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, false
	}
	intPart := parts[0]
	if intPart == "" {
		return 0, false
	}
	for _, r := range intPart {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
		if len(fracPart) > 2 {
			return 0, false
		}
		for _, r := range fracPart {
			if r < '0' || r > '9' {
				return 0, false
			}
		}
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}
	yuan, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, false
	}
	frac, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return 0, false
	}
	return yuan*100 + frac, true
}

// parseServiceItemNonNegativeInt 时长 / 排序解析：留空返回 blank 哨兵，否则 MUST 为非负整数。
func parseServiceItemNonNegativeInt(s string, blank int) (int, bool) {
	if s == "" {
		return blank, true
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseServiceItemStatus 状态解析：留空返回哨兵（确认阶段保持原值 / 新建默认上架）。
func parseServiceItemStatus(s string) (int, bool) {
	switch s {
	case "":
		return serviceItemBlank, true
	case "上架", "1":
		return models.ServiceItemStatusOn, true
	case "下架", "0":
		return models.ServiceItemStatusOff, true
	default:
		return 0, false
	}
}

// ==================== 确认导入 ====================

// ConfirmServiceItemImport 确认服务项目导入批次：单事务，只处理 Pending 行。
//
//   - 库内 0 匹配 → 新建：项目名称 / 价格取文件值，分类 / 时长 / 状态 / 排序留空取默认（状态默认上架、排序默认 0）；
//   - 库内 1 匹配 → 只更新文件中填写的列，项目名称与价格必更新；
//   - 失败行与跳过行 MUST NOT 写入；MUST NOT 触碰 barber_order_items。
func ConfirmServiceItemImport(batchID, operatorID uint) (*ImportPreview, error) {
	var batch models.BarberImportBatch
	var rows []models.BarberImportRow

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&batch, batchID).Error; err != nil {
			return ErrImportBatchNotFound
		}
		// 会员导入入口 MUST NOT 操作服务项目批次，反之亦然。
		if batch.BizType != models.ImportBizTypeServiceItem {
			return ErrImportBatchNotFound
		}
		if batch.Status == models.ImportStatusConfirmed {
			return errors.New("该批次已确认导入")
		}
		if batch.Status == models.ImportStatusRolledBack {
			return errors.New("该批次已回滚")
		}

		if err := tx.Where("batch_id = ?", batch.ID).Order("row_no ASC").Find(&rows).Error; err != nil {
			return err
		}

		// 二次查重：预览之后可能有其他入口建了同名项目，确认时以当前库为准重新计数。
		pendingNames := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.Result == models.ImportRowResultPending {
				pendingNames = append(pendingNames, row.ItemName)
			}
		}
		nameCounts, targetIDs, err := loadExistingServiceItemNames(tx, pendingNames)
		if err != nil {
			return err
		}

		for i := range rows {
			row := &rows[i]
			if row.Result != models.ImportRowResultPending {
				continue // 失败与跳过的行 MUST NOT 写入
			}

			switch nameCounts[row.ItemName] {
			case 0:
				item, err := createServiceItemFromImportRow(tx, *row)
				if err != nil {
					return err
				}
				row.AccountID = item.ID
			case 1:
				id := targetIDs[row.ItemName]
				if err := updateServiceItemFromImportRow(tx, id, *row); err != nil {
					return err
				}
				row.AccountID = id
			default:
				row.Result = models.ImportRowResultFailed
				row.ErrorMsg = serviceItemMsgDBAmbiguous
				if err := updateServiceItemImportRowResult(tx, row); err != nil {
					return err
				}
				continue
			}

			// 本行落库后该项目名在库中已唯一，后续同名行只更新不走新建。
			nameCounts[row.ItemName] = 1
			if targetIDs == nil {
				targetIDs = map[string]uint{}
			}
			targetIDs[row.ItemName] = row.AccountID

			row.Result = models.ImportRowResultSuccess
			row.ErrorMsg = ""
			if err := updateServiceItemImportRowResult(tx, row); err != nil {
				return err
			}
		}

		if err := recountBatch(tx, &batch, rows); err != nil {
			return err
		}
		confirmedAt := time.Now()
		if err := tx.Model(&models.BarberImportBatch{}).Where("id = ?", batch.ID).Updates(map[string]interface{}{
			"status":       models.ImportStatusConfirmed,
			"confirmed_at": confirmedAt,
		}).Error; err != nil {
			return err
		}
		batch.Status = models.ImportStatusConfirmed
		batch.ConfirmedAt = &confirmedAt
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionImportConfirm,
		TargetType: models.BarberAuditTargetImportBatch,
		TargetID:   batch.ID,
		TargetNo:   batch.BatchNo,
		AfterValue: mustJSON(map[string]interface{}{
			"biz_type":     batch.BizType,
			"file_name":    batch.FileName,
			"success_rows": batch.SuccessRows,
			"failed_rows":  batch.FailedRows,
			"skipped_rows": batch.SkippedRows,
		}),
		Reason:     "服务项目导入确认",
		OperatorID: operatorID,
	})

	return &ImportPreview{Batch: batch, Rows: rows}, nil
}

// createServiceItemFromImportRow 按文件值新建服务项目；留空列取默认（状态上架、时长 0、排序 0）。
func createServiceItemFromImportRow(tx *gorm.DB, row models.BarberImportRow) (*models.BarberServiceItem, error) {
	item := models.BarberServiceItem{
		Name:       row.ItemName,
		Category:   row.ItemCategory,
		PriceCents: row.ItemPriceCents,
		Status:     models.ServiceItemStatusOn,
	}
	if row.ItemDurationMinutes != serviceItemBlank {
		item.DurationMinutes = row.ItemDurationMinutes
	}
	if row.ItemStatus != serviceItemBlank {
		item.Status = row.ItemStatus
	}
	if row.ItemSort != serviceItemBlank {
		item.Sort = row.ItemSort
	}
	if err := tx.Create(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// updateServiceItemFromImportRow 只更新文件中填写的列；留空列保持原值。
func updateServiceItemFromImportRow(tx *gorm.DB, id uint, row models.BarberImportRow) error {
	updates := map[string]interface{}{
		"name":        row.ItemName,
		"price_cents": row.ItemPriceCents,
	}
	if row.ItemCategory != "" {
		updates["category"] = row.ItemCategory
	}
	if row.ItemDurationMinutes != serviceItemBlank {
		updates["duration_minutes"] = row.ItemDurationMinutes
	}
	if row.ItemStatus != serviceItemBlank {
		updates["status"] = row.ItemStatus
	}
	if row.ItemSort != serviceItemBlank {
		updates["sort"] = row.ItemSort
	}
	return tx.Model(&models.BarberServiceItem{}).Where("id = ?", id).Updates(updates).Error
}

// updateServiceItemImportRowResult 回写单行结果（account_id 列在服务项目批次里记目标项目 id）。
func updateServiceItemImportRowResult(tx *gorm.DB, row *models.BarberImportRow) error {
	return tx.Model(&models.BarberImportRow{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
		"result":     row.Result,
		"error_msg":  row.ErrorMsg,
		"account_id": row.AccountID,
	}).Error
}
