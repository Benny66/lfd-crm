package services

import (
	"base-backend/database"
	"base-backend/models"
	"strconv"
	"strings"
)

// 发型师名字来源统一收口（design D5）：迁移后订单 / 理发记录的 stylist_id 已是
// staff.id，从 users 表按 id 取名会取错人或空。展示名按
// staff.name → 关联账号 real_name → username → staff.id 字符串 兜底。

// GetStaffDisplayNames 按员工 id 批量取展示名。查不到的 id 不进 map，
// 由调用方决定「未指定」等兜底文案；查库失败同样返回空 map（与既有取名逻辑一致，
// 不让展示层的取数失败阻断列表 / 报表主流程）。
func GetStaffDisplayNames(ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	staffIDs := normalizeStaffIDs(ids)
	if len(staffIDs) == 0 {
		return result
	}

	staffs := loadStaffRows(staffIDs)
	users := loadStaffUsers(staffs)
	for _, s := range staffs {
		name := strings.TrimSpace(s.Name)
		if name == "" && s.UserID != nil {
			if u, ok := users[*s.UserID]; ok {
				name = strings.TrimSpace(u.RealName)
				if name == "" {
					name = strings.TrimSpace(u.Username)
				}
			}
		}
		if name == "" {
			name = strconv.FormatUint(uint64(s.ID), 10)
		}
		result[s.ID] = name
	}
	return result
}

// GetStaffContacts 按员工 id 取关联账号用户名（未关联 / 查不到时为空串），
// 供发型师候选项补 username，修复前端 real_name 为空时显示数字 id。
func GetStaffContacts(ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	staffIDs := normalizeStaffIDs(ids)
	if len(staffIDs) == 0 {
		return result
	}

	staffs := loadStaffRows(staffIDs)
	users := loadStaffUsers(staffs)
	for _, s := range staffs {
		if s.UserID == nil {
			continue
		}
		if u, ok := users[*s.UserID]; ok {
			result[s.ID] = u.Username
		}
	}
	return result
}

// normalizeStaffIDs 剔除 0（未指定）与重复 id，保序。
func normalizeStaffIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// loadStaffRows 一次 IN 查询取员工 id / name / user_id。
func loadStaffRows(ids []uint) []models.BarberStaff {
	var staffs []models.BarberStaff
	if err := database.DB.Model(&models.BarberStaff{}).
		Select("id, name, user_id").Where("id IN ?", ids).Find(&staffs).Error; err != nil {
		return nil
	}
	return staffs
}

// loadStaffUsers 按需一次 IN 查询取关联账号的 id / real_name / username / status。
func loadStaffUsers(staffs []models.BarberStaff) map[uint]models.User {
	result := make(map[uint]models.User)
	userIDs := make([]uint, 0, len(staffs))
	for _, s := range staffs {
		if s.UserID != nil && *s.UserID > 0 {
			userIDs = append(userIDs, *s.UserID)
		}
	}
	if len(userIDs) == 0 {
		return result
	}
	var users []models.User
	if err := database.DB.Model(&models.User{}).
		Select("id, real_name, username, status").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return result
	}
	for _, u := range users {
		result[u.ID] = u
	}
	return result
}
