package services

import (
	"bytes"
	"strings"
	"testing"

	"base-backend/database"
	"base-backend/models"

	"github.com/xuri/excelize/v2"
)

// readServiceItemExportRows 打开导出的 xlsx，返回首个 sheet 的全部行。
func readServiceItemExportRows(t *testing.T, content []byte) [][]string {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("导出内容不是合法 xlsx: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetList()[0])
	if err != nil {
		t.Fatalf("读 sheet 失败: %v", err)
	}
	return rows
}

// Test_ServiceItemBatchExport_HeadersMatchTemplate 导出表头与模板列定义逐字一致。
func Test_ServiceItemBatchExport_HeadersMatchTemplate(t *testing.T) {
	setupBarberTestDB(t)
	content, filename, err := ExportServiceItems(ServiceItemFilter{})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if !strings.HasSuffix(filename, ".xlsx") {
		t.Fatalf("文件名应为 xlsx，实际 %q", filename)
	}

	rows := readServiceItemExportRows(t, content)
	if len(rows) == 0 {
		t.Fatal("导出内容缺少表头")
	}
	cols := GetServiceItemBatchColumns()
	if len(rows[0]) < len(cols) {
		t.Fatalf("导出表头列数 %d 少于列定义 %d", len(rows[0]), len(cols))
	}
	for i, col := range cols {
		if rows[0][i] != col.Header {
			t.Fatalf("第 %d 列表头应为 %q，实际 %q", i+1, col.Header, rows[0][i])
		}
	}
}

// Test_ServiceItemBatchExport_FollowsFilter 导出与列表同口径：行数等于同条件列表 total。
func Test_ServiceItemBatchExport_FollowsFilter(t *testing.T) {
	setupBarberTestDB(t)
	seedServiceItemForImport(t, "男士精剪", "剪发", 6800, 45)
	seedServiceItemForImport(t, "女士剪发", "剪发", 9800, 60)
	seedServiceItemForImport(t, "数码烫", "烫染", 59800, 180)
	if err := database.DB.Model(&models.BarberServiceItem{}).
		Where("name = ?", "女士剪发").Update("status", models.ServiceItemStatusOff).Error; err != nil {
		t.Fatal(err)
	}

	filter := ServiceItemFilter{Category: "剪发", Status: models.ServiceItemStatusOn}
	_, total, err := GetServiceItemList(1, 100, filter)
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}

	content, _, err := ExportServiceItems(filter)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	rows := readServiceItemExportRows(t, content)
	dataRows := len(rows) - 1 // 去掉表头
	if int64(dataRows) != total {
		t.Fatalf("导出行数 %d 应与列表 total %d 一致", dataRows, total)
	}
	if total != 1 {
		t.Fatalf("筛选条件应只命中 1 条（男士精剪），实际 %d", total)
	}
	if rows[1][0] != "男士精剪" || rows[1][2] != "68.00" || rows[1][4] != "上架" {
		t.Fatalf("导出内容不符，实际 %v", rows[1])
	}
}
