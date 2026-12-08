## Context

登录落点现状（`frontend/src/router/index.js`）：

```
13  { path: '/', component: Layout, redirect: '/system/user',
19    children: [ { path: 'system' ... }, ... ] }

230 beforeEach(to) {
      if (to.path === '/login' || to.path === '/403') { ... return }
      if (!token) next('/login')
237   const required = to.meta.permission
238   if (required && !hasPermission(required)) next('/403')
```

`Login.vue:162` 登录成功固定 `router.push('/')`，于是「根路径静态 redirect」+「守卫 403」组合出两个结果：

- 有 `users:view` 的账号（当前所有账号都因 `普通用户` 角色带着它）落在用户管理；
- 一旦角色被精简到只有业务权限，登录第一屏就是 403。

`Layout.vue:140` 的 `menus` 直接遍历根路由 children，**顺序即渲染顺序**，所以调菜单顺序只需要调整 children 数组，不需要动 Layout。

## Goals / Non-Goals

**Goals:**

- 登录落地页 = 统计报表；无报表权限回退到菜单顺序中第一个有权限的页面；一个都没有才 403。
- 侧边栏顺序改为 客户 → 交易 → 服务 → 数据 → 设置 → 系统管理。
- 落地候选与菜单共用同一份顺序来源（路由表），不引入第二份清单。
- 主动访问无权限页面仍 403（不改变既有语义）。

**Non-Goals:**

- 不改移动端（`mobile/`）与小程序（`miniapp/`）的首页与导航。
- 不改任何权限码、接口、后端路由、数据库。
- 不做「用户自定义首页」或「记住上次访问页」。
- 不改 `Layout.vue`、`stores/app.js`、`Login.vue`。
- 不动 `system` 分组自身的 `redirect: '/system/user'`。

## Decisions

### D1 根路径不静态 redirect，交给守卫解析

Vue Router 的 `redirect` 在路由解析阶段发生，守卫拿到的已经是 `/system/user`，无法区分「用户是从 `/` 落下来的」还是「用户主动访问 `/system/user`」。

做法：删掉 `/` 的 `redirect`，在 `beforeEach` 顶部加分支：

```js
if (to.path === '/') {
  next(resolveLandingPath())
  return
}
```

`/` 自身不声明 `permission`，因此不会命中下面的 403 判断；`/system` 这类分组级 `redirect` 仍在路由解析阶段生效，与本次逻辑不冲突。

### D2 落地优先级：报表 → 首个有权可见叶子 → 403

`reports:view → /barber/report` 是用户明确要求的第一优先级。

回退不能只列几个候选：业务模块会随 `make gen` 增加，硬编码清单必然漂移。改为遍历路由表：

```js
function resolveLandingPath() {
  const appStore = useAppStore()
  if (appStore.hasPermission('reports:view')) return '/barber/report'
  const root = router.options.routes.find((r) => r.path === '/')
  for (const group of root?.children || []) {
    for (const leaf of group.children || []) {
      if (leaf.meta?.hidden) continue
      const code = leaf.meta?.permission
      if (code && appStore.hasPermission(code)) return leaf.path
    }
  }
  return '/403'
}
```

叶子 `path` 在本项目中均为绝对路径（`/barber/order` 等），无需拼父路径；这一点与 `Layout.vue:157` 的拼接逻辑一致。

### D3 顺序调整只动 children 数组

`Layout.vue` 不做排序、只按数组顺序渲染，所以把 `system` 分组整体移到 `barber/settings` 之后、`// 【gen:route】` 标记之前即可。`// 【gen:route】` 是 `make gen group=` 的注入锚点，必须保持在末尾，否则新模块会被插到「系统管理」后面。

### D4 数据组内「统计报表」提到「存量导入」之前

落地页是报表，若报表在菜单里排第二、导入排第一，用户从菜单回去时会觉得落点「跳过了第一项」。把报表提前，让默认落点与分组首项一致。

### D5 与既有 403 需求的关系

`frontend-rbac` 既有需求「无权限路由必须跳转 403 页面且不得死循环」约束的是**声明了 permission 的具体路由**。`/` 不声明 permission，本次新增的是「根路径的落点选择」规则，两者不冲突。落地解析返回 `/403` 时该请求本身仍走白名单分支，不会二次跳转。

## Risks / Trade-offs

| 风险 | 影响 | 处置 |
|---|---|---|
| `/` 从静态 redirect 改成守卫解析 | 极少数直接访问 `/` 的场景多一次守卫调用 | 无副作用；解析是纯内存计算，不发请求 |
| 回退顺序依赖 children 数组顺序 | 调整菜单顺序会连带改变回退落点 | 这是设计意图（菜单顺序即优先级），已在规格中写明 |
| 当前库里所有账号都有 `users:view` 与 `reports:view` | 「回退到首个有权页面」在现有账号上无法实测 | 用一个只授权少数权限的临时角色账号验证，验证后删除 |
| 移动端/小程序首页未同步调整 | 三端首页可能不一致 | 本次非目标；两端各自有自己的导航模型，后续单独立项 |
