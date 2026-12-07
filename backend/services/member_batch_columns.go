// 客户档案批量操作：导入模板与导出表头的列定义（唯一来源）。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 单一来源约束（design D7）：模板列 MUST 与导出列完全一致，两处 MUST 由本文件的
// 同一份列定义生成，MUST NOT 各自维护一份文案。导出服务 MUST 调 GetMemberExportColumns()
// 取列，MUST NOT 另写列清单。
package services

import (
	"github.com/xuri/excelize/v2"
)

// 客户档案导入/导出列键（解析与取值按这些键定位列，避免魔法下标）。
const (
	MemberColPhone         = "phone"          // 账户手机号
	MemberColTitle         = "title"          // 账户称呼
	MemberColMemberName    = "member_name"    // 成员姓名
	MemberColRelation      = "relation"       // 与户主关系
	MemberColSourceChannel = "source_channel" // 来源渠道
	MemberColBirthday      = "birthday"       // 生日
	MemberColRemark        = "remark"         // 备注
)

// MemberColumn 客户档案模板列 / 导出列。
//
// Key 供导入解析与导出取值定位字段，Header 为列头文案（模板与导出逐字相同）。
type MemberColumn struct {
	Key    string
	Header string
}

// memberBatchColumns 唯一一份列清单。顺序即列顺序，模板与导出都取自它。
var memberBatchColumns = []MemberColumn{
	{Key: MemberColPhone, Header: "账户手机号"},
	{Key: MemberColTitle, Header: "账户称呼"},
	{Key: MemberColMemberName, Header: "成员姓名"},
	{Key: MemberColRelation, Header: "与户主关系"},
	{Key: MemberColSourceChannel, Header: "来源渠道"},
	{Key: MemberColBirthday, Header: "生日"},
	{Key: MemberColRemark, Header: "备注"},
}

// memberBatchTemplateNotes 模板的字段说明行（以 # 开头，导入解析时按注释行跳过）。
var memberBatchTemplateNotes = []string{
	"# 字段说明：本文件为客户档案导入模板，示例行可删除；以 # 开头的行不会被导入",
	"# 账户手机号必填且为大陆 11 位（可带空格或横线，导入时自动规范化）",
	"# 成员姓名必填，不超过 20 字；成员姓名即该账户的首位成员",
	"# 生日格式 YYYY-MM-DD，可留空，且不得晚于今天",
	"# 与户主关系填 1-5（1 本人 / 2 配偶 / 3 子女 / 4 父母 / 5 其他），可留空",
	"# 来源渠道填 1-8（1 自然到店 / 2 老客推荐 / 3 美团 / 4 大众点评 / 5 抖音 / 6 小红书 / 7 微信 / 8 其他），可留空",
	"# 账户称呼留空时默认取成员姓名；备注不超过 500 字",
	"# 同一手机号在文件内重复时只采用最后一行；库中已存在的手机号会被跳过",
}

// GetMemberBatchColumns 返回列定义（唯一来源）。返回副本，避免调用方改写共享切片。
func GetMemberBatchColumns() []MemberColumn {
	cols := make([]MemberColumn, len(memberBatchColumns))
	copy(cols, memberBatchColumns)
	return cols
}

// GetMemberExportColumns 导出侧取列。
//
// 导出 MUST 调本函数，MUST NOT 另写一份列清单（与模板同源，见 design D7）。
func GetMemberExportColumns() []MemberColumn {
	return GetMemberBatchColumns()
}

// GetMemberImportTemplate 生成客户档案导入模板（.xlsx）。
//
// 模板含 7 列表头、一行示例数据与以 # 开头的字段说明行（导入解析时跳过 # 行与空行）。
// 返回文件内容与文件名。
func GetMemberImportTemplate() ([]byte, string) {
	cols := GetMemberBatchColumns()

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	// 第 1 行：表头，顺序即列顺序。
	for i, col := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, col.Header)
	}

	// 第 2 行：示例数据（按列顺序，与列数等长）。
	sample := []interface{}{
		"13800000000", // 账户手机号
		"王姐",          // 账户称呼
		"王姐",          // 成员姓名
		"1",           // 与户主关系
		"1",           // 来源渠道
		"1990-01-01",  // 生日
		"示例行，可删除",     // 备注
	}
	for i, v := range sample {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}

	// 第 3 行起：字段说明行，首列以 # 开头。
	for r, note := range memberBatchTemplateNotes {
		cell, _ := excelize.CoordinatesToCellName(1, r+3)
		_ = f.SetCellValue(sheet, cell, note)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, ""
	}
	return buf.Bytes(), "客户档案导入模板.xlsx"
}
