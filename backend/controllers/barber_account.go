// 理发店账户与成员的 HTTP 层。
//
// 分层铁律：controller 只做参数解析 + 调 service + 组装响应；
// MUST NOT 直接操作 GORM，MUST NOT 手写 c.JSON（护栏强制）。
package controllers

import (
	"base-backend/models"
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// barberTimeLayout 生日等纯日期字段的解析格式。
const barberTimeLayout = "2006-01-02"

// currentOperatorID 从 JWT 中间件写入的上下文取当前登录员工 id。
func currentOperatorID(c *gin.Context) uint {
	uid, exists := c.Get("userID")
	if !exists {
		return 0
	}
	id, _ := uid.(uint)
	return id
}

// parseDatePtr 解析可选日期（yyyy-MM-dd）。空串返回 nil。
func parseDatePtr(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation(barberTimeLayout, s, time.Local)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// CheckBarberPhone 手机号查重（GET /accounts/check-phone）。
//
// spec 要求 1 秒内返回该账户下全部成员并给出两个可选动作入口。
func CheckBarberPhone(c *gin.Context) {
	phone := c.Query("phone")
	if phone == "" {
		utils.Fail(c, 400, "手机号不能为空")
		return
	}

	result, err := services.CheckPhoneByPhone(phone)
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, result)
}

// CreateBarberAccount 新客登记：新建账户 + 首位成员（POST /accounts）。
func CreateBarberAccount(c *gin.Context) {
	var req struct {
		Phone         string `json:"phone" binding:"required"`
		Title         string `json:"title"`
		MemberName    string `json:"member_name" binding:"required"`
		Relation      int    `json:"relation"`
		Wechat        string `json:"wechat"`
		Birthday      string `json:"birthday"`
		SourceChannel int    `json:"source_channel"`
		Remark        string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	// 手机号格式由 services.CreateAccountWithMember 统一判定（唯一定义点，
	// 基于归一化值），本层只做绑定与错误转响应，MUST NOT 自行判定格式。

	birthday, err := parseDatePtr(req.Birthday)
	if err != nil {
		utils.Fail(c, 400, "生日格式错误，应为 yyyy-MM-dd")
		return
	}

	account, member, err := services.CreateAccountWithMember(services.CreateAccountWithMemberInput{
		Phone:         req.Phone,
		Title:         req.Title,
		MemberName:    req.MemberName,
		Relation:      req.Relation,
		Wechat:        req.Wechat,
		Birthday:      birthday,
		SourceChannel: req.SourceChannel,
		Remark:        req.Remark,
		OperatorID:    currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"account_id":   account.ID,
		"member_id":    member.ID,
		"phone_masked": utils.MaskPhone(account.Phone),
		"title":        account.Title,
	})
}

// GetBarberAccountList 账户列表检索（GET /accounts），供关联选择器使用。
//
// keyword 同时匹配账户称呼、手机号与成员姓名；page_size 上限 50，
// 防止选择器一次拉穿整张表。
func GetBarberAccountList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	if pageSize > 50 {
		pageSize = 50
	}

	list, total, err := services.ListAccounts(services.AccountListFilter{
		Keyword:  c.Query("keyword"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberAccount 账户详情（GET /accounts/:id），手机号脱敏。
func GetBarberAccount(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的账户ID")
		return
	}

	account, err := services.GetAccount(uint(id))
	if err != nil {
		utils.Fail(c, 404, err.Error())
		return
	}
	utils.Success(c, account)
}

// GetBarberAccountPhone 查看完整手机号（GET /accounts/:id/phone）。
//
// 权限码 members:phone:view 挂在路由上；本方法负责写审计日志（spec 明确要求）。
func GetBarberAccountPhone(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的账户ID")
		return
	}

	phone, err := services.GetAccountPhonePlain(uint(id))
	if err != nil {
		utils.Fail(c, 404, err.Error())
		return
	}

	operatorID := currentOperatorID(c)
	services.WriteBarberAuditLog(services.BarberAuditInput{
		Action:     "view_full_phone",
		TargetType: "account",
		TargetID:   uint(id),
		OperatorID: operatorID,
		Reason:     "店员查看完整手机号",
	})

	utils.Success(c, gin.H{"phone": phone})
}

// CreateBarberMember 在已有账户下新增家庭成员（POST /members）。
func CreateBarberMember(c *gin.Context) {
	var req struct {
		AccountID     uint   `json:"account_id" binding:"required"`
		Name          string `json:"name" binding:"required"`
		Relation      int    `json:"relation"`
		Wechat        string `json:"wechat"`
		Birthday      string `json:"birthday"`
		SourceChannel int    `json:"source_channel"`
		Remark        string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	birthday, err := parseDatePtr(req.Birthday)
	if err != nil {
		utils.Fail(c, 400, "生日格式错误，应为 yyyy-MM-dd")
		return
	}

	member, dupWarning, err := services.CreateMember(services.CreateMemberInput{
		AccountID:     req.AccountID,
		Name:          req.Name,
		Relation:      req.Relation,
		Wechat:        req.Wechat,
		Birthday:      birthday,
		SourceChannel: req.SourceChannel,
		Remark:        req.Remark,
		OperatorID:    currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"member_id":              member.ID,
		"account_id":             member.AccountID,
		"name":                   member.Name,
		"duplicate_name_warning": dupWarning,
	})
}

// GetBarberMemberList 成员列表检索与筛选（GET /members）。
func GetBarberMemberList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))

	accountID, _ := strconv.Atoi(c.Query("account_id"))
	relation, _ := strconv.Atoi(c.Query("relation"))
	sourceChannel, _ := strconv.Atoi(c.Query("source_channel"))
	status, _ := strconv.Atoi(c.Query("status"))

	list, total, err := services.GetMemberList(page, pageSize, services.MemberListFilter{
		Keyword:       c.Query("keyword"),
		PhoneLastFour: c.Query("phone_last_four"),
		AccountID:     uint(accountID),
		Relation:      relation,
		SourceChannel: sourceChannel,
		Status:        status,
	})
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberMember 成员详情（GET /members/:id）。
func GetBarberMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}

	detail, err := services.GetMemberDetail(uint(id))
	if err != nil {
		utils.Fail(c, 404, err.Error())
		return
	}
	utils.Success(c, detail)
}

// UpdateBarberMember 编辑成员资料（PUT /members/:id）。
//
// 请求体 MUST NOT 含余额、积分、到店统计：service 层不解析这些字段。
func UpdateBarberMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}

	var req struct {
		Name          *string `json:"name"`
		Relation      *int    `json:"relation"`
		Avatar        *string `json:"avatar"`
		Wechat        *string `json:"wechat"`
		Birthday      *string `json:"birthday"`
		SourceChannel *int    `json:"source_channel"`
		Remark        *string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	var birthday *time.Time
	if req.Birthday != nil {
		birthday, err = parseDatePtr(*req.Birthday)
		if err != nil {
			utils.Fail(c, 400, "生日格式错误，应为 yyyy-MM-dd")
			return
		}
	}

	if err := services.UpdateMember(uint(id), services.UpdateMemberInput{
		Name:          req.Name,
		Relation:      req.Relation,
		Avatar:        req.Avatar,
		Wechat:        req.Wechat,
		Birthday:      birthday,
		SourceChannel: req.SourceChannel,
		Remark:        req.Remark,
	}); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// SaveBarberPreference 保存成员偏好（PUT /members/:id/preference）。
func SaveBarberPreference(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}

	var req struct {
		HairstyleTags    []string `json:"hairstyle_tags"`
		LengthPref       int      `json:"length_pref"`
		ColorTags        []string `json:"color_tags"`
		ColorNote        string   `json:"color_note"`
		TabooTags        []string `json:"taboo_tags"`
		PreferredStaffID uint     `json:"preferred_staff_id"`
		TimePrefs        []string `json:"time_prefs"`
		ServicePrefs     []string `json:"service_prefs"`
		Note             string   `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	if err := services.SavePreference(services.SavePreferenceInput{
		MemberID:         uint(id),
		HairstyleTags:    req.HairstyleTags,
		LengthPref:       req.LengthPref,
		ColorTags:        req.ColorTags,
		ColorNote:        req.ColorNote,
		TabooTags:        req.TabooTags,
		PreferredStaffID: req.PreferredStaffID,
		TimePrefs:        req.TimePrefs,
		ServicePrefs:     req.ServicePrefs,
		Note:             req.Note,
	}); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// CreateBarberConsent 写入告知与同意留痕（POST /members/:id/consents）。
func CreateBarberConsent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}

	var req struct {
		AccountID   uint   `json:"account_id" binding:"required"`
		ConsentType int    `json:"consent_type" binding:"required"`
		Method      string `json:"method"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	if err := services.CreateConsentLog(uint(id), req.AccountID, req.ConsentType, req.Method, currentOperatorID(c)); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// UploadMemberAvatar 上传成员头像（POST /members/:id/avatar）。
//
// 只负责解析 multipart 与把 service 错误映射成业务码；头像只落盘并返回稳定 URL，
// 写库仍由保存资料的 PUT /members/:id 完成。
func UploadMemberAvatar(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	files := form.File["file"]
	if len(files) == 0 {
		utils.Fail(c, 400, "请选择要上传的头像")
		return
	}

	f, err := files[0].Open()
	if err != nil {
		utils.Fail(c, 400, "读取上传文件失败: "+err.Error())
		return
	}
	defer f.Close()

	stableURL, err := services.UploadMemberAvatar(uint(id), files[0].Filename, files[0].Size, f)
	if err != nil {
		if errors.Is(err, services.ErrAvatarMemberNotFound) {
			utils.Fail(c, 404, err.Error())
		} else {
			utils.Fail(c, 400, err.Error())
		}
		return
	}
	utils.Success(c, gin.H{"avatar": stableURL})
}

// GetMemberAvatarFile 读取成员头像（GET /member_avatars/:token）。
//
// 令牌非法或文件不存在只用 HTTP 404 表达：该路由不挂 JWT，且返回的是图片字节流，
// MUST NOT 套统一业务响应协议，也 MUST NOT 返回 401/403。
func GetMemberAvatarFile(c *gin.Context) {
	file, mime, err := services.GetMemberAvatarFile(c.Param("token"))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()

	c.Header("Content-Type", mime)
	c.Header("Cache-Control", "private, max-age=31536000")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, file)
}

// MarkBarberMemberFollowUp 标记成员已回访（POST /members/:id/follow-up）。
//
// 幂等：重复调用只刷新时间戳，不新增任何记录。
func MarkBarberMemberFollowUp(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "无效的成员ID")
		return
	}
	at, err := services.MarkMemberFollowUp(uint(id))
	if err != nil {
		if errors.Is(err, services.ErrMemberNotFound) {
			utils.FailWithStatus(c, 404, 404, "成员不存在")
			return
		}
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, gin.H{"member_id": id, "last_follow_up_at": at})
}

// 编译期断言：确保 models 常量在本文件被引用（避免误删 import）。
var _ = models.ConsentTypeInfo
