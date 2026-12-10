// 首页宫格的装饰色盘：每个入口给一个色相，帮用户一眼区分「开单 / 查档 / 登记 …」。
//
// 这些颜色与品牌主色无关，是有意的多色装饰。放在这个文件里而不是直接写在 .vue 内，
// 是为了让「.vue 不许出现主题色字面值」的静态冒烟（smoke:theme）保持简单：
// 规则不区分「装饰蓝」和「主题蓝」，只能靠文件边界划清——
// 凡是 .vue 里出现的主题色字面值都算违规，色盘统一收在这里。
export const ACTION_PALETTE = {
  checkout: { bg: '#e8f3ff', color: '#1989fa' },
  members: { bg: '#f0efff', color: '#6c5ce7' },
  register: { bg: '#e8f8ee', color: '#07c160' },
  recharge: { bg: '#fff7e6', color: '#ffb400' },
  haircut: { bg: '#fff2e8', color: '#ff8f1f' },
  orders: { bg: '#eef6ff', color: '#3a86ff' },
}
