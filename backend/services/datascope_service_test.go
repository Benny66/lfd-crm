package services

import (
	"base-backend/database"
	"base-backend/models"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// Test_DataScopeRuleUpsertAndCustomSet 覆盖规则读写：upsert 只留一行、custom 集合全量替换、
// 切非 custom 档清空集合、非法档位无副作用。
func Test_DataScopeRuleUpsertAndCustomSet(t *testing.T) {
	setupTestDB(t)

	role := mustCreateRole(t, "r1")
	d1 := mustCreateDept(t, "D1", 0)
	d2 := mustCreateDept(t, "D2", 0)
	d3 := mustCreateDept(t, "D3", 0)

	// 未配置时返回空 scope（前端据此显示「未配置（全量）」）。
	dto, err := GetRoleDataScope(role.ID)
	if err != nil {
		t.Fatalf("GetRoleDataScope 失败: %v", err)
	}
	if dto.Scope != "" || len(dto.DeptIDs) != 0 || dto.Resource != models.DataScopeResourceAll {
		t.Fatalf("未配置时应返回空 scope 与空集合，实际 %+v", dto)
	}

	if err := SetRoleDataScope(role.ID, models.DataScopeCustom, []uint{d1.ID, d2.ID}); err != nil {
		t.Fatalf("写入 custom 失败: %v", err)
	}
	dto, _ = GetRoleDataScope(role.ID)
	if dto.Scope != models.DataScopeCustom {
		t.Fatalf("scope 期望 custom，实际 %q", dto.Scope)
	}
	assertSameIDSet(t, "custom 初始集合", dto.DeptIDs, []uint{d1.ID, d2.ID})

	// 重复提交同角色同资源 → 规则表仍只有 1 行，部门集合被全量替换。
	if err := SetRoleDataScope(role.ID, models.DataScopeCustom, []uint{d2.ID, d3.ID}); err != nil {
		t.Fatalf("重复写入 custom 失败: %v", err)
	}
	var ruleCount int64
	database.DB.Model(&models.DataScopeRule{}).Where("role_id = ?", role.ID).Count(&ruleCount)
	if ruleCount != 1 {
		t.Fatalf("同角色同资源应只有 1 条规则，实际 %d", ruleCount)
	}
	dto, _ = GetRoleDataScope(role.ID)
	assertSameIDSet(t, "custom 换集合后", dto.DeptIDs, []uint{d2.ID, d3.ID})

	// 切到 dept 档 → 历史部门集合必须清空（防下次切回 custom 时静默生效）。
	if err := SetRoleDataScope(role.ID, models.DataScopeDept, []uint{d1.ID}); err != nil {
		t.Fatalf("切到 dept 失败: %v", err)
	}
	dto, _ = GetRoleDataScope(role.ID)
	if dto.Scope != models.DataScopeDept || len(dto.DeptIDs) != 0 {
		t.Fatalf("切到 dept 后应清空部门集合，实际 %+v", dto)
	}

	// 非法档位：报错且库里不得有任何变更。
	var before models.DataScopeRule
	database.DB.Where("role_id = ?", role.ID).First(&before)
	if err := SetRoleDataScope(role.ID, "bogus", []uint{d1.ID}); err == nil ||
		!strings.Contains(err.Error(), "无效的数据范围档位") {
		t.Fatalf("未知档位应返回「无效的数据范围档位」，实际 err=%v", err)
	}
	var after models.DataScopeRule
	database.DB.Where("role_id = ?", role.ID).First(&after)
	if after.ID != before.ID || after.Scope != before.Scope {
		t.Fatalf("未知档位不得改动库内规则：before=%+v after=%+v", before, after)
	}
	var deptRows int64
	database.DB.Model(&models.DataScopeRuleDepartment{}).Where("rule_id = ?", before.ID).Count(&deptRows)
	if deptRows != 0 {
		t.Fatalf("未知档位不得写入部门行，实际 %d 行", deptRows)
	}

	// custom 但集合为空：报错且不落任何行。
	if err := SetRoleDataScope(role.ID, models.DataScopeCustom, nil); err == nil ||
		!strings.Contains(err.Error(), "至少选择一个部门") {
		t.Fatalf("custom 空集合应报错，实际 err=%v", err)
	}

	// 角色不存在时拒绝（避免给不存在的 role 留孤儿规则）。
	if err := SetRoleDataScope(999999, models.DataScopeAll, nil); err == nil ||
		!strings.Contains(err.Error(), "角色不存在") {
		t.Fatalf("角色不存在应报错，实际 err=%v", err)
	}
}

// countQueried 统计 fn 执行期间触发的 query 回调次数（用于断言「管理员直通不查规则」）。
func countQueried(t *testing.T, fn func() error) int {
	t.Helper()
	cbName := "test:datascope_query_counter"
	count := 0
	register := func(c *gorm.DB) { count++ }
	if err := database.DB.Callback().Query().Before("gorm:query").Register(cbName, register); err != nil {
		t.Fatalf("注册查询计数器失败: %v", err)
	}
	defer func() {
		_ = database.DB.Callback().Query().Remove(cbName)
	}()
	if err := fn(); err != nil {
		t.Fatalf("被测函数返回错误: %v", err)
	}
	return count
}

// Test_DataScopeResolveAdminShortCircuit 覆盖：管理员直通全量且一次规则查询都不发。
func Test_DataScopeResolveAdminShortCircuit(t *testing.T) {
	setupTestDB(t)

	admin := mustCreateUser(t, "admin", 0)
	role := mustCreateRole(t, "r")
	bindUserRole(t, admin.ID, role.ID)
	if err := SetRoleDataScope(role.ID, models.DataScopeSelf, nil); err != nil {
		t.Fatalf("写入规则失败: %v", err)
	}

	var scope *models.DataScope
	n := countQueried(t, func() error {
		var err error
		scope, err = ResolveDataScope(admin.ID, true, "users")
		return err
	})
	if scope == nil || !scope.All {
		t.Fatalf("管理员应直通 All=true，实际 %+v", scope)
	}
	if n != 0 {
		t.Fatalf("管理员直通不得查询数据库（含角色规则），实际发起 %d 次查询", n)
	}
}

// Test_DataScopeResolveNoRuleMeansAll 覆盖：无角色 / 有角色无规则 → 全量（存量零回归）。
func Test_DataScopeResolveNoRuleMeansAll(t *testing.T) {
	setupTestDB(t)

	noRole := mustCreateUser(t, "u-norole", 0)
	scope, err := ResolveDataScope(noRole.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if !scope.All {
		t.Fatalf("无任何角色时应全量，实际 %+v", scope)
	}

	user := mustCreateUser(t, "u-role", 0)
	role := mustCreateRole(t, "empty-role")
	bindUserRole(t, user.ID, role.ID)
	scope, err = ResolveDataScope(user.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if !scope.All {
		t.Fatalf("有角色但无规则时应全量，实际 %+v", scope)
	}
}

// Test_DataScopeResolveSingleScopes 覆盖各档位单独解析，含 dept_id=0 的两条空集语义。
func Test_DataScopeResolveSingleScopes(t *testing.T) {
	setupTestDB(t)

	d1 := mustCreateDept(t, "D1", 0)
	d2 := mustCreateDept(t, "D2", d1.ID)

	// all 档：整体短路为全量。
	userAll := mustCreateUser(t, "u-all", d2.ID)
	roleAll := mustCreateRole(t, "role-all")
	bindUserRole(t, userAll.ID, roleAll.ID)
	if err := SetRoleDataScope(roleAll.ID, models.DataScopeAll, nil); err != nil {
		t.Fatalf("写入 all 规则失败: %v", err)
	}
	scope, err := ResolveDataScope(userAll.ID, false, "users")
	if err != nil || !scope.All {
		t.Fatalf("all 档应短路为全量，实际 %+v err=%v", scope, err)
	}

	// self 档：即使 dept_id = 0 也仍得 SelfID。
	userSelf := mustCreateUser(t, "u-self", 0)
	roleSelf := mustCreateRole(t, "role-self")
	bindUserRole(t, userSelf.ID, roleSelf.ID)
	if err := SetRoleDataScope(roleSelf.ID, models.DataScopeSelf, nil); err != nil {
		t.Fatalf("写入 self 规则失败: %v", err)
	}
	scope, err = ResolveDataScope(userSelf.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != userSelf.ID || len(scope.DeptIDs) != 0 {
		t.Fatalf("dept_id=0 的 self 仍应得 SelfID，实际 %+v", scope)
	}

	// dept 档：dept_id > 0 时放行本部门；dept_id = 0 时为空集。
	userDept := mustCreateUser(t, "u-dept", d2.ID)
	roleDept := mustCreateRole(t, "role-dept")
	bindUserRole(t, userDept.ID, roleDept.ID)
	if err := SetRoleDataScope(roleDept.ID, models.DataScopeDept, nil); err != nil {
		t.Fatalf("写入 dept 规则失败: %v", err)
	}
	scope, _ = ResolveDataScope(userDept.ID, false, "users")
	assertSameIDSet(t, "dept 档", scope.DeptIDs, []uint{d2.ID})
	if scope.SelfID != 0 || scope.All {
		t.Fatalf("dept 档不应产生本人或全量来源，实际 %+v", scope)
	}

	userNoDept := mustCreateUser(t, "u-nodept", 0)
	roleDept2 := mustCreateRole(t, "role-dept2")
	bindUserRole(t, userNoDept.ID, roleDept2.ID)
	if err := SetRoleDataScope(roleDept2.ID, models.DataScopeDept, nil); err != nil {
		t.Fatalf("写入 dept 规则失败: %v", err)
	}
	scope, _ = ResolveDataScope(userNoDept.ID, false, "users")
	if scope.All || scope.SelfID != 0 || len(scope.DeptIDs) != 0 {
		t.Fatalf("dept_id=0 的 dept 档必须是空集（不得退化成本人、不得含 0），实际 %+v", scope)
	}

	// dept_and_child 档：dept_id > 0 时放行子树；dept_id = 0 时为空集。
	userChild := mustCreateUser(t, "u-child", d1.ID)
	roleChild := mustCreateRole(t, "role-child")
	bindUserRole(t, userChild.ID, roleChild.ID)
	if err := SetRoleDataScope(roleChild.ID, models.DataScopeDeptAndChild, nil); err != nil {
		t.Fatalf("写入 dept_and_child 规则失败: %v", err)
	}
	scope, _ = ResolveDataScope(userChild.ID, false, "users")
	assertSameIDSet(t, "dept_and_child 档", scope.DeptIDs, []uint{d1.ID, d2.ID})

	userChildNoDept := mustCreateUser(t, "u-child-nodept", 0)
	roleChild2 := mustCreateRole(t, "role-child2")
	bindUserRole(t, userChildNoDept.ID, roleChild2.ID)
	if err := SetRoleDataScope(roleChild2.ID, models.DataScopeDeptAndChild, nil); err != nil {
		t.Fatalf("写入 dept_and_child 规则失败: %v", err)
	}
	scope, _ = ResolveDataScope(userChildNoDept.ID, false, "users")
	if scope.All || scope.SelfID != 0 || len(scope.DeptIDs) != 0 {
		t.Fatalf("dept_id=0 的 dept_and_child 档必须是空集，实际 %+v", scope)
	}
}

// Test_DataScopeResolveCustomIsExact 覆盖：custom 精确匹配，不展开下级。
func Test_DataScopeResolveCustomIsExact(t *testing.T) {
	setupTestDB(t)

	d1 := mustCreateDept(t, "D1", 0)
	d2 := mustCreateDept(t, "D2", d1.ID)
	d3 := mustCreateDept(t, "D3", 0)

	user := mustCreateUser(t, "u-custom", d3.ID)
	role := mustCreateRole(t, "role-custom")
	bindUserRole(t, user.ID, role.ID)
	if err := SetRoleDataScope(role.ID, models.DataScopeCustom, []uint{d1.ID, d3.ID}); err != nil {
		t.Fatalf("写入 custom 规则失败: %v", err)
	}

	scope, err := ResolveDataScope(user.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	// d2 是 d1 的下级，但 custom 只放行配置的两个部门本身。
	assertSameIDSet(t, "custom 精确匹配", scope.DeptIDs, []uint{d1.ID, d3.ID})
	for _, id := range scope.DeptIDs {
		if id == d2.ID {
			t.Fatalf("custom 不得展开下级，结果中不应出现 D2(%d)：%v", d2.ID, scope.DeptIDs)
		}
	}
	if scope.SelfID != 0 || scope.All {
		t.Fatalf("custom 档不应产生本人或全量来源，实际 %+v", scope)
	}
}

// Test_DataScopeResolveUnion 覆盖多角色并集：self ∪ dept、custom ∪ dept 且去重排序。
func Test_DataScopeResolveUnion(t *testing.T) {
	setupTestDB(t)

	d1 := mustCreateDept(t, "D1", 0)
	d2 := mustCreateDept(t, "D2", d1.ID)

	user := mustCreateUser(t, "u-union", d1.ID)
	roleSelf := mustCreateRole(t, "role-u-self")
	roleDept := mustCreateRole(t, "role-u-dept")
	bindUserRole(t, user.ID, roleSelf.ID)
	bindUserRole(t, user.ID, roleDept.ID)
	if err := SetRoleDataScope(roleSelf.ID, models.DataScopeSelf, nil); err != nil {
		t.Fatalf("写入 self 规则失败: %v", err)
	}
	if err := SetRoleDataScope(roleDept.ID, models.DataScopeDeptAndChild, nil); err != nil {
		t.Fatalf("写入 dept_and_child 规则失败: %v", err)
	}

	scope, err := ResolveDataScope(user.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.SelfID != user.ID {
		t.Fatalf("self ∪ dept 应保留 SelfID，实际 %+v", scope)
	}
	assertSameIDSet(t, "self ∪ dept_and_child", scope.DeptIDs, []uint{d1.ID, d2.ID})
	// 升序：ApplyDataScope 的 IN 条件依赖稳定顺序，也便于核对。
	if len(scope.DeptIDs) == 2 && scope.DeptIDs[0] > scope.DeptIDs[1] {
		t.Fatalf("DeptIDs 应升序返回，实际 %v", scope.DeptIDs)
	}

	// custom ∪ dept：并集后再去重（d1 同时出现在两档里）。
	user2 := mustCreateUser(t, "u-union2", d1.ID)
	roleCustom := mustCreateRole(t, "role-u-custom")
	roleDept2 := mustCreateRole(t, "role-u-dept2")
	bindUserRole(t, user2.ID, roleCustom.ID)
	bindUserRole(t, user2.ID, roleDept2.ID)
	if err := SetRoleDataScope(roleCustom.ID, models.DataScopeCustom, []uint{d1.ID, d2.ID}); err != nil {
		t.Fatalf("写入 custom 规则失败: %v", err)
	}
	if err := SetRoleDataScope(roleDept2.ID, models.DataScopeDept, nil); err != nil {
		t.Fatalf("写入 dept 规则失败: %v", err)
	}
	scope, _ = ResolveDataScope(user2.ID, false, "users")
	assertSameIDSet(t, "custom ∪ dept", scope.DeptIDs, []uint{d1.ID, d2.ID})
	if len(scope.DeptIDs) != 2 {
		t.Fatalf("并集应去重，实际 %v", scope.DeptIDs)
	}
}

// Test_DataScopeResolveResourceOverride 覆盖：资源专属规则覆盖 '*'，未知档位得空集。
func Test_DataScopeResolveResourceOverride(t *testing.T) {
	setupTestDB(t)

	user := mustCreateUser(t, "u-override", 0)
	role := mustCreateRole(t, "role-override")
	bindUserRole(t, user.ID, role.ID)

	// '*' 配 all，但 users 资源专属配 self → self 生效（All 不得为 true）。
	if err := database.DB.Create(&models.DataScopeRule{
		RoleID: role.ID, Resource: models.DataScopeResourceAll, Scope: models.DataScopeAll,
	}).Error; err != nil {
		t.Fatalf("写入 '*' 规则失败: %v", err)
	}
	if err := database.DB.Create(&models.DataScopeRule{
		RoleID: role.ID, Resource: "users", Scope: models.DataScopeSelf,
	}).Error; err != nil {
		t.Fatalf("写入 users 规则失败: %v", err)
	}

	scope, err := ResolveDataScope(user.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != user.ID {
		t.Fatalf("资源专属规则应覆盖 '*'，实际 %+v", scope)
	}

	// 别的资源仍走 '*' = all。
	scope, _ = ResolveDataScope(user.ID, false, "orders")
	if !scope.All {
		t.Fatalf("未配专属规则的资源应回到 '*' = all，实际 %+v", scope)
	}

	// 未知档位：不产生任何来源（空集），绝不静默全量。
	userUnknown := mustCreateUser(t, "u-unknown", 0)
	roleUnknown := mustCreateRole(t, "role-unknown")
	bindUserRole(t, userUnknown.ID, roleUnknown.ID)
	if err := database.DB.Create(&models.DataScopeRule{
		RoleID: roleUnknown.ID, Resource: models.DataScopeResourceAll, Scope: "bogus",
	}).Error; err != nil {
		t.Fatalf("写入未知档位规则失败: %v", err)
	}
	scope, err = ResolveDataScope(userUnknown.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != 0 || len(scope.DeptIDs) != 0 {
		t.Fatalf("未知档位必须解析为空集，实际 %+v", scope)
	}
}

// Test_DataScopeResolveRoleStatusIgnored 覆盖 design D9：角色禁用不参与范围解析
// （与既有 PermissionRequired 口径一致，否则会出现「权限码生效但范围被收回」）。
func Test_DataScopeResolveRoleStatusIgnored(t *testing.T) {
	setupTestDB(t)

	d1 := mustCreateDept(t, "D1", 0)
	user := mustCreateUser(t, "u-disabled-role", d1.ID)
	role := mustCreateRole(t, "role-disabled")
	bindUserRole(t, user.ID, role.ID)
	if err := SetRoleDataScope(role.ID, models.DataScopeDept, nil); err != nil {
		t.Fatalf("写入 dept 规则失败: %v", err)
	}
	if err := database.DB.Model(&models.Role{}).Where("id = ?", role.ID).Update("status", 0).Error; err != nil {
		t.Fatalf("禁用角色失败: %v", err)
	}

	scope, err := ResolveDataScope(user.ID, false, "users")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All {
		t.Fatalf("角色被禁用后不得退化为全量")
	}
	assertSameIDSet(t, "禁用角色仍按规则解析", scope.DeptIDs, []uint{d1.ID})
}

// setupDataScopeStaff 给 self 分流用例补建 barber_staff 表
// （setupTestDB 的迁移清单不含第 1 批新增的员工表）。
func setupDataScopeStaff(t *testing.T) {
	t.Helper()
	if err := database.DB.AutoMigrate(&models.BarberStaff{}); err != nil {
		t.Fatalf("迁移 barber_staff 失败: %v", err)
	}
}

// mustCreateDataScopeStaff 建员工；userID 为 nil 表示未关联账号。
func mustCreateDataScopeStaff(t *testing.T, name string, userID *uint, status int) models.BarberStaff {
	t.Helper()
	staff := models.BarberStaff{
		StaffNo: "DS-" + name, Name: name, StaffType: models.StaffTypeBarber,
		UserID: userID, Status: status, Sort: 1,
	}
	if err := database.DB.Create(&staff).Error; err != nil {
		t.Fatalf("创建员工 %s 失败: %v", name, err)
	}
	// Status=0 是零值，Create 会跳过并落库 default:1；用显式 Update 强制写成停用态。
	if err := database.DB.Model(&models.BarberStaff{}).Where("id = ?", staff.ID).
		Update("status", status).Error; err != nil {
		t.Fatalf("设置员工 %s 状态失败: %v", name, err)
	}
	staff.Status = status
	return staff
}

// bindSelfRole 建角色、绑定用户并写 self 规则（四个用例的共同前置）。
func bindSelfRole(t *testing.T, userID uint, roleCode string) {
	t.Helper()
	role := mustCreateRole(t, roleCode)
	bindUserRole(t, userID, role.ID)
	if err := SetRoleDataScope(role.ID, models.DataScopeSelf, nil); err != nil {
		t.Fatalf("写入 self 规则失败: %v", err)
	}
}

// Test_DataScopeResolveSelfUsesStaffIDForOrders 订单 self 档取关联启用员工的 staff.id，
// 停用员工不参与；绝不再返回 user.id。
func Test_DataScopeResolveSelfUsesStaffIDForOrders(t *testing.T) {
	setupTestDB(t)
	setupDataScopeStaff(t)

	user := mustCreateUser(t, "ds-orders", 0)
	other := mustCreateUser(t, "ds-orders-other", 0)
	bindSelfRole(t, user.ID, "role-orders-self")
	// user_id 唯一：一个账号最多一名员工，故用「别人的员工 + 未关联员工」做干扰项。
	mustCreateDataScopeStaff(t, "orders-unlinked", nil, models.StaffStatusOn)
	otherID := other.ID
	mustCreateDataScopeStaff(t, "orders-other", &otherID, models.StaffStatusOn)
	uid := user.ID
	active := mustCreateDataScopeStaff(t, "orders-on", &uid, models.StaffStatusOn)

	scope, err := ResolveDataScope(user.ID, false, "orders")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != active.ID {
		t.Fatalf("orders self 应取启用员工 %d，实际 %+v", active.ID, scope)
	}
	if scope.SelfID == user.ID {
		t.Fatalf("orders self 不得再回退 user.id=%d", user.ID)
	}
}

// Test_DataScopeResolveSelfUsesStaffIDForHaircutRecords 理发记录同样按 staff.id，
// 且只取当前用户关联的员工（别的用户关联员工不得串入）。
func Test_DataScopeResolveSelfUsesStaffIDForHaircutRecords(t *testing.T) {
	setupTestDB(t)
	setupDataScopeStaff(t)

	user := mustCreateUser(t, "ds-haircut", 0)
	other := mustCreateUser(t, "ds-haircut-other", 0)
	bindSelfRole(t, user.ID, "role-haircut-self")
	otherID := other.ID
	mustCreateDataScopeStaff(t, "haircut-other", &otherID, models.StaffStatusOn)
	uid := user.ID
	mine := mustCreateDataScopeStaff(t, "haircut-mine", &uid, models.StaffStatusOn)

	scope, err := ResolveDataScope(user.ID, false, "haircut_records")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != mine.ID {
		t.Fatalf("haircut_records self 应取员工 %d，实际 %+v", mine.ID, scope)
	}
}

// Test_DataScopeResolveSelfStillUsesUserIDForOtherResources 非白名单资源的 self
// 仍等于 user.id——充值 / 次卡 / 积分 / 导入批次的 owner 列是 operator_id。
func Test_DataScopeResolveSelfStillUsesUserIDForOtherResources(t *testing.T) {
	setupTestDB(t)
	setupDataScopeStaff(t)

	user := mustCreateUser(t, "ds-other-res", 0)
	bindSelfRole(t, user.ID, "role-other-res-self")
	uid := user.ID
	mustCreateDataScopeStaff(t, "other-res-linked", &uid, models.StaffStatusOn)

	for _, resource := range []string{"users", "recharges", "cards", "points_ledgers", "import_batches"} {
		scope, err := ResolveDataScope(user.ID, false, resource)
		if err != nil {
			t.Fatalf("资源 %s 的 ResolveDataScope 失败: %v", resource, err)
		}
		if scope.All || scope.SelfID != user.ID {
			t.Errorf("资源 %s 的 self 应仍为 user.id=%d（即使已关联员工 %d），实际 %+v",
				resource, user.ID, uid, scope)
		}
	}
}

// Test_DataScopeResolveSelfEmptyWhenNoActiveStaff 查不到启用员工时 SelfID=0
// （fail-closed：ApplyDataScope 产出 1 = 0），不回退 user.id。
func Test_DataScopeResolveSelfEmptyWhenNoActiveStaff(t *testing.T) {
	setupTestDB(t)
	setupDataScopeStaff(t)

	user := mustCreateUser(t, "ds-no-staff", 0)
	other := mustCreateUser(t, "ds-no-staff-other", 0)
	bindSelfRole(t, user.ID, "role-no-staff-self")

	scope, err := ResolveDataScope(user.ID, false, "orders")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != 0 {
		t.Fatalf("无员工时 self 应为 0（空集），实际 %+v", scope)
	}

	// 别人的启用员工 + 本人的停用员工都不算命中。
	otherID := other.ID
	mustCreateDataScopeStaff(t, "no-staff-other", &otherID, models.StaffStatusOn)
	uid := user.ID
	mustCreateDataScopeStaff(t, "no-staff-off", &uid, models.StaffStatusOff)

	scope, err = ResolveDataScope(user.ID, false, "haircut_records")
	if err != nil {
		t.Fatalf("ResolveDataScope 失败: %v", err)
	}
	if scope.All || scope.SelfID != 0 {
		t.Fatalf("无启用员工时 self 应为 0（空集），实际 %+v", scope)
	}
}
