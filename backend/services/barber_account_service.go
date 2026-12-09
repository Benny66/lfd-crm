// 理发店账户与成员业务逻辑。
//
// 分层铁律：本文件 MUST NOT import gin，只通过 GORM 访问 DB。
// 资产（储值、积分、次卡）在账户层；到店行为与偏好在成员层（见 design 第二节）。
//
// 余额与积分字段 MUST 只能由流水类服务伴随流水更新，本文件的任何方法
// MUST NOT 接受余额或积分余额作为入参（见 design 第三节）。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ==================== 请求载体 ====================

// CreateAccountWithMemberInput 首次进店登记的入参：账户 + 首位成员。
type CreateAccountWithMemberInput struct {
	Phone         string // 手机号（必填，账户唯一标识）
	Title         string // 账户称呼（可空，默认取首位成员姓名）
	MemberName    string // 首位成员姓名（必填）
	Relation      int    // 与户主关系
	Wechat        string
	Birthday      *time.Time
	SourceChannel int
	Remark        string
	OperatorID    uint // 登记店员
}

// CreateMemberInput 在已有账户下新增成员。
type CreateMemberInput struct {
	AccountID     uint
	Name          string // 必填
	Relation      int
	Wechat        string
	Birthday      *time.Time
	SourceChannel int
	Remark        string
	OperatorID    uint
}

// CheckPhoneResult 手机号查重结果。
type CheckPhoneResult struct {
	Matched bool          `json:"matched"` // 是否命中已有账户
	Account *AccountBrief `json:"account"` // 命中时给出账户信息
	Members []MemberBrief `json:"members"` // 命中时给出账户下全部成员
	Actions []string      `json:"actions"` // 可选动作标识
}

// AccountBrief 账户摘要（查重与列表用，手机号已脱敏）。
type AccountBrief struct {
	ID                    uint   `json:"id"`
	PhoneMasked           string `json:"phone_masked"`
	Title                 string `json:"title"`
	IsMember              bool   `json:"is_member"`
	Level                 int    `json:"level"`
	PrincipalBalanceCents int64  `json:"principal_balance_cents"`
	GiftBalanceCents      int64  `json:"gift_balance_cents"`
	PointsBalance         int    `json:"points_balance"`
}

// MemberBrief 成员摘要。
type MemberBrief struct {
	ID          uint   `json:"id"`
	AccountID   uint   `json:"account_id"`
	Name        string `json:"name"`
	Relation    int    `json:"relation"`
	Avatar      string `json:"avatar"`
	PhoneMasked string `json:"phone_masked"`
	// AccountTitle 账户称呼（为空时回落为该账户首位成员姓名）。
	// 列表展示用称呼代替 account_id：店员不认识「31」是谁。
	AccountTitle string     `json:"account_title"`
	LastVisitAt  *time.Time `json:"last_visit_at"`
	Status       int        `json:"status"`
}

// MemberListFilter 成员列表筛选条件。
type MemberListFilter struct {
	Keyword       string // 姓名模糊检索
	PhoneLastFour string // 手机号后四位
	AccountID     uint   // 所属账户（0 表示不限）
	Relation      int    // 与户主关系（0 表示不限）
	SourceChannel int    // 来源渠道（0 表示不限）
	Status        int    // 成员状态（0 表示不限）
}

// ==================== 账户 ====================

// CheckPhoneByPhone 手机号查重：命中返回账户下全部成员与可选动作。
//
// PRD 3.1.4：查重结果分两种——未命中则新建账户并创建首位成员；
// 命中则展示该账户下全部成员，提供「选择已有成员」与「新增家庭成员」两个动作。
func CheckPhoneByPhone(phone string) (*CheckPhoneResult, error) {
	normalized := utils.NormalizePhone(phone)
	if normalized == "" {
		return nil, errors.New("手机号不能为空")
	}

	var account models.BarberAccount
	err := database.DB.Where("phone = ?", normalized).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &CheckPhoneResult{
			Matched: false,
			Actions: []string{"create_account"},
		}, nil
	}
	if err != nil {
		return nil, err
	}

	members, err := listMembersByAccount(account.ID)
	if err != nil {
		return nil, err
	}

	return &CheckPhoneResult{
		Matched: true,
		Account: toAccountBrief(&account),
		Members: members,
		Actions: []string{"select_member", "create_member"},
	}, nil
}

// CreateAccountWithMember 首次进店登记：新建账户并同时创建首位成员。
//
// 手机号唯一性由数据库唯一索引兜底；撞索引时转为明确业务错误，
// 保证并发提交同一手机号只产生一条账户（spec 场景）。
func CreateAccountWithMember(in CreateAccountWithMemberInput) (*models.BarberAccount, *models.BarberMember, error) {
	// 手机号格式：全链路唯一定义点。判定 MUST 基于归一化值——先归一化再判长度与号段，
	// MUST NOT 依赖原始串长度（原始串长度作为短路条件会让 8/10 位纯数字直接放行入库）。
	phone := utils.NormalizePhone(in.Phone)
	if len(phone) != 11 || !utils.IsMainlandPhone(phone) {
		return nil, nil, errors.New("请输入 11 位手机号")
	}
	name := strings.TrimSpace(in.MemberName)
	if name == "" {
		return nil, nil, errors.New("必须填写成员姓名")
	}
	if len([]rune(name)) > 20 {
		return nil, nil, errors.New("成员姓名不能超过 20 字")
	}
	if in.Birthday != nil && in.Birthday.After(time.Now()) {
		return nil, nil, errors.New("生日不能晚于今天")
	}

	var account models.BarberAccount
	var member models.BarberMember

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		title := strings.TrimSpace(in.Title)
		if title == "" {
			title = name // 账户称呼默认取首位成员姓名
		}
		account = models.BarberAccount{
			Phone:  phone,
			Title:  title,
			Level:  models.MemberLevelNormal,
			Status: models.AccountStatusNormal,
		}
		if err := tx.Create(&account).Error; err != nil {
			return err
		}

		now := time.Now()
		member = models.BarberMember{
			AccountID:     account.ID,
			Name:          name,
			Relation:      in.Relation,
			Wechat:        strings.TrimSpace(in.Wechat),
			Birthday:      in.Birthday,
			SourceChannel: in.SourceChannel,
			FirstVisitAt:  now,
			Status:        models.MemberStatusNormal,
			Remark:        strings.TrimSpace(in.Remark),
		}
		if err := tx.Create(&member).Error; err != nil {
			return err
		}

		// 首次登记 MUST 写入基本信息收集的同意留痕（spec 明确要求）。
		return tx.Create(&models.BarberConsentLog{
			MemberID:       member.ID,
			AccountID:      account.ID,
			ConsentType:    models.ConsentTypeInfo,
			ConsentVersion: models.ConsentVersionCurrent,
			Method:         "口头确认",
			ConfirmedBy:    in.OperatorID,
			ConfirmedAt:    now,
		}).Error
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, nil, errors.New("该手机号已存在账户")
		}
		return nil, nil, err
	}

	return &account, &member, nil
}

// GetAccount 获取账户详情（手机号脱敏）。
func GetAccount(id uint) (*AccountBrief, error) {
	var account models.BarberAccount
	if err := database.DB.First(&account, id).Error; err != nil {
		return nil, errors.New("账户不存在")
	}
	return toAccountBrief(&account), nil
}

// GetAccountPhonePlain 查看完整手机号。
//
// 审计日志由 controller 层写入（需要操作人上下文），本方法只负责取数。
func GetAccountPhonePlain(id uint) (string, error) {
	var account models.BarberAccount
	if err := database.DB.First(&account, id).Error; err != nil {
		return "", errors.New("账户不存在")
	}
	return account.Phone, nil
}

// ==================== 成员 ====================

// CreateMember 在已有账户下新增成员（家人共用号码场景）。
//
// 返回 duplicateNameWarning 表示同账户下已有同名成员（spec 允许提交但 MUST 提示）。
func CreateMember(in CreateMemberInput) (*models.BarberMember, bool, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, false, errors.New("必须填写成员姓名")
	}
	if len([]rune(name)) > 20 {
		return nil, false, errors.New("成员姓名不能超过 20 字")
	}
	if in.Birthday != nil && in.Birthday.After(time.Now()) {
		return nil, false, errors.New("生日不能晚于今天")
	}

	var account models.BarberAccount
	if err := database.DB.First(&account, in.AccountID).Error; err != nil {
		return nil, false, errors.New("账户不存在")
	}

	// 成员数上限来自门店配置（默认 6）。
	config, err := GetStoreConfig()
	if err != nil {
		return nil, false, err
	}
	var currentCount int64
	if err := database.DB.Model(&models.BarberMember{}).
		Where("account_id = ?", in.AccountID).Count(&currentCount).Error; err != nil {
		return nil, false, err
	}
	if int(currentCount) >= config.MaxMembersPerAccount {
		return nil, false, errors.New("该账户成员数已达上限 " + itoa(config.MaxMembersPerAccount))
	}

	var dupCount int64
	if err := database.DB.Model(&models.BarberMember{}).
		Where("account_id = ? AND name = ?", in.AccountID, name).Count(&dupCount).Error; err != nil {
		return nil, false, err
	}
	duplicateWarning := dupCount > 0

	member := models.BarberMember{
		AccountID:     in.AccountID,
		Name:          name,
		Relation:      in.Relation,
		Wechat:        strings.TrimSpace(in.Wechat),
		Birthday:      in.Birthday,
		SourceChannel: in.SourceChannel,
		FirstVisitAt:  time.Now(),
		Status:        models.MemberStatusNormal,
		Remark:        strings.TrimSpace(in.Remark),
	}
	if err := database.DB.Create(&member).Error; err != nil {
		return nil, false, err
	}
	return &member, duplicateWarning, nil
}

// AccountListFilter 账户检索条件（供关联选择器使用）。
type AccountListFilter struct {
	Keyword  string // 同时模糊匹配账户称呼、账户手机号、成员姓名
	Page     int
	PageSize int
}

// AccountOption 账户选择器选项：账户摘要 + 成员概况。
//
// 与 AccountBrief 分开定义：列表要给选择器足够的辨识信息（几个成员、余额多少），
// 而查重接口只需要账户本身。
type AccountOption struct {
	AccountBrief
	MemberCount int      `json:"member_count"`
	MemberNames []string `json:"member_names"` // 最多 3 个，按成员 id 升序
}

// accountOptionNameLimit 选择器里展示的成员姓名上限。
const accountOptionNameLimit = 3

// ListAccounts 账户列表检索（GET /accounts）。
//
// 搜索口径同时覆盖三种「店员记得住」的线索：账户称呼、账户手机号、该账户下成员姓名。
// 成员姓名用 EXISTS 子查询而不是 JOIN，避免一个账户有多个成员时在分页里重复出现。
func ListAccounts(filter AccountListFilter) ([]AccountOption, int64, error) {
	query := database.DB.Model(&models.BarberAccount{})

	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		query = query.Where(
			"barber_accounts.phone LIKE ? OR barber_accounts.title LIKE ? OR EXISTS ("+
				"SELECT 1 FROM barber_members m WHERE m.account_id = barber_accounts.id AND m.name LIKE ?)",
			like, like, like,
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var accounts []models.BarberAccount
	if err := query.
		Order("barber_accounts.id DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&accounts).Error; err != nil {
		return nil, 0, err
	}
	if len(accounts) == 0 {
		return []AccountOption{}, total, nil
	}

	// 一次取回本页账户的成员，避免逐账户查询的 N+1。
	ids := make([]uint, 0, len(accounts))
	for _, a := range accounts {
		ids = append(ids, a.ID)
	}
	var members []models.BarberMember
	if err := database.DB.
		Where("account_id IN ?", ids).
		Order("id ASC").
		Find(&members).Error; err != nil {
		return nil, 0, err
	}
	namesByAccount := make(map[uint][]string, len(accounts))
	countByAccount := make(map[uint]int, len(accounts))
	for _, m := range members {
		countByAccount[m.AccountID]++
		if len(namesByAccount[m.AccountID]) < accountOptionNameLimit {
			namesByAccount[m.AccountID] = append(namesByAccount[m.AccountID], m.Name)
		}
	}

	list := make([]AccountOption, 0, len(accounts))
	for _, a := range accounts {
		names := namesByAccount[a.ID]
		if names == nil {
			names = []string{}
		}
		list = append(list, AccountOption{
			AccountBrief: AccountBrief{
				ID:                    a.ID,
				PhoneMasked:           utils.MaskPhone(a.Phone),
				Title:                 accountDisplayTitle(a, names),
				IsMember:              a.IsMember,
				Level:                 a.Level,
				PrincipalBalanceCents: a.PrincipalBalanceCents,
				GiftBalanceCents:      a.GiftBalanceCents,
				PointsBalance:         a.PointsBalance,
			},
			MemberCount: countByAccount[a.ID],
			MemberNames: names,
		})
	}
	return list, total, nil
}

// accountDisplayTitle 账户称呼兜底：未填称呼时取首位成员姓名，
// 与「账户称呼为空默认取首位成员姓名」的既有约定一致。
func accountDisplayTitle(a models.BarberAccount, names []string) string {
	if t := strings.TrimSpace(a.Title); t != "" {
		return t
	}
	if len(names) > 0 {
		return names[0]
	}
	return utils.MaskPhone(a.Phone)
}

// MarkMemberFollowUp 标记成员已回访：把 last_follow_up_at 置为当前时间并返回新值。
//
// 幂等：连续调用只更新时间戳，不产生任何关联记录（回访是状态位，不是流水）。
func MarkMemberFollowUp(memberID uint) (*time.Time, error) {
	var member models.BarberMember
	if err := database.DB.Select("id").First(&member, memberID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMemberNotFound
		}
		return nil, err
	}
	now := time.Now()
	if err := database.DB.Model(&models.BarberMember{}).Where("id = ?", memberID).
		Update("last_follow_up_at", now).Error; err != nil {
		return nil, err
	}
	return &now, nil
}

// GetMemberList 成员列表检索与筛选（分页）。
//
// 手机号一律脱敏返回；按手机号后四位检索时在 SQL 侧用 LIKE 匹配后四位。
func GetMemberList(page, pageSize int, filter MemberListFilter) ([]MemberBrief, int64, error) {
	query := database.DB.Model(&models.BarberMember{}).
		Joins("JOIN barber_accounts ON barber_accounts.id = barber_members.account_id")

	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		query = query.Where("barber_members.name LIKE ?", "%"+kw+"%")
	}
	if tail := strings.TrimSpace(filter.PhoneLastFour); tail != "" {
		query = query.Where("barber_accounts.phone LIKE ?", "%"+tail)
	}
	if filter.AccountID > 0 {
		query = query.Where("barber_members.account_id = ?", filter.AccountID)
	}
	if filter.Relation > 0 {
		query = query.Where("barber_members.relation = ?", filter.Relation)
	}
	if filter.SourceChannel > 0 {
		query = query.Where("barber_members.source_channel = ?", filter.SourceChannel)
	}
	if filter.Status > 0 {
		query = query.Where("barber_members.status = ?", filter.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []struct {
		models.BarberMember
		Phone        string
		AccountTitle string
	}
	if err := query.
		Select("barber_members.*, barber_accounts.phone AS phone, barber_accounts.title AS account_title").
		Order("barber_members.id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	// 称呼为空的账户用「首位成员姓名」兜底：一次批量查，避免逐行回查账户
	emptyTitleIDs := make([]uint, 0, len(rows))
	for _, r := range rows {
		if strings.TrimSpace(r.AccountTitle) == "" {
			emptyTitleIDs = append(emptyTitleIDs, r.AccountID)
		}
	}
	fallbackTitles := firstMemberNames(emptyTitleIDs)

	list := make([]MemberBrief, 0, len(rows))
	for _, r := range rows {
		title := strings.TrimSpace(r.AccountTitle)
		if title == "" {
			title = fallbackTitles[r.AccountID]
		}
		if title == "" {
			title = utils.MaskPhone(r.Phone)
		}
		list = append(list, MemberBrief{
			ID:           r.ID,
			AccountID:    r.AccountID,
			Name:         r.Name,
			Relation:     r.Relation,
			Avatar:       r.Avatar,
			PhoneMasked:  utils.MaskPhone(r.Phone),
			AccountTitle: title,
			LastVisitAt:  r.LastVisitAt,
			Status:       r.Status,
		})
	}
	return list, total, nil
}

// 账户展示信息（列表加「账户」列用）。
type accountCard struct {
	Title       string
	PhoneMasked string
}

// accountCards 批量取账户称呼与脱敏手机号，称呼回落规则与账户列表一致。
// 列表类接口用它把 account_id 翻译成人话：店员不认识「31」，但认识「唐家（新客）」。
func accountCards(accountIDs []uint) map[uint]accountCard {
	out := make(map[uint]accountCard, len(accountIDs))
	ids := make([]uint, 0, len(accountIDs))
	seen := make(map[uint]bool, len(accountIDs))
	for _, id := range accountIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out
	}

	var accounts []models.BarberAccount
	database.DB.Where("id IN ?", ids).Find(&accounts)
	fallback := firstMemberNames(ids)

	for _, a := range accounts {
		names := make([]string, 0, 1)
		if n := fallback[a.ID]; n != "" {
			names = append(names, n)
		}
		out[a.ID] = accountCard{
			Title:       accountDisplayTitle(a, names),
			PhoneMasked: utils.MaskPhone(a.Phone),
		}
	}
	return out
}

// firstMemberNames 取每个账户下 id 最小的成员姓名，作为账户称呼的兜底。
// 只查一次，AccountID 列表可能含重复，交给 GROUP BY 去重。
func firstMemberNames(accountIDs []uint) map[uint]string {
	out := make(map[uint]string, len(accountIDs))
	if len(accountIDs) == 0 {
		return out
	}
	var rows []struct {
		AccountID uint
		Name      string
	}
	database.DB.Model(&models.BarberMember{}).
		Select("account_id, name").
		Where("id IN (?)", database.DB.Model(&models.BarberMember{}).
			Select("MIN(id)").Where("account_id IN ?", accountIDs).Group("account_id")).
		Scan(&rows)
	for _, r := range rows {
		out[r.AccountID] = r.Name
	}
	return out
}

// PreferenceView 成员偏好的对外视图。
//
// 模型把多选标签存成 JSON 数组字符串（models.BarberMemberPreference 的 *Tags 字段是 string），
// 但保存接口收的是数组、页面渲染也按数组处理——直接返回模型会让前端拿到字符串后
// 调 .join() 崩溃（浏览器实机走查发现）。因此出参统一反序列化为数组，契约与入参对称。
type PreferenceView struct {
	MemberID         uint     `json:"member_id"`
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

// parseTags 把 JSON 数组字符串还原成切片；空串与非法 JSON 一律返回空切片（不阻断渲染）。
func parseTags(raw string) []string {
	out := []string{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

// toPreferenceView 把存储模型转成对外视图。
func toPreferenceView(p *models.BarberMemberPreference) *PreferenceView {
	return &PreferenceView{
		MemberID:         p.MemberID,
		HairstyleTags:    parseTags(p.HairstyleTags),
		LengthPref:       p.LengthPref,
		ColorTags:        parseTags(p.ColorTags),
		ColorNote:        p.ColorNote,
		TabooTags:        parseTags(p.TabooTags),
		PreferredStaffID: p.PreferredStaffID,
		TimePrefs:        parseTags(p.TimePrefs),
		ServicePrefs:     parseTags(p.ServicePrefs),
		Note:             p.Note,
	}
}

// MemberDetail 成员详情聚合：成员信息 + 账户资产 + 偏好 + 同意留痕。
type MemberDetail struct {
	Member     models.BarberMember       `json:"member"`
	Account    *AccountBrief             `json:"account"`
	Preference *PreferenceView           `json:"preference"`
	Consents   []models.BarberConsentLog `json:"consents"`
}

// GetMemberDetail 获取成员详情（手机号脱敏）。
func GetMemberDetail(id uint) (*MemberDetail, error) {
	var member models.BarberMember
	if err := database.DB.First(&member, id).Error; err != nil {
		return nil, errors.New("成员不存在")
	}

	var account models.BarberAccount
	if err := database.DB.First(&account, member.AccountID).Error; err != nil {
		return nil, errors.New("账户不存在")
	}

	var pref models.BarberMemberPreference
	prefErr := database.DB.Where("member_id = ?", id).First(&pref).Error
	if prefErr != nil && !errors.Is(prefErr, gorm.ErrRecordNotFound) {
		return nil, prefErr
	}

	var consents []models.BarberConsentLog
	if err := database.DB.Where("member_id = ?", id).
		Order("id DESC").Find(&consents).Error; err != nil {
		return nil, err
	}

	detail := &MemberDetail{
		Member:   member,
		Account:  toAccountBrief(&account),
		Consents: consents,
	}
	if prefErr == nil {
		detail.Preference = toPreferenceView(&pref)
	}
	return detail, nil
}

// UpdateMemberInput 成员资料编辑入参。指针表示「未传则不改」。
type UpdateMemberInput struct {
	Name          *string
	Relation      *int
	Avatar        *string
	Wechat        *string
	Birthday      *time.Time
	SourceChannel *int
	Remark        *string
}

// UpdateMember 编辑成员资料。
//
// MUST NOT 接受余额、积分、到店统计等系统维护字段——这些只能由业务动作变更。
func UpdateMember(id uint, in UpdateMemberInput) error {
	var member models.BarberMember
	if err := database.DB.First(&member, id).Error; err != nil {
		return errors.New("成员不存在")
	}

	updates := map[string]interface{}{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return errors.New("成员姓名不能为空")
		}
		if len([]rune(name)) > 20 {
			return errors.New("成员姓名不能超过 20 字")
		}
		updates["name"] = name
	}
	if in.Relation != nil {
		updates["relation"] = *in.Relation
	}
	if in.Avatar != nil {
		updates["avatar"] = *in.Avatar
	}
	if in.Wechat != nil {
		updates["wechat"] = strings.TrimSpace(*in.Wechat)
	}
	if in.Birthday != nil {
		if in.Birthday.After(time.Now()) {
			return errors.New("生日不能晚于今天")
		}
		updates["birthday"] = *in.Birthday
	}
	if in.SourceChannel != nil {
		updates["source_channel"] = *in.SourceChannel
	}
	if in.Remark != nil {
		if len([]rune(*in.Remark)) > 500 {
			return errors.New("备注不能超过 500 字")
		}
		updates["remark"] = strings.TrimSpace(*in.Remark)
	}

	if len(updates) == 0 {
		return nil
	}
	return database.DB.Model(&member).Updates(updates).Error
}

// ==================== 偏好 ====================

// SavePreferenceInput 偏好保存入参。
type SavePreferenceInput struct {
	MemberID         uint
	HairstyleTags    []string
	LengthPref       int
	ColorTags        []string
	ColorNote        string
	TabooTags        []string
	PreferredStaffID uint
	TimePrefs        []string
	ServicePrefs     []string
	Note             string
}

// sensitiveTabooKeywords 健康类禁忌关键词：属敏感个人信息，保存前 MUST 有单独同意留痕。
var sensitiveTabooKeywords = []string{"头皮敏感", "酒精过敏", "过敏", "敏感", "孕期哺乳期", "忌含氨染膏"}

// SavePreference 保存成员偏好（覆盖为最新偏好）。
//
// 含健康类禁忌时 MUST 先取得敏感信息单独同意（spec 明确要求）。
func SavePreference(in SavePreferenceInput) error {
	var member models.BarberMember
	if err := database.DB.First(&member, in.MemberID).Error; err != nil {
		return errors.New("成员不存在")
	}

	if len([]rune(in.Note)) > 300 {
		return errors.New("偏好备注不能超过 300 字")
	}
	if len([]rune(in.ColorNote)) > 300 {
		return errors.New("染膏备注不能超过 300 字")
	}

	if in.PreferredStaffID > 0 {
		var staff models.User
		if err := database.DB.First(&staff, in.PreferredStaffID).Error; err != nil {
			return errors.New("偏好发型师不存在")
		}
	}

	if containsSensitiveTaboo(in.TabooTags) {
		var count int64
		if err := database.DB.Model(&models.BarberConsentLog{}).
			Where("member_id = ? AND consent_type = ?", in.MemberID, models.ConsentTypeSensitive).
			Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errors.New("需先取得敏感信息单独同意")
		}
	}

	pref := models.BarberMemberPreference{
		MemberID:         in.MemberID,
		HairstyleTags:    marshalTags(in.HairstyleTags),
		LengthPref:       in.LengthPref,
		ColorTags:        marshalTags(in.ColorTags),
		ColorNote:        strings.TrimSpace(in.ColorNote),
		TabooTags:        marshalTags(in.TabooTags),
		PreferredStaffID: in.PreferredStaffID,
		TimePrefs:        marshalTags(in.TimePrefs),
		ServicePrefs:     marshalTags(in.ServicePrefs),
		Note:             strings.TrimSpace(in.Note),
	}

	// 幂等 upsert：偏好是成员的一对一附属记录。
	var existing models.BarberMemberPreference
	err := database.DB.Where("member_id = ?", in.MemberID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return database.DB.Create(&pref).Error
	}
	if err != nil {
		return err
	}
	return database.DB.Model(&existing).Updates(map[string]interface{}{
		"hairstyle_tags":     pref.HairstyleTags,
		"length_pref":        pref.LengthPref,
		"color_tags":         pref.ColorTags,
		"color_note":         pref.ColorNote,
		"taboo_tags":         pref.TabooTags,
		"preferred_staff_id": pref.PreferredStaffID,
		"time_prefs":         pref.TimePrefs,
		"service_prefs":      pref.ServicePrefs,
		"note":               pref.Note,
	}).Error
}

// CreateConsentLog 写入告知与同意留痕。
func CreateConsentLog(memberID, accountID uint, consentType int, method string, operatorID uint) error {
	// 照片使用同意自 barber-haircut-record 起开放：首次拍照前必须留痕（AC-3.3-04）。
	var member models.BarberMember
	if err := database.DB.First(&member, memberID).Error; err != nil {
		return errors.New("成员不存在")
	}
	if method == "" {
		method = "口头确认"
	}
	return database.DB.Create(&models.BarberConsentLog{
		MemberID:       memberID,
		AccountID:      accountID,
		ConsentType:    consentType,
		ConsentVersion: models.ConsentVersionCurrent,
		Method:         method,
		ConfirmedBy:    operatorID,
		ConfirmedAt:    time.Now(),
	}).Error
}

// ==================== 内部工具 ====================

func listMembersByAccount(accountID uint) ([]MemberBrief, error) {
	var rows []struct {
		models.BarberMember
		Phone string
	}
	if err := database.DB.Model(&models.BarberMember{}).
		Joins("JOIN barber_accounts ON barber_accounts.id = barber_members.account_id").
		Where("barber_members.account_id = ?", accountID).
		Select("barber_members.*, barber_accounts.phone AS phone").
		Order("barber_members.id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	list := make([]MemberBrief, 0, len(rows))
	for _, r := range rows {
		list = append(list, MemberBrief{
			ID:          r.ID,
			AccountID:   r.AccountID,
			Name:        r.Name,
			Relation:    r.Relation,
			Avatar:      r.Avatar,
			PhoneMasked: utils.MaskPhone(r.Phone),
			LastVisitAt: r.LastVisitAt,
			Status:      r.Status,
		})
	}
	return list, nil
}

func toAccountBrief(a *models.BarberAccount) *AccountBrief {
	return &AccountBrief{
		ID:                    a.ID,
		PhoneMasked:           utils.MaskPhone(a.Phone),
		Title:                 a.Title,
		IsMember:              a.IsMember,
		Level:                 a.Level,
		PrincipalBalanceCents: a.PrincipalBalanceCents,
		GiftBalanceCents:      a.GiftBalanceCents,
		PointsBalance:         a.PointsBalance,
	}
}

// containsSensitiveTaboo 判断禁忌标签是否含健康类（敏感个人信息）。
func containsSensitiveTaboo(tags []string) bool {
	for _, t := range tags {
		for _, kw := range sensitiveTabooKeywords {
			if strings.Contains(t, kw) {
				return true
			}
		}
	}
	return false
}

// marshalTags 把标签数组序列化为 JSON 数组字符串；空数组落空串而非 "[]"，
// 让「未设置」与「设置为空」在存储层一致，简化前端判断。
func marshalTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		quoted = append(quoted, `"`+strings.ReplaceAll(t, `"`, `\"`)+`"`)
	}
	if len(quoted) == 0 {
		return ""
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

// isUniqueViolation 判断错误是否为唯一索引冲突（跨 SQLite 与 MySQL）。
//
// 用文本匹配而非驱动特定错误码：两种驱动的错误类型不同，
// 而「UNIQUE constraint failed」与「Duplicate entry」是各自稳定的英文串。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate entry") ||
		strings.Contains(msg, "unique violation")
}

// itoa 避免为本文件引入 strconv 仅为拼接错误信息。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
