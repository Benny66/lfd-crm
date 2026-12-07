package database

import (
	"log"

	"base-backend/models"
)

// seedDefaultServiceItems 按 name 幂等写入系统默认服务项目。
//
// 逐项按 name 精确匹配（与 seed-demo 的 seedItems 同一行为原型）：
//   - 命中同名行 → 整行跳过，不更新任何字段，店长改过的价格 / 分类 /
//     时长 / 状态 / 排序全部保留；
//   - 未命中 → 创建一个上架项目，字段取 DefaultServiceItems 的定义值。
//
// 删除视为缺失：被店长删掉的默认项下次启动会按默认原值重建（design 开放问题 1）。
func seedDefaultServiceItems() {
	for _, def := range models.DefaultServiceItems {
		var existing models.BarberServiceItem
		res := DB.Where("name = ?", def.Name).Limit(1).Find(&existing)
		if res.Error != nil {
			log.Printf("查询默认服务项目 %s 失败: %v", def.Name, res.Error)
			continue
		}
		if res.RowsAffected > 0 {
			continue
		}
		item := models.BarberServiceItem{
			Name:            def.Name,
			Category:        def.Category,
			PriceCents:      def.PriceCents,
			DurationMinutes: def.DurationMinutes,
			Status:          models.ServiceItemStatusOn,
			Sort:            def.Sort,
		}
		if err := DB.Create(&item).Error; err != nil {
			log.Printf("创建默认服务项目 %s 失败: %v", def.Name, err)
		}
	}
}
