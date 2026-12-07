package services

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// readServiceItemTemplateRows 生成模板并读回逐行内容（测试辅助）。
func readServiceItemTemplateRows(t *testing.T) ([][]string, string) {
	t.Helper()

	content, filename := GetServiceItemImportTemplate()
	if len(content) == 0 {
		t.Fatal("模板内容 MUST 非空")
	}
	if !strings.HasPrefix(string(content[:2]), "PK") {
		t.Fatal("模板 MUST 为 xlsx（zip）文件流")
	}

	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("模板无法被 excelize 解析: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		t.Fatal("模板 MUST 含工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		t.Fatalf("读取模板行失败: %v", err)
	}
	return rows, filename
}

// Test_ServiceItemBatchTemplate_ContainsHeaderSampleAndNote
// 场景「下载模板成功」：xlsx 首行 6 列表头逐字固定、1 行示例数据、至少 1 行以 # 开头的字段说明。
func Test_ServiceItemBatchTemplate_ContainsHeaderSampleAndNote(t *testing.T) {
	rows, filename := readServiceItemTemplateRows(t)

	if !strings.HasSuffix(filename, ".xlsx") {
		t.Fatalf("模板文件名 MUST 为 .xlsx，实际 %q", filename)
	}
	if len(rows) < 2 {
		t.Fatalf("模板 MUST 含表头与示例行，实际只有 %d 行", len(rows))
	}

	// 首行：6 列表头，文案与顺序逐字固定（价格(元) 为半角括号）。
	header := rows[0]
	wantHeader := []string{"项目名称", "分类", "价格(元)", "时长(分钟)", "状态", "排序"}
	if len(header) != len(wantHeader) {
		t.Fatalf("模板首行 MUST 为 %d 列，实际 %d 列：%v", len(wantHeader), len(header), header)
	}
	for i, want := range wantHeader {
		if header[i] != want {
			t.Fatalf("第 %d 列表头应为 %q，实际 %q", i+1, want, header[i])
		}
	}

	// 示例行与说明行分开统计。
	var sampleRow []string
	noteLines := make([]string, 0, len(rows))
	for _, rec := range rows[1:] {
		first := ""
		if len(rec) > 0 {
			first = strings.TrimSpace(rec[0])
		}
		if first == "" {
			continue
		}
		if strings.HasPrefix(first, "#") {
			noteLines = append(noteLines, first)
			continue
		}
		if sampleRow != nil {
			t.Fatalf("模板 MUST 只含 1 行示例数据，多余行：%v", rec)
		}
		sampleRow = rec
	}
	if sampleRow == nil {
		t.Fatal("模板 MUST 含 1 行示例数据")
	}
	if sampleRow[0] != "精剪" || sampleRow[2] != "68.00" {
		t.Fatalf("示例行首列应为 精剪、价格列为 68.00，实际 %v", sampleRow)
	}

	if len(noteLines) == 0 {
		t.Fatal("模板 MUST 含至少 1 行以 # 开头的字段说明")
	}
	notes := strings.Join(noteLines, "\n")
	for _, must := range []string{
		"必填列：项目名称、价格(元)",
		"上架 / 下架 / 1 / 0",
		"68.05 元 → 6805 分",
	} {
		if !strings.Contains(notes, must) {
			t.Fatalf("字段说明 MUST 写明 %q，实际说明：\n%s", must, notes)
		}
	}
}

// Test_ServiceItemBatchTemplate_HeadersMatchExportColumns
// 场景「导出表头与模板列一致」：模板列定义与导出列定义逐字相同（同一份列定义生成）。
func Test_ServiceItemBatchTemplate_HeadersMatchExportColumns(t *testing.T) {
	rows, _ := readServiceItemTemplateRows(t)

	exportCols := GetServiceItemExportColumns()
	wantHeader := []string{"项目名称", "分类", "价格(元)", "时长(分钟)", "状态", "排序"}
	if len(exportCols) != len(wantHeader) {
		t.Fatalf("导出列 MUST 为 %d 列，实际 %d 列", len(wantHeader), len(exportCols))
	}

	templateHeader := rows[0]
	if len(templateHeader) != len(exportCols) {
		t.Fatalf("模板列数 %d 与导出列数 %d MUST 一致", len(templateHeader), len(exportCols))
	}
	for i, col := range exportCols {
		if templateHeader[i] != col.Header {
			t.Fatalf("第 %d 列文案不一致：模板 %q，导出 %q", i+1, templateHeader[i], col.Header)
		}
		if strings.TrimSpace(col.Key) == "" {
			t.Fatalf("第 %d 列 MUST 有列键（导入解析与导出取值共用）", i+1)
		}
	}

	// 导出侧取列 MUST 与唯一列清单逐字相同（MUST NOT 另写一份）。
	baseCols := GetServiceItemBatchColumns()
	if len(baseCols) != len(exportCols) {
		t.Fatalf("唯一列清单 %d 列与导出列 %d 列 MUST 一致", len(baseCols), len(exportCols))
	}
	for i := range baseCols {
		if baseCols[i] != exportCols[i] {
			t.Fatalf("第 %d 列定义不一致：清单 %+v，导出 %+v", i+1, baseCols[i], exportCols[i])
		}
	}

	// 必填列 MUST 恰好是「项目名称」与「价格(元)」两列。
	required := make(map[string]bool)
	for _, col := range exportCols {
		if col.Required {
			required[col.Header] = true
		}
	}
	if len(required) != 2 || !required["项目名称"] || !required["价格(元)"] {
		t.Fatalf("必填列 MUST 为 项目名称 与 价格(元)，实际 %v", required)
	}
}
