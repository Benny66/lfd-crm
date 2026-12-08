// 服务项目批量导出。
//
// 列取自 service_item_batch_columns.go 的唯一列定义（与导入模板同源）；
// 筛选直接复用 GetServiceItemList，不另写一套条件，避免与列表口径漂移。
// 分层铁律：本文件 MUST NOT import gin。
package services

import (
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"
)

// serviceItemExportPageSize 导出取全量的分页尺寸：服务项目是低频小表，
// 取一个足够大的页即可，不引入新的查询分支。
const serviceItemExportPageSize = 100000

// ExportServiceItems 按列表同口径筛选后导出 xlsx，返回文件内容与文件名。
//
// MUST NOT 按门店过滤（服务项目没有门店维度）。
func ExportServiceItems(filter ServiceItemFilter) ([]byte, string, error) {
	items, _, err := GetServiceItemList(1, serviceItemExportPageSize, filter)
	if err != nil {
		return nil, "", err
	}

	cols := GetServiceItemExportColumns()
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	for i, col := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, col.Header)
	}

	for r, item := range items {
		row := r + 2
		values := map[string]interface{}{
			ServiceItemColName:     item.Name,
			ServiceItemColCategory: item.Category,
			// 导出价格回到「元」口径，与模板/导入一致，保留两位小数。
			ServiceItemColPrice:    fmt.Sprintf("%.2f", float64(item.PriceCents)/100),
			ServiceItemColDuration: item.DurationMinutes,
			ServiceItemColStatus:   serviceItemStatusLabel(item.Status),
			ServiceItemColSort:     item.Sort,
		}
		for i, col := range cols {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			_ = f.SetCellValue(sheet, cell, values[col.Key])
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("服务项目_%s.xlsx", time.Now().Format("20060102"))
	return buf.Bytes(), filename, nil
}

// serviceItemStatusLabel 状态列的展示文案，与导入侧接受的「上架 / 下架」保持一致。
func serviceItemStatusLabel(status int) string {
	if status == 0 {
		return "下架"
	}
	return "上架"
}
