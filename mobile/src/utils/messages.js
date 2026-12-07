// 记录缺失类业务文案的唯一来源。
//
// 措辞 MUST 与后端语义对齐：后端 services.GetMemberDetail 在记录缺失时返回的
// message 即本常量值（业务码 404、HTTP 200）。移动端只在此处定义一次，
// 页面与拦截器 MUST NOT 再硬编码同类提示串。
export const MEMBER_NOT_FOUND = '成员不存在'
