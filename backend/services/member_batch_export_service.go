// 客户档案导出：按当前列表筛选条件生成 .xlsx，手机号一律脱敏。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束（design D7）：
//   - 列定义 MUST 取自 member_batch_columns.go 的同一份清单（GetMemberExportColumns），
//     MUST NOT 另写一份列文案；
//   - 手机号 MUST 调 utils.MaskPhone（存量存在 7–10 位短号，自写截取会退化成明文）；
//   - MUST NOT 输出余额、积分、微信、头像、账户状态、会员等级；
//   - 单次上限 models.ExportMaxRows，判据为未分页命中总数，超限 MUST NOT 生成文件。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"errors"
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"
)

// ErrExportTooManyRows 导出命中行数超过单次上限（controller 转业务码 400）。
var ErrExportTooManyRows = errors.New(
	fmt.Sprintf("单次导出不能超过 %d 行，请缩小筛选范围", models.ExportMaxRows))

// memberExportRow 导出一行所需的成员 + 账户字段（只读，MUST NOT 读资产字段）。
type memberExportRow struct {
	models.BarberMember
	// Phone 账户手机号（导出前 MUST 经 MaskPhone 脱敏）
	Phone string
	// Title 账户称呼
	Title string
}

// ExportMembers 按当前列表筛选条件导出客户档案为 .xlsx。
//
// 筛选条件 MUST 与 GET /api/members 一致：直接复用 MemberListFilter 与 GetMemberList
// 的筛选语义（不另写一套筛选条件，避免两处漂移）；行数一致性由
// Test_MemberBatchExport_FollowsFilter 兜住。
//
// 命中总数超过 models.ExportMaxRows 时 MUST NOT 进入生成阶段，直接返回
// ErrExportTooManyRows（判据用未分页 total，MUST NOT 边写边判）。
func ExportMembers(filter MemberListFilter) (content []byte, filename string, err error) {
	// 一次查询同时拿到命中总数与（不超过上限的）行：pageSize 取上限 + 1，
	// 使 total 超限时立刻可判、且无需额外 Count 查询。
	briefs, total, err := GetMemberList(1, models.ExportMaxRows+1, filter)
	if err != nil {
		return nil, "", err
	}
	if total > models.ExportMaxRows {
		return nil, "", ErrExportTooManyRows
	}
	if total == 0 {
		return exportMemberRows(nil)
	}

	ids := make([]uint, 0, len(briefs))
	for _, b := range briefs {
		ids = append(ids, b.ID)
	}

	var rows []memberExportRow
	if err := database.DB.Model(&models.BarberMember{}).
		Select("barber_members.*, barber_accounts.phone AS phone, barber_accounts.title AS title").
		Joins("JOIN barber_accounts ON barber_accounts.id = barber_members.account_id").
		Where("barber_members.id IN ?", ids).
		Order("barber_members.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, "", err
	}

	return exportMemberRows(rows)
}

// exportMemberRows 按唯一列定义生成 xlsx 内容与带日期的文件名。
func exportMemberRows(rows []memberExportRow) ([]byte, string, error) {
	columns := GetMemberExportColumns()

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	// 第 1 行：表头（与导入模板逐字相同，同一份列定义）。
	for i, col := range columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, col.Header); err != nil {
			return nil, "", err
		}
	}

	// 数据行：按列 Key 取值，MUST NOT 按下标硬编码。
	for r, row := range rows {
		for c, col := range columns {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			if err := f.SetCellValue(sheet, cell, memberExportCellValue(col.Key, row)); err != nil {
				return nil, "", err
			}
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("客户档案_%s.xlsx", time.Now().Format("20060102"))
	return buf.Bytes(), filename, nil
}

// memberExportCellValue 按列键取单元格值。
//
// 手机号列 MUST 调 utils.MaskPhone；不存在的列键返回空串（由列清单与取值的
// 单元测试兜住，避免新增列时静默导出空列）。
func memberExportCellValue(key string, row memberExportRow) interface{} {
	switch key {
	case MemberColPhone:
		return utils.MaskPhone(row.Phone)
	case MemberColTitle:
		return row.Title
	case MemberColMemberName:
		return row.Name
	case MemberColRelation:
		return row.Relation
	case MemberColSourceChannel:
		return row.SourceChannel
	case MemberColBirthday:
		if row.Birthday == nil {
			return ""
		}
		return row.Birthday.Format("2006-01-02")
	case MemberColRemark:
		return row.Remark
	default:
		return ""
	}
}
