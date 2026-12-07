// 理发店服务项目、门店配置与积分规则的写操作。
//
// 读取逻辑在 barber_config_service.go（GetStoreConfig / GetPointsRule）。
// 分层铁律：本文件 MUST NOT import gin。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"encoding/json"
	"errors"
	"strings"
)

// ==================== 服务项目 ====================

// ServiceItemFilter 服务项目列表筛选。
type ServiceItemFilter struct {
	Keyword  string
	Category string
	Status   int // 0 表示不限
}

// GetServiceItemList 服务项目列表。
func GetServiceItemList(page, pageSize int, filter ServiceItemFilter) ([]models.BarberServiceItem, int64, error) {
	query := database.DB.Model(&models.BarberServiceItem{})

	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		query = query.Where("name LIKE ?", "%"+kw+"%")
	}
	if cat := strings.TrimSpace(filter.Category); cat != "" {
		query = query.Where("category = ?", cat)
	}
	if filter.Status > 0 {
		query = query.Where("status = ?", filter.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.BarberServiceItem
	if err := query.Order("sort ASC, id ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// GetServiceItem 获取单个服务项目。
func GetServiceItem(id uint) (*models.BarberServiceItem, error) {
	var item models.BarberServiceItem
	if err := database.DB.First(&item, id).Error; err != nil {
		return nil, errors.New("服务项目不存在")
	}
	return &item, nil
}

// CreateServiceItemInput 创建服务项目入参。
type CreateServiceItemInput struct {
	Name            string
	Category        string
	PriceCents      int64
	DurationMinutes int
	Sort            int
}

// CreateServiceItem 创建服务项目。
func CreateServiceItem(in CreateServiceItemInput) (*models.BarberServiceItem, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("项目名称不能为空")
	}
	if len([]rune(name)) > 50 {
		return nil, errors.New("项目名称不能超过 50 字")
	}
	if in.PriceCents < 0 {
		return nil, errors.New("单价必须为非负整数（单位：分）")
	}
	if in.DurationMinutes < 0 {
		return nil, errors.New("默认耗时不能为负")
	}

	item := models.BarberServiceItem{
		Name:            name,
		Category:        strings.TrimSpace(in.Category),
		PriceCents:      in.PriceCents,
		DurationMinutes: in.DurationMinutes,
		Status:          models.ServiceItemStatusOn,
		Sort:            in.Sort,
	}
	if err := database.DB.Create(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateServiceItemInput 更新服务项目入参（指针表示「未传则不改」）。
type UpdateServiceItemInput struct {
	Name            *string
	Category        *string
	PriceCents      *int64
	DurationMinutes *int
	Status          *int
	Sort            *int
}

// UpdateServiceItem 更新服务项目。
//
// 改价 MUST NOT 影响历史订单：订单明细冗余了 ItemName 与 UnitPriceCents 快照。
func UpdateServiceItem(id uint, in UpdateServiceItemInput) error {
	var item models.BarberServiceItem
	if err := database.DB.First(&item, id).Error; err != nil {
		return errors.New("服务项目不存在")
	}

	updates := map[string]interface{}{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return errors.New("项目名称不能为空")
		}
		if len([]rune(name)) > 50 {
			return errors.New("项目名称不能超过 50 字")
		}
		updates["name"] = name
	}
	if in.Category != nil {
		updates["category"] = strings.TrimSpace(*in.Category)
	}
	if in.PriceCents != nil {
		if *in.PriceCents < 0 {
			return errors.New("单价必须为非负整数（单位：分）")
		}
		updates["price_cents"] = *in.PriceCents
	}
	if in.DurationMinutes != nil {
		if *in.DurationMinutes < 0 {
			return errors.New("默认耗时不能为负")
		}
		updates["duration_minutes"] = *in.DurationMinutes
	}
	if in.Status != nil {
		if *in.Status != models.ServiceItemStatusOn && *in.Status != models.ServiceItemStatusOff {
			return errors.New("上架状态取值非法")
		}
		updates["status"] = *in.Status
	}
	if in.Sort != nil {
		updates["sort"] = *in.Sort
	}

	if len(updates) == 0 {
		return nil
	}
	return database.DB.Model(&item).Updates(updates).Error
}

// DeleteServiceItem 删除服务项目。
//
// 已被订单引用时 MUST 拒绝删除（改为下架），否则历史订单会失去项目引用。
func DeleteServiceItem(id uint) error {
	var item models.BarberServiceItem
	if err := database.DB.First(&item, id).Error; err != nil {
		return errors.New("服务项目不存在")
	}

	var refCount int64
	if err := database.DB.Model(&models.BarberOrderItem{}).
		Where("item_id = ?", id).Count(&refCount).Error; err != nil {
		return err
	}
	if refCount > 0 {
		return errors.New("该项目已被订单引用，请改为下架")
	}

	var cardCount int64
	if err := database.DB.Model(&models.BarberCard{}).
		Where("item_id = ?", id).Count(&cardCount).Error; err != nil {
		return err
	}
	if cardCount > 0 {
		return errors.New("该项目已被次卡绑定，请改为下架")
	}

	return database.DB.Delete(&item).Error
}

// ==================== 门店配置 ====================

// UpdateStoreConfigInput 更新门店配置入参（指针表示「未传则不改」）。
type UpdateStoreConfigInput struct {
	SubjectType            *int
	DeductionOrder         *int
	PointsPerYuan          *int
	PointsRedeemRate       *int
	PointsDeductCapPercent *int
	PointsBalanceCap       *int
	MaxMembersPerAccount   *int
	LevelSilverCents       *int64
	LevelGoldCents         *int64
	LevelBlackCents        *int64
	CardEnabled            *bool
}

// UpdateStoreConfig 更新门店配置（单例）。
//
// MUST 写审计日志（变更项、变更前后值、操作人、时间）——spec 明确要求。
// 权限由路由上的 store_config:edit 控制（店主）；本方法不重复判角色。
func UpdateStoreConfig(in UpdateStoreConfigInput, operatorID uint) (*models.BarberStoreConfig, error) {
	config, err := GetStoreConfig()
	if err != nil {
		return nil, err
	}

	before := map[string]interface{}{
		"subject_type":              config.SubjectType,
		"deduction_order":           config.DeductionOrder,
		"points_per_yuan":           config.PointsPerYuan,
		"points_redeem_rate":        config.PointsRedeemRate,
		"points_deduct_cap_percent": config.PointsDeductCapPercent,
		"points_balance_cap":        config.PointsBalanceCap,
		"max_members_per_account":   config.MaxMembersPerAccount,
		"level_silver_cents":        config.LevelSilverCents,
		"level_gold_cents":          config.LevelGoldCents,
		"level_black_cents":         config.LevelBlackCents,
		"card_enabled":              config.CardEnabled,
	}

	updates := map[string]interface{}{}
	if in.SubjectType != nil {
		if *in.SubjectType != models.SubjectTypeIndividual && *in.SubjectType != models.SubjectTypeEnterprise {
			return nil, errors.New("门店主体类型取值非法")
		}
		updates["subject_type"] = *in.SubjectType
	}
	if in.DeductionOrder != nil {
		if *in.DeductionOrder != models.DeductionOrderGiftFirst && *in.DeductionOrder != models.DeductionOrderPrincipalFirst {
			return nil, errors.New("储值扣减顺序取值非法")
		}
		updates["deduction_order"] = *in.DeductionOrder
	}
	if in.PointsPerYuan != nil {
		if *in.PointsPerYuan < 0 {
			return nil, errors.New("积分值不能为负")
		}
		updates["points_per_yuan"] = *in.PointsPerYuan
	}
	if in.PointsRedeemRate != nil {
		if *in.PointsRedeemRate <= 0 {
			return nil, errors.New("抵扣比例必须为正整数")
		}
		updates["points_redeem_rate"] = *in.PointsRedeemRate
	}
	if in.PointsDeductCapPercent != nil {
		if *in.PointsDeductCapPercent < 0 || *in.PointsDeductCapPercent > 100 {
			return nil, errors.New("抵扣上限百分比须在 0 至 100 之间")
		}
		updates["points_deduct_cap_percent"] = *in.PointsDeductCapPercent
	}
	if in.PointsBalanceCap != nil {
		if *in.PointsBalanceCap <= 0 {
			return nil, errors.New("积分余额上限必须为正整数")
		}
		updates["points_balance_cap"] = *in.PointsBalanceCap
	}
	if in.MaxMembersPerAccount != nil {
		if *in.MaxMembersPerAccount < 1 || *in.MaxMembersPerAccount > 20 {
			return nil, errors.New("单账户成员数上限须在 1 至 20 之间")
		}
		updates["max_members_per_account"] = *in.MaxMembersPerAccount
	}

	// 等级阈值：必须逐级递增（spec 明确要求）。
	silver, gold, black := config.LevelSilverCents, config.LevelGoldCents, config.LevelBlackCents
	if in.LevelSilverCents != nil {
		silver = *in.LevelSilverCents
	}
	if in.LevelGoldCents != nil {
		gold = *in.LevelGoldCents
	}
	if in.LevelBlackCents != nil {
		black = *in.LevelBlackCents
	}
	if in.LevelSilverCents != nil || in.LevelGoldCents != nil || in.LevelBlackCents != nil {
		if silver < 0 || gold < 0 || black < 0 {
			return nil, errors.New("会员等级阈值不能为负")
		}
		if !(silver <= gold && gold <= black) {
			return nil, errors.New("会员等级阈值必须逐级递增")
		}
		updates["level_silver_cents"] = silver
		updates["level_gold_cents"] = gold
		updates["level_black_cents"] = black
	}

	if in.CardEnabled != nil {
		updates["card_enabled"] = *in.CardEnabled
	}

	if len(updates) == 0 {
		return config, nil
	}

	if err := database.DB.Model(&models.BarberStoreConfig{}).
		Where("id = ?", config.ID).Updates(updates).Error; err != nil {
		return nil, err
	}

	after, err := GetStoreConfig()
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:      models.BarberAuditActionStoreConfigEdit,
		TargetType:  models.BarberAuditTargetStoreConfig,
		TargetID:    config.ID,
		BeforeValue: mustJSON(before),
		AfterValue: mustJSON(map[string]interface{}{
			"subject_type":              after.SubjectType,
			"deduction_order":           after.DeductionOrder,
			"points_per_yuan":           after.PointsPerYuan,
			"points_redeem_rate":        after.PointsRedeemRate,
			"points_deduct_cap_percent": after.PointsDeductCapPercent,
			"points_balance_cap":        after.PointsBalanceCap,
			"max_members_per_account":   after.MaxMembersPerAccount,
			"level_silver_cents":        after.LevelSilverCents,
			"level_gold_cents":          after.LevelGoldCents,
			"level_black_cents":         after.LevelBlackCents,
			"card_enabled":              after.CardEnabled,
		}),
		Reason:     "门店配置变更",
		OperatorID: operatorID,
	})

	return after, nil
}

// ==================== 积分规则 ====================

// GetPointsRuleList 积分规则列表。
func GetPointsRuleList() ([]models.BarberPointsRule, error) {
	var list []models.BarberPointsRule
	if err := database.DB.Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// UpdatePointsRuleInput 更新积分规则入参。
type UpdatePointsRuleInput struct {
	PointsValue *int
	Enabled     *bool
}

// UpdatePointsRule 更新积分规则。
//
// 规则键 MUST NOT 修改（幂等键与发放逻辑依赖它），只允许改积分值与启用状态。
func UpdatePointsRule(id uint, in UpdatePointsRuleInput) error {
	var rule models.BarberPointsRule
	if err := database.DB.First(&rule, id).Error; err != nil {
		return errors.New("积分规则不存在")
	}

	updates := map[string]interface{}{}
	if in.PointsValue != nil {
		if *in.PointsValue < 0 {
			return errors.New("积分值不能为负")
		}
		updates["points_value"] = *in.PointsValue
	}
	if in.Enabled != nil {
		updates["enabled"] = *in.Enabled
	}
	if len(updates) == 0 {
		return nil
	}
	return database.DB.Model(&rule).Updates(updates).Error
}

// ==================== 内部工具 ====================

// mustJSON 序列化为审计用的 JSON 文本；失败时返回可读占位而非 panic。
func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `"<序列化失败>"`
	}
	return string(b)
}

// 编译期断言：utils 的金额校验在本文件被引用（避免误删 import）。
var _ = utils.ValidateCents
