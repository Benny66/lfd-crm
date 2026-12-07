// 理发记录（档案）业务逻辑。
//
// 分层铁律：本文件 MUST NOT import gin，只通过 GORM 访问 DB。
//
// 照片落盘与签名 URL 在 barber_haircut_photo_service.go，本文件只处理记录本身与时间轴/列表/回收站。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 理发记录相关错误
var (
	ErrHaircutNotFound  = errors.New("理发记录不存在")
	ErrHaircutDeleted   = errors.New("理发记录已在回收站，超过 30 天不可恢复")
	ErrHaircutOrderBind = errors.New("关联订单与成员不匹配")
)

// HaircutRecordInput 创建/编辑理发记录的入参。
type HaircutRecordInput struct {
	MemberID        uint
	OrderID         uint
	ServiceDate     string // 2006-01-02 15:04:05 或 2006-01-02
	StylistID       uint
	ServiceItemIDs  []uint
	StyleTags       []string
	Formula         string
	DurationMinutes int
	Satisfaction    int
	Feedback        string
	Remark          string
}

// HaircutRecordFilter 列表筛选条件。
type HaircutRecordFilter struct {
	MemberID   uint
	StylistID  uint
	StyleTag   string
	From       string
	To         string
	IncludeDel bool
}

// HaircutPhotoView 照片展示结构（含签名 URL）。
type HaircutPhotoView struct {
	ID        uint   `json:"id"`
	Angle     int    `json:"angle"`
	SortNo    int    `json:"sort_no"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	URL       string `json:"url"`
}

// HaircutRecordItem 列表行（带成员名、发型师名、项目名与封面）。
type HaircutRecordItem struct {
	ID              uint               `json:"id"`
	MemberID        uint               `json:"member_id"`
	MemberName      string             `json:"member_name"`
	AccountID       uint               `json:"account_id"`
	OrderID         uint               `json:"order_id"`
	OrderNo         string             `json:"order_no"`
	ServiceDate     string             `json:"service_date"`
	StylistID       uint               `json:"stylist_id"`
	StylistName     string             `json:"stylist_name"`
	ServiceItemIDs  []uint             `json:"service_item_ids"`
	ServiceItemText string             `json:"service_item_text"`
	StyleTags       []string           `json:"style_tags"`
	Formula         string             `json:"formula"`
	DurationMinutes int                `json:"duration_minutes"`
	Satisfaction    int                `json:"satisfaction"`
	Feedback        string             `json:"feedback"`
	Remark          string             `json:"remark"`
	PhotoCount      int                `json:"photo_count"`
	CoverPhotoID    uint               `json:"cover_photo_id"`
	CoverURL        string             `json:"cover_url"`
	Photos          []HaircutPhotoView `json:"photos,omitempty"`
	DeletedAt       string             `json:"deleted_at,omitempty"`
}

// parseServiceDate 解析服务日期，支持带时间与仅日期两种写法。
func parseServiceDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("服务日期格式应为 YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss")
}

// normalizeTags 去空、去重并序列化为 JSON 数组字符串。
func normalizeTags(tags []string) string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// normalizeIDs 去重并序列化服务项目 id 列表。
func normalizeIDs(ids []uint) string {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// decodeIDs 反序列化项目 id 列表。
func decodeIDs(raw string) []uint {
	out := []uint{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []uint{}
	}
	if out == nil {
		out = []uint{}
	}
	return out
}

// decodeTags 反序列化标签列表。
func decodeTags(raw string) []string {
	out := []string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// resolveMemberAccount 校验成员存在并返回其账户 id。
func resolveMemberAccount(memberID uint) (uint, error) {
	if memberID == 0 {
		return 0, errors.New("关联成员必填")
	}
	var member models.BarberMember
	if err := database.DB.First(&member, memberID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrMemberNotFound
		}
		return 0, err
	}
	return member.AccountID, nil
}

// validateItemsAndStylist 校验服务项目与发型师有效。
func validateItemsAndStylist(itemIDs []uint, stylistID uint) error {
	if len(itemIDs) == 0 {
		return errors.New("服务项目必填")
	}
	var cnt int64
	if err := database.DB.Model(&models.BarberServiceItem{}).
		Where("id IN ?", itemIDs).Count(&cnt).Error; err != nil {
		return err
	}
	if int(cnt) != len(itemIDs) {
		return errors.New("服务项目不存在")
	}
	if stylistID == 0 {
		return errors.New("发型师必填")
	}
	var user models.User
	if err := database.DB.First(&user, stylistID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("发型师不存在")
		}
		return err
	}
	return nil
}

// validateOrderBinding 校验关联订单归属同一成员。
func validateOrderBinding(orderID, memberID uint) error {
	if orderID == 0 {
		return nil
	}
	var order models.BarberOrder
	if err := database.DB.First(&order, orderID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrderNotFound
		}
		return err
	}
	if order.MemberID != memberID {
		return ErrHaircutOrderBind
	}
	return nil
}

// CreateHaircutRecord 创建理发记录。
func CreateHaircutRecord(in HaircutRecordInput, operatorID uint) (uint, error) {
	return createHaircutRecord(database.DB, in, operatorID)
}

func createHaircutRecord(db *gorm.DB, in HaircutRecordInput, operatorID uint) (uint, error) {
	accountID, err := resolveMemberAccount(in.MemberID)
	if err != nil {
		return 0, err
	}
	if err := validateItemsAndStylist(in.ServiceItemIDs, in.StylistID); err != nil {
		return 0, err
	}
	if err := validateOrderBinding(in.OrderID, in.MemberID); err != nil {
		return 0, err
	}
	serviceDate, err := parseServiceDate(in.ServiceDate)
	if err != nil {
		return 0, err
	}
	if serviceDate.IsZero() {
		serviceDate = time.Now()
	}
	if !models.ValidateSatisfaction(in.Satisfaction) {
		return 0, errors.New("客户满意度只能为 0（未评）或 1-5 星")
	}
	if !models.ValidateHaircutDuration(in.DurationMinutes) {
		return 0, errors.New("服务耗时只能为 0（未填）或 1-600 分钟")
	}

	record := models.BarberHaircutRecord{
		MemberID:        in.MemberID,
		AccountID:       accountID,
		OrderID:         in.OrderID,
		ServiceDate:     serviceDate,
		StylistID:       in.StylistID,
		ServiceItemIDs:  normalizeIDs(in.ServiceItemIDs),
		StyleTags:       normalizeTags(in.StyleTags),
		Formula:         strings.TrimSpace(in.Formula),
		DurationMinutes: in.DurationMinutes,
		Satisfaction:    in.Satisfaction,
		Feedback:        strings.TrimSpace(in.Feedback),
		Remark:          strings.TrimSpace(in.Remark),
		OperatorID:      operatorID,
	}
	if err := db.Create(&record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

// UpdateHaircutRecordInput 编辑入参（字段全量覆盖，order_id=0 表示解绑）。
type UpdateHaircutRecordInput = HaircutRecordInput

// UpdateHaircutRecord 编辑理发记录。
func UpdateHaircutRecord(id uint, in UpdateHaircutRecordInput, operatorID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var record models.BarberHaircutRecord
		if err := tx.First(&record, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrHaircutNotFound
			}
			return err
		}
		// 成员变更需重新推导账户并重新校验订单归属
		accountID, err := resolveMemberAccount(in.MemberID)
		if err != nil {
			return err
		}
		if err := validateItemsAndStylist(in.ServiceItemIDs, in.StylistID); err != nil {
			return err
		}
		if err := validateOrderBinding(in.OrderID, in.MemberID); err != nil {
			return err
		}
		serviceDate, err := parseServiceDate(in.ServiceDate)
		if err != nil {
			return err
		}
		if serviceDate.IsZero() {
			serviceDate = record.ServiceDate
		}
		if !models.ValidateSatisfaction(in.Satisfaction) {
			return errors.New("客户满意度只能为 0（未评）或 1-5 星")
		}
		if !models.ValidateHaircutDuration(in.DurationMinutes) {
			return errors.New("服务耗时只能为 0（未填）或 1-600 分钟")
		}

		return tx.Model(&record).Updates(map[string]interface{}{
			"member_id":        in.MemberID,
			"account_id":       accountID,
			"order_id":         in.OrderID,
			"service_date":     serviceDate,
			"stylist_id":       in.StylistID,
			"service_item_ids": normalizeIDs(in.ServiceItemIDs),
			"style_tags":       normalizeTags(in.StyleTags),
			"formula":          strings.TrimSpace(in.Formula),
			"duration_minutes": in.DurationMinutes,
			"satisfaction":     in.Satisfaction,
			"feedback":         strings.TrimSpace(in.Feedback),
			"remark":           strings.TrimSpace(in.Remark),
		}).Error
	})
}

// GetHaircutRecord 读取单条记录（含照片列表）。
func GetHaircutRecord(id uint) (*HaircutRecordItem, error) {
	return getHaircutRecord(database.DB, id)
}

func getHaircutRecord(db *gorm.DB, id uint) (*HaircutRecordItem, error) {
	var record models.BarberHaircutRecord
	if err := db.First(&record, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrHaircutNotFound
		}
		return nil, err
	}
	var photos []models.BarberHaircutPhoto
	if err := db.Where("record_id = ?", record.ID).Order("sort_no asc, id asc").Find(&photos).Error; err != nil {
		return nil, err
	}
	items := []HaircutRecordItem{{}}
	hydrateHaircutRecords(db, []models.BarberHaircutRecord{record}, map[uint][]models.BarberHaircutPhoto{record.ID: photos}, items)
	return &items[0], nil
}

// ListHaircutRecords 分页列表。scope 由路由上的 DataScope("haircut_records") 解析后透传。
func ListHaircutRecords(page, pageSize int, filter HaircutRecordFilter, scope *models.DataScope) ([]HaircutRecordItem, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := database.DB.Model(&models.BarberHaircutRecord{})
	if filter.IncludeDel {
		query = query.Unscoped().Where("deleted_at IS NOT NULL")
	}
	query = ApplyDataScope(query, scope, ScopeColumns{Owner: "stylist_id"})
	if filter.MemberID > 0 {
		query = query.Where("member_id = ?", filter.MemberID)
	}
	if filter.StylistID > 0 {
		query = query.Where("stylist_id = ?", filter.StylistID)
	}
	if from, err := parseServiceDate(filter.From); err == nil && !from.IsZero() {
		query = query.Where("service_date >= ?", from)
	}
	if to, err := parseServiceDate(filter.To); err == nil && !to.IsZero() {
		// 「到」日期含当天
		query = query.Where("service_date < ?", to.Add(24*time.Hour))
	}
	if tag := strings.TrimSpace(filter.StyleTag); tag != "" {
		// 标签以 JSON 数组存储，用 LIKE 命中带引号的完整标签，避免「短发」误命中「超短发」以外的子串
		query = query.Where("style_tags LIKE ?", "%\""+tag+"\"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var records []models.BarberHaircutRecord
	orderBy := "service_date DESC, id DESC"
	if err := query.Order(orderBy).Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error; err != nil {
		return nil, 0, err
	}

	photoMap, err := loadPhotos(database.DB, records)
	if err != nil {
		return nil, 0, err
	}
	out := make([]HaircutRecordItem, len(records))
	hydrateHaircutRecords(database.DB, records, photoMap, out)
	return out, total, nil
}

// loadPhotos 批量取记录的照片（避免 N+1）。
func loadPhotos(db *gorm.DB, records []models.BarberHaircutRecord) (map[uint][]models.BarberHaircutPhoto, error) {
	result := make(map[uint][]models.BarberHaircutPhoto, len(records))
	if len(records) == 0 {
		return result, nil
	}
	ids := make([]uint, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	var photos []models.BarberHaircutPhoto
	if err := db.Where("record_id IN ?", ids).Order("sort_no asc, id asc").Find(&photos).Error; err != nil {
		return nil, err
	}
	for _, p := range photos {
		result[p.RecordID] = append(result[p.RecordID], p)
	}
	return result, nil
}

// hydrateHaircutRecords 为列表行补齐成员名、发型师名、项目名与照片 URL（批量查询，避免 N+1）。
func hydrateHaircutRecords(db *gorm.DB, records []models.BarberHaircutRecord, photoMap map[uint][]models.BarberHaircutPhoto, out []HaircutRecordItem) {
	memberNames := make(map[uint]string, len(records))
	stylistNames := make(map[uint]string, len(records))
	itemNames := make(map[uint]string, len(records))
	orderNos := make(map[uint]string, len(records))

	memberIDs := make([]uint, 0, len(records))
	stylistIDs := make([]uint, 0, len(records))
	itemIDs := make([]uint, 0, len(records))
	orderIDs := make([]uint, 0, len(records))
	for _, r := range records {
		memberIDs = append(memberIDs, r.MemberID)
		stylistIDs = append(stylistIDs, r.StylistID)
		itemIDs = append(itemIDs, decodeIDs(r.ServiceItemIDs)...)
		if r.OrderID > 0 {
			orderIDs = append(orderIDs, r.OrderID)
		}
	}

	if len(memberIDs) > 0 {
		var members []models.BarberMember
		db.Select("id, name").Where("id IN ?", memberIDs).Find(&members)
		for _, m := range members {
			memberNames[m.ID] = m.Name
		}
	}
	if len(stylistIDs) > 0 {
		var users []models.User
		db.Select("id, real_name, username").Where("id IN ?", stylistIDs).Find(&users)
		for _, u := range users {
			name := u.RealName
			if strings.TrimSpace(name) == "" {
				name = u.Username
			}
			stylistNames[u.ID] = name
		}
	}
	if len(itemIDs) > 0 {
		var items []models.BarberServiceItem
		db.Select("id, name").Where("id IN ?", itemIDs).Find(&items)
		for _, it := range items {
			itemNames[it.ID] = it.Name
		}
	}
	if len(orderIDs) > 0 {
		var orders []models.BarberOrder
		db.Select("id, order_no").Where("id IN ?", orderIDs).Find(&orders)
		for _, o := range orders {
			orderNos[o.ID] = o.OrderNo
		}
	}

	for i, r := range records {
		ids := decodeIDs(r.ServiceItemIDs)
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			if n, ok := itemNames[id]; ok {
				names = append(names, n)
			}
		}
		item := HaircutRecordItem{
			ID:              r.ID,
			MemberID:        r.MemberID,
			MemberName:      memberNames[r.MemberID],
			AccountID:       r.AccountID,
			OrderID:         r.OrderID,
			OrderNo:         orderNos[r.OrderID],
			ServiceDate:     r.ServiceDate.Format("2006-01-02 15:04:05"),
			StylistID:       r.StylistID,
			StylistName:     stylistNames[r.StylistID],
			ServiceItemIDs:  ids,
			ServiceItemText: strings.Join(names, "、"),
			StyleTags:       decodeTags(r.StyleTags),
			Formula:         r.Formula,
			DurationMinutes: r.DurationMinutes,
			Satisfaction:    r.Satisfaction,
			Feedback:        r.Feedback,
			Remark:          r.Remark,
			PhotoCount:      r.PhotoCount,
			CoverPhotoID:    r.CoverPhotoID,
		}
		if !r.DeletedAt.Time.IsZero() {
			item.DeletedAt = r.DeletedAt.Time.Format("2006-01-02 15:04:05")
		}
		photos := photoMap[r.ID]
		views := make([]HaircutPhotoView, 0, len(photos))
		for _, p := range photos {
			views = append(views, HaircutPhotoView{
				ID:        p.ID,
				Angle:     p.Angle,
				SortNo:    p.SortNo,
				MimeType:  p.MimeType,
				SizeBytes: p.SizeBytes,
				URL:       utils.SignPhotoURL(p.ID, utils.PhotoURLTTL),
			})
			if p.ID == r.CoverPhotoID {
				item.CoverURL = utils.SignPhotoURL(p.ID, utils.PhotoURLTTL)
			}
		}
		// 未指定封面时取第一张
		if item.CoverURL == "" && len(views) > 0 {
			item.CoverURL = views[0].URL
		}
		item.Photos = views
		out[i] = item
	}
}

// DeleteHaircutRecord 删除（软删除）理发记录与其照片。
func DeleteHaircutRecord(id uint, confirm bool, operatorID uint) error {
	if !confirm {
		return errors.New("删除理发记录需要二次确认")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var record models.BarberHaircutRecord
		if err := tx.First(&record, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrHaircutNotFound
			}
			return err
		}
		now := time.Now()
		if err := tx.Model(&models.BarberHaircutPhoto{}).
			Where("record_id = ?", record.ID).
			Update("deleted_at", now).Error; err != nil {
			return err
		}
		if err := tx.Delete(&record).Error; err != nil {
			return err
		}
		return writeHaircutAudit(tx, "haircut_record_delete", record.ID, operatorID, fmt.Sprintf("删除理发记录（成员 %d）", record.MemberID))
	})
}

// RestoreHaircutRecord 从回收站恢复（限 30 天内）。
func RestoreHaircutRecord(id uint, operatorID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var record models.BarberHaircutRecord
		if err := tx.Unscoped().First(&record, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrHaircutNotFound
			}
			return err
		}
		if record.DeletedAt.Time.IsZero() {
			return errors.New("该记录不在回收站")
		}
		if time.Since(record.DeletedAt.Time) > models.HaircutRecycleDays*24*time.Hour {
			return ErrHaircutDeleted
		}
		if err := tx.Unscoped().Model(&models.BarberHaircutPhoto{}).
			Where("record_id = ?", record.ID).
			Update("deleted_at", nil).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Model(&models.BarberHaircutRecord{}).
			Where("id = ?", record.ID).
			Update("deleted_at", nil).Error; err != nil {
			return err
		}
		return writeHaircutAudit(tx, "haircut_record_restore", record.ID, operatorID, "从回收站恢复理发记录")
	})
}

// VerifyHaircutPhotoCounts 校验并修正 photo_count 与实际照片行数的一致性。
func VerifyHaircutPhotoCounts() ([]map[string]interface{}, error) {
	var records []models.BarberHaircutRecord
	if err := database.DB.Find(&records).Error; err != nil {
		return nil, err
	}
	issues := make([]map[string]interface{}, 0)
	for _, r := range records {
		var actual int64
		if err := database.DB.Model(&models.BarberHaircutPhoto{}).
			Where("record_id = ?", r.ID).Count(&actual).Error; err != nil {
			return nil, err
		}
		if int(actual) != r.PhotoCount {
			issues = append(issues, map[string]interface{}{
				"record_id": r.ID,
				"expected":  r.PhotoCount,
				"actual":    actual,
			})
			if err := database.DB.Model(&models.BarberHaircutRecord{}).
				Where("id = ?", r.ID).
				Update("photo_count", actual).Error; err != nil {
				return nil, err
			}
		}
	}
	return issues, nil
}

// writeHaircutAudit 写一条理发记录审计日志（记录删除/恢复这类不可逆或可回溯动作）。
func writeHaircutAudit(tx *gorm.DB, action string, recordID, operatorID uint, detail string) error {
	if tx == nil {
		tx = database.DB
	}
	operatorName := ""
	var user models.User
	if err := tx.Select("id, real_name, username").First(&user, operatorID).Error; err == nil {
		operatorName = user.RealName
		if strings.TrimSpace(operatorName) == "" {
			operatorName = user.Username
		}
	}
	return tx.Create(&models.BarberAuditLog{
		OperatorID:   operatorID,
		OperatorName: operatorName,
		Action:       action,
		TargetType:   "haircut_record",
		TargetID:     recordID,
		Reason:       detail,
		OperatedAt:   time.Now(),
	}).Error
}
