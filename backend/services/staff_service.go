package services

import (
	"base-backend/database"
	"base-backend/models"
	"errors"
	"strings"
)

// 员工管理服务（openspec/changes/add-stylist-management）。
// 分层铁律：本文件 MUST NOT import gin；业务错误用 errors.New，由 controller 映射响应码。

// StaffItem 员工列表行：模型字段 + 关联账号用户名（未关联为空串）。
type StaffItem struct {
	models.BarberStaff
	Username string `json:"username"`
}

// CreateStaffInput 新增员工入参；UserID 为 nil 表示不关联账号。
type CreateStaffInput struct {
	StaffNo   string `json:"staff_no"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	StaffType string `json:"staff_type"`
	UserID    *uint  `json:"user_id"`
	Sort      int    `json:"sort"`
}

// UpdateStaffInput 编辑只允许改岗位与状态，其余字段即使传入也被忽略。
type UpdateStaffInput struct {
	StaffType *string `json:"staff_type"`
	Status    *int    `json:"status"`
}

// ListStaff 返回全部员工（含停用）及关联账号用户名。
func ListStaff() ([]StaffItem, error) {
	var staffs []models.BarberStaff
	if err := database.DB.Order("sort ASC, id ASC").Find(&staffs).Error; err != nil {
		return nil, err
	}
	users := loadStaffUsers(staffs)
	out := make([]StaffItem, 0, len(staffs))
	for _, s := range staffs {
		username := ""
		if s.UserID != nil {
			if u, ok := users[*s.UserID]; ok {
				username = u.Username
			}
		}
		out = append(out, StaffItem{BarberStaff: s, Username: username})
	}
	return out, nil
}

// CreateStaff 新增员工：工号唯一、姓名非空且 ≤50、岗位白名单；可未关联账号。
func CreateStaff(in CreateStaffInput) (*models.BarberStaff, error) {
	staffNo := strings.TrimSpace(in.StaffNo)
	if staffNo == "" {
		return nil, errors.New("工号不能为空")
	}
	var count int64
	if err := database.DB.Model(&models.BarberStaff{}).Where("staff_no = ?", staffNo).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("工号已存在")
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("姓名不能为空")
	}
	if len(name) > 50 {
		return nil, errors.New("姓名不能超过50字")
	}
	if !validStaffType(in.StaffType) {
		return nil, errors.New("无效的岗位类型")
	}
	if in.UserID != nil {
		if err := ensureUserAvailable(*in.UserID); err != nil {
			return nil, err
		}
	}

	staff := models.BarberStaff{
		StaffNo: staffNo, Name: name, Phone: strings.TrimSpace(in.Phone),
		StaffType: in.StaffType, UserID: in.UserID,
		Status: models.StaffStatusOn, Sort: in.Sort,
	}
	if err := database.DB.Create(&staff).Error; err != nil {
		return nil, err
	}
	return &staff, nil
}

// UpdateStaff 编辑员工：只改 StaffType 与 Status；岗位非法时拒绝，不写库。
func UpdateStaff(staffID uint, in UpdateStaffInput) error {
	var staff models.BarberStaff
	if err := database.DB.First(&staff, staffID).Error; err != nil {
		return errors.New("员工不存在")
	}
	if in.StaffType != nil && !validStaffType(*in.StaffType) {
		return errors.New("无效的岗位类型")
	}
	if in.Status != nil && *in.Status != models.StaffStatusOn && *in.Status != models.StaffStatusOff {
		return errors.New("无效的状态")
	}

	updates := make(map[string]interface{})
	if in.StaffType != nil {
		updates["staff_type"] = *in.StaffType
	}
	if in.Status != nil {
		updates["status"] = *in.Status
	}
	if len(updates) == 0 {
		return nil
	}
	return database.DB.Model(&models.BarberStaff{}).Where("id = ?", staffID).Updates(updates).Error
}

// LinkUser 关联账号：用户须存在且未被其他员工关联；
// 唯一索引是最终兜底（并发下由 DB 拒绝重复）。
func LinkUser(staffID, userID uint) error {
	var staff models.BarberStaff
	if err := database.DB.First(&staff, staffID).Error; err != nil {
		return errors.New("员工不存在")
	}
	if staff.UserID != nil && *staff.UserID == userID {
		return nil // 幂等：已关联同一账号
	}
	if err := ensureUserAvailable(userID); err != nil {
		return err
	}
	return database.DB.Model(&models.BarberStaff{}).Where("id = ?", staffID).
		Update("user_id", userID).Error
}

// UnlinkUser 解绑账号：只置 user_id = NULL，不删用户、不改订单归属。
func UnlinkUser(staffID uint) error {
	var staff models.BarberStaff
	if err := database.DB.First(&staff, staffID).Error; err != nil {
		return errors.New("员工不存在")
	}
	return database.DB.Model(&models.BarberStaff{}).Where("id = ?", staffID).
		Update("user_id", nil).Error
}

// validStaffType 岗位白名单：新增岗位只加常量与本函数分支，不改表、不迁移。
func validStaffType(t string) bool {
	switch t {
	case models.StaffTypeBarber, models.StaffTypeManager,
		models.StaffTypeReceptionist, models.StaffTypeTechnician:
		return true
	}
	return false
}

// ensureUserAvailable 校验账号存在且尚未关联其他员工。
func ensureUserAvailable(userID uint) error {
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return errors.New("用户不存在或已被其他员工关联")
	}
	var count int64
	if err := database.DB.Model(&models.BarberStaff{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return errors.New("用户不存在或已被其他员工关联")
	}
	return nil
}
