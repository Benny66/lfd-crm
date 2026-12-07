// 理发店存量储值导入：模板、解析校验（预览）、确认写入、整批回滚。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束（design 第九节）：
//   - 上传走 multipart，服务端内存解析，MUST NOT 落磁盘；
//   - 预览阶段 MUST NOT 触碰账户与余额，只写 Batch 与 Row；
//   - 确认与回滚 MUST 单事务，且余额变化 MUST 通过流水（期初/回滚），保证「余额 = 流水合计」。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// ErrImportBatchNotFound 导入批次不存在（controller 转业务码 404）。
var ErrImportBatchNotFound = errors.New("导入批次不存在")

// 模板表头。顺序即列顺序，MUST 与解析顺序一致。
var importTemplateHeaders = []string{
	"账户手机号", "账户称呼", "储值本金余额(分)", "储值赠送金余额(分)", "积分余额", "备注",
}

// ==================== 模板 ====================

// GetImportTemplate 生成导入模板（CSV，UTF-8 BOM）。
//
// 模板含表头、一行示例数据与以 # 开头的字段说明行（解析时跳过 # 行与空行）。
func GetImportTemplate() ([]byte, string) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(&buf)

	_ = writer.Write(importTemplateHeaders)
	_ = writer.Write([]string{"13800000000", "王家", "50000", "10000", "300", "示例行，可删除"})
	_ = writer.Write([]string{"# 字段说明：金额单位为分（50000 = 500.00 元），必须为非负整数"})
	_ = writer.Write([]string{"# 账户手机号必填且为大陆 11 位；积分余额可留空（按 0 处理）"})
	_ = writer.Write([]string{"# 同一手机号在文件内重复时只采用最后一行"})
	writer.Flush()

	return buf.Bytes(), "理发店存量储值导入模板.csv"
}

// ==================== 解析与校验 ====================

// RawImportRow 解析出的原始行（未校验）。
type RawImportRow struct {
	RowNo          int
	Phone          string
	Title          string
	PrincipalCents string
	GiftCents      string
	Points         string
	Remark         string
}

// ParseImportFile 内存解析上传文件（Excel 走 excelize，CSV 走标准库）。
//
// MUST NOT 落磁盘；非 Excel/CSV 一律拒绝；数据行超过上限拒绝。
func ParseImportFile(fileName string, data []byte) ([]RawImportRow, error) {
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

	rows := make([]RawImportRow, 0, len(records))
	rowNo := 0
	for _, rec := range records {
		if isBlankOrCommentRecord(rec) {
			continue
		}
		// 第一条非注释行是表头，跳过。
		if len(rows) == 0 && rowNo == 0 && isHeaderRecord(rec) {
			rowNo++
			continue
		}
		rowNo++
		rows = append(rows, toRawRow(rowNo, rec))
	}

	if len(rows) > models.ImportMaxRows {
		return nil, fmt.Errorf("单次导入不能超过 %d 行", models.ImportMaxRows)
	}
	return rows, nil
}

func parseCSVRecords(data []byte) ([][]string, error) {
	// 去掉 UTF-8 BOM，避免第一列表头带上不可见字符。
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1 // 列数不齐也读出来，逐行校验给错误原因
	return reader.ReadAll()
}

func parseExcelRecords(data []byte) ([][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("仅支持 Excel 或 CSV 文件")
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("Excel 文件没有工作表")
	}
	return f.GetRows(sheets[0])
}

func isBlankOrCommentRecord(rec []string) bool {
	if len(rec) == 0 {
		return true
	}
	first := strings.TrimSpace(rec[0])
	return first == "" || strings.HasPrefix(first, "#")
}

func isHeaderRecord(rec []string) bool {
	return len(rec) > 0 && strings.TrimSpace(rec[0]) == importTemplateHeaders[0]
}

func toRawRow(rowNo int, rec []string) RawImportRow {
	get := func(i int) string {
		if i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	return RawImportRow{
		RowNo:          rowNo,
		Phone:          get(0),
		Title:          get(1),
		PrincipalCents: get(2),
		GiftCents:      get(3),
		Points:         get(4),
		Remark:         get(5),
	}
}

// ==================== 上传与预览 ====================

// ImportPreview 上传预览结果。
type ImportPreview struct {
	Batch models.BarberImportBatch `json:"batch"`
	Rows  []models.BarberImportRow `json:"rows"`
}

// UploadImportFile 上传并校验：写批次（预览态）与逐行结果，MUST NOT 触碰账户与余额。
func UploadImportFile(fileName string, data []byte, operatorID uint) (*ImportPreview, error) {
	if len(data) == 0 {
		return nil, errors.New("上传文件为空")
	}

	sum := sha256.Sum256(data)
	fileHash := hex.EncodeToString(sum[:])

	// 文件级幂等：相同文件哈希已存在则拒绝。
	var existingCount int64
	if err := database.DB.Model(&models.BarberImportBatch{}).
		Where("file_hash = ?", fileHash).Count(&existingCount).Error; err != nil {
		return nil, err
	}
	if existingCount > 0 {
		return nil, errors.New("该文件已导入过")
	}

	rawRows, err := ParseImportFile(fileName, data)
	if err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, errors.New("导入文件没有数据行")
	}

	// 先扫一遍找出每个手机号的最后一行，用于重复行处理。
	lastRowNoByPhone := make(map[string]int, len(rawRows))
	for _, r := range rawRows {
		if phone := utils.NormalizePhone(r.Phone); phone != "" {
			lastRowNoByPhone[phone] = r.RowNo
		}
	}

	var batch models.BarberImportBatch
	var rows []models.BarberImportRow

	err = database.DB.Transaction(func(tx *gorm.DB) error {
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
			Status:        models.ImportStatusPreview,
			OverwriteMode: models.ImportOverwriteOverwrite,
			OperatorID:    operatorID,
		}
		if err := tx.Create(&batch).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.New("该文件已导入过")
			}
			return err
		}

		for _, r := range rawRows {
			row := validateImportRow(r)
			if row.Result == models.ImportRowResultPending {
				// 文件内重复：只采用最后一行，早期行标记跳过。
				if lastRowNoByPhone[row.Phone] != r.RowNo {
					row.Result = models.ImportRowResultSkipped
					row.ErrorMsg = "手机号在文件内重复，采用最后一行"
				}
			}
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

// validateImportRow 逐行校验：手机号格式、金额非负整数分、积分非负整数。
//
// 单行失败 MUST NOT 影响其他行。
func validateImportRow(raw RawImportRow) models.BarberImportRow {
	row := models.BarberImportRow{
		RowNo:  raw.RowNo,
		Title:  strings.TrimSpace(raw.Title),
		Remark: strings.TrimSpace(raw.Remark),
		Result: models.ImportRowResultPending,
	}

	phone := utils.NormalizePhone(raw.Phone)
	if phone == "" || !utils.IsMainlandPhone(phone) {
		row.Phone = raw.Phone
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = "手机号格式错误"
		return row
	}
	row.Phone = phone

	principal, err := parseNonNegativeInt(raw.PrincipalCents)
	if err != nil {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = "金额必须为非负整数（单位：分）"
		return row
	}
	gift, err := parseNonNegativeInt(raw.GiftCents)
	if err != nil {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = "金额必须为非负整数（单位：分）"
		return row
	}
	row.PrincipalCents = principal
	row.GiftCents = gift

	if strings.TrimSpace(raw.Points) != "" {
		points, err := parseNonNegativeInt(raw.Points)
		if err != nil {
			row.Result = models.ImportRowResultFailed
			row.ErrorMsg = "积分必须为非负整数"
			return row
		}
		row.Points = int(points)
	}

	return row
}

// parseNonNegativeInt 解析非负整数；空串按 0 处理。
func parseNonNegativeInt(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("必须为非负整数")
	}
	return n, nil
}

// recountBatch 按行结果重算批次计数并落库。
func recountBatch(tx *gorm.DB, batch *models.BarberImportBatch, rows []models.BarberImportRow) error {
	var success, failed, skipped int
	for _, r := range rows {
		switch r.Result {
		case models.ImportRowResultFailed:
			failed++
		case models.ImportRowResultSkipped:
			skipped++
		default:
			success++
		}
	}
	batch.SuccessRows = success
	batch.FailedRows = failed
	batch.SkippedRows = skipped
	return tx.Model(&models.BarberImportBatch{}).Where("id = ?", batch.ID).Updates(map[string]interface{}{
		"success_rows": success,
		"failed_rows":  failed,
		"skipped_rows": skipped,
	}).Error
}

// ==================== 确认导入 ====================

// ConfirmImport 确认导入：按行写入账户、期初余额流水与积分流水，单事务。
//
// 幂等：批次「已确认」后 MUST NOT 再次确认。
func ConfirmImport(batchID uint, overwriteMode int, operatorID uint) (*models.BarberImportBatch, error) {
	if overwriteMode != models.ImportOverwriteOverwrite && overwriteMode != models.ImportOverwriteSkip {
		return nil, errors.New("覆盖方式取值非法")
	}

	var batch models.BarberImportBatch
	var successCount int

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&batch, batchID).Error; err != nil {
			return ErrImportBatchNotFound
		}
		if batch.Status == models.ImportStatusConfirmed {
			return errors.New("该批次已确认导入")
		}
		if batch.Status == models.ImportStatusRolledBack {
			return errors.New("该批次已回滚")
		}

		var rows []models.BarberImportRow
		if err := tx.Where("batch_id = ?", batch.ID).Order("row_no ASC").Find(&rows).Error; err != nil {
			return err
		}

		for i := range rows {
			row := &rows[i]
			if row.Result != models.ImportRowResultPending {
				continue // 失败与跳过的行 MUST NOT 写入
			}

			accountID, err := applyImportRow(tx, batch.BatchNo, *row, overwriteMode, operatorID)
			if err != nil {
				return err
			}
			if accountID == 0 {
				// 账户已存在且店主选择跳过。
				row.Result = models.ImportRowResultSkipped
				row.ErrorMsg = "账户已存在，按店主选择跳过"
			} else {
				row.Result = models.ImportRowResultSuccess
				row.AccountID = accountID
				successCount++
			}
			if err := tx.Model(&models.BarberImportRow{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"result":     row.Result,
				"error_msg":  row.ErrorMsg,
				"account_id": row.AccountID,
			}).Error; err != nil {
				return err
			}
		}

		now := time.Now()
		if err := recountBatch(tx, &batch, rows); err != nil {
			return err
		}
		if err := tx.Model(&models.BarberImportBatch{}).Where("id = ?", batch.ID).Updates(map[string]interface{}{
			"status":         models.ImportStatusConfirmed,
			"overwrite_mode": overwriteMode,
			"confirmed_at":   now,
		}).Error; err != nil {
			return err
		}
		batch.Status = models.ImportStatusConfirmed
		batch.OverwriteMode = overwriteMode
		batch.ConfirmedAt = &now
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
			"file_name":    batch.FileName,
			"file_hash":    batch.FileHash,
			"success_rows": batch.SuccessRows,
			"failed_rows":  batch.FailedRows,
			"skipped_rows": batch.SkippedRows,
		}),
		Reason:     "存量储值导入确认",
		OperatorID: operatorID,
	})

	return &batch, nil
}

// applyImportRow 写入单行：匹配或新建账户，写期初余额流水与积分流水。
//
// 返回 0 表示「账户已存在且选择跳过」。
func applyImportRow(
	tx *gorm.DB,
	batchNo string,
	row models.BarberImportRow,
	overwriteMode int,
	operatorID uint,
) (uint, error) {
	var account models.BarberAccount
	err := tx.Where("phone = ?", row.Phone).First(&account).Error

	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		// 新建账户 + 首位成员（姓名「待补充」）。
		title := row.Title
		if title == "" {
			title = "待补充" // 账户称呼为空时默认取首位成员姓名
		}
		account = models.BarberAccount{
			Phone:  row.Phone,
			Title:  title,
			Level:  models.MemberLevelNormal,
			Status: models.AccountStatusNormal,
		}
		if err := tx.Create(&account).Error; err != nil {
			return 0, err
		}
		member := models.BarberMember{
			AccountID:    account.ID,
			Name:         "待补充",
			FirstVisitAt: time.Now(),
			Status:       models.MemberStatusNormal,
		}
		if err := tx.Create(&member).Error; err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	default:
		if overwriteMode == models.ImportOverwriteSkip {
			return 0, nil
		}
	}

	// 期初余额流水（本金与赠送金），余额随流水累加，保持「余额 = 流水合计」。
	if row.PrincipalCents > 0 || row.GiftCents > 0 {
		if _, err := appendBalanceLedger(tx, &account, 0, models.BalanceChangeOpening,
			row.PrincipalCents, row.GiftCents,
			models.LedgerRefTypeImport, batchNo, operatorID, "存量导入期初余额", time.Now()); err != nil {
			return 0, err
		}
	}

	if row.Points > 0 {
		if _, err := appendPointsLedger(tx, PointsLedgerInput{
			AccountID:      account.ID,
			ChangeType:     models.PointsChangeEarn,
			Amount:         row.Points,
			Source:         models.PointsSourceImport,
			RuleKey:        "import",
			RefNo:          batchNo,
			IdempotencyKey: buildPointsIdempotencyKey(models.PointsSourceImport, batchNo, "import", 0),
			OperatorID:     operatorID,
			Remark:         "存量导入期初积分",
		}); err != nil {
			return 0, err
		}
	}

	return account.ID, nil
}

// ==================== 查询 ====================

// GetImportBatchList 导入批次列表（时间倒序）。
//
// 只返回存量储值导入批次（biz_type = 0）：客户档案导入与储值导入共用批次表，
// 但不共用需求，储值导入列表 MUST NOT 混入客户档案导入批次（见 design D1）。
//
// scope 由路由上的 middleware.DataScope("import_batches") 解析后透传；
// Owner 列为 barber_import_batches.operator_id。
func GetImportBatchList(page, pageSize int, scope *models.DataScope) ([]models.BarberImportBatch, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberImportBatch{}), scope, ScopeColumns{Owner: "operator_id"}).
		Where("biz_type = ?", models.ImportBizTypeStoredValue)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.BarberImportBatch
	if err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ImportBatchDetail 批次详情。
type ImportBatchDetail struct {
	Batch models.BarberImportBatch `json:"batch"`
	Rows  []models.BarberImportRow `json:"rows"`
}

// GetImportBatchDetail 批次详情（含逐行结果）。
func GetImportBatchDetail(id uint) (*ImportBatchDetail, error) {
	var batch models.BarberImportBatch
	if err := database.DB.First(&batch, id).Error; err != nil {
		return nil, ErrImportBatchNotFound
	}
	var rows []models.BarberImportRow
	if err := database.DB.Where("batch_id = ?", id).Order("row_no ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return &ImportBatchDetail{Batch: batch, Rows: rows}, nil
}

// ==================== 回滚 ====================

// RollbackImport 整批回滚：24 小时内、期间无消费、生成反向流水、单事务。
func RollbackImport(batchID, operatorID uint) (*models.BarberImportBatch, error) {
	var batch models.BarberImportBatch

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&batch, batchID).Error; err != nil {
			return ErrImportBatchNotFound
		}
		if batch.Status == models.ImportStatusRolledBack {
			return errors.New("该批次已回滚")
		}
		if batch.Status != models.ImportStatusConfirmed || batch.ConfirmedAt == nil {
			return errors.New("只有已确认导入的批次可以回滚")
		}
		if time.Since(*batch.ConfirmedAt) > 24*time.Hour {
			return errors.New("导入超过 24 小时不可回滚")
		}

		var rows []models.BarberImportRow
		if err := tx.Where("batch_id = ? AND result = ?", batch.ID, models.ImportRowResultSuccess).
			Order("row_no ASC").Find(&rows).Error; err != nil {
			return err
		}

		// 期间无消费判定：确认时间之后该批账户不存在已支付/部分退款订单。
		for _, row := range rows {
			if row.AccountID == 0 {
				continue
			}
			var orderCount int64
			if err := tx.Model(&models.BarberOrder{}).
				Where("account_id = ? AND paid_at >= ? AND status IN ?",
					row.AccountID, *batch.ConfirmedAt,
					[]int{models.OrderStatusPaid, models.OrderStatusPartialRefund}).
				Count(&orderCount).Error; err != nil {
				return err
			}
			if orderCount > 0 {
				return errors.New("该批次存在已消费账户，不可回滚")
			}
		}

		for _, row := range rows {
			if row.AccountID == 0 {
				continue
			}
			var account models.BarberAccount
			if err := tx.First(&account, row.AccountID).Error; err != nil {
				return errors.New("账户不存在")
			}
			if account.PrincipalBalanceCents < row.PrincipalCents ||
				account.GiftBalanceCents < row.GiftCents {
				return errors.New("账户余额不足以回滚，请先核对")
			}

			if row.PrincipalCents > 0 || row.GiftCents > 0 {
				if _, err := appendBalanceLedger(tx, &account, 0, models.BalanceChangeRollback,
					-row.PrincipalCents, -row.GiftCents,
					models.LedgerRefTypeImport, batch.BatchNo, operatorID, "导入回滚", time.Now()); err != nil {
					return err
				}
			}

			if row.Points > 0 {
				if _, err := appendPointsLedger(tx, PointsLedgerInput{
					AccountID:      account.ID,
					ChangeType:     models.PointsChangeRollback,
					Amount:         -row.Points,
					Source:         models.PointsSourceImport,
					RuleKey:        "import_rollback",
					RefNo:          batch.BatchNo,
					IdempotencyKey: buildPointsIdempotencyKey(models.PointsSourceImport, batch.BatchNo, "import_rollback", 0),
					OperatorID:     operatorID,
					Remark:         "导入回滚扣回积分",
				}); err != nil {
					return err
				}
			}
		}

		now := time.Now()
		if err := tx.Model(&models.BarberImportBatch{}).Where("id = ?", batch.ID).Updates(map[string]interface{}{
			"status":         models.ImportStatusRolledBack,
			"rolled_back_at": now,
		}).Error; err != nil {
			return err
		}
		batch.Status = models.ImportStatusRolledBack
		batch.RolledBackAt = &now
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionImportRollback,
		TargetType: models.BarberAuditTargetImportBatch,
		TargetID:   batch.ID,
		TargetNo:   batch.BatchNo,
		Reason:     "存量储值导入整批回滚",
		OperatorID: operatorID,
	})

	return &batch, nil
}
