## ADDED Requirements

### Requirement: 报表名单必须可执行动作

报表的新客、流失、下次到店预测三张明细名单 MUST 提供行级动作：查看客户档案、查看并复制完整手机号（受 `members:phone:view` 控制）、标记已回访。名单行 MUST 返回 `member_id`；手机号 MUST 通过独立的受权限控制的接口按需获取，MUST NOT 在名单响应中直接返回明文手机号。

#### Scenario: 从流失名单查看客户
- **WHEN** 店长在「客户流失统计」名单点击某行「查看客户」
- **THEN** 跳转到该成员详情页，返回时回到报表并保留原筛选与分页

#### Scenario: 复制完整手机号
- **WHEN** 持有 `members:phone:view` 的用户点击「查看手机号」
- **THEN** 调用受权限控制的手机号接口取回明文，展示并提供复制按钮

#### Scenario: 无手机号查看权限
- **WHEN** 不持有 `members:phone:view` 的用户查看名单
- **THEN** 不渲染「查看手机号」入口，列表只显示脱敏号

#### Scenario: 标记已回访
- **WHEN** 店长点击某行「标记已回访」并确认
- **THEN** 该成员的 `last_follow_up_at` 更新为当前时间，名单该行显示「今日已联系」，刷新后仍保留

#### Scenario: 标记接口幂等
- **WHEN** 同一行连续点击两次「标记已回访」
- **THEN** 只记录最后一次时间，不产生重复记录，不报错

#### Scenario: 名单显示联系间隔
- **WHEN** 名单返回包含 `last_follow_up_at`
- **THEN** 行内展示「距上次联系 N 天」，从未联系过显示「未联系」

#### Scenario: 标记后按联系状态筛选
- **WHEN** 用户在流失名单选择「仅看未联系」
- **THEN** 只返回 `last_follow_up_at` 为空或早于当前区间起点的成员

### Requirement: 回访标记的数据归属

回访标记 MUST 记录到成员维度（`barber_members.last_follow_up_at`），MUST NOT 修改订单、积分或余额数据；标记动作 MUST 记录操作人，便于追溯。

#### Scenario: 标记不影响账务
- **WHEN** 用户标记某成员已回访
- **THEN** 该成员的订单、余额流水、积分流水数量与金额 MUST 保持不变

#### Scenario: 并发标记
- **WHEN** 两个店员同时标记同一成员
- **THEN** 最终只保留一个时间值，不报错
