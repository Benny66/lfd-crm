package router

import (
	"base-backend/controllers"
	"base-backend/middleware"

	"github.com/gin-gonic/gin"
)

// SetupRouter 配置所有路由
func SetupRouter(r *gin.Engine) {
	// 静态文件服务：品牌图片（logo/favicon）放在 backend/static/，通过 /static/<file> 访问
	r.Static("/static", "./static")

	// API路由组
	api := r.Group("/api")

	// ==================== 公开接口（无需鉴权）====================
	api.GET("/system/info", controllers.GetSystemInfo)

	auth := api.Group("/auth")
	{
		auth.POST("/login", controllers.Login)
		auth.POST("/mp-login", controllers.MpLogin)
		auth.POST("/logout", controllers.Logout)
	}

	// ==================== 需要JWT鉴权的接口 ====================
	protected := api.Group("")
	protected.Use(middleware.JWTAuth())
	protected.Use(middleware.OperationLogger())
	// 演示环境（config.demo.enabled）下拦截退款/删除/导出/导入写库/治理写；
	// 未开启时直接 Next，零额外查询。放在 OperationLogger 之后，被拒的请求同样留痕。
	protected.Use(middleware.DemoGuard())

	// 仪表盘概览（openspec/changes/dashboard-landing）
	// 入口处第一屏：今日三指标 + 近 7 日趋势，权限独立于报表（前台没有 reports:view）。
	dashboardGroup := protected.Group("/dashboard")
	{
		dashboardGroup.GET("/overview",
			middleware.PermissionRequired("dashboard:view"),
			middleware.DataScope("orders"),
			controllers.GetDashboardOverview)
	}

	// 用户相关（当前用户自身信息，无需权限码，JWT 即可）
	protected.GET("/auth/info", controllers.GetUserInfo)
	protected.PUT("/auth/password", controllers.ChangePassword)

	// ==================== 系统管理（按权限码 RBAC 接线）====================
	// 用户管理
	userGroup := protected.Group("/users")
	{
		// 两条只读路由接入行级数据范围：PermissionRequired 在前（先 403，无权限时不解析范围），
		// DataScope 在后（解析可见行）。顺序不可颠倒，见 design 四·①②。
		userGroup.GET("", middleware.PermissionRequired("users:view"), middleware.DataScope("users"), controllers.GetUserList)
		userGroup.GET("/:id", middleware.PermissionRequired("users:view"), middleware.DataScope("users"), controllers.GetUser)
		userGroup.POST("", middleware.PermissionRequired("users:create"), controllers.CreateUser)
		userGroup.PUT("/:id", middleware.PermissionRequired("users:edit"), controllers.UpdateUser)
		userGroup.DELETE("/:id", middleware.PermissionRequired("users:delete"), controllers.DeleteUser)
		userGroup.PUT("/:id/password", middleware.PermissionRequired("users:edit"), controllers.ResetPassword)
		userGroup.PUT("/:id/status", middleware.PermissionRequired("users:edit"), controllers.ToggleUserStatus)
	}

	// 角色管理
	roleGroup := protected.Group("/roles")
	{
		roleGroup.GET("", middleware.PermissionRequired("roles:view"), controllers.GetRoleList)
		// 静态段 /all 必须先于参数路由 /:id 注册，否则会被 :id 吃掉
		roleGroup.GET("/all", middleware.PermissionRequired("roles:view"), controllers.GetAllRoles)
		roleGroup.GET("/:id", middleware.PermissionRequired("roles:view"), controllers.GetRole)
		roleGroup.POST("", middleware.PermissionRequired("roles:create"), controllers.CreateRole)
		roleGroup.PUT("/:id", middleware.PermissionRequired("roles:edit"), controllers.UpdateRole)
		roleGroup.DELETE("/:id", middleware.PermissionRequired("roles:delete"), controllers.DeleteRole)
		// 角色数据范围配置：resource 由服务端固定为 "*"，不接受客户端传入
		roleGroup.GET("/:id/data-scope", middleware.PermissionRequired("roles:view"), controllers.GetRoleDataScope)
		roleGroup.PUT("/:id/data-scope", middleware.PermissionRequired("roles:edit"), controllers.SetRoleDataScope)
	}

	// 部门管理
	// 只读的 /departments/tree 本期不接入数据范围：组织架构通常全员可见，
	// 且部门表本身就是范围解析的输入，接入会形成自指（design 五·与 initBaseData）。
	deptGroup := protected.Group("/departments")
	{
		deptGroup.GET("/tree", middleware.PermissionRequired("departments:view"), controllers.GetDepartmentTree)
		deptGroup.POST("", middleware.PermissionRequired("departments:create"), controllers.CreateDepartment)
		deptGroup.PUT("/:id", middleware.PermissionRequired("departments:edit"), controllers.UpdateDepartment)
		deptGroup.DELETE("/:id", middleware.PermissionRequired("departments:delete"), controllers.DeleteDepartment)
	}

	// 权限管理
	permGroup := protected.Group("/permissions")
	{
		permGroup.GET("", middleware.PermissionRequired("permissions:view"), controllers.GetPermissionList)
		permGroup.GET("/all", middleware.PermissionRequired("permissions:view"), controllers.GetAllPermissions)
		permGroup.GET("/:id", middleware.PermissionRequired("permissions:view"), controllers.GetPermission)
		permGroup.POST("", middleware.PermissionRequired("permissions:create"), controllers.CreatePermission)
		permGroup.PUT("/:id", middleware.PermissionRequired("permissions:edit"), controllers.UpdatePermission)
		permGroup.DELETE("/:id", middleware.PermissionRequired("permissions:delete"), controllers.DeletePermission)
		permGroup.GET("/role/:roleID", middleware.PermissionRequired("permissions:view"), controllers.GetRolePermissions)
		permGroup.POST("/role/:roleID/assign", middleware.PermissionRequired("permissions:edit"), controllers.AssignPermissionsToRole)
	}

	// 日志管理
	logGroup := protected.Group("/logs")
	{
		logGroup.GET("/operation", middleware.PermissionRequired("logs:view"), controllers.GetOperationLogList)
		logGroup.GET("/login", middleware.PermissionRequired("logs:view"), controllers.GetLoginLogList)
		// 清空操作日志属于破坏性高危操作，仅超级管理员可执行
		logGroup.DELETE("/operation", middleware.AdminRequired(), controllers.ClearOperationLog)
	}

	// 字典管理
	dictGroup := protected.Group("/dict")
	{
		dictGroup.GET("/types", middleware.PermissionRequired("dict:view"), controllers.GetDictTypeList)
		// 全量导出：静态段 /types/export 需先于 /types/:id 注册，避免被参数路由抢占
		dictGroup.GET("/types/export", middleware.PermissionRequired("dict:view"), controllers.ExportAllDictTypes)
		dictGroup.GET("/types/:id", middleware.PermissionRequired("dict:view"), controllers.GetDictType)
		dictGroup.GET("/types/:id/items/export", middleware.PermissionRequired("dict:view"), controllers.ExportDictItems)
		dictGroup.POST("/types/:id/items/import", middleware.PermissionRequired("dict:create"), controllers.ImportDictItems)
		dictGroup.POST("/types", middleware.PermissionRequired("dict:create"), controllers.CreateDictType)
		dictGroup.PUT("/types/:id", middleware.PermissionRequired("dict:edit"), controllers.UpdateDictType)
		dictGroup.DELETE("/types/:id", middleware.PermissionRequired("dict:delete"), controllers.DeleteDictType)
		dictGroup.GET("/items", middleware.PermissionRequired("dict:view"), controllers.GetDictItemList)
		dictGroup.POST("/items", middleware.PermissionRequired("dict:create"), controllers.CreateDictItem)
		dictGroup.PUT("/items/:id", middleware.PermissionRequired("dict:edit"), controllers.UpdateDictItem)
		dictGroup.DELETE("/items/:id", middleware.PermissionRequired("dict:delete"), controllers.DeleteDictItem)
		dictGroup.GET("/code/:code", middleware.PermissionRequired("dict:view"), controllers.GetDictItemsByCode)
	}

	// ==================== 理发店业务模块（openspec/changes/barber-core）====================
	// 账户与成员：客户档案无「归属员工」维度，且查档是产品核心价值（发型师必须能查
	// 客户偏好与上次发型），故在 internal/guard 的 dataScopeExemptResources 显式豁免
	// 行级数据范围。理由见 design 第四节。
	accountGroup := protected.Group("/accounts")
	{
		// 列表检索（关联选择器用）：按称呼 / 手机号 / 成员姓名搜索，只读
		accountGroup.GET("", middleware.PermissionRequired("accounts:view"), controllers.GetBarberAccountList)
		// 静态段 /check-phone 必须先于 /:id 注册，否则会被参数路由吃掉
		accountGroup.GET("/check-phone", middleware.PermissionRequired("accounts:view"), controllers.CheckBarberPhone)
		accountGroup.GET("/:id", middleware.PermissionRequired("accounts:view"), controllers.GetBarberAccount)
		// 查看完整手机号：独立权限码 + 写审计日志（PRD 3.11）
		accountGroup.GET("/:id/phone", middleware.PermissionRequired("members:phone:view"), controllers.GetBarberAccountPhone)
		accountGroup.POST("", middleware.PermissionRequired("accounts:create"), controllers.CreateBarberAccount)
	}

	memberGroup := protected.Group("/members")
	{
		memberGroup.GET("", middleware.PermissionRequired("members:view"), controllers.GetBarberMemberList)
		memberGroup.GET("/:id", middleware.PermissionRequired("members:view"), controllers.GetBarberMember)
		memberGroup.POST("", middleware.PermissionRequired("members:create"), controllers.CreateBarberMember)
		memberGroup.PUT("/:id", middleware.PermissionRequired("members:edit"), controllers.UpdateBarberMember)
		memberGroup.PUT("/:id/preference", middleware.PermissionRequired("members:edit"), controllers.SaveBarberPreference)
		memberGroup.POST("/:id/consents", middleware.PermissionRequired("members:edit"), controllers.CreateBarberConsent)
		memberGroup.POST("/:id/avatar", middleware.PermissionRequired("members:edit"), controllers.UploadMemberAvatar)
		// 标记已回访：报表名单的行操作，写成员的回访时间戳
		memberGroup.POST("/:id/follow-up", middleware.PermissionRequired("members:edit"), controllers.MarkBarberMemberFollowUp)
	}

	// 业务审计日志：审计数据由权限码控制可见性，不做行级隔离（与基座 logs 同理）。
	auditGroup := protected.Group("/barber_audit_logs")
	{
		auditGroup.GET("", middleware.PermissionRequired("logs:view"), controllers.GetBarberAuditLogList)
	}

	// 服务项目与门店配置：全局配置数据，无归属员工/部门维度，收窄只会让开单下拉框
	// 消失，属功能回归而非隔离。故在 dataScopeExemptResources 显式豁免。
	serviceItemGroup := protected.Group("/service_items")
	{
		serviceItemGroup.GET("", middleware.PermissionRequired("service_items:view"), controllers.GetBarberServiceItemList)
		serviceItemGroup.GET("/:id", middleware.PermissionRequired("service_items:view"), controllers.GetBarberServiceItem)
		serviceItemGroup.POST("", middleware.PermissionRequired("service_items:create"), controllers.CreateBarberServiceItem)
		serviceItemGroup.PUT("/:id", middleware.PermissionRequired("service_items:edit"), controllers.UpdateBarberServiceItem)
		serviceItemGroup.DELETE("/:id", middleware.PermissionRequired("service_items:delete"), controllers.DeleteBarberServiceItem)
	}

	// 服务项目批量操作（openspec/changes/add-service-item-batch-ops）：与 /service_items
	// 同一份数据，同样无归属维度，MUST NOT 挂 DataScope。
	serviceItemBatchGroup := protected.Group("/service_item_batch")
	{
		serviceItemBatchGroup.GET("/template", middleware.PermissionRequired("service_items:view"), controllers.DownloadServiceItemImportTemplate)
		serviceItemBatchGroup.GET("/export", middleware.PermissionRequired("service_items:view"), controllers.ExportServiceItems)
		serviceItemBatchGroup.POST("/imports", middleware.PermissionRequired("service_items:edit"), controllers.PreviewServiceItemImport)
		// 确认导入会新建项目，故同时要求 create 与 edit 两个权限。
		serviceItemBatchGroup.POST("/imports/:id/confirm",
			middleware.PermissionRequired("service_items:create"),
			middleware.PermissionRequired("service_items:edit"),
			controllers.ConfirmServiceItemImport,
		)
	}

	storeConfigGroup := protected.Group("/store_config")
	{
		storeConfigGroup.GET("", middleware.PermissionRequired("store_config:view"), controllers.GetBarberStoreConfig)
		storeConfigGroup.PUT("", middleware.PermissionRequired("store_config:edit"), controllers.UpdateBarberStoreConfig)
	}

	// 积分规则属「规则配置」，与门店配置同权限（PRD 3.11：规则与权限配置仅店主）。
	pointsRuleGroup := protected.Group("/points_rules")
	{
		pointsRuleGroup.GET("", middleware.PermissionRequired("store_config:view"), controllers.GetBarberPointsRuleList)
		pointsRuleGroup.PUT("/:id", middleware.PermissionRequired("store_config:edit"), controllers.UpdateBarberPointsRule)
	}

	// 储值与次卡：这三类资源有明确的「归属员工」列（operator_id），按 design 第四节
	// 挂 DataScope——发型师只能看到自己经手的充值、流水与次卡。
	rechargeGroup := protected.Group("/recharges")
	{
		rechargeGroup.GET("", middleware.PermissionRequired("recharges:view"), middleware.DataScope("recharges"), controllers.GetBarberRechargeList)
		rechargeGroup.POST("", middleware.PermissionRequired("recharges:create"), controllers.CreateBarberRecharge)
		// 充值退款仅店主/管理员：只退本金、一笔充值只退一次。
		rechargeGroup.POST("/:id/refund", middleware.PermissionRequired("recharges:refund"), controllers.RefundBarberRecharge)
	}

	balanceLedgerGroup := protected.Group("/balance_ledgers")
	{
		balanceLedgerGroup.GET("", middleware.PermissionRequired("balance_ledgers:view"), middleware.DataScope("balance_ledgers"), controllers.GetBarberBalanceLedgerList)
		// 导出走 export 权限码（不是 :view），二次验证在 controller 内完成。
		balanceLedgerGroup.GET("/export", middleware.PermissionRequired("balance_ledgers:export"), controllers.ExportBarberBalance)
		// 手工调整仅店主：由 recharges:adjust 控制。
		balanceLedgerGroup.POST("/adjust", middleware.PermissionRequired("recharges:adjust"), controllers.AdjustBarberBalance)
		// 告知补登记是店员日常动作，归入余额相关写权限 recharges:create。
		balanceLedgerGroup.PUT("/:id/notify", middleware.PermissionRequired("recharges:create"), controllers.MarkBarberLedgerNotified)
	}

	cardGroup := protected.Group("/cards")
	{
		cardGroup.GET("", middleware.PermissionRequired("cards:view"), middleware.DataScope("cards"), controllers.GetBarberCardList)
		cardGroup.POST("", middleware.PermissionRequired("cards:create"), controllers.CreateBarberCard)
	}

	// 发型师候选：开单选择器与订单列表筛选共用，只返回启用员工。
	// 不挂 DataScope——发型师数据范围按用户 2026-12-07 口径保持全员可见。
	stylistGroup := protected.Group("/stylists")
	{
		stylistGroup.GET("", middleware.PermissionRequired("stylists:view"), controllers.GetBarberStylistList)
	}

	// 订单：Owner 列为 barber_orders.stylist_id（design 第四节），
	// 发型师配 self 档后只能看到自己的订单。
	orderGroup := protected.Group("/orders")
	{
		orderGroup.GET("", middleware.PermissionRequired("orders:view"), middleware.DataScope("orders"), controllers.GetBarberOrderList)
		// 导出走 export 权限码（不是 :view），二次验证在 controller 内完成。
		orderGroup.GET("/export", middleware.PermissionRequired("orders:export"), middleware.DataScope("orders"), controllers.ExportBarberOrders)
		// 首页今日概览：静态段必须注册在 /:id 之前，保证不被参数路由吞掉。
		orderGroup.GET("/today-summary", middleware.PermissionRequired("orders:view"), middleware.DataScope("orders"), controllers.GetBarberTodaySummary)
		orderGroup.GET("/:id", middleware.PermissionRequired("orders:view"), middleware.DataScope("orders"), controllers.GetBarberOrder)
		orderGroup.POST("", middleware.PermissionRequired("orders:create"), controllers.CreateBarberOrder)
		// 开单即结算的原子入口：支付校验失败时不产生订单。
		orderGroup.POST("/checkout", middleware.PermissionRequired("orders:create"), controllers.CreateBarberOrderAndPay)
		orderGroup.POST("/:id/pay", middleware.PermissionRequired("orders:create"), controllers.PayBarberOrder)
		// 改备注与改待支付订单的明细同属开单动作，沿用 orders:create。
		orderGroup.PUT("/:id", middleware.PermissionRequired("orders:create"), controllers.UpdateBarberOrder)
		orderGroup.POST("/:id/refund", middleware.PermissionRequired("orders:refund"), controllers.RefundBarberOrder)
		orderGroup.POST("/:id/partial-refund", middleware.PermissionRequired("orders:refund"), controllers.PartialRefundBarberOrder)
	}

	// 一次消费（openspec/changes/fix-consume-workflow-linkage）：单事务联动生成订单/理发记录/积分流水。
	// 权限码沿用 orders:create（复用移动端 Checkout 同款后端入口），MUST NOT 新增权限码。
	// 是否叠加 haircut_records:create 待原型评审，见 design 开放问题 1。
	consumeGroup := protected.Group("/consume")
	{
		consumeGroup.POST("", middleware.PermissionRequired("orders:create"), controllers.CreateBarberConsume)
		consumeGroup.PUT("/:order_id", middleware.PermissionRequired("orders:create"), controllers.UpdateBarberConsume)
	}

	// 积分流水：Owner 列为 barber_points_ledgers.operator_id。
	pointsLedgerGroup := protected.Group("/points_ledgers")
	{
		pointsLedgerGroup.GET("", middleware.PermissionRequired("points_ledgers:view"), middleware.DataScope("points_ledgers"), controllers.GetBarberPointsLedgerList)
		pointsLedgerGroup.GET("/:id", middleware.PermissionRequired("points_ledgers:view"), middleware.DataScope("points_ledgers"), controllers.GetBarberPointsLedger)
		// 手工调整与一致性校验仅店主：分别由 adjust / verify 权限码控制。
		pointsLedgerGroup.POST("/adjust", middleware.PermissionRequired("points_ledgers:adjust"), controllers.AdjustBarberPoints)
		pointsLedgerGroup.POST("/verify", middleware.PermissionRequired("points_ledgers:verify"), controllers.VerifyBarberPointsConsistency)
	}

	// 存量导入：Owner 列为 barber_import_batches.operator_id。
	importBatchGroup := protected.Group("/import_batches")
	{
		// 模板是静态文件，用 create 权限码（非 :view，不触发 DataScope 接线要求）。
		importBatchGroup.GET("/template", middleware.PermissionRequired("import_batches:create"), controllers.DownloadBarberImportTemplate)
		importBatchGroup.POST("/upload", middleware.PermissionRequired("import_batches:create"), controllers.UploadBarberImportFile)
		importBatchGroup.GET("", middleware.PermissionRequired("import_batches:view"), middleware.DataScope("import_batches"), controllers.GetBarberImportBatchList)
		importBatchGroup.GET("/:id", middleware.PermissionRequired("import_batches:view"), middleware.DataScope("import_batches"), controllers.GetBarberImportBatch)
		importBatchGroup.POST("/:id/confirm", middleware.PermissionRequired("import_batches:confirm"), controllers.ConfirmBarberImport)
		importBatchGroup.POST("/:id/rollback", middleware.PermissionRequired("import_batches:rollback"), controllers.RollbackBarberImport)
	}

	// 理发记录：Owner 列为 barber_haircut_records.stylist_id（openspec/changes/barber-haircut-record），
	// 发型师配 self 档后只能看到自己的孩子记录。
	haircutGroup := protected.Group("/haircut_records")
	{
		haircutGroup.GET("", middleware.PermissionRequired("haircut_records:view"), middleware.DataScope("haircut_records"), controllers.GetBarberHaircutRecordList)
		// 回收站与一致性校验只授予店主/店长，由 delete 权限码控制（非 :view，不做行级范围）。
		haircutGroup.GET("/recycle", middleware.PermissionRequired("haircut_records:delete"), controllers.GetBarberHaircutRecycleBin)
		haircutGroup.GET("/verify", middleware.PermissionRequired("haircut_records:delete"), controllers.VerifyBarberHaircutPhotos)
		haircutGroup.GET("/:id", middleware.PermissionRequired("haircut_records:view"), middleware.DataScope("haircut_records"), controllers.GetBarberHaircutRecord)
		haircutGroup.POST("", middleware.PermissionRequired("haircut_records:create"), controllers.CreateBarberHaircutRecord)
		haircutGroup.PUT("/:id", middleware.PermissionRequired("haircut_records:update"), controllers.UpdateBarberHaircutRecord)
		haircutGroup.DELETE("/:id", middleware.PermissionRequired("haircut_records:delete"), controllers.DeleteBarberHaircutRecord)
		haircutGroup.POST("/:id/restore", middleware.PermissionRequired("haircut_records:delete"), controllers.RestoreBarberHaircutRecord)
		haircutGroup.POST("/:id/photos", middleware.PermissionRequired("haircut_records:update"), controllers.UploadBarberHaircutPhotos)
		haircutGroup.PUT("/:id/photos/:photo_id", middleware.PermissionRequired("haircut_records:update"), controllers.UpdateBarberHaircutPhoto)
		haircutGroup.DELETE("/:id/photos/:photo_id", middleware.PermissionRequired("haircut_records:update"), controllers.DeleteBarberHaircutPhoto)
		haircutGroup.POST("/:id/cover", middleware.PermissionRequired("haircut_records:update"), controllers.SetBarberHaircutCover)
	}

	// 照片读取：不挂 JWT，改由 HMAC 签名 + 过期时间保证时效（<img> 无法带请求头）。
	api.GET("/haircut_photos/:id", controllers.GetBarberHaircutPhotoFile)
	api.GET("/member_avatars/:token", controllers.GetMemberAvatarFile)

	// 统计报表：只读聚合，仅店主/店长可见（reports:view）。
	// 不做行级数据范围收窄——报表是全店合计数，按员工收窄会让「营业额」等指标
	// 与账实不符，故在 guard 的 dataScopeExemptResources 显式豁免（见该清单）。
	reportGroup := protected.Group("/reports")
	{
		reportGroup.GET("/customers", middleware.PermissionRequired("reports:view"), controllers.GetBarberCustomerReport)
		reportGroup.GET("/store", middleware.PermissionRequired("reports:view"), controllers.GetBarberStoreReport)
		reportGroup.GET("/new-customers", middleware.PermissionRequired("reports:view"), controllers.GetBarberNewCustomerReport)
		reportGroup.GET("/churn", middleware.PermissionRequired("reports:view"), controllers.GetBarberChurnReport)
		reportGroup.GET("/predictions", middleware.PermissionRequired("reports:view"), controllers.GetBarberPredictionReport)
	}

	// 客户档案批量操作（openspec/changes/add-member-batch-ops）：模板/导入/导出/批量编辑。
	//
	// 权限码只复用既有 members:view（模板、导出）与 members:edit（预览、确认、批量编辑），
	// MUST NOT 新增权限码。客户档案已在 guard 的 dataScopeExemptResources 中豁免，
	// 故 MUST NOT 挂 middleware.DataScope（挂上会让发型师看不到任何客户）。
	// 独立分组而非塞进 /members：该组已有 GET /:id 与 PUT /:id，静态段插错位置会 404。
	memberBatchGroup := protected.Group("/member_batch")
	{
		memberBatchGroup.GET("/template", middleware.PermissionRequired("members:view"), controllers.DownloadMemberImportTemplate)
		memberBatchGroup.GET("/export", middleware.PermissionRequired("members:view"), controllers.ExportMembers)
		memberBatchGroup.POST("/imports", middleware.PermissionRequired("members:edit"), controllers.PreviewMemberImport)
		memberBatchGroup.POST("/imports/:id/confirm", middleware.PermissionRequired("members:edit"), controllers.ConfirmMemberImport)
		memberBatchGroup.PUT("/batch-edit", middleware.PermissionRequired("members:edit"), controllers.BatchEditMembers)
	}

	// 员工管理（openspec/changes/add-stylist-management）：员工名册是全局配置数据，
	// 无归属维度，MUST NOT 挂 middleware.DataScope——挂上 self 档恒为空集，
	// 店长会看不到需要管理的员工（见 design D6）。
	staffGroup := protected.Group("/staff")
	{
		staffGroup.GET("", middleware.PermissionRequired("staff:view"), controllers.GetStaffList)
		staffGroup.POST("", middleware.PermissionRequired("staff:edit"), controllers.CreateStaff)
		staffGroup.PUT("/:id", middleware.PermissionRequired("staff:edit"), controllers.UpdateStaff)
		staffGroup.PUT("/:id/link-user", middleware.PermissionRequired("staff:edit"), controllers.LinkStaffUser)
		staffGroup.PUT("/:id/unlink-user", middleware.PermissionRequired("staff:edit"), controllers.UnlinkStaffUser)
	}

	// 【gen:routes】

	// 静态托管前端产物（dist/dist-mobile 存在时启用，SPA 回退）
	setupStaticServing(r)
}
