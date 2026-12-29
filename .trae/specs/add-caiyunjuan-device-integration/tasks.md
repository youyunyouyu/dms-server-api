# Tasks

> 阶段一（Task 1）交付后必须由用户审核数据库设计并确认，才可继续 Task 2 及之后。

- [ ] Task 1: 数据库设计与迁移（**先交付审核**）
  - [ ] SubTask 1.1: 新建 `migrations/000005_integration_foundation.up.sql` / `.down.sql`：`wm_merchant` + 12 张 `wm_integration_*` 表 + `wm_integration_providers`（caiyunjuan）与 `wm_device_type`（caiyunjuan / CYJ）幂等种子
  - [ ] SubTask 1.2: 新建 `migrations/000006_existing_table_columns.up.sql` / `.down.sql`：`wm_device_cmd_log` 加 `request_id` 与 `uk_request_id`；`wm_device_box` 加 12 列与 `uk_device_box_id`
  - [ ] SubTask 1.3: 在开发库 `wm_dms` 执行 `migrate up`，核对 13 张表、索引与种子；再执行 `migrate down` 验证回滚，最后重新 `up`
  - [ ] SubTask 1.4: 输出「表结构对照说明」（复用/新建/改造清单 + 字段来源），提交用户审核

- [ ] Task 2: Provider 框架与彩云卷 Client（依赖 Task 1 审核通过）
  - [ ] SubTask 2.1: 定义 `integrations/device` 的 Provider 接口（token、profile、machines、boxes、args、products、orders、incomes、faults、output）
  - [ ] SubTask 2.2: 实现 `integrations/device/caiyunjun` HTTP client：统一信封解析（`code` / `isSuccess`）、错误码映射（1001/2001-2008/3001-3004）、超时与重试上限
  - [ ] SubTask 2.3: token 管理：Redis 缓存 + 分布式锁刷新 + 撤销；AppSecret 解密（AES-256-GCM）
  - [ ] SubTask 2.4: 单元测试（httptest 伪造厂商响应，覆盖业务错误码、token 过期重试、锁竞争）

- [ ] Task 3: 账号绑定与解绑（依赖 Task 2）
  - [ ] SubTask 3.1: `modules/integration` 服务：绑定流程（换 token → profile → 唯一性校验 → 加密落库 → 建 7 条同步任务）
  - [ ] SubTask 3.2: 解绑流程（停同步、撤 token、清缓存、保留数据）
  - [ ] SubTask 3.3: 把 `modules/merchant` 的 `Merchant` 表名从 `sys_merchants` 改为 `wm_merchant`（与真实库对齐；`MerchantMember` 仍映射不存在的 `sys_merchant_members`，不在本期范围）
  - [ ] SubTask 3.4: 商家端接口 `POST /api/merchant/v1/integration-accounts`、`DELETE /:id`、`GET /:id`
  - [ ] SubTask 3.5: 测试：重复绑定冲突、跨商家解绑、凭证无效

- [ ] Task 4: 异步数据同步（依赖 Task 3）
  - [ ] SubTask 4.1: 同步调度（`internal/worker` + `wm_integration_syncs` + Redis 锁，支持重试、退避、互斥、超时、手动触发）
  - [ ] SubTask 4.2: 7 类同步实现，分页游标推进、订单重叠窗口去重、故障最近 7 天
  - [ ] SubTask 4.3: 同步监控与手动触发接口
  - [ ] SubTask 4.4: 测试：幂等重跑、分页中断不推进游标、同步失败不清空本地数据

- [ ] Task 5: 统一设备查询 API（依赖 Task 4）
  - [ ] SubTask 5.1: 商家端 `GET /api/merchant/v1/devices`、`/:mid`、`/:mid/boxes|args|products|orders|incomes|faults|operations`
  - [ ] SubTask 5.2: 全部读本地库，强制 `merchant_id` 过滤，响应只暴露 `mid`
  - [ ] SubTask 5.3: 测试：跨商家隔离、越权返回 403

- [ ] Task 6: 设备操作、命令与回调（依赖 Task 5）
  - [ ] SubTask 6.1: 五类操作（货道批量修改、补满库存、电机测试、参数修改、出货），先建命令再调厂商
  - [ ] SubTask 6.2: 回调端点 `POST /api/callback/v1/output`：落库 → 幂等 → 关联命令 → 状态机 → 事件流
  - [ ] SubTask 6.3: 命令超时补偿任务（超时未回调置失败）
  - [ ] SubTask 6.4: 测试：重复回调幂等、未知 requestId、超时补偿

- [ ] Task 7: 联调与交付（依赖 Task 6）
  - [ ] SubTask 7.1: 全量迁移、路由索引再生成（`cmd/api-index`）
  - [ ] SubTask 7.2: 交付文档：修改文件清单、迁移说明、API 路由与 Handler 对照表、测试结果、未完成事项

# Task Dependencies

- Task 2 依赖 Task 1 的数据库审核结论（尤其「待确认的 5 个设计点」）
- Task 3 依赖 Task 2 的 client 与 token 能力
- Task 4 依赖 Task 3 的账号数据
- Task 5 依赖 Task 4 的本地数据
- Task 6 依赖 Task 5 的设备查询与权限链路
- Task 7 依赖 Task 6
