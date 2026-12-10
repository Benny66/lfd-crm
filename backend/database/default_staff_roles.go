package database

import (
	"base-backend/models"
	"errors"
	"log"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// 默认岗位角色与配套账号（openspec/changes/add-default-staff-roles）。
//
// 三张权限矩阵集中在本文件，database.go 只负责「确保存在 + 首次分配 + 建账号」。
// 测试直接遍历 DefaultStaffRoles / DefaultStaffAccounts 断言，避免规格与代码漂移。
//
// 约束：
//   - 权限码必须已在 initBaseData 的声明块注册，本文件不新增权限码；
//   - 角色只在首次创建时分配权限，已存在角色不重新同步（避免覆盖店主调整）；
//   - 账号按 username 幂等，命中即跳过，不改密码/姓名/角色。

type defaultRoleDef struct {
	Code        string
	Name        string
	Description string
	Sort        int
	Permissions []string
}

type defaultAccountDef struct {
	Username  string
	RealName  string
	Password  string
	RoleCode  string
	StaffNo   string
	StaffType string
}

// DefaultStaffRoles 三个默认角色，按「店长 → 前台 → 发型师」排序。
var DefaultStaffRoles = []defaultRoleDef{
	{
		Code:        "manager",
		Name:        "店长",
		Description: "门店经营全流程，不含系统管理",
		Sort:        10,
		Permissions: []string{
			// 仪表盘
			"dashboard:view",
			// 账户
			"accounts:view", "accounts:create", "accounts:edit",
			// 成员
			"members:view", "members:create", "members:edit", "members:phone:view",
			// 订单
			"orders:view", "orders:create", "orders:refund", "orders:export",
			// 发型师候选
			"stylists:view",
			// 充值
			"recharges:view", "recharges:create", "recharges:refund", "recharges:adjust",
			// 余额
			"balance_ledgers:view", "balance_ledgers:export",
			// 积分
			"points_ledgers:view", "points_ledgers:adjust",
			// 次卡
			"cards:view", "cards:create",
			// 历史导入
			"import_batches:view", "import_batches:create", "import_batches:confirm", "import_batches:rollback",
			// 服务项目
			"service_items:view", "service_items:create", "service_items:edit", "service_items:delete",
			// 门店配置
			"store_config:view", "store_config:edit",
			// 理发记录
			"haircut_records:view", "haircut_records:create", "haircut_records:update", "haircut_records:delete",
			// 报表
			"reports:view",
			// 员工
			"staff:view", "staff:edit",
		},
	},
	{
		Code:        "receptionist",
		Name:        "前台",
		Description: "接待、开单收款、建档充值",
		Sort:        20,
		Permissions: []string{
			// 仪表盘：前台每天开门第一眼看今日经营
			"dashboard:view",
			"accounts:view", "accounts:create", "accounts:edit",
			"members:view", "members:create", "members:edit", "members:phone:view",
			"orders:view", "orders:create", "orders:export",
			"stylists:view",
			"recharges:view", "recharges:create",
			"balance_ledgers:view",
			"points_ledgers:view",
			"cards:view", "cards:create",
			"service_items:view",
			"haircut_records:view", "haircut_records:create",
		},
	},
	{
		Code:        "stylist",
		Name:        "发型师",
		Description: "看单、看客户、记理发记录",
		Sort:        30,
		Permissions: []string{
			"members:view",
			"orders:view",
			"service_items:view",
			"haircut_records:view", "haircut_records:create", "haircut_records:update",
		},
	},
}

// DefaultStaffAccounts 三个默认登录账号，各自绑定对应角色并建员工档案。
// 初始密码仅用于首次登录，创建时日志提示改密。
var DefaultStaffAccounts = []defaultAccountDef{
	{Username: "manager", RealName: "店长", Password: "123456", RoleCode: "manager", StaffNo: "S001", StaffType: models.StaffTypeManager},
	{Username: "receptionist", RealName: "前台", Password: "123456", RoleCode: "receptionist", StaffNo: "S002", StaffType: models.StaffTypeReceptionist},
	{Username: "stylist", RealName: "发型师", Password: "123456", RoleCode: "stylist", StaffNo: "S003", StaffType: models.StaffTypeBarber},
}

// ensureDefaultRole 按 code 确认角色存在。created 为 true 表示本次新建。
func ensureDefaultRole(def defaultRoleDef) (models.Role, bool, error) {
	var role models.Role
	err := DB.Where("code = ?", def.Code).First(&role).Error
	if err == nil {
		return role, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return role, false, err
	}
	role = models.Role{
		Name:        def.Name,
		Code:        def.Code,
		Description: def.Description,
		Status:      1,
		Sort:        def.Sort,
	}
	if err := DB.Create(&role).Error; err != nil {
		return role, false, err
	}
	return role, true, nil
}

// assignDefaultRolePermissions 按权限码给新建角色分配权限，权限码缺失只记日志不中断。
func assignDefaultRolePermissions(roleID uint, codes []string) {
	for _, code := range codes {
		var perm models.Permission
		if err := DB.Where("code = ?", code).First(&perm).Error; err != nil {
			log.Printf("默认角色权限码不存在 %s: %v", code, err)
			continue
		}
		syncRolePermissions(roleID, []models.Permission{perm})
	}
}

// ensureDefaultUser 按 username 确认账号存在，只在新建时生成密码哈希。
func ensureDefaultUser(def defaultAccountDef) (models.User, bool, error) {
	var user models.User
	err := DB.Where("username = ?", def.Username).First(&user).Error
	if err == nil {
		return user, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return user, false, err
	}
	raw, err := bcrypt.GenerateFromPassword([]byte(def.Password), bcrypt.DefaultCost)
	if err != nil {
		return user, false, err
	}
	user = models.User{
		Username: def.Username,
		Password: string(raw),
		RealName: def.RealName,
		Status:   1,
		IsAdmin:  false,
	}
	if err := DB.Create(&user).Error; err != nil {
		return user, false, err
	}
	return user, true, nil
}

// bindDefaultUserRole 绑定角色（幂等）。
func bindDefaultUserRole(userID uint, roleCode string) {
	var role models.Role
	if err := DB.Where("code = ?", roleCode).First(&role).Error; err != nil {
		log.Printf("绑定默认角色失败 user=%d role=%s: %v", userID, roleCode, err)
		return
	}
	var count int64
	DB.Model(&models.UserRole{}).Where("user_id = ? AND role_id = ?", userID, role.ID).Count(&count)
	if count > 0 {
		return
	}
	if err := DB.Create(&models.UserRole{UserID: userID, RoleID: role.ID}).Error; err != nil {
		log.Printf("绑定默认角色失败 user=%d role=%s: %v", userID, roleCode, err)
	}
}

// ensureDefaultStaffProfile 按 user_id 幂等建员工档案；工号冲突只记日志，不阻塞启动。
func ensureDefaultStaffProfile(userID uint, def defaultAccountDef) {
	var staff models.BarberStaff
	err := DB.Where("user_id = ?", userID).First(&staff).Error
	if err == nil {
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Printf("查询默认员工档案失败 %s: %v", def.StaffNo, err)
		return
	}
	uid := userID
	staff = models.BarberStaff{
		StaffNo:   def.StaffNo,
		Name:      def.RealName,
		StaffType: def.StaffType,
		UserID:    &uid,
		Status:    models.StaffStatusOn,
	}
	if err := DB.Create(&staff).Error; err != nil {
		log.Printf("创建默认员工档案失败 %s: %v", def.StaffNo, err)
	}
}

// initDefaultStaffAccounts 初始化三个默认角色、账号与员工档案。
// MUST 在 syncPermissions 之后调用：角色权限分配依赖 permissions 表已有记录。
func initDefaultStaffAccounts() {
	for _, def := range DefaultStaffRoles {
		role, created, err := ensureDefaultRole(def)
		if err != nil {
			log.Printf("初始化默认角色失败 %s: %v", def.Code, err)
			continue
		}
		if !created {
			continue
		}
		assignDefaultRolePermissions(role.ID, def.Permissions)
	}

	for _, def := range DefaultStaffAccounts {
		user, created, err := ensureDefaultUser(def)
		if err != nil {
			log.Printf("初始化默认账号失败 %s: %v", def.Username, err)
			continue
		}
		if !created {
			continue
		}
		bindDefaultUserRole(user.ID, def.RoleCode)
		ensureDefaultStaffProfile(user.ID, def)
		log.Printf("已创建默认账号 %s / %s（角色 %s），请登录后修改密码", def.Username, def.Password, def.RoleCode)
	}
}

// backfillDashboardPermission 老库升级补授仪表盘权限。
//
// existed 是「本进程启动前 dashboard:view 这个权限码存在几条」。0 表示本次启动
// 才由 syncPermissions 建出来 → 视为功能上线，补给店长与前台；
// 非 0 表示功能早已存在 → 用户可能已手工取消过，一律不动。
// 发型师不授：只看自己的单，看不到全店经营，给一个空仪表盘比不给更糟。
func backfillDashboardPermission(existed int64) {
	if existed != 0 {
		return
	}
	grantPermissionToRole("manager", "dashboard:view")
	grantPermissionToRole("receptionist", "dashboard:view")
}

// grantPermissionToRole 给指定角色补一个权限码，幂等。
//
// 与 assignDefaultRolePermissions 的分工：那个只在角色「新建」时调用，用于灌全套默认权限；
// 这个是给「已存在的角色」补单个新权限（老库升级用），角色或权限缺失时静默跳过——
// 用户删过默认角色不算错误，不该让启动失败。
func grantPermissionToRole(roleCode, permCode string) {
	var role models.Role
	if err := DB.Where("code = ?", roleCode).First(&role).Error; err != nil {
		return
	}
	var perm models.Permission
	if err := DB.Where("code = ?", permCode).First(&perm).Error; err != nil {
		log.Printf("[权限补授] 权限码不存在 %s，跳过角色 %s", permCode, roleCode)
		return
	}
	var count int64
	DB.Model(&models.RolePermission{}).
		Where("role_id = ? AND permission_id = ?", role.ID, perm.ID).Count(&count)
	if count > 0 {
		return
	}
	if err := DB.Create(&models.RolePermission{RoleID: role.ID, PermissionID: perm.ID}).Error; err != nil {
		log.Printf("[权限补授] 角色 %s 授予 %s 失败: %v", roleCode, permCode, err)
		return
	}
	log.Printf("[权限补授] 角色 %s 已获得 %s", roleCode, permCode)
}
