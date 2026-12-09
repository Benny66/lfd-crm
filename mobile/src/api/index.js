import request from '@/utils/request'

// 认证
// config 可传 { skipGlobalError: true }：错误由调用方自行呈现，豁免全局 toast 与
// 「登录已过期」弹窗，避免登录页同一条消息既弹 toast 又显示在表单内联错误区
export const login = (data, config = {}) => request.post('/auth/login', data, config)
export const logout = () => request.post('/auth/logout')
export const getUserInfo = () => request.get('/auth/info')
export const changePassword = (data) => request.put('/auth/password', data)

// 系统信息
export const getSystemInfo = () => request.get('/system/info')

// 字典
export const getDictItemsByCode = (code) => request.get(`/dict/code/${code}`)

// ==================== 理发店：账户与成员 ====================
export const checkBarberPhone = (phone) => request.get('/accounts/check-phone', { params: { phone } })
export const createBarberAccount = (data) => request.post('/accounts', data)
export const getBarberAccount = (id) => request.get(`/accounts/${id}`)
export const getBarberAccountPhone = (id) => request.get(`/accounts/${id}/phone`)
export const getBarberMemberList = (params) => request.get('/members', { params })
export const getBarberMember = (id) => request.get(`/members/${id}`)
export const createBarberMember = (data) => request.post('/members', data)

// ==================== 理发店：项目与配置 ====================
export const getBarberServiceItemList = (params) => request.get('/service_items', { params })
export const getBarberStoreConfig = () => request.get('/store_config')

// ==================== 理发店：储值与次卡 ====================
export const createBarberRecharge = (data) => request.post('/recharges', data)
export const getBarberBalanceLedgerList = (params) => request.get('/balance_ledgers', { params })
// 补登记「已当面告知客户」：余额流水合规留痕（spec barber-stored-value）
export const markBarberLedgerNotified = (id) => request.put(`/balance_ledgers/${id}/notify`)
export const createBarberCard = (data) => request.post('/cards', data)
export const getBarberCardList = (params) => request.get('/cards', { params })
export const getBarberPointsLedgerList = (params) => request.get('/points_ledgers', { params })

// ==================== 理发店：订单 ====================
export const createBarberOrderAndPay = (data) => request.post('/orders/checkout', data)
export const getBarberOrderList = (params) => request.get('/orders', { params })
export const getBarberOrder = (id) => request.get(`/orders/${id}`)
// 整单退款：权限码 orders:refund，资金原路回滚（储值/次卡/积分）
export const refundBarberOrder = (id, data) => request.post(`/orders/${id}/refund`, data)
// 首页今日概览：单数 / 实收（分）/ 待支付单数，数据范围由后端按当前用户过滤
export const getTodaySummary = () => request.get('/orders/today-summary')
// 发型师候选（开单必选）：权限码 stylists:view
export const getBarberStylistList = () => request.get('/stylists')

// ==================== 理发店：理发记录与照片 ====================
export const getBarberHaircutList = (params) => request.get('/haircut_records', { params })
export const getBarberHaircut = (id) => request.get(`/haircut_records/${id}`)
export const createBarberHaircut = (data) => request.post('/haircut_records', data)
export const updateBarberHaircut = (id, data) => request.put(`/haircut_records/${id}`, data)
export const uploadBarberHaircutPhotos = (id, files) => {
  const form = new FormData()
  files.forEach((f) => form.append('files', f))
  return request.post(`/haircut_records/${id}/photos`, form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
export const setBarberHaircutCover = (id, photoId) =>
  request.post(`/haircut_records/${id}/cover`, { photo_id: photoId })
export const deleteBarberHaircutPhoto = (id, photoId) =>
  request.delete(`/haircut_records/${id}/photos/${photoId}`)
// 同意留痕（照片使用同意 consent_type=4 拍照前必须先写）
export const createBarberConsent = (memberId, data) => request.post(`/members/${memberId}/consents`, data)
