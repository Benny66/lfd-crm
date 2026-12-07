// 理发店业务枚举的中文映射与展示格式化。
// 取值与后端 models/barber_*.go 的常量一一对应，改动任一侧 MUST 同步另一侧。

// 金额一律是整数「分」，展示时转元并保留两位小数。
export function yuan(cents) {
  const n = Number(cents || 0)
  return (n / 100).toFixed(2)
}

// 把「元」输入转成整数分（表单提交用）。
export function toCents(yuanValue) {
  const n = Number(yuanValue || 0)
  return Math.round(n * 100)
}

export const LEVEL_OPTIONS = [
  { value: 1, label: '普通' },
  { value: 2, label: '银卡' },
  { value: 3, label: '金卡' },
  { value: 4, label: '黑卡' },
]
export const levelLabel = (v) => LEVEL_OPTIONS.find((o) => o.value === v)?.label || '-'

export const RELATION_OPTIONS = [
  { value: 1, label: '本人' },
  { value: 2, label: '配偶' },
  { value: 3, label: '子女' },
  { value: 4, label: '父母' },
  { value: 5, label: '其他' },
]
export const relationLabel = (v) => RELATION_OPTIONS.find((o) => o.value === v)?.label || '未填'

export const SOURCE_CHANNEL_OPTIONS = [
  { value: 1, label: '自然到店' },
  { value: 2, label: '老客推荐' },
  { value: 3, label: '美团' },
  { value: 4, label: '大众点评' },
  { value: 5, label: '抖音' },
  { value: 6, label: '小红书' },
  { value: 7, label: '微信' },
  { value: 8, label: '其他' },
]
export const sourceChannelLabel = (v) =>
  SOURCE_CHANNEL_OPTIONS.find((o) => o.value === v)?.label || '未填'

export const LENGTH_PREF_OPTIONS = [
  { value: 0, label: '未填' },
  { value: 1, label: '极短' },
  { value: 2, label: '短' },
  { value: 3, label: '中' },
  { value: 4, label: '长' },
  { value: 5, label: '保持现有' },
]
export const lengthPrefLabel = (v) => LENGTH_PREF_OPTIONS.find((o) => o.value === v)?.label || '未填'

export const CONSENT_TYPE_OPTIONS = [
  { value: 1, label: '基本信息收集' },
  { value: 2, label: '敏感信息（健康类禁忌）' },
  { value: 3, label: '家庭共享储值与积分' },
]

export const PAY_METHOD_OPTIONS = [
  { value: 1, label: '现金' },
  { value: 2, label: '微信' },
  { value: 3, label: '支付宝' },
  { value: 4, label: '储值本金' },
  { value: 5, label: '储值赠送金' },
  { value: 6, label: '次卡' },
]
export const payMethodLabel = (v) => PAY_METHOD_OPTIONS.find((o) => o.value === v)?.label || '-'

export const RECHARGE_PAY_METHOD_OPTIONS = [
  { value: 1, label: '现金' },
  { value: 2, label: '微信' },
  { value: 3, label: '支付宝' },
]
export const rechargePayMethodLabel = (v) =>
  RECHARGE_PAY_METHOD_OPTIONS.find((o) => o.value === v)?.label || '-'

export const ORDER_STATUS_OPTIONS = [
  { value: 1, label: '待支付' },
  { value: 2, label: '已支付' },
  { value: 3, label: '已退款' },
  { value: 4, label: '已取消' },
  { value: 5, label: '部分退款' },
]
export const orderStatusLabel = (v) => ORDER_STATUS_OPTIONS.find((o) => o.value === v)?.label || '-'
export const orderStatusTag = (v) =>
  ({ 1: 'warning', 2: 'success', 3: 'danger', 4: 'info', 5: 'warning' })[v] || 'info'

export const ORDER_SOURCE_OPTIONS = [
  { value: 1, label: '到店散客' },
  { value: 2, label: '预约到店' },
  { value: 3, label: '店员代登记' },
]
export const orderSourceLabel = (v) => ORDER_SOURCE_OPTIONS.find((o) => o.value === v)?.label || '-'

export const BALANCE_CHANGE_OPTIONS = [
  { value: 1, label: '充值' },
  { value: 2, label: '储值消费' },
  { value: 3, label: '退款' },
  { value: 4, label: '手工调整' },
  { value: 5, label: '期初余额' },
  { value: 6, label: '次卡购买' },
  { value: 7, label: '导入回滚' },
]
export const balanceChangeLabel = (v) => BALANCE_CHANGE_OPTIONS.find((o) => o.value === v)?.label || '-'

export const POINTS_CHANGE_OPTIONS = [
  { value: 1, label: '获取' },
  { value: 2, label: '消耗' },
  { value: 4, label: '手工调整' },
  { value: 5, label: '回滚' },
]
export const pointsChangeLabel = (v) => POINTS_CHANGE_OPTIONS.find((o) => o.value === v)?.label || '-'

export const POINTS_SOURCE_OPTIONS = [
  { value: 1, label: '消费' },
  { value: 2, label: '首单' },
  { value: 9, label: '手工' },
  { value: 10, label: '导入' },
  { value: 11, label: '退款回滚' },
]
export const pointsSourceLabel = (v) => POINTS_SOURCE_OPTIONS.find((o) => o.value === v)?.label || '-'

export const CARD_STATUS_OPTIONS = [
  { value: 1, label: '有效' },
  { value: 2, label: '已用尽' },
]
export const cardStatusLabel = (v) => CARD_STATUS_OPTIONS.find((o) => o.value === v)?.label || '-'

export const SUBJECT_TYPE_OPTIONS = [
  { value: 1, label: '个体工商户' },
  { value: 2, label: '企业法人' },
]
export const subjectTypeLabel = (v) => SUBJECT_TYPE_OPTIONS.find((o) => o.value === v)?.label || '-'

export const DEDUCTION_ORDER_OPTIONS = [
  { value: 1, label: '先扣赠送金' },
  { value: 2, label: '先扣本金' },
]
export const deductionOrderLabel = (v) =>
  DEDUCTION_ORDER_OPTIONS.find((o) => o.value === v)?.label || '-'

export const IMPORT_STATUS_OPTIONS = [
  { value: 1, label: '预览' },
  { value: 2, label: '已确认导入' },
  { value: 3, label: '已回滚' },
]
export const importStatusLabel = (v) => IMPORT_STATUS_OPTIONS.find((o) => o.value === v)?.label || '-'
export const importStatusTag = (v) => ({ 1: 'warning', 2: 'success', 3: 'info' })[v] || 'info'

export const IMPORT_ROW_RESULT_OPTIONS = [
  { value: 0, label: '待处理' },
  { value: 1, label: '成功' },
  { value: 2, label: '失败' },
  { value: 3, label: '跳过' },
]
export const importRowResultLabel = (v) =>
  IMPORT_ROW_RESULT_OPTIONS.find((o) => o.value === v)?.label || '-'
export const importRowResultTag = (v) =>
  ({ 0: 'warning', 1: 'success', 2: 'danger', 3: 'info' })[v] || 'info'

// 多选标签统一归一化为数组：后端已按数组出参（PreferenceView），这里兜住历史数据
// 或异常返回的 JSON 字符串，避免模板里 .join() 崩溃。
export function toArray(v) {
  if (Array.isArray(v)) return v
  if (typeof v === 'string' && v.trim()) {
    try {
      const parsed = JSON.parse(v)
      return Array.isArray(parsed) ? parsed : []
    } catch {
      return []
    }
  }
  return []
}

// 后端时间字段是 RFC3339（含纳秒与时区偏移），表格展示统一成「YYYY-MM-DD HH:mm」。
export function fmtTime(v) {
  if (!v) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return String(v)
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

// ==================== 理发记录照片 ====================
export const PHOTO_ANGLE_OPTIONS = [
  { value: 1, label: '正面' },
  { value: 2, label: '左侧' },
  { value: 3, label: '右侧' },
  { value: 4, label: '背面' },
  { value: 5, label: '细节' },
  { value: 6, label: '其他' },
]
export const photoAngleLabel = (v) =>
  PHOTO_ANGLE_OPTIONS.find((o) => o.value === v)?.label || '其他'

export const SATISFACTION_OPTIONS = [
  { value: 0, label: '未评' },
  { value: 1, label: '1 星' },
  { value: 2, label: '2 星' },
  { value: 3, label: '3 星' },
  { value: 4, label: '4 星' },
  { value: 5, label: '5 星' },
]
