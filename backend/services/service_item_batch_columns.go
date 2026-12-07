// 服务项目批量操作：导入模板与导出表头的列定义（唯一来源）。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 单一来源约束（design D4）：模板列 MUST 与导出列完全一致，两处 MUST 由本文件的
// 同一份列定义生成，MUST NOT 各自维护一份文案。后续导出服务（5.1）MUST 调
// GetServiceItemExportColumns() 取列，MUST NOT 另写一份表头数组。
package services

import (
	"github.com/xuri/excelize/v2"
)

// 服务项目导入/导出列键（解析与取值按这些键定位列，避免魔法下标）。
const (
	ServiceItemColName     = "item_name"             // 项目名称
	ServiceItemColCategory = "item_category"         // 分类
	ServiceItemColPrice    = "item_price_yuan"       // 价格(元)，导入时 ×100 换算成分
	ServiceItemColDuration = "item_duration_minutes" // 时长(分钟)
	ServiceItemColStatus   = "item_status"           // 上架/下架/1/0
	ServiceItemColSort     = "item_sort"             // 排序
)

// ServiceItemColumn 服务项目模板列 / 导出列。
//
// Key 供导入解析与导出取值定位字段，Header 为列头文案（模板与导出逐字相同），
// Required 标记必填列（项目名称与价格(元)）。
type ServiceItemColumn struct {
	Key      string
	Header   string
	Required bool
}

// serviceItemBatchColumns 唯一一份列清单。顺序即列顺序，模板与导出都取自它。
// 分类为 free text（≤20 字），不在这里强制枚举。
var serviceItemBatchColumns = []ServiceItemColumn{
	{Key: ServiceItemColName, Header: "项目名称", Required: true},
	{Key: ServiceItemColCategory, Header: "分类", Required: false},
	{Key: ServiceItemColPrice, Header: "价格(元)", Required: true},
	{Key: ServiceItemColDuration, Header: "时长(分钟)", Required: false},
	{Key: ServiceItemColStatus, Header: "状态", Required: false},
	{Key: ServiceItemColSort, Header: "排序", Required: false},
}

// serviceItemBatchTemplateNotes 模板的字段说明行（以 # 开头，导入解析时按注释行跳过）。
var serviceItemBatchTemplateNotes = []string{
	"# 字段说明：本文件为服务项目导入模板，示例行可删除；以 # 开头的行不会被导入",
	"# 必填列：项目名称、价格(元)；项目名称不超过 50 字，分类为自由文本不超过 20 字（不强制枚举）",
	"# 价格(元)填元，>=0 且最多两位小数，导入时按 ×100 精确换算为分（如 68.05 元 → 6805 分）",
	"# 时长(分钟)与排序填整数且 >=0；状态填 上架 / 下架 / 1 / 0，留空表示不改（新建默认上架）",
	"# 项目名称在文件内重复时采用最后一行；库中同名多条会判失败并给出原因",
	"# 本模板不含门店列：服务项目为全局配置",
}

// GetServiceItemBatchColumns 返回列定义（唯一来源）。返回副本，避免调用方改写共享切片。
func GetServiceItemBatchColumns() []ServiceItemColumn {
	cols := make([]ServiceItemColumn, len(serviceItemBatchColumns))
	copy(cols, serviceItemBatchColumns)
	return cols
}

// GetServiceItemExportColumns 导出侧取列。
//
// 后续导出服务 MUST 调本函数，MUST NOT 另写一份列清单（与模板同源，见 design D4）。
func GetServiceItemExportColumns() []ServiceItemColumn {
	return GetServiceItemBatchColumns()
}

// GetServiceItemImportTemplate 生成服务项目导入模板（.xlsx）。
//
// 模板含 6 列表头、一行示例数据与以 # 开头的字段说明行（导入解析时跳过 # 行与空行）。
// 返回文件内容与文件名；文件名带 xlsx 扩展名，供 controller 写 Content-Disposition。
func GetServiceItemImportTemplate() ([]byte, string) {
	cols := GetServiceItemBatchColumns()

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	// 第 1 行：表头，顺序即列顺序，文案取自唯一列定义。
	for i, col := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, col.Header)
	}

	// 第 2 行：示例数据（按列顺序，与列数等长）。价格为元口径，示例 68.00 元 = 6800 分。
	sample := []interface{}{
		"精剪",    // 项目名称
		"剪发",    // 分类
		"68.00", // 价格(元)
		"45",    // 时长(分钟)
		"上架",    // 状态
		"1",     // 排序
	}
	for i, v := range sample {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}

	// 第 3 行起：字段说明行，首列以 # 开头。
	for r, note := range serviceItemBatchTemplateNotes {
		cell, _ := excelize.CoordinatesToCellName(1, r+3)
		_ = f.SetCellValue(sheet, cell, note)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, ""
	}
	return buf.Bytes(), "服务项目导入模板.xlsx"
}
