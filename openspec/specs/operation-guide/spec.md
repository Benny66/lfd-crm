# operation-guide Specification

## Purpose

TBD - created by archiving change add-operation-guide. Update Purpose after archive.

## Requirements

### Requirement: 首次进入自动启动单条流程引导

除 `/login` 与 `/403` 外，账号在**已读记录不存在**的情况下进入管理端时，系统 MUST 在首屏渲染完成后自动启动一条引导，MUST 只启动一条，MUST NOT 连续播放全部流程。

自动启动的流程按 `GUIDE_FLOWS` 的声明顺序，取**第一条当前账号有权限**的流程。若当前账号没有任何流程权限，MUST NOT 自动启动，也 MUST NOT 写入已读记录。

引导 MUST 可随时通过「跳过」按钮或 `Esc` 退出；正常走完与主动跳过都视为一次会话结束，MUST 在结束时写入已读记录以阻止下次自动启动。

#### Scenario: 有订单权限的账号首次进入

- **WHEN** 持有 `orders:view` 的账号首次登录并进入管理端
- **THEN** 自动启动「开单与收款」流程，遮罩与首个气泡出现在当前页面，且当前不弹出其他流程

#### Scenario: 已读记录存在时不再自动启动

- **WHEN** 账号已有当前内容版本的已读记录后重新登录或刷新页面
- **THEN** MUST NOT 自动启动任何引导，页面直接进入正常工作状态

#### Scenario: 跳过也记为已读

- **WHEN** 账号在第 2 步点击「跳过」
- **THEN** 引导立即关闭、遮罩移除、页面恢复可操作，已读记录被写入，刷新后不再自动启动

#### Scenario: 内容版本升级后重新引导一次

- **WHEN** `GUIDE_VERSION` 从 1 升到 2，而账号存在 v1 的已读记录
- **THEN** 本次进入视为未读，自动启动一次；结束后写入 v2 记录，v1 记录不再生效

#### Scenario: 无任何流程权限的账号不弹窗

- **WHEN** 账号不持有四条流程所需的任一权限（如只有 `dict:view`）
- **THEN** MUST NOT 自动启动引导，且 MUST NOT 写入已读记录（补发权限后仍能首次触发）

### Requirement: 引导内容按权限裁剪

引导内容 MUST 以静态数据结构声明，每条流程 MUST 声明 `key`、`title`、`desc`、所需 `permission` 与步骤数组；每个步骤 MUST 声明 `route`、`target`（`data-tour` 取值）、`title`、`desc`、`placement`。

流程与步骤 MUST 按当前账号权限裁剪：缺该流程 `permission` 的流程 MUST NOT 出现在自动启动候选与浮动入口的可播放判断中。

步骤内部若指向仅在更高权限下才渲染的控件（如「导出」需要 `orders:export`、充值「手工调整」需要 `recharges:adjust`），MUST 在步骤上声明 `permission`，缺权限时跳过该步而不是显示空高亮。

#### Scenario: 只看报表的账号自动落在报表流程

- **WHEN** 账号不持有 `orders:view` 但持有 `reports:view` 首次进入
- **THEN** 自动启动「统计报表」流程（在声明顺序中它是第一条有权限的流程），MUST NOT 尝试播放订单流程

#### Scenario: 无权限的流程不参与浮动入口判断

- **WHEN** 账号不持有 `recharges:view` 与 `cards:view`，进入储值与次卡页
- **THEN** 页面 MUST NOT 显示「本页指引」按钮（该页仅属于无权限流程），其余有权限页面正常显示

#### Scenario: 无权限的步骤被跳过

- **WHEN** 账号持有 `orders:view` 但不持有 `orders:export`，播放「开单与收款」
- **THEN** 指向导出按钮的步骤 MUST 被跳过，上一步直接进入下一步，进度总数按实际可播放步骤计算

#### Scenario: 全部流程都无权限时不出现指引

- **WHEN** 账号不持有任何流程权限，进入管理端任意页面
- **THEN** MUST NOT 出现「本页指引」按钮，MUST NOT 自动启动引导，页面 MUST NOT 出现空遮罩或报错

### Requirement: 跨页步骤与锚点容错

步骤的 `route` 与当前路由不一致时，系统 MUST 先完成路由跳转，再等待目标元素出现并定位，MUST NOT 在旧页面上高亮。

目标元素在超时窗口（2500ms）内未出现时，系统 MUST 跳过该步骤并继续后续步骤，MUST NOT 中断整个会话、MUST NOT 高亮错误位置或屏幕左上角。

引导激活期间，窗口尺寸变化或页面滚动后，高亮框与气泡 MUST 重新计算位置以跟随目标元素。

#### Scenario: 从订单页跳到一次消费页

- **WHEN** 当前位于 `/barber/order`，用户点击「下一步」进入 `route` 为 `/barber/consume` 的步骤
- **THEN** 系统跳转到 `/barber/consume`，待目标元素渲染后高亮它，气泡内容为该步骤的 `title` 与 `desc`

#### Scenario: 目标元素缺失时跳过

- **WHEN** 某步骤的 `target` 在当前页面找不到（页面改版或该元素被条件隐藏），等待超过 2500ms
- **THEN** 该步骤被跳过并自动进入下一步，会话继续，控制台不抛出未捕获异常

#### Scenario: 窗口缩放后高亮跟随

- **WHEN** 引导停留在某一步时调整浏览器窗口尺寸
- **THEN** 高亮框与气泡在下一帧重新定位到同一目标元素，MUST NOT 停留在旧坐标

#### Scenario: 用户自行导航离开

- **WHEN** 引导播放中用户点击侧边栏进入其他菜单
- **THEN** 引导会话结束、遮罩移除，且 MUST NOT 写入已读记录（该次未完成不算已看过）

### Requirement: 页面浮动入口从当前页起播

系统 MUST 在内容区右下角提供浮动「本页指引」按钮；该按钮 MUST 仅在**当前路由出现在某条当前账号有权限的流程步骤中**时显示，其余页面（如系统管理、字典管理）MUST NOT 显示。

点击浮动按钮后，系统 MUST 播放该流程，且起播点 MUST 是「当前页面的第一个可播放步骤」，MUST NOT 回到流程第 1 步重播已看过的页面。播放到流程最后一步即结束，MUST NOT 继续循环。

入口 MUST 不依赖已读状态：已看过的账号点击按钮仍从头（当前页起）播放。

引导进行中时，浮动按钮 MUST 不可重复启动第二个会话（禁用或隐藏，行为稳定）。

#### Scenario: 订单页点浮动按钮从订单页起播

- **WHEN** 当前位于 `/barber/order` 且引导未激活，用户点击「本页指引」
- **THEN** 直接从「订单页筛选」这一步开始播放，MUST NOT 先跳回 `/barber/consume` 播放开单的前四步

#### Scenario: 无指引的页面不显示按钮

- **WHEN** 用户进入系统管理下的任一页面（该页不在任何流程步骤中）
- **THEN** 右下角 MUST NOT 出现「本页指引」按钮，页面右下角保持原样

#### Scenario: 已看过仍可重放

- **WHEN** 账号已存在已读记录，在客户档案页点击「本页指引」
- **THEN** 从客户档案页的第一步开始播放，不被已读记录阻止

#### Scenario: 引导中不叠加第二个会话

- **WHEN** 引导正在播放时用户点击「本页指引」
- **THEN** MUST NOT 出现两层遮罩或两个气泡；按钮处于禁用态，或点击后先结束当前会话再重播

### Requirement: 已读状态存本地且不写后端

已读记录 MUST 存于 `localStorage`，键 MUST 同时包含用户标识与 `GUIDE_VERSION`，格式为 `guide:done:<userId>:v<version>`；用户标识取 `userInfo.id`，缺失时回退 `userInfo.username`，两者都缺失时 MUST NOT 自动启动引导。

本能力 MUST NOT 新增后端接口、数据表或权限码；MUST NOT 向服务端上报任何引导行为。

`localStorage` 不可用（无痕模式、配额异常）时，读写 MUST 被 `try/catch` 包裹：自动引导在同一页面生命周期内最多触发一次（内存标记），页面浮动入口 MUST 保持可用。

#### Scenario: 不同账号互不影响

- **WHEN** 同一浏览器先后登录两个账号
- **THEN** 已读记录分别落在各自的键上，A 看过不导致 B 不弹

#### Scenario: 无痕模式下不崩

- **WHEN** `localStorage.setItem` 抛出异常（配额或隐私模式）
- **THEN** 引导不中断，控制台无未捕获异常，同一次页面加载内不重复自动弹窗

#### Scenario: 清缓存后重新引导

- **WHEN** 用户清除浏览器站点数据后重新登录
- **THEN** 已读记录丢失，引导按首次逻辑重新自动启动一次

### Requirement: 手指指向与聚焦视觉

引导激活时，系统 MUST 在目标控件**外侧**显示手指图标，指尖朝向该控件，并带轻微呼吸/点动动效；手指图标 MUST NOT 遮盖目标控件的文字、图标或按钮本身。

目标周围 MUST 以圆角高亮框与压暗遮罩突出，遮罩不透明度 MUST ≤ 0.45，保证目标控件及其周边仍然可辨认。

气泡与手指 MUST 位于目标外侧，且当目标靠近视口边缘时自动翻边，气泡与手指 MUST 整体保持在视口内。

#### Scenario: 手指指尖朝向目标

- **WHEN** 某步骤 `placement` 为 `top`（气泡在目标上方）
- **THEN** 手指位于目标上方、指尖向下指向该控件，气泡不与目标重叠

#### Scenario: 目标贴近视口底部时自动翻边

- **WHEN** 目标控件距视口底部不足气泡高度（如表格最后一行的操作按钮）
- **THEN** 气泡与手指翻到目标上方，且整体不出视口、不被裁切

#### Scenario: 手指不遮挡按钮文字

- **WHEN** 手指指向「新客登记」这类文字按钮
- **THEN** 手指落在按钮外侧，按钮文字完整可读，MUST NOT 出现手指压在文字上的情况

### Requirement: 锚点只增属性不改页面行为

目标页面 MUST 以 `data-tour="<key>"` 属性暴露锚点，锚点 key MUST 与 `flows.js` 中的 `target` 一一对应。

新增锚点 MUST NOT 改变原有 DOM 结构层级、样式、交互逻辑或权限判断；MUST NOT 为引导新增按钮、隐藏元素或条件渲染分支。

#### Scenario: 锚点不影响页面渲染

- **WHEN** 引导从未启动，用户正常使用任意目标页面
- **THEN** 页面结构与本次改动前一致，`data-tour` 属性不可见、不占位、不影响布局与事件

#### Scenario: 锚点与内容表一致

- **WHEN** 运行 `npm run smoke:guide`
- **THEN** 脚本逐个校验 `flows.js` 中每个 `target` 都能在同 `route` 对应的页面文件中找到 `data-tour="<target>"`，缺失即失败并列出缺失项
