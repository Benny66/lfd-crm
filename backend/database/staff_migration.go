package database

import (
	"base-backend/models"
	"fmt"
	"log"
	"sort"
	"strings"

	"gorm.io/gorm"
)

// migrateStylistIDsToStaff 一次性把历史 stylist_id（原 user.id）改写为员工 id。
//
// 调用方 MUST 用「迁移前 barber_staff 表不存在」作为闸门（见 database.Init），
// 本函数自身不判断闸门，便于测试直接调用。整个流程在一个事务内完成：
// 旧 id 集合 → 映射（复用同 user_id 员工 / 新建 barber）→ 原子改写两表。
func migrateStylistIDsToStaff() error {
	oldIDs, err := collectNonZeroStylistIDs(DB)
	if err != nil {
		return fmt.Errorf("读取历史 stylist_id 失败: %w", err)
	}
	if len(oldIDs) == 0 {
		return nil // 空库：无历史数据，不建任何员工
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		mapping, err := buildStaffMapping(tx, oldIDs)
		if err != nil {
			return err
		}
		// 直接用表名写原生 SQL：两表都是固定常量，且绕过 GORM 软删除作用域，
		// 保证回收站里的理发记录还原后也指向员工而不是旧 user.id。
		if err := rewriteStylistIDs(tx, "barber_orders", oldIDs, mapping); err != nil {
			return fmt.Errorf("迁移 barber_orders.stylist_id 失败: %w", err)
		}
		if err := rewriteStylistIDs(tx, "barber_haircut_records", oldIDs, mapping); err != nil {
			return fmt.Errorf("迁移 barber_haircut_records.stylist_id 失败: %w", err)
		}
		log.Printf("历史发型师 ID 迁移完成：%d 个旧 ID 已映射到员工表", len(mapping))
		return nil
	})
}

// collectNonZeroStylistIDs 取两表 stylist_id 非 0 值的并集（跳过「未指定」哨兵）。
// 排序让员工按旧 id 升序创建，映射可复现，便于排查与写测试。
func collectNonZeroStylistIDs(db *gorm.DB) ([]uint, error) {
	seen := make(map[uint]bool)
	for _, model := range []interface{}{&models.BarberOrder{}, &models.BarberHaircutRecord{}} {
		var ids []uint
		if err := db.Unscoped().Model(model).
			Where("stylist_id <> 0").Distinct().Pluck("stylist_id", &ids).Error; err != nil {
			return nil, err
		}
		for _, id := range ids {
			if id != 0 {
				seen[id] = true
			}
		}
	}
	out := make([]uint, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// buildStaffMapping 为每个旧 id 建立 旧 user.id → staff.id 映射。
// 已存在 user_id = 旧 id 的员工时直接复用（店长手工改名 / 建号不会被覆盖）。
func buildStaffMapping(tx *gorm.DB, oldIDs []uint) (map[uint]uint, error) {
	mapping := make(map[uint]uint, len(oldIDs))
	for _, oldID := range oldIDs {
		var staff models.BarberStaff
		res := tx.Where("user_id = ?", oldID).Order("id ASC").Limit(1).Find(&staff)
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 0 {
			name := fmt.Sprintf("员工%d", oldID)
			var user models.User
			ures := tx.Where("id = ?", oldID).Limit(1).Find(&user)
			if ures.Error != nil {
				return nil, ures.Error
			}
			if ures.RowsAffected > 0 && strings.TrimSpace(user.RealName) != "" {
				name = user.RealName
			}
			userID := oldID
			staff = models.BarberStaff{
				StaffNo:   fmt.Sprintf("MIG-%d", oldID),
				Name:      name,
				StaffType: models.StaffTypeBarber,
				UserID:    &userID,
				Status:    models.StaffStatusOn,
				Sort:      0,
			}
			if err := tx.Create(&staff).Error; err != nil {
				return nil, err
			}
		}
		mapping[oldID] = staff.ID
	}
	return mapping, nil
}

// rewriteStylistIDs 用单条 CASE 原子改写 stylist_id。
//
// 刻意不用「逐项 UPDATE ... WHERE stylist_id = 旧 id」的循环：员工 id 与旧 user.id
// 可能存在交叉（A 映射到 B、B 映射到 C），循环会把刚改写的 B 行二次更新成 C。
// CASE 在同一条语句里基于原始值求值，天然规避该链式覆盖；WHERE 限定只动待迁移行，
// stylist_id = 0 的行不会被命中。
func rewriteStylistIDs(tx *gorm.DB, table string, oldIDs []uint, mapping map[uint]uint) error {
	var caseExpr strings.Builder
	caseExpr.WriteString("CASE stylist_id")
	args := make([]interface{}, 0, len(oldIDs)*3)
	for _, oldID := range oldIDs {
		caseExpr.WriteString(" WHEN ? THEN ?")
		args = append(args, oldID, mapping[oldID])
	}
	caseExpr.WriteString(" ELSE stylist_id END")

	placeholders := make([]string, 0, len(oldIDs))
	for _, oldID := range oldIDs {
		placeholders = append(placeholders, "?")
		args = append(args, oldID)
	}
	sql := fmt.Sprintf("UPDATE %s SET stylist_id = %s WHERE stylist_id IN (%s)",
		table, caseExpr.String(), strings.Join(placeholders, ","))
	return tx.Exec(sql, args...).Error
}
