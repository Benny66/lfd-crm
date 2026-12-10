package database

import (
	"base-backend/config"
	"base-backend/models"
	"log"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB 全局数据库实例
var DB *gorm.DB

// Init 初始化数据库连接并自动迁移建表。
//
// 日志级别默认 Info；设置 BASE_BACKEND_DB_LOG=silent 可关闭 SQL 日志，
// 供一次性脚本（如 cmd/seed-demo）避免把结论淹没在迁移与权限同步的 SQL 里。
func Init() {
	var err error

	logLevel := logger.Info
	if os.Getenv("BASE_BACKEND_DB_LOG") == "silent" {
		logLevel = logger.Silent
	}

	dbType := config.GlobalConfig.Database.Type

	switch dbType {
	case "mysql":
		dsn := config.GlobalConfig.Database.MySQL.DSN()
		log.Printf("连接 MySQL 数据库: %s@%s/%s", config.GlobalConfig.Database.MySQL.Username,
			config.GlobalConfig.Database.MySQL.Host, config.GlobalConfig.Database.MySQL.Database)
		DB, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
			Logger: logger.Default.LogMode(logLevel),
		})
		if err != nil {
			log.Fatalf("MySQL 连接失败: %v\n请检查 config.yaml 中的 mysql 配置", err)
		}
		log.Println("MySQL 数据库连接成功")

	default: // sqlite
		dsn := config.GlobalConfig.Database.SQLite.DSN
		dir := filepath.Dir(dsn)
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("无法创建数据库目录 %s: %v", dir, err)
		}

		DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
			Logger: logger.Default.LogMode(logLevel),
		})
		if err != nil {
			log.Fatalf("SQLite 连接失败: %v", err)
		}

		// 启用WAL模式提升SQLite并发性能
		if err := DB.Exec("PRAGMA journal_mode=WAL;").Error; err != nil {
			log.Printf("警告: 无法启用WAL模式（目录可能只读），使用默认journal模式: %v", err)
		}
		DB.Exec("PRAGMA foreign_keys=ON;")
		log.Println("SQLite 数据库连接成功")
	}

	// 临时关闭外键约束（仅 SQLite 需要），避免 AutoMigrate 重建表时外键校验失败
	if dbType == "sqlite" {
		DB.Exec("PRAGMA foreign_keys=OFF;")
	}

	// 历史 stylist_id 迁移闸门（design D3）：表不存在意味着首次从旧版本升级。
	// MUST 在 AutoMigrate 之前取值——建表之后闸门将永远是 false，迁移不会执行。
	needsMigration := !DB.Migrator().HasTable(&models.BarberStaff{})

	// 自动迁移建表（系统管理五件套相关表）
	err = DB.AutoMigrate(
		// 【gen:migrate】
		// 理发店业务模块（openspec/changes/barber-core）
		&models.BarberAccount{},
		&models.BarberMember{},
		&models.BarberMemberPreference{},
		&models.BarberConsentLog{},
		&models.BarberServiceItem{},
		// 通用员工表（openspec/changes/add-stylist-management）
		&models.BarberStaff{},
		&models.BarberStoreConfig{},
		&models.BarberPointsRule{},
		&models.BarberOrder{},
		&models.BarberOrderItem{},
		&models.BarberOrderPayment{},
		&models.BarberOrderRefund{},
		&models.BarberRecharge{},
		&models.BarberBalanceLedger{},
		&models.BarberPointsLedger{},
		&models.BarberCard{},
		&models.BarberCardUsage{},
		&models.BarberImportBatch{},
		&models.BarberImportRow{},
		&models.BarberAuditLog{},
		// 理发记录与照片（openspec/changes/barber-haircut-record）
		&models.BarberHaircutRecord{},
		&models.BarberHaircutPhoto{},
		&models.User{},
		&models.Role{},
		&models.UserRole{},
		&models.Permission{},
		&models.RolePermission{},
		&models.DictType{},
		&models.DictItem{},
		&models.OperationLog{},
		&models.LoginLog{},
		// 数据权限基座：这三张表不内嵌 BaseModel 的也要显式列出，
		// 模型完整性护栏只校验「内嵌 BaseModel 的必须注册」，漏项不会红。
		&models.Department{},
		&models.DataScopeRule{},
		&models.DataScopeRuleDepartment{},
	)
	if err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	// 报表聚合热点索引（openspec/changes/barber-reports）。
	// 报表按 paid_at 区间扫订单、按 created_at 区间扫充值/流水；用原生 SQL 建索引
	// 是为了覆盖内嵌 BaseModel 的 created_at（结构体 tag 无法逐模型区分）。
	// HasIndex 守卫保证二次启动幂等，SQLite 与 MySQL 都支持 CREATE INDEX。
	reportIndexes := []struct {
		model interface{}
		name  string
		sql   string
	}{
		{&models.BarberOrder{}, "idx_barber_orders_status_paid_at",
			"CREATE INDEX idx_barber_orders_status_paid_at ON barber_orders(status, paid_at)"},
		{&models.BarberRecharge{}, "idx_barber_recharges_created_at",
			"CREATE INDEX idx_barber_recharges_created_at ON barber_recharges(created_at)"},
		{&models.BarberBalanceLedger{}, "idx_barber_balance_ledgers_created_at",
			"CREATE INDEX idx_barber_balance_ledgers_created_at ON barber_balance_ledgers(created_at)"},
	}
	for _, idx := range reportIndexes {
		if DB.Migrator().HasIndex(idx.model, idx.name) {
			continue
		}
		if e := DB.Exec(idx.sql).Error; e != nil {
			log.Printf("创建报表索引 %s 失败（不影响功能，仅影响聚合性能）: %v", idx.name, e)
		}
	}

	// 迁移完成后重新开启外键约束（仅 SQLite）
	if dbType == "sqlite" {
		DB.Exec("PRAGMA foreign_keys=ON;")
	}

	// 一次性历史迁移：仅在首次升级（barber_staff 原本不存在）时执行。
	// 建表之后、对外服务之前；失败直接终止启动，避免带着错位的 stylist_id 运行。
	if needsMigration {
		if err := migrateStylistIDsToStaff(); err != nil {
			log.Fatalf("历史发型师 ID 迁移失败: %v", err)
		}
	}

	log.Printf("数据库初始化成功，所有表已自动创建（类型: %s）", dbType)

	// 初始化基础数据
	initBaseData()
	// 系统默认服务项目：按 name 幂等写入，已存在的整行跳过（不覆盖店长改动）
	seedDefaultServiceItems()
	// 演示环境自愈：把内置 admin 刷回可登录状态（放在最后，覆盖前面所有种子数据）
	ensureDemoAdmin()
}

// initBaseData 初始化基础数据（管理员账号、默认角色、权限、字典）
func initBaseData() {
	// 创建默认角色
	var roleCount int64
	DB.Model(&models.Role{}).Count(&roleCount)
	if roleCount == 0 {
		roles := []models.Role{
			{Name: "超级管理员", Code: "admin", Description: "系统超级管理员，拥有所有权限", Status: 1},
			{Name: "普通用户", Code: "user", Description: "普通用户，只读权限", Status: 1},
		}
		DB.Create(&roles)
	}

	// 创建默认管理员用户
	var userCount int64
	DB.Model(&models.User{}).Count(&userCount)
	if userCount == 0 {
		hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		adminUser := models.User{
			Username: "admin",
			Password: string(hash),
			RealName: "系统管理员",
			Email:    "admin@company.com",
			Phone:    "13800138000",
			Status:   1,
			IsAdmin:  true,
		}
		DB.Create(&adminUser)

		// 绑定管理员角色
		var adminRole models.Role
		DB.Where("code = ?", "admin").First(&adminRole)
		if adminRole.ID > 0 {
			DB.Create(&models.UserRole{UserID: adminUser.ID, RoleID: adminRole.ID})
		}
	}

	// 创建默认权限（系统管理相关 + 各业务模块）
	// 下方权限声明块内的锚点是 make gen 注入新模块权限码的位置，同时也是 guard
	// 「权限码必须注册进 initBaseData」的提取范围起点，不要删除或改名。
	permissions := []models.Permission{
		// 【gen:permissions】
		// 用户管理权限
		{Name: "查看用户", Code: "users:view", Type: "api", Sort: 1, Status: 1},
		{Name: "创建用户", Code: "users:create", Type: "api", Sort: 2, Status: 1},
		{Name: "编辑用户", Code: "users:edit", Type: "api", Sort: 3, Status: 1},
		{Name: "删除用户", Code: "users:delete", Type: "api", Sort: 4, Status: 1},
		// 角色管理权限
		{Name: "查看角色", Code: "roles:view", Type: "api", Sort: 5, Status: 1},
		{Name: "创建角色", Code: "roles:create", Type: "api", Sort: 6, Status: 1},
		{Name: "编辑角色", Code: "roles:edit", Type: "api", Sort: 7, Status: 1},
		{Name: "删除角色", Code: "roles:delete", Type: "api", Sort: 8, Status: 1},
		// 权限管理权限
		{Name: "查看权限", Code: "permissions:view", Type: "api", Sort: 9, Status: 1},
		{Name: "创建权限", Code: "permissions:create", Type: "api", Sort: 10, Status: 1},
		{Name: "编辑权限", Code: "permissions:edit", Type: "api", Sort: 11, Status: 1},
		{Name: "删除权限", Code: "permissions:delete", Type: "api", Sort: 12, Status: 1},
		// 字典权限
		{Name: "查看字典", Code: "dict:view", Type: "api", Sort: 13, Status: 1},
		{Name: "创建字典", Code: "dict:create", Type: "api", Sort: 14, Status: 1},
		{Name: "编辑字典", Code: "dict:edit", Type: "api", Sort: 15, Status: 1},
		{Name: "删除字典", Code: "dict:delete", Type: "api", Sort: 16, Status: 1},
		// 日志权限
		{Name: "查看日志", Code: "logs:view", Type: "api", Sort: 17, Status: 1},
		// 部门管理权限
		// Sort 不写死：syncPermissions 按表内最大值递增，写死会与存量排序值撞车。
		{Name: "部门查看", Code: "departments:view", Type: "api", Status: 1},
		{Name: "部门新增", Code: "departments:create", Type: "api", Status: 1},
		{Name: "部门编辑", Code: "departments:edit", Type: "api", Status: 1},
		{Name: "部门删除", Code: "departments:delete", Type: "api", Status: 1},
		// 理发店业务模块权限（openspec/changes/barber-core）
		// Sort 不写死：syncPermissions 按表内最大值递增。
		{Name: "查看账户", Code: "accounts:view", Type: "api", Status: 1},
		{Name: "创建账户", Code: "accounts:create", Type: "api", Status: 1},
		{Name: "编辑账户", Code: "accounts:edit", Type: "api", Status: 1},
		{Name: "查看成员", Code: "members:view", Type: "api", Status: 1},
		{Name: "创建成员", Code: "members:create", Type: "api", Status: 1},
		{Name: "编辑成员", Code: "members:edit", Type: "api", Status: 1},
		{Name: "查看完整手机号", Code: "members:phone:view", Type: "api", Status: 1},
		{Name: "查看订单", Code: "orders:view", Type: "api", Status: 1},
		{Name: "查看发型师候选", Code: "stylists:view", Type: "api", Status: 1},
		{Name: "创建订单", Code: "orders:create", Type: "api", Status: 1},
		{Name: "订单退款", Code: "orders:refund", Type: "api", Status: 1},
		{Name: "导出订单", Code: "orders:export", Type: "api", Status: 1},
		{Name: "查看充值", Code: "recharges:view", Type: "api", Status: 1},
		{Name: "创建充值", Code: "recharges:create", Type: "api", Status: 1},
		{Name: "充值退款", Code: "recharges:refund", Type: "api", Status: 1},
		{Name: "余额手工调整", Code: "recharges:adjust", Type: "api", Status: 1},
		{Name: "查看余额流水", Code: "balance_ledgers:view", Type: "api", Status: 1},
		{Name: "导出余额与流水", Code: "balance_ledgers:export", Type: "api", Status: 1},
		{Name: "查看积分流水", Code: "points_ledgers:view", Type: "api", Status: 1},
		{Name: "积分手工调整", Code: "points_ledgers:adjust", Type: "api", Status: 1},
		{Name: "积分一致性校验", Code: "points_ledgers:verify", Type: "api", Status: 1},
		{Name: "查看次卡", Code: "cards:view", Type: "api", Status: 1},
		{Name: "购买次卡", Code: "cards:create", Type: "api", Status: 1},
		{Name: "查看导入批次", Code: "import_batches:view", Type: "api", Status: 1},
		{Name: "上传导入文件", Code: "import_batches:create", Type: "api", Status: 1},
		{Name: "确认导入", Code: "import_batches:confirm", Type: "api", Status: 1},
		{Name: "导入回滚", Code: "import_batches:rollback", Type: "api", Status: 1},
		{Name: "查看服务项目", Code: "service_items:view", Type: "api", Status: 1},
		{Name: "创建服务项目", Code: "service_items:create", Type: "api", Status: 1},
		{Name: "编辑服务项目", Code: "service_items:edit", Type: "api", Status: 1},
		{Name: "删除服务项目", Code: "service_items:delete", Type: "api", Status: 1},
		{Name: "查看门店配置", Code: "store_config:view", Type: "api", Status: 1},
		{Name: "编辑门店配置", Code: "store_config:edit", Type: "api", Status: 1},
		// 理发记录与照片（openspec/changes/barber-haircut-record）
		{Name: "查看理发记录", Code: "haircut_records:view", Type: "api", Status: 1},
		{Name: "创建理发记录", Code: "haircut_records:create", Type: "api", Status: 1},
		{Name: "编辑理发记录与照片", Code: "haircut_records:update", Type: "api", Status: 1},
		{Name: "删除与恢复理发记录", Code: "haircut_records:delete", Type: "api", Status: 1},
		// 统计报表（openspec/changes/barber-reports）
		{Name: "查看统计报表", Code: "reports:view", Type: "api", Status: 1},
		// 通用员工管理（openspec/changes/add-stylist-management）
		// Sort 不写死：syncPermissions 按表内最大值递增。
		{Name: "查看员工", Code: "staff:view", Type: "api", Status: 1},
		{Name: "编辑员工", Code: "staff:edit", Type: "api", Status: 1},
		// 仪表盘（openspec/changes/dashboard-landing）
		// 入口级权限：有它登录后落在 /dashboard，没有则落到菜单首个有权限的页面。
		{Name: "查看仪表盘", Code: "dashboard:view", Type: "api", Status: 1},
	}
	// 仪表盘权限「仅补授一次」的判据：本进程启动前该权限码是否已存在。
	// 老库升级时它不存在 → 本次创建后给店长/前台补授；之后店主手工取消不会被回补。
	var dashboardPermExisted int64
	DB.Model(&models.Permission{}).Where("code = ?", "dashboard:view").Count(&dashboardPermExisted)

	syncPermissions(permissions)

	// 创建默认字典类型（通用示例，非业务绑定）
	var dictCount int64
	DB.Model(&models.DictType{}).Count(&dictCount)
	if dictCount == 0 {
		dictTypes := []models.DictType{
			{Name: "用户状态", Code: "user_status", Description: "用户启用状态", Status: 1},
			{Name: "通用状态", Code: "common_status", Description: "通用启用禁用状态", Status: 1},
		}
		DB.Create(&dictTypes)

		dictItems := []models.DictItem{
			{DictTypeID: 1, Label: "启用", Value: "1", Sort: 1, Status: 1},
			{DictTypeID: 1, Label: "禁用", Value: "0", Sort: 2, Status: 1},
			{DictTypeID: 2, Label: "是", Value: "1", Sort: 1, Status: 1},
			{DictTypeID: 2, Label: "否", Value: "0", Sort: 2, Status: 1},
		}
		DB.Create(&dictItems)
	}

	// 会员偏好标签的五类字典种子。独立于上面的通用字典 seed：后者用
	// 「DictType 整表 Count == 0」守卫，已有 user_status 等字典的库补不上新标签。
	initMemberPreferenceDictTags()

	// 为超级管理员角色分配所有权限（幂等：新增权限码自动纳入，使权限管理界面完整可见）
	var adminRole models.Role
	DB.Where("code = ?", "admin").First(&adminRole)
	if adminRole.ID > 0 {
		var permissions []models.Permission
		DB.Find(&permissions)
		syncRolePermissions(adminRole.ID, permissions)
	}

	// 为「普通用户」角色分配只读权限（所有 :view），使 RBAC 可开箱演示权限差异。
	// 否则非管理员用户登录后 permissions 为空，前端菜单会被过滤得一干二净（见 design D9）。
	var userRole models.Role
	DB.Where("code = ?", "user").First(&userRole)
	if userRole.ID > 0 {
		var viewPermissions []models.Permission
		DB.Where("code LIKE ?", "%:view").Find(&viewPermissions)
		syncRolePermissions(userRole.ID, viewPermissions)
	}

	// 三个默认岗位角色与配套账号、员工档案（openspec/changes/add-default-staff-roles）。
	// MUST 放在 syncPermissions 之后：角色权限分配依赖 permissions 表已有记录。
	// 幂等：角色按 code、账号按 username、员工按 user_id；已存在的记录一律不动。
	initDefaultStaffAccounts()

	// 老库升级：dashboard:view 是本次启动才建出来的，就把它补给默认角色。
	backfillDashboardPermission(dashboardPermExisted)

	initBarberBaseData()
}

// initBarberBaseData 初始化理发店模块的基础数据（门店配置单例 + 默认积分规则）。
//
// MUST 保持幂等（先 Count 再 Create）：基座每次启动都会跑 initBaseData，
// 重复初始化会把店主改过的配置冲掉。
func initBarberBaseData() {
	// 门店配置单例：系统内仅一条。已存在则跳过，保留店主已改的取值。
	var configCount int64
	DB.Model(&models.BarberStoreConfig{}).Count(&configCount)
	if configCount == 0 {
		DB.Create(&models.BarberStoreConfig{
			SubjectType:            models.SubjectTypeIndividual,
			DeductionOrder:         models.DeductionOrderGiftFirst,
			PointsPerYuan:          1,      // 100 元 = 100 积分
			PointsRedeemRate:       100,    // 100 积分抵 1 元（本次不实现抵扣）
			PointsDeductCapPercent: 20,     // 单笔抵扣上限 20%（本次不实现抵扣）
			PointsBalanceCap:       100000, // 单账户积分余额上限
			MaxMembersPerAccount:   6,
			LevelSilverCents:       50000,  // 累计充值 500 元升银卡
			LevelGoldCents:         100000, // 累计充值 1000 元升金卡
			LevelBlackCents:        300000, // 累计充值 3000 元升黑卡
			CardEnabled:            true,
		})
	}

	// 默认积分规则。本次只自动触发 consume 与 first_visit；
	// birthday / invite / activity 无调度支撑，默认停用（店主可自行开启但不会自动发放）。
	var ruleCount int64
	DB.Model(&models.BarberPointsRule{}).Count(&ruleCount)
	if ruleCount == 0 {
		rules := []models.BarberPointsRule{
			{RuleKey: models.PointsRuleKeyConsume, Name: "消费获取", PointsValue: 1, Enabled: true},
			{RuleKey: models.PointsRuleKeyFirstVisit, Name: "首次到店奖励", PointsValue: 50, Enabled: true},
			{RuleKey: models.PointsRuleKeyBirthday, Name: "生日奖励", PointsValue: 100, Enabled: false},
			{RuleKey: models.PointsRuleKeyInvite, Name: "邀请奖励", PointsValue: 200, Enabled: false},
			{RuleKey: models.PointsRuleKeyActivity, Name: "活动奖励", PointsValue: 0, Enabled: false},
		}
		DB.Create(&rules)
	}
}

// syncPermissions 按 code 幂等写入权限：已存在则跳过（不覆盖既有记录），不存在则创建。
//
// 刻意不使用「整批 Count()==0 才写入」的守卫——否则新增权限码对已有数据库永远不生效，
// 这正是「新模块生成后非管理员用户 403」的放大器。Sort 按当前表内最大值递增，
// 故声明里的 Sort 仅决定空库首次初始化的顺序，不会与存量排序值冲突。
func syncPermissions(permissions []models.Permission) {
	var maxSort int
	row := DB.Model(&models.Permission{}).Select("COALESCE(MAX(sort), 0)").Row()
	if err := row.Scan(&maxSort); err != nil {
		log.Printf("读取权限最大排序值失败，从 1 开始: %v", err)
		maxSort = 0
	}

	for _, perm := range permissions {
		var existing models.Permission
		if err := DB.Where("code = ?", perm.Code).First(&existing).Error; err == nil {
			continue
		}
		maxSort++
		perm.Sort = maxSort
		if err := DB.Create(&perm).Error; err != nil {
			log.Printf("初始化权限失败 %s: %v", perm.Code, err)
		}
	}
}

// syncRolePermissions 按 (role_id, permission_id) 幂等写入角色权限关联。
// 与 syncPermissions 配套：仅有 permissions 记录而缺关联，新权限码依然不生效。
func syncRolePermissions(roleID uint, permissions []models.Permission) {
	for _, perm := range permissions {
		var count int64
		DB.Model(&models.RolePermission{}).
			Where("role_id = ? AND permission_id = ?", roleID, perm.ID).Count(&count)
		if count > 0 {
			continue
		}
		if err := DB.Create(&models.RolePermission{RoleID: roleID, PermissionID: perm.ID}).Error; err != nil {
			log.Printf("分配角色权限失败 role=%d perm=%s: %v", roleID, perm.Code, err)
		}
	}
}

// memberPreferenceTagDef 一类偏好标签的字典种子定义。
// values 的顺序即清单顺序，决定 DictItem.Sort（1..8）；文本同时作为 label 与 value。
type memberPreferenceTagDef struct {
	name   string
	code   string
	values []string
}

// memberPreferenceTagDefs 五类会员偏好标签的已确认默认清单（共 40 项）。
var memberPreferenceTagDefs = []memberPreferenceTagDef{
	{name: "发型标签", code: "hairstyle_tags", values: []string{
		"短发", "长发", "中长发", "刘海", "卷发", "寸头", "锁骨发", "蓬松感",
	}},
	{name: "染发标签", code: "color_tags", values: []string{
		"黑色", "深棕", "栗色", "亚麻色", "金色", "灰色", "酒红", "挑染",
	}},
	{name: "禁忌标签", code: "taboo_tags", values: []string{
		"头皮敏感", "染膏过敏", "孕期哺乳期", "不做漂染", "不剪短", "忌含氨染膏", "气味敏感", "忌拉扯",
	}},
	{name: "时间偏好", code: "time_prefs", values: []string{
		"工作日白天", "工作日晚间", "周末", "上午", "下午", "晚上", "需预约", "不赶时间",
	}},
	{name: "服务偏好", code: "service_prefs", values: []string{
		"安静不闲聊", "喜欢聊天", "指定发型师", "拒绝推销", "慢一点", "快一点", "重造型", "只洗剪",
	}},
}

// initMemberPreferenceDictTags 按 code 幂等补齐五类偏好标签的字典类型与默认项。
//
// 刻意不使用通用字典 seed 的「DictType 整表 Count == 0」守卫：已有 user_status 等
// 字典的升级库同样需要补种。判重分两层——类型按 code，默认项按 (dict_type_id, value)。
// 已存在的类型与项整条跳过，不回写 status/sort/label，保住店员在字典页的改动。
func initMemberPreferenceDictTags() {
	for idx, def := range memberPreferenceTagDefs {
		var dictType models.DictType
		if err := DB.Where("code = ?", def.code).First(&dictType).Error; err != nil {
			dictType = models.DictType{
				Name:        def.name,
				Code:        def.code,
				Description: "会员偏好标签：" + def.name,
				Status:      1,
				Sort:        idx + 1,
			}
			if createErr := DB.Create(&dictType).Error; createErr != nil {
				log.Printf("初始化偏好标签字典类型失败 %s: %v", def.code, createErr)
				continue
			}
		}

		for i, value := range def.values {
			var count int64
			if err := DB.Model(&models.DictItem{}).
				Where("dict_type_id = ? AND value = ?", dictType.ID, value).Count(&count).Error; err != nil {
				log.Printf("判重偏好标签字典项失败 %s/%s: %v", def.code, value, err)
				continue
			}
			if count > 0 {
				continue
			}
			item := models.DictItem{
				DictTypeID: dictType.ID,
				Label:      value,
				Value:      value,
				Sort:       i + 1,
				Status:     1,
			}
			if err := DB.Create(&item).Error; err != nil {
				log.Printf("初始化偏好标签字典项失败 %s/%s: %v", def.code, value, err)
			}
		}
	}
}
