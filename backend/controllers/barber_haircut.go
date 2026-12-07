// 理发记录与照片的 HTTP 层。
package controllers

import (
	"base-backend/middleware"
	"base-backend/models"
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
)

// failHaircutErr 把 service 错误转成业务码：记录/成员/订单/照片不存在返回 404，其余 400。
func failHaircutErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrHaircutNotFound),
		errors.Is(err, services.ErrPhotoNotFound):
		utils.Fail(c, 404, err.Error())
	case errors.Is(err, services.ErrMemberNotFound),
		errors.Is(err, services.ErrOrderNotFound):
		utils.Fail(c, 404, err.Error())
	default:
		utils.Fail(c, 400, err.Error())
	}
}

// haircutRecordRequest 创建/编辑理发记录的请求体。
type haircutRecordRequest struct {
	MemberID        uint     `json:"member_id"`
	OrderID         uint     `json:"order_id"`
	ServiceDate     string   `json:"service_date"`
	StylistID       uint     `json:"stylist_id"`
	ServiceItemIDs  []uint   `json:"service_item_ids"`
	StyleTags       []string `json:"style_tags"`
	Formula         string   `json:"formula"`
	DurationMinutes int      `json:"duration_minutes"`
	Satisfaction    int      `json:"satisfaction"`
	Feedback        string   `json:"feedback"`
	Remark          string   `json:"remark"`
}

func (r haircutRecordRequest) toInput() services.HaircutRecordInput {
	return services.HaircutRecordInput{
		MemberID:        r.MemberID,
		OrderID:         r.OrderID,
		ServiceDate:     r.ServiceDate,
		StylistID:       r.StylistID,
		ServiceItemIDs:  r.ServiceItemIDs,
		StyleTags:       r.StyleTags,
		Formula:         r.Formula,
		DurationMinutes: r.DurationMinutes,
		Satisfaction:    r.Satisfaction,
		Feedback:        r.Feedback,
		Remark:          r.Remark,
	}
}

// GetBarberHaircutRecordList 理发记录列表（GET /haircut_records）。
func GetBarberHaircutRecordList(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	memberID, _ := strconv.Atoi(c.Query("member_id"))
	stylistID, _ := strconv.Atoi(c.Query("stylist_id"))

	filter := services.HaircutRecordFilter{
		MemberID:  uint(memberID),
		StylistID: uint(stylistID),
		StyleTag:  c.Query("style_tag"),
		From:      c.Query("from"),
		To:        c.Query("to"),
	}
	list, total, err := services.ListHaircutRecords(page, pageSize, filter, middleware.GetDataScope(c))
	if err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetBarberHaircutRecord 理发记录详情（GET /haircut_records/:id）。
func GetBarberHaircutRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	item, err := services.GetHaircutRecord(uint(id))
	if err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, item)
}

// CreateBarberHaircutRecord 创建理发记录（POST /haircut_records）。
func CreateBarberHaircutRecord(c *gin.Context) {
	var req haircutRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	operatorID := c.GetUint("userID")
	id, err := services.CreateHaircutRecord(req.toInput(), operatorID)
	if err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": id})
}

// UpdateBarberHaircutRecord 编辑理发记录（PUT /haircut_records/:id）。
func UpdateBarberHaircutRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	var req haircutRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := services.UpdateHaircutRecord(uint(id), req.toInput(), c.GetUint("userID")); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": id})
}

// DeleteBarberHaircutRecord 删除理发记录（DELETE /haircut_records/:id，需 confirm）。
func DeleteBarberHaircutRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := services.DeleteHaircutRecord(uint(id), req.Confirm, c.GetUint("userID")); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": id})
}

// RestoreBarberHaircutRecord 从回收站恢复（POST /haircut_records/:id/restore）。
func RestoreBarberHaircutRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	if err := services.RestoreHaircutRecord(uint(id), c.GetUint("userID")); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": id})
}

// GetBarberHaircutRecycleBin 回收站列表（GET /haircut_records/recycle）。
func GetBarberHaircutRecycleBin(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	filter := services.HaircutRecordFilter{IncludeDel: true}
	// 回收站只授予店主/店长（haircut_records:delete），不做行级范围收窄。
	// 注意：不能传 nil —— ApplyDataScope 会把 nil 翻成 1 = 0（fail-closed），回收站会永远为空。
	scope := &models.DataScope{All: true}
	list, total, err := services.ListHaircutRecords(page, pageSize, filter, scope)
	if err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// VerifyBarberHaircutPhotos 照片计数一致性校验（GET /haircut_records/verify）。
func VerifyBarberHaircutPhotos(c *gin.Context) {
	issues, err := services.VerifyHaircutPhotoCounts()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, gin.H{"issues": issues, "fixed": len(issues)})
}

// UploadBarberHaircutPhotos 上传照片（POST /haircut_records/:id/photos，multipart: files[]）。
func UploadBarberHaircutPhotos(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		files = form.File["file"]
	}
	if len(files) == 0 {
		utils.Fail(c, 400, "请选择要上传的照片")
		return
	}

	uploads := make([]services.HaircutPhotoUpload, 0, len(files))
	closers := make([]io.Closer, 0, len(files))
	defer func() {
		for _, cl := range closers {
			_ = cl.Close()
		}
	}()
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			utils.Fail(c, 400, "读取上传文件失败: "+err.Error())
			return
		}
		closers = append(closers, f)
		uploads = append(uploads, services.HaircutPhotoUpload{
			Filename: fh.Filename,
			Size:     fh.Size,
			Reader:   f,
		})
	}

	views, err := services.UploadHaircutPhotos(uint(id), uploads, c.GetUint("userID"))
	if err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"list": views})
}

// UpdateBarberHaircutPhoto 修改照片角度/排序（PUT /haircut_records/:id/photos/:photo_id）。
func UpdateBarberHaircutPhoto(c *gin.Context) {
	recordID, _ := strconv.Atoi(c.Param("id"))
	photoID, _ := strconv.Atoi(c.Param("photo_id"))
	if recordID <= 0 || photoID <= 0 {
		utils.Fail(c, 400, "记录或照片 id 不合法")
		return
	}
	var req struct {
		Angle  int `json:"angle"`
		SortNo int `json:"sort_no"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := services.UpdateHaircutPhoto(uint(recordID), uint(photoID), req.Angle, req.SortNo); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": photoID})
}

// SetBarberHaircutCover 指定封面（POST /haircut_records/:id/cover）。
func SetBarberHaircutCover(c *gin.Context) {
	recordID, _ := strconv.Atoi(c.Param("id"))
	if recordID <= 0 {
		utils.Fail(c, 400, "记录 id 不合法")
		return
	}
	var req struct {
		PhotoID uint `json:"photo_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := services.SetHaircutCover(uint(recordID), req.PhotoID); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"cover_photo_id": req.PhotoID})
}

// DeleteBarberHaircutPhoto 删除单张照片（DELETE /haircut_records/:id/photos/:photo_id）。
func DeleteBarberHaircutPhoto(c *gin.Context) {
	recordID, _ := strconv.Atoi(c.Param("id"))
	photoID, _ := strconv.Atoi(c.Param("photo_id"))
	if recordID <= 0 || photoID <= 0 {
		utils.Fail(c, 400, "记录或照片 id 不合法")
		return
	}
	if err := services.DeleteHaircutPhoto(uint(recordID), uint(photoID)); err != nil {
		failHaircutErr(c, err)
		return
	}
	utils.Success(c, gin.H{"id": photoID})
}

// GetBarberHaircutPhotoFile 签名读取照片（GET /haircut_photos/:id?exp=&sig=）。
//
// 该路由不挂 JWT：<img> 无法携带请求头，改由 HMAC 签名 + 过期时间保证「链接有时效」。
func GetBarberHaircutPhotoFile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.Status(401)
		return
	}
	exp := utils.ParsePhotoExp(c.Query("exp"))
	if !utils.VerifyPhotoSig(uint(id), exp, c.Query("sig")) {
		c.Status(401)
		return
	}
	file, mime, err := services.GetHaircutPhotoFile(uint(id))
	if err != nil {
		if errors.Is(err, services.ErrPhotoNotFound) {
			c.Status(404)
			return
		}
		c.Status(500)
		return
	}
	defer file.Close()
	c.Header("Content-Type", mime)
	c.Header("Cache-Control", "private, max-age=600")
	c.Status(200)
	_, _ = io.Copy(c.Writer, file)
}
