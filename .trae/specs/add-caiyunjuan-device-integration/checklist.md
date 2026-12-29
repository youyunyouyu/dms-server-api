# Checklist

## 阶段一：数据库设计与迁移

- [ ] 13 张新表（`wm_merchant` + 12 张 `wm_integration_*`）在建表语句中均使用 `CREATE TABLE IF NOT EXISTS`，字符集 `utf8mb4` / `utf8mb4_unicode_ci` / `InnoDB`，与现有库一致
- [ ] `wm_merchant` 具备 `id`、`code` 唯一键、`status`、`deleted_at`，可作为 `merchant_id` 的唯一来源
- [ ] `wm_integration_accounts.merchant_id` 注释指向 `wm_merchant.id`，不存在复用 `wm_shop.user_id` 的痕迹
- [ ] `wm_device_box` 新增 12 列均有默认值，`uk_device_box_id(device_id, box_id)` 存在且 `box_id` 可空（自有设备为 NULL 不冲突），`uk_device_box_num` 已降级为 `idx_device_box_num`
- [ ] `wm_merchant.code` 可空且唯一键为 `(code, deleted_at)`，插入多条未编码商家不报重复
- [ ] 新增表均未创建外键约束，与现有库「0 外键」策略一致
- [ ] `wm_integration_accounts` 具备 `(provider_id, account_id, deleted_at)` 与 `(provider_id, merchant_id, deleted_at)` 两个唯一键，满足「一个账号只绑一个商家、一个商家只绑一个账号」
- [ ] `wm_integration_syncs` 具备 `(account_id, sync_type)` 唯一键与 `(status, next_run_at)` 索引，可支撑到期扫描
- [ ] `wm_integration_orders` 具备 `(account_id, order_id)` 唯一键，满足重叠时间窗口去重
- [ ] `wm_integration_faults` 具备 `(account_id, machine_num, box_num, fault_type, content_time)` 唯一键，满足无厂商主键去重
- [ ] `wm_integration_callback_events` 具备 `(provider_id, request_id, action, machine_num)` 唯一键，满足重复回调幂等
- [ ] 所有第三方业务表均含 `provider_raw_data JSON` 列
- [ ] 金额列统一 `DECIMAL(10,2)`（收入为 `DECIMAL(12,2)`），无 float/double
- [ ] `wm_device_cmd_log.request_id` 为可空列且带唯一索引，未影响既有列
- [ ] 迁移 down 脚本按依赖倒序删除，执行后库结构与迁移前一致
- [ ] 种子数据幂等：重复执行 `migrate up` 不报错、不产生重复行
- [ ] 开发库 `wm_dms` 上 `migrate up` → `migrate down` → `migrate up` 三次执行全部成功

## 阶段二之后（占位，待审核通过后细化）

- [ ] Provider 接口与彩云卷 client 不依赖 Gin，可独立单测
- [ ] 所有厂商调用均检查业务 `code` / `isSuccess`，不只看 HTTP 状态
- [ ] AppSecret 无明文落库、无明文日志；AccessToken 不出现在任何 API 响应
- [ ] 普通查询接口不实时调用厂商 API
- [ ] 命令下发成功与设备执行成功在状态上严格区分
