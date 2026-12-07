// 客户档案批量操作的 HTTP 层：模板下载、导入预览、确认导入、导出、批量编辑。
//
// 分层铁律：本文件 MUST NOT 直接操作 GORM，也 MUST NOT 手写 c.JSON
// （统一走 utils.Success / utils.Fail，见 AGENTS.md 第 2 条）。
//
// 文件流例外：模板与导出属「所有接口返回 {code,message,data}」的既有例外，
// 直接写 Content-Disposition + 文件字节（与 GET /api/import_batches/template 一致）。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
)

// memberBatchXLSXMime 导出文件的 MIME 类型。
const memberBatchXLSXMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// batchEditAllowedFields 批量编辑请求体的白名单字段（其余字段一律拒绝整批）。
var batchEditAllowedFields = map[string]bool{
	"ids":            true,
	"relation":       true,
	"source_channel": true,
	"remark":         true,
}

// DownloadMemberImportTemplate 下载客户档案导入模板（GET /member_batch/template）。
func DownloadMemberImportTemplate(c *gin.Context) {
	content, filename := services.GetMemberImportTemplate()

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, memberBatchXLSXMime, content)
}

// PreviewMemberImport 上传并预览（POST /member_batch/imports）。
//
// 行级失败/跳过属正常结果（code 200 + 逐行原因），只有请求级错误才转 code 400。
func PreviewMemberImport(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		utils.Fail(c, 400, "请选择要上传的文件")
		return
	}
	defer file.Close()

	// 体积早退：避免把超大文件读进内存（service 侧还有一道同源判定）。
	if header.Size > services.MaxImportFileBytes {
		utils.Fail(c, 400, "上传文件过大（上限 10MB）")
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, services.MaxImportFileBytes+1))
	if err != nil {
		utils.Fail(c, 400, "读取上传文件失败")
		return
	}

	preview, err := services.PreviewMemberImport(header.Filename, data, currentOperatorID(c))
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, preview)
}

// ConfirmMemberImport 确认导入（POST /member_batch/imports/:id/confirm）。
//
// 批次不存在转 code 404；已确认/已回滚等业务错误转 code 400。
// 行级失败（确认时手机号已被占用）属正常结果，走 code 200 + 逐行原因。
func ConfirmMemberImport(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的批次ID")
		return
	}

	preview, err := services.ConfirmMemberImport(uint(id), currentOperatorID(c))
	if err != nil {
		if errors.Is(err, services.ErrImportBatchNotFound) {
			utils.Fail(c, 404, err.Error())
			return
		}
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, preview)
}

// ExportMembers 按当前筛选条件导出（GET /member_batch/export）。
//
// 筛选参数与 GET /api/members 同名；命中行数超上限时 MUST 返回 code 400
// 且 MUST NOT 写 Content-Disposition、MUST NOT 返回任何文件字节。
func ExportMembers(c *gin.Context) {
	accountID, _ := strconv.Atoi(c.Query("account_id"))
	relation, _ := strconv.Atoi(c.Query("relation"))
	sourceChannel, _ := strconv.Atoi(c.Query("source_channel"))
	status, _ := strconv.Atoi(c.Query("status"))

	filter := services.MemberListFilter{
		Keyword:       c.Query("keyword"),
		PhoneLastFour: c.Query("phone_last_four"),
		AccountID:     uint(accountID),
		Relation:      relation,
		SourceChannel: sourceChannel,
		Status:        status,
	}

	content, filename, err := services.ExportMembers(filter)
	if err != nil {
		// 文案固定，原样透传给前端（MUST NOT 在此改写）。
		if errors.Is(err, services.ErrExportTooManyRows) {
			utils.Fail(c, 400, err.Error())
			return
		}
		utils.Fail(c, 500, err.Error())
		return
	}

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, memberBatchXLSXMime, content)
}

// BatchEditMembers 批量编辑三项属性（PUT /member_batch/batch-edit）。
//
// 请求级非法（禁用字段 / 空 ids / 枚举越界 / 备注超长）转 code 400；
// 行级失败（选中行含不存在成员）走 code 200 + updated_count=0 + 逐行原因。
func BatchEditMembers(c *gin.Context) {
	raw, err := c.GetRawData()
	if err != nil {
		utils.Fail(c, 400, "读取请求体失败")
		return
	}

	// 先按原始键集合找白名单外字段：MUST NOT 用「忽略未知字段」策略，
	// 否则店主提交 name/birthday/status 时会以为改了却什么都没改。
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	var req struct {
		IDs           []uint  `json:"ids"`
		Relation      *int    `json:"relation"`
		SourceChannel *int    `json:"source_channel"`
		Remark        *string `json:"remark"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	result, err := services.BatchEditMembers(req.IDs, services.BatchEditPatch{
		Relation:      req.Relation,
		SourceChannel: req.SourceChannel,
		Remark:        req.Remark,
		UnknownFields: batchEditUnknownFields(body),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, result)
}

// batchEditUnknownFields 取请求体里白名单外的字段名（排序保证提示稳定）。
func batchEditUnknownFields(body map[string]json.RawMessage) []string {
	unknown := make([]string, 0)
	for key := range body {
		if !batchEditAllowedFields[key] {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	return unknown
}
