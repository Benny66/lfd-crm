import request from '@/utils/request'

// ==================== 认证 ====================
// config 可传 { skipGlobalError: true }：错误由调用方自行呈现，豁免全局 toast 与
// 「登录已过期」弹窗，避免登录页同一条消息既弹 toast 又显示在表单内联错误区
export const login = (data, config = {}) => request.post('/auth/login', data, config)
export const logout = () => request.post('/auth/logout')
export const getUserInfo = () => request.get('/auth/info')
export const changePassword = (data) => request.put('/auth/password', data)

// ==================== 用户管理 ====================
export const getUserList = (params) => request.get('/users', { params })
export const getUser = (id) => request.get(`/users/${id}`)
export const createUser = (data) => request.post('/users', data)
export const updateUser = (id, data) => request.put(`/users/${id}`, data)
export const deleteUser = (id) => request.delete(`/users/${id}`)
export const resetPassword = (id, data) => request.put(`/users/${id}/password`, data)
export const toggleUserStatus = (id, data) => request.put(`/users/${id}/status`, data)

// ==================== 角色管理 ====================
export const getRoleList = (params) => request.get('/roles', { params })
export const getAllRoles = () => request.get('/roles/all')
export const getRole = (id) => request.get(`/roles/${id}`)
export const createRole = (data) => request.post('/roles', data)
export const updateRole = (id, data) => request.put(`/roles/${id}`, data)
export const deleteRole = (id) => request.delete(`/roles/${id}`)
// 角色数据范围：本期一套配置落在 resource='*'，该字段不出现在界面上（见 design 三）
// 无规则时后端返回 { resource: '*', scope: '', dept_ids: [] }
export const getRoleDataScope = (roleId) => request.get(`/roles/${roleId}/data-scope`)
export const setRoleDataScope = (roleId, data) => request.put(`/roles/${roleId}/data-scope`, data)

// ==================== 部门管理 ====================
// 部门树是部门选择器的唯一数据源：用户页与角色「自定义部门数据」都必须复用
// getDepartmentTree()，不得再定义第二套取数函数（避免两份树不同步）。
export const getDepartmentTree = () => request.get('/departments/tree')
export const createDepartment = (data) => request.post('/departments', data)
export const updateDepartment = (id, data) => request.put(`/departments/${id}`, data)
export const deleteDepartment = (id) => request.delete(`/departments/${id}`)

// ==================== 权限管理 ====================
export const getPermissionList = (params) => request.get('/permissions', { params })
export const getAllPermissions = () => request.get('/permissions/all')
export const getPermission = (id) => request.get(`/permissions/${id}`)
export const createPermission = (data) => request.post('/permissions', data)
export const updatePermission = (id, data) => request.put(`/permissions/${id}`, data)
export const deletePermission = (id) => request.delete(`/permissions/${id}`)
export const getRolePermissions = (roleID) => request.get(`/permissions/role/${roleID}`)
export const assignPermissionsToRole = (roleID, data) => request.post(`/permissions/role/${roleID}/assign`, data)

// ==================== 字典管理 ====================
export const getDictTypeList = (params) => request.get('/dict/types', { params })
export const getDictType = (id) => request.get(`/dict/types/${id}`)
export const createDictType = (data) => request.post('/dict/types', data)
export const updateDictType = (id, data) => request.put(`/dict/types/${id}`, data)
export const deleteDictType = (id) => request.delete(`/dict/types/${id}`)
export const getDictItemList = (params) => request.get('/dict/items', { params })
export const createDictItem = (data) => request.post('/dict/items', data)
export const updateDictItem = (id, data) => request.put(`/dict/items/${id}`, data)
export const deleteDictItem = (id) => request.delete(`/dict/items/${id}`)
export const getDictItemsByCode = (code) => request.get(`/dict/code/${code}`)
// 单类型导出 / 下载导入模板（响应为 blob 文件）
export const exportDictItems = (id, params) => request.get(`/dict/types/${id}/items/export`, { params, responseType: 'blob' })
// 全量导出（多 sheet，响应为 blob 文件）
export const exportAllDictTypes = (params) => request.get('/dict/types/export', { params, responseType: 'blob' })
// 上传 xlsx 按 value 覆盖合并导入
export const importDictItems = (id, formData) => request.post(`/dict/types/${id}/items/import`, formData)

// ==================== 日志管理 ====================
export const getOperationLogList = (params) => request.get('/logs/operation', { params })
export const getLoginLogList = (params) => request.get('/logs/login', { params })
export const clearOperationLog = () => request.delete('/logs/operation')

// ==================== 系统信息 ====================
export const getSystemInfo = () => request.get('/system/info')

// ==================== 理发店：账户与成员 ====================
// 账户检索：按账户称呼 / 手机号 / 成员姓名模糊搜索，供关联选择器使用（只读）。
export const getBarberAccountList = (params) => request.get('/accounts', { params })
export const checkBarberPhone = (phone) => request.get('/accounts/check-phone', { params: { phone } })
export const createBarberAccount = (data) => request.post('/accounts', data)
export const getBarberAccount = (id) => request.get(`/accounts/${id}`)
export const getBarberAccountPhone = (id) => request.get(`/accounts/${id}/phone`)
export const getBarberMemberList = (params) => request.get('/members', { params })
export const getBarberMember = (id) => request.get(`/members/${id}`)
export const createBarberMember = (data) => request.post('/members', data)
export const updateBarberMember = (id, data) => request.put(`/members/${id}`, data)
// 标记已回访：报表名单的行操作，幂等刷新 last_follow_up_at
export const markBarberMemberFollowUp = (id) => request.post(`/members/${id}/follow-up`)
export const saveBarberPreference = (id, data) => request.put(`/members/${id}/preference`, data)
export const createBarberConsent = (id, data) => request.post(`/members/${id}/consents`, data)
// 头像只落盘并返回稳定 URL，写库仍走 updateBarberMember；FormData 的 Content-Type
// 由 request.js 拦截器删除后交给浏览器生成 boundary，此处不手工设置。
export const uploadMemberAvatar = (id, file) => {
  const form = new FormData()
  form.append('file', file)
  return request.post(`/members/${id}/avatar`, form)
}
export const getBarberAuditLogList = (params) => request.get('/barber_audit_logs', { params })

// ==================== 理发店：服务项目与门店配置 ====================
export const getBarberServiceItemList = (params) => request.get('/service_items', { params })
export const getBarberServiceItem = (id) => request.get(`/service_items/${id}`)
export const createBarberServiceItem = (data) => request.post('/service_items', data)
export const updateBarberServiceItem = (id, data) => request.put(`/service_items/${id}`, data)
export const deleteBarberServiceItem = (id) => request.delete(`/service_items/${id}`)
export const getBarberStoreConfig = () => request.get('/store_config')
export const updateBarberStoreConfig = (data) => request.put('/store_config', data)
export const getBarberPointsRuleList = () => request.get('/points_rules')
export const updateBarberPointsRule = (id, data) => request.put(`/points_rules/${id}`, data)

// ==================== 理发店：储值与次卡 ====================
export const getBarberRechargeList = (params) => request.get('/recharges', { params })
export const createBarberRecharge = (data) => request.post('/recharges', data)
export const getBarberBalanceLedgerList = (params) => request.get('/balance_ledgers', { params })
// 导出走二次验证：登录密码放在请求头 X-Confirm-Password（design 第十七节），
// MUST NOT 放进 query 或 body，避免进 access log 与操作日志的 req_body。
export const exportBarberBalance = (params, confirmPassword) =>
  request.get('/balance_ledgers/export', {
    params,
    responseType: 'blob',
    headers: { 'X-Confirm-Password': confirmPassword },
  })
export const adjustBarberBalance = (data) => request.post('/balance_ledgers/adjust', data)
export const markBarberLedgerNotified = (id) => request.put(`/balance_ledgers/${id}/notify`)
export const getBarberCardList = (params) => request.get('/cards', { params })
export const createBarberCard = (data) => request.post('/cards', data)

// ==================== 理发店：订单 ====================
export const getBarberOrderList = (params) => request.get('/orders', { params })
export const getBarberOrder = (id) => request.get(`/orders/${id}`)
export const createBarberOrder = (data) => request.post('/orders', data)
export const createBarberOrderAndPay = (data) => request.post('/orders/checkout', data)
export const payBarberOrder = (id, data) => request.post(`/orders/${id}/pay`, data)
export const updateBarberOrder = (id, data) => request.put(`/orders/${id}`, data)
export const refundBarberOrder = (id, data) => request.post(`/orders/${id}/refund`, data)
export const partialRefundBarberOrder = (id, data) => request.post(`/orders/${id}/partial-refund`, data)
// 导出走二次验证：登录密码放请求头 X-Confirm-Password（同余额导出，MUST NOT 进 query/body）。
export const exportBarberOrders = (params, confirmPassword) =>
  request.get('/orders/export', {
    params,
    responseType: 'blob',
    headers: { 'X-Confirm-Password': confirmPassword },
  })
// ==================== 理发店：一次消费 ====================
// 组合入口：单事务生成订单 + 理发记录 + 积分流水；入参不含积分/余额字段。
export const createConsume = (data) => request.post('/consume', data)
export const updateConsume = (id, data) => request.put(`/consume/${id}`, data)

// 发型师候选（开单选择器与订单列表筛选共用；权限码 stylists:view）。
export const getBarberStylistList = () => request.get('/stylists')

// ==================== 通用员工管理（staff:view / staff:edit） ====================
// 全部走 @/utils/request 封装，权限码与后端 staffGroup 一致。
export const getStaffList = () => request.get('/staff')
export const createStaff = (data) => request.post('/staff', data)
export const updateStaff = (id, data) => request.put(`/staff/${id}`, data)
export const linkStaffUser = (id, data) => request.put(`/staff/${id}/link-user`, data)
export const unlinkStaffUser = (id) => request.put(`/staff/${id}/unlink-user`)
export const refundBarberRecharge = (id, data) => request.post(`/recharges/${id}/refund`, data)

// ==================== 理发店：积分 ====================
export const getBarberPointsLedgerList = (params) => request.get('/points_ledgers', { params })
export const getBarberPointsLedger = (id) => request.get(`/points_ledgers/${id}`)
export const adjustBarberPoints = (data) => request.post('/points_ledgers/adjust', data)
export const verifyBarberPoints = () => request.post('/points_ledgers/verify')

// ==================== 理发店：存量导入 ====================
export const downloadBarberImportTemplate = () =>
  request.get('/import_batches/template', { responseType: 'blob' })
export const uploadBarberImportFile = (file) => {
  const form = new FormData()
  form.append('file', file)
  return request.post('/import_batches/upload', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
export const getBarberImportBatchList = (params) => request.get('/import_batches', { params })
export const getBarberImportBatch = (id) => request.get(`/import_batches/${id}`)
export const confirmBarberImport = (id, data) => request.post(`/import_batches/${id}/confirm`, data)
export const rollbackBarberImport = (id) => request.post(`/import_batches/${id}/rollback`)

// ==================== 理发店：客户档案批量操作 ====================
// 模板与导出属文件流响应（响应协议既有例外），故走 blob；
// 其余走统一 {code, message, data}，与成员列表同权限码：members:view / members:edit。
export const downloadMemberImportTemplate = () =>
  request.get('/member_batch/template', { responseType: 'blob' })
export const previewMemberImport = (file) => {
  const form = new FormData()
  form.append('file', file)
  return request.post('/member_batch/imports', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
export const confirmMemberImport = (id) => request.post(`/member_batch/imports/${id}/confirm`)
export const exportMembers = (params) =>
  request.get('/member_batch/export', { params, responseType: 'blob' })
export const batchEditMembers = (data) => request.put('/member_batch/batch-edit', data)

// ==================== 理发店：服务项目批量操作 ====================
export const downloadServiceItemImportTemplate = () =>
  request.get('/service_item_batch/template', { responseType: 'blob' })
export const previewServiceItemImport = (file) => {
  const form = new FormData()
  form.append('file', file)
  return request.post('/service_item_batch/imports', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
export const confirmServiceItemImport = (id) => request.post(`/service_item_batch/imports/${id}/confirm`)
export const exportServiceItems = (params) =>
  request.get('/service_item_batch/export', { params, responseType: 'blob' })

// ==================== 理发店：理发记录与照片 ====================
export const getBarberHaircutList = (params) => request.get('/haircut_records', { params })
export const getBarberHaircut = (id) => request.get(`/haircut_records/${id}`)
export const createBarberHaircut = (data) => request.post('/haircut_records', data)
export const updateBarberHaircut = (id, data) => request.put(`/haircut_records/${id}`, data)
export const deleteBarberHaircut = (id, data) => request.delete(`/haircut_records/${id}`, { data })
export const restoreBarberHaircut = (id) => request.post(`/haircut_records/${id}/restore`)
export const getBarberHaircutRecycleBin = (params) => request.get('/haircut_records/recycle', { params })
export const verifyBarberHaircutPhotos = () => request.get('/haircut_records/verify')
export const uploadBarberHaircutPhotos = (id, files) => {
  const form = new FormData()
  files.forEach((f) => form.append('files', f))
  return request.post(`/haircut_records/${id}/photos`, form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
export const updateBarberHaircutPhoto = (id, photoId, data) =>
  request.put(`/haircut_records/${id}/photos/${photoId}`, data)
export const deleteBarberHaircutPhoto = (id, photoId) =>
  request.delete(`/haircut_records/${id}/photos/${photoId}`)
export const setBarberHaircutCover = (id, photoId) =>
  request.post(`/haircut_records/${id}/cover`, { photo_id: photoId })

// ==================== 仪表盘（openspec/changes/dashboard-landing） ====================
// 登录后首屏：今日三指标 + 近 7 日趋势。独立于报表接口——
// 报表要 reports:view，前台没有；且报表无逐日序列，拼 7 次请求不划算。
export const getDashboardOverview = () => request.get('/dashboard/overview')

// ==================== 统计报表（PRD 3.8，五张表） ====================
export const getBarberCustomerReport = (params) => request.get('/reports/customers', { params })
export const getBarberStoreReport = (params) => request.get('/reports/store', { params })
export const getBarberNewCustomerReport = (params) => request.get('/reports/new-customers', { params })
export const getBarberChurnReport = (params) => request.get('/reports/churn', { params })
export const getBarberPredictionReport = (params) => request.get('/reports/predictions', { params })
