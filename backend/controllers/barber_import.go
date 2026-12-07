// 理发店存量储值导入的 HTTP 层。
package controllers

import (
	"base-backend/middleware"
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"io"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
)

// maxImportFileSize 上传体积上限（10MB）：1000 行文本远小于此，超限直接拒绝，
// 避免把超大文件读进内存。
const maxImportFileSize = 10 << 20

// DownloadBarberImportTemplate 下载导入模板（GET /import_batches/template）。
func DownloadBarberImportTemplate(c *gin.Context) {
	content, filename := services.GetImportTemplate()
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, "text/csv; charset=utf-8", content)
}

// UploadBarberImportFile 上传并预览（POST /import_batches/upload）。
//
// 预览阶段 MUST NOT 触碰账户与余额。
func UploadBarberImportFile(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		utils.Fail(c, 400, "请选择要上传的文件")
		return
	}
	defer file.Close()

	if header.Size > maxImportFileSize {
		utils.Fail(c, 400, "上传文件过大（上限 10MB）")
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, maxImportFileSize+1))
	if err != nil {
		utils.Fail(c, 400, "读取上传文件失败")
		return
	}

	preview, err := services.UploadImportFile(header.Filename, data, currentOperatorID(c))
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, preview)
}

// GetBarberImportBatchList 导入批次列表（GET /import_batches）。
func GetBarberImportBatchList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))

	list, total, err := services.GetImportBatchList(page, pageSize, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberImportBatch 导入批次详情（GET /import_batches/:id）。
func GetBarberImportBatch(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的批次ID")
		return
	}

	detail, err := services.GetImportBatchDetail(uint(id))
	if err != nil {
		if errors.Is(err, services.ErrImportBatchNotFound) {
			utils.Fail(c, 404, err.Error())
			return
		}
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, detail)
}

// ConfirmBarberImport 确认导入（POST /import_batches/:id/confirm）。
func ConfirmBarberImport(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的批次ID")
		return
	}

	var req struct {
		OverwriteMode int `json:"overwrite_mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	batch, err := services.ConfirmImport(uint(id), req.OverwriteMode, currentOperatorID(c))
	if err != nil {
		if errors.Is(err, services.ErrImportBatchNotFound) {
			utils.Fail(c, 404, err.Error())
			return
		}
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, batch)
}

// RollbackBarberImport 整批回滚（POST /import_batches/:id/rollback）。
func RollbackBarberImport(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的批次ID")
		return
	}

	batch, err := services.RollbackImport(uint(id), currentOperatorID(c))
	if err != nil {
		if errors.Is(err, services.ErrImportBatchNotFound) {
			utils.Fail(c, 404, err.Error())
			return
		}
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, batch)
}
