// 理发店门店配置与积分规则的读取逻辑。
//
// 本文件只提供「读取」与默认值兜底；配置的更新在 barber_catalog_service.go。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"errors"

	"gorm.io/gorm"
)

// defaultStoreConfig 门店配置默认值。
//
// 用于「配置记录尚未创建」的极端场景（正常情况下 initBarberBaseData 已建单例），
// 保证业务不因配置缺失而 500——但取值是明确的保守默认，不是随机兜底。
func defaultStoreConfig() *models.BarberStoreConfig {
	return &models.BarberStoreConfig{
		SubjectType:            models.SubjectTypeIndividual,
		DeductionOrder:         models.DeductionOrderGiftFirst,
		PointsPerYuan:          1,
		PointsRedeemRate:       100,
		PointsDeductCapPercent: 20,
		PointsBalanceCap:       100000,
		MaxMembersPerAccount:   6,
		CardEnabled:            true,
	}
}

// GetStoreConfig 读取门店配置（单例）。
//
// 记录不存在时返回默认值而非报错：业务调用方（开单、充值、成员上限校验）
// 都需要一个可用配置，返回错误会让所有业务链路因配置未初始化而不可用。
func GetStoreConfig() (*models.BarberStoreConfig, error) {
	var config models.BarberStoreConfig
	err := database.DB.Order("id ASC").First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaultStoreConfig(), nil
	}
	if err != nil {
		return nil, err
	}
	return &config, nil
}

// GetPointsRule 按规则键读取积分规则。
//
// 规则不存在时返回 nil（调用方据此判定「不发放」），不报错：
// 规则被删除与规则被停用对业务的效果一致，都不应发放。
func GetPointsRule(ruleKey string) (*models.BarberPointsRule, error) {
	var rule models.BarberPointsRule
	err := database.DB.Where("rule_key = ?", ruleKey).First(&rule).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rule, nil
}
