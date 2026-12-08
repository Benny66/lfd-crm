// 服务项目批量操作的 HTTP 层：模板下载、导入预览、确认导入、导出。
//
// 分层铁律：本文件 MUST NOT 直接操作 GORM，也 MUST NOT 手写 c.JSON
// （统一走 utils.Success / utils.Fail）。
//
// 文件流例外：模板与导出直接写 Content-Disposition + 文件字节，
// 与 /member_batch/template、/member_batch/export 的既有约定一致。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"io"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
)

// serviceItemBatchXLSXMime 服务项目模板与导出的 MIME 类型。
const serviceItemBatchXLSXMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// DownloadServiceItemImportTemplate 下载服务项目导入模板（GET /service_item_batch/template）。
func DownloadServiceItemImportTemplate(c *gin.Context) {
	content, filename := services.GetServiceItemImportTemplate()

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, serviceItemBatchXLSXMime, content)
}

// PreviewServiceItemImport 上传并预览（POST /service_item_batch/imports）。
//
// 行级失败/跳过属正常结果（code 200 + 逐行原因），只有请求级错误才转 code 400。
func PreviewServiceItemImport(c *gin.Context) {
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

	preview, err := services.PreviewServiceItemImport(header.Filename, data, currentOperatorID(c))
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, preview)
}

// ConfirmServiceItemImport 确认导入（POST /service_item_batch/imports/:id/confirm）。
//
// 批次不存在转 code 404；已确认 / 已回滚等业务错误转 code 400。
func ConfirmServiceItemImport(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的批次ID")
		return
	}

	preview, err := services.ConfirmServiceItemImport(uint(id), currentOperatorID(c))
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

// ExportServiceItems 按列表同口径导出（GET /service_item_batch/export）。
func ExportServiceItems(c *gin.Context) {
	status, _ := strconv.Atoi(c.Query("status"))

	filter := services.ServiceItemFilter{
		Keyword:  c.Query("keyword"),
		Category: c.Query("category"),
		Status:   status,
	}

	content, filename, err := services.ExportServiceItems(filter)
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, serviceItemBatchXLSXMime, content)
}
