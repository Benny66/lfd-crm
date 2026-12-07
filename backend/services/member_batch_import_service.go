// 客户档案批量导入：上传预览（逐行判定）与确认导入（批量新建账户 + 首位成员）。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束（design D1–D4）：
//   - 复用 barber_import_batches / barber_import_rows，以 biz_type = 1 判别；
//   - 逐行判定顺序固定 raw 判空 → NormalizePhone → 预查重 → IsMainlandPhone，
//     查重与格式校验共用同一个 normalized 值；
//   - 只做新增：命中「手机号已存在」一律跳过，不提供覆盖/更新路径；
//   - 预览 MUST NOT 新建账户或成员；确认走单事务，行级失败 MUST NOT 回滚整批。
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

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// MaxImportFileBytes 客户档案导入上传体积上限（10MB）。
//
// 体积判定下沉到 service，使「文件超 10MB 被拒」可在 services 包内单测（design D8）。
const MaxImportFileBytes = 10 << 20

// 行级原因文案（spec 明确要求的三条固定文案，其余为本实现的自定义原因）。
const (
	memberImportMsgPhoneEmpty      = "手机号不能为空"
	memberImportMsgPhoneExists     = "手机号已存在"
	memberImportMsgPhoneInvalid    = "手机号格式错误"
	memberImportMsgPhoneDuplicate  = "手机号在文件内重复，采用最后一行"
	memberImportMsgNameEmpty       = "成员姓名不能为空"
	memberImportMsgNameTooLong     = "成员姓名不能超过 20 字"
	memberImportMsgRelationInvalid = "与户主关系取值应为 1-5"
	memberImportMsgChannelInvalid  = "来源渠道取值应为 1-8"
	memberImportMsgBirthdayInvalid = "生日格式应为 YYYY-MM-DD"
	memberImportMsgBirthdayFuture  = "生日不能晚于今天"
	memberImportMsgRemarkTooLong   = "备注不能超过 500 字"
)

// 客户档案导入的字段约束（与 spec / design D10 一致，集中定义避免魔法数）。
const (
	memberImportMaxNameRunes   = 20
	memberImportMaxRemarkRunes = 500
)

// MemberRawImportRow 客户档案导入的原始行（未校验）。
type MemberRawImportRow struct {
	RowNo         int
	Phone         string
	Title         string
	MemberName    string
	Relation      string
	SourceChannel string
	Birthday      string
	Remark        string
}

// ParseMemberImportFile 内存解析客户档案上传文件（Excel 走 excelize，CSV 走标准库）。
//
// MUST NOT 落磁盘；非 Excel/CSV 一律拒绝；超体积与超行数按请求级错误返回。
// 空行与以 # 开头的说明行跳过；第一条非注释行若为表头则跳过（并按表头文案定位列，
// 表头缺失时按固定列顺序解析）。
func ParseMemberImportFile(fileName string, data []byte) ([]MemberRawImportRow, error) {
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

	columns := GetMemberBatchColumns()
	colIndex := defaultMemberColumnIndex(columns)

	rows := make([]MemberRawImportRow, 0, len(records))
	rowNo := 0
	headerSkipped := false
	for _, rec := range records {
		if isBlankOrCommentRecord(rec) {
			continue
		}
		if !headerSkipped {
			headerSkipped = true
			if idx, ok := matchMemberHeaderIndex(rec, columns); ok {
				colIndex = idx
				continue // 表头行：跳过
			}
		}
		rowNo++
		rows = append(rows, toMemberRawRow(rowNo, rec, colIndex))
	}

	if len(rows) > models.ImportMaxRows {
		return nil, fmt.Errorf("单次导入不能超过 %d 行", models.ImportMaxRows)
	}
	return rows, nil
}

// defaultMemberColumnIndex 按列清单顺序返回「列键 → 列下标」。
func defaultMemberColumnIndex(columns []MemberColumn) map[string]int {
	idx := make(map[string]int, len(columns))
	for i, col := range columns {
		idx[col.Key] = i
	}
	return idx
}

// matchMemberHeaderIndex 首行表头匹配：7 列文案逐列一致时返回按文案定位的下标。
//
// 返回 false 表示该行不是本模板的表头（按固定列顺序解析该行为数据行）。
func matchMemberHeaderIndex(rec []string, columns []MemberColumn) (map[string]int, bool) {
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

// toMemberRawRow 按列下标取一行的 7 个字段值。
func toMemberRawRow(rowNo int, rec []string, colIndex map[string]int) MemberRawImportRow {
	get := func(key string) string {
		i, ok := colIndex[key]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	return MemberRawImportRow{
		RowNo:         rowNo,
		Phone:         get(MemberColPhone),
		Title:         get(MemberColTitle),
		MemberName:    get(MemberColMemberName),
		Relation:      get(MemberColRelation),
		SourceChannel: get(MemberColSourceChannel),
		Birthday:      get(MemberColBirthday),
		Remark:        get(MemberColRemark),
	}
}

// PreviewMemberImport 上传预览：写批次（biz_type = 1、预览态）与逐行结果，
// MUST NOT 新建账户或成员。
//
// 行级失败与跳过 MUST NOT 让本函数返回错误（那会让 controller 吐请求级 400）。
func PreviewMemberImport(fileName string, data []byte, operatorID uint) (*ImportPreview, error) {
	rawRows, err := ParseMemberImportFile(fileName, data)
	if err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, errors.New("导入文件没有数据行")
	}

	sum := sha256.Sum256(data)
	fileHash := hex.EncodeToString(sum[:])

	// 文件级幂等（同 biz_type + 同文件哈希）：
	//   - 批次已确认 → 拒绝，同文件不重复导入；
	//   - 批次仍是预览态 → 不新建批次、不改动既有行，直接返回既有预览（幂等复用），
	//     用户可继续确认或换文件重来（客户导入没有回滚入口，直接拒会把人锁死）。
	reused, err := findReusableMemberImportPreview(fileHash)
	if err != nil {
		return nil, err
	}
	if reused != nil {
		return reused, nil
	}

	// 文件内同一 normalized 手机号重复时只采用最后一行。
	lastRowNoByPhone := make(map[string]int, len(rawRows))
	for _, r := range rawRows {
		if phone := utils.NormalizePhone(r.Phone); phone != "" {
			lastRowNoByPhone[phone] = r.RowNo
		}
	}

	var batch models.BarberImportBatch
	var rows []models.BarberImportRow

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// 预查重：一次 IN 查询批量取出存量手机号，MUST NOT 逐行 SELECT。
		existingPhones, err := loadExistingAccountPhones(tx, normalizedPhones(rawRows))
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
			BizType:       models.ImportBizTypeMember,
			Status:        models.ImportStatusPreview,
			OverwriteMode: models.ImportOverwriteSkip, // 只做新增：命中已存在即跳过
			OperatorID:    operatorID,
		}
		if err := tx.Create(&batch).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.New("该文件已导入过")
			}
			return err
		}

		for _, raw := range rawRows {
			row := validateMemberImportRow(raw, existingPhones)
			if row.Result == models.ImportRowResultPending {
				if lastRowNoByPhone[row.Phone] != raw.RowNo {
					row.Result = models.ImportRowResultSkipped
					row.ErrorMsg = memberImportMsgPhoneDuplicate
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

// findReusableMemberImportPreview 按文件哈希查同 biz_type 的既有批次。
//
//   - 未命中：返回 (nil, nil)，由调用方新建批次；
//   - 命中且仍为预览态：返回既有批次与其逐行结果（幂等复用，不改动行数据）；
//   - 命中且已确认/已回滚：返回「该文件已导入过」。
func findReusableMemberImportPreview(fileHash string) (*ImportPreview, error) {
	var existing models.BarberImportBatch
	err := database.DB.Where("file_hash = ? AND biz_type = ?", fileHash, models.ImportBizTypeMember).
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

// normalizedPhones 取全部非空 normalized 手机号（去重），用于一次 IN 预查重。
func normalizedPhones(rawRows []MemberRawImportRow) []string {
	seen := make(map[string]struct{}, len(rawRows))
	phones := make([]string, 0, len(rawRows))
	for _, r := range rawRows {
		phone := utils.NormalizePhone(r.Phone)
		if phone == "" {
			continue
		}
		if _, ok := seen[phone]; ok {
			continue
		}
		seen[phone] = struct{}{}
		phones = append(phones, phone)
	}
	return phones
}

// loadExistingAccountPhones 一次 IN 查询取存量手机号集合。
func loadExistingAccountPhones(tx *gorm.DB, phones []string) (map[string]bool, error) {
	existing := make(map[string]bool, len(phones))
	if len(phones) == 0 {
		return existing, nil
	}
	var found []string
	if err := tx.Model(&models.BarberAccount{}).Where("phone IN ?", phones).Pluck("phone", &found).Error; err != nil {
		return nil, err
	}
	for _, p := range found {
		existing[p] = true
	}
	return existing, nil
}

// validateMemberImportRow 逐行判定。
//
// 顺序 MUST 固定：raw 判空 → NormalizePhone → 预查重 → IsMainlandPhone，
// 命中存量直接判跳过并给出原因，该行 MUST NOT 再进入格式校验。
func validateMemberImportRow(raw MemberRawImportRow, existingPhones map[string]bool) models.BarberImportRow {
	row := models.BarberImportRow{
		RowNo:  raw.RowNo,
		Title:  strings.TrimSpace(raw.Title),
		Remark: strings.TrimSpace(raw.Remark),
		Result: models.ImportRowResultPending,
	}

	// 1. raw 判空
	if strings.TrimSpace(raw.Phone) == "" {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgPhoneEmpty
		return row
	}

	// 2. NormalizePhone（后续查重与格式校验共用此值）
	phone := utils.NormalizePhone(raw.Phone)
	row.Phone = phone

	// 3. 预查重：命中存量账户即跳过，不再进入格式校验
	if existingPhones[phone] {
		row.Result = models.ImportRowResultSkipped
		row.ErrorMsg = memberImportMsgPhoneExists
		return row
	}

	// 4. 格式校验
	if !utils.IsMainlandPhone(phone) {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgPhoneInvalid
		return row
	}

	name := strings.TrimSpace(raw.MemberName)
	if name == "" {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgNameEmpty
		return row
	}
	if len([]rune(name)) > memberImportMaxNameRunes {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgNameTooLong
		return row
	}
	row.MemberName = name

	relation, ok := parseMemberRelation(raw.Relation)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgRelationInvalid
		return row
	}
	row.Relation = relation

	channel, ok := parseMemberSourceChannel(raw.SourceChannel)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgChannelInvalid
		return row
	}
	row.SourceChannel = channel

	birthday, ok, future := parseMemberBirthday(raw.Birthday)
	if !ok {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgBirthdayInvalid
		return row
	}
	if future {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgBirthdayFuture
		return row
	}
	row.Birthday = birthday

	if len([]rune(row.Remark)) > memberImportMaxRemarkRunes {
		row.Result = models.ImportRowResultFailed
		row.ErrorMsg = memberImportMsgRemarkTooLong
		return row
	}

	return row
}

// parseMemberRelation 与户主关系：空按 1（本人）处理，其余 MUST 在 1..5。
func parseMemberRelation(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return models.MemberRelationSelf, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	if n < models.MemberRelationSelf || n > models.MemberRelationOther {
		return 0, false
	}
	return n, true
}

// parseMemberSourceChannel 来源渠道：空按 0（未填）处理，其余 MUST 在 0..8。
func parseMemberSourceChannel(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return models.MemberSourceUnspecified, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	if n < models.MemberSourceUnspecified || n > models.MemberSourceOther {
		return 0, false
	}
	return n, true
}

// parseMemberBirthday 生日解析。
//
// 空值返回 nil；接受 YYYY-MM-DD 文本（同时容忍 / 分隔与单位数月日），
// 也接受 xlsx 日期序列号（Excel 把日期存成数字，读回来是 "45000" 这类串）。
// 第二个返回值表示格式是否合法，第三个返回值表示是否晚于今天。
func parseMemberBirthday(s string) (*time.Time, bool, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true, false
	}

	for _, layout := range []string{"2006-01-02", "2006/01/02", "2006-1-2", "2006/1/2"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
			return &d, true, d.After(memberImportToday())
		}
	}

	// xlsx 日期序列号换算（1900 纪元）。
	serial, err := strconv.ParseFloat(s, 64)
	if err != nil || serial < 1 {
		return nil, false, false
	}
	t, err := excelize.ExcelDateToTime(serial, false)
	if err != nil {
		return nil, false, false
	}
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	return &d, true, d.After(memberImportToday())
}

// memberImportToday 今天零点（本地时区），用于「生日不得晚于今天」判定。
func memberImportToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

// ==================== 确认导入 ====================

// ConfirmMemberImport 确认导入：每行新建 1 个账户与 1 个首位成员，单事务。
//
// 只处理预览判为可导入（Pending）的行；确认阶段再按 normalized 手机号二次查重，
// 命中则把该行判失败并继续处理其他行（MUST NOT 整批回滚）。
// 批次「已确认」后 MUST NOT 再次确认。
func ConfirmMemberImport(batchID, operatorID uint) (*ImportPreview, error) {
	var batch models.BarberImportBatch
	var rows []models.BarberImportRow

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&batch, batchID).Error; err != nil {
			return ErrImportBatchNotFound
		}
		// 客户档案导入入口 MUST NOT 操作存量储值导入批次。
		if batch.BizType != models.ImportBizTypeMember {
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

		// 二次查重：一次 IN 查询取存量手机号（覆盖「预览后、确认前被其他入口登记」）。
		pendingPhones := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.Result == models.ImportRowResultPending && row.Phone != "" {
				pendingPhones = append(pendingPhones, row.Phone)
			}
		}
		existingPhones, err := loadExistingAccountPhones(tx, pendingPhones)
		if err != nil {
			return err
		}

		now := time.Now()
		for i := range rows {
			row := &rows[i]
			if row.Result != models.ImportRowResultPending {
				continue // 失败与跳过的行 MUST NOT 写入
			}

			if existingPhones[row.Phone] {
				// 该行失败，其余行继续（MUST NOT 让整批回滚）。
				row.Result = models.ImportRowResultFailed
				row.ErrorMsg = memberImportMsgPhoneExists
				if err := updateMemberImportRowResult(tx, row); err != nil {
					return err
				}
				continue
			}

			accountID, err := createAccountAndFirstMember(tx, *row, now)
			if err != nil {
				return err
			}
			existingPhones[row.Phone] = true
			row.Result = models.ImportRowResultSuccess
			row.AccountID = accountID
			row.ErrorMsg = ""
			if err := updateMemberImportRowResult(tx, row); err != nil {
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
		Reason:     "客户档案导入确认",
		OperatorID: operatorID,
	})

	return &ImportPreview{Batch: batch, Rows: rows}, nil
}

// updateMemberImportRowResult 回写单行结果。
func updateMemberImportRowResult(tx *gorm.DB, row *models.BarberImportRow) error {
	return tx.Model(&models.BarberImportRow{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
		"result":     row.Result,
		"error_msg":  row.ErrorMsg,
		"account_id": row.AccountID,
	}).Error
}

// createAccountAndFirstMember 新建 1 个账户与 1 个首位成员，返回账户 id。
//
// 账户称呼留空时取成员姓名；成员首次到店时间 MUST 为创建时间。
// MUST NOT 触碰余额与积分，MUST NOT 写任何流水。
func createAccountAndFirstMember(tx *gorm.DB, row models.BarberImportRow, now time.Time) (uint, error) {
	title := strings.TrimSpace(row.Title)
	if title == "" {
		title = row.MemberName
	}

	account := models.BarberAccount{
		Phone:  row.Phone,
		Title:  title,
		Level:  models.MemberLevelNormal,
		Status: models.AccountStatusNormal,
	}
	if err := tx.Create(&account).Error; err != nil {
		return 0, err
	}

	member := models.BarberMember{
		AccountID:     account.ID,
		Name:          row.MemberName,
		Relation:      row.Relation,
		SourceChannel: row.SourceChannel,
		Birthday:      row.Birthday,
		FirstVisitAt:  now,
		Status:        models.MemberStatusNormal,
		Remark:        row.Remark,
	}
	if err := tx.Create(&member).Error; err != nil {
		return 0, err
	}

	return account.ID, nil
}
