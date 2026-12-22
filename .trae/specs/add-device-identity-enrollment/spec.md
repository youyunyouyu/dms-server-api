# 设备身份注册与认证系统 Spec

## Why

当前设备身份完全依赖 `wm_device.device_password_hash` 明文比对（[service.go](file:///e:/code/youyun/dms-server-api/modules/deviceauth/service/service.go#L63-L66)），存在三个问题：设备可以自行注册到平台（无准入控制）、共享密钥无法证明设备持有私钥、密钥泄露后无法轮换与吊销。

本变更引入「一次性激活码 + Ed25519 公钥 + Redis 挑战应答 + 设备专用 JWT」的完整设备身份体系，实现规范 [设备身份注册与认证系统开发规范h.md](file:///e:/code/youyun/dms-server-api/docs/设备身份注册与认证系统开发规范h.md) 的第一至第五阶段后端部分。

## What Changes

- **新增数据库迁移** `migrations/000003_device_identity.{up,down}.sql`：新建 `wm_device_type`、`wm_device_mid_sequence`、`wm_device_activation_code`、`wm_device_credential`、`wm_device_fingerprint` 五张表，并写入设备类型种子数据（`mobile_case_machine→SJK`、`puzzle_machine→PTJ`）与全局序号初始行（`id=1, current_value=0`）。迁移可重复执行。
- **新增模块** `modules/deviceidentity/`（沿用项目现有 `model / repository / service / handler / routes.go` 分层 + 新增 `crypto/` 纯函数包）。
- **新增基础设施** `internal/redis/challenge_store.go`：Challenge 写入与 Lua 脚本原子消费（fail-closed）。
- **新增设备端接口**（`/api/device/v1`）：`POST /enroll`、`POST /auth/challenge`、`POST /auth/verify`。
- **新增平台管理端接口**（`/api/platform/v1`）：激活码批量生成/列表/详情/撤销、设备凭证列表/吊销、设备指纹历史、设备禁用/启用。
- **扩展** `internal/auth`：`Principal` 增加可选 `mid` / `key_id` claim；`Manager` 增加 `SignAccessWithTTL` 以支持设备 Token 独立有效期。
- **扩展配置** `internal/config`：新增 `device_auth.challenge_ttl`（默认 `60s`）、`device_auth.token_ttl`（默认 `1h`）。
- **调整路由注册签名**：`api/device/v1`、`api/platform/v1` 的 `RegisterRoutes` 增加 Redis 客户端 / 日志 / 设备认证配置参数，`internal/bootstrap/routes.go` 同步更新。
- **新增测试依赖** `github.com/alicebob/miniredis/v2`（仅 test 使用，用户已确认）。

非破坏性变更：现有 `POST /api/device/v1/auth/login`（mid + 密码）完整保留，两条链路并存。

## Impact

- 受影响能力：设备准入（激活码）、设备身份（MID）、设备密钥（Ed25519 凭证）、设备认证（Challenge-Response）、设备令牌（JWT）、设备指纹、平台管理端设备治理。
- 受影响代码：
  - 新增：`migrations/000003_device_identity.*`、`modules/deviceidentity/**`、`internal/redis/challenge_store.go`
  - 修改：`internal/auth/jwt.go`、`internal/config/config.go`、`api/device/v1/routes.go`、`api/platform/v1/routes.go`、`internal/bootstrap/routes.go`、`configs/config.sample.yaml`、`go.mod`
- 不受影响：商家端 / Open API 认证链路、`modules/deviceauth` 现有登录逻辑、`internal/middleware/auth.go`（复用，不改）。
- 数据库风险：`wm_device` 为存量表，本次迁移**不创建、不修改**它；`wm_device_fingerprint` 若在目标库已存在且结构不同（`mid` 为主键），迁移使用 `CREATE TABLE IF NOT EXISTS` 不会破坏既有数据，但需在实施前人工核对（见 checklist）。

## 关键设计决策

1. **gin 路由参数名统一用 `:id`**：现有 `modules/device/routes.go` 已注册 `/devices/:id`，gin 对同层不同名 wildcard 会 panic（已核对 gin v1.12.0 `tree.go`）。因此平台端新接口写成 `/devices/:id/credentials` 等，Handler 内把 `c.Param("id")` 当作 MID 处理，对外 URL 语义与规范一致。
2. **设备 JWT 的 `sub` 保持数字设备 ID**：`modules/devicecomm/handler/handler.go:33` 用 `strconv.ParseUint(p.ID, 10, 64)` 取设备 ID。若改成 `sub=mid` 会导致所有既有设备通信接口失效。`mid` / `key_id` 通过新增的可选 claim 携带。
3. **Challenge 值用固定结构 JSON 做整串比较**：Lua 脚本不解析 JSON，而是把请求侧的 `mid/key_id/purpose` 序列化成确定性字符串与 Redis 值整串比对后再 `DEL`，避免依赖 Redis `cjson`（miniredis 兼容性更稳），同时保持原子性。
4. **设备状态语义复用现有值**：`wm_device.status` 使用 `active` / `disabled`，与 `deviceauth.Login` 的判断保持一致，不新增状态枚举。
5. **RBAC 与审计**：项目当前无 RBAC 权限点体系与审计表。本期敏感操作仅要求 `platform-api` 认证，并以结构化 zap 日志记录审计事件（不新建审计表、不引入 RBAC 框架），作为已知限制写入 spec，不扩大范围。

## ADDED Requirements

### Requirement: 设备类型编码

系统 SHALL 提供 `wm_device_type` 表维护 `device_type → type_code` 映射，`type_code` 唯一且不可由设备客户端提交决定。

#### Scenario: 迁移写入种子类型

- **WHEN** 执行 `migrate up`
- **THEN** `wm_device_type` 中存在 `mobile_case_machine → SJK`、`puzzle_machine → PTJ`，且重复执行不产生重复行

#### Scenario: 未知设备类型

- **WHEN** 激活码关联的 `device_type` 在 `wm_device_type` 中不存在
- **THEN** 注册失败，事务回滚，不分配 MID

### Requirement: 全局 MID 序号

系统 SHALL 使用单行表 `wm_device_mid_sequence`（固定 `id=1`）为所有设备类型提供全局递增序号，格式为 `{type_code}6{5位序号}`。

#### Scenario: 跨类型全局递增

- **WHEN** 依次注册 SJK 与 PTJ 设备
- **THEN** MID 分别为 `SJK600001`、`PTJ600002`，数字部分全局唯一且严格递增

#### Scenario: 序号耗尽

- **WHEN** `current_value` 已达 `99999`
- **THEN** 注册失败并返回明确错误，不溢出、不循环、不回绕

#### Scenario: 并发注册

- **WHEN** 多实例并发调用注册接口
- **THEN** 通过 `SELECT ... FOR UPDATE` 行锁保证 MID 不重复

#### Scenario: 预绑定不消耗序号

- **WHEN** 使用预绑定 MID 的激活码注册
- **THEN** `current_value` 不变

### Requirement: 一次性激活码

系统 SHALL 使用密码学安全随机数生成激活码，数据库仅保存 SHA-256 摘要，明文只在生成响应中返回一次。

#### Scenario: 批量生成

- **WHEN** 管理员提交 `{device_type, quantity, expires_at, mid?}`
- **THEN** 返回 `quantity` 个互不重复的明文激活码，库中仅存 64 位十六进制摘要

#### Scenario: 重复消费

- **WHEN** 同一激活码被并发提交注册
- **THEN** 仅一个请求成功，其余返回「激活码无效或不可用」

#### Scenario: 状态不可用

- **WHEN** 激活码已使用 / 已撤销 / 已过期
- **THEN** 注册失败，错误信息不泄露该激活码是否属于某台特定设备

#### Scenario: 管理端不返回明文

- **WHEN** 查询激活码列表或详情
- **THEN** 响应中不包含完整明文激活码

### Requirement: 设备注册

系统 SHALL 提供 `POST /api/device/v1/enroll`，在单个 MySQL 事务内完成激活码消费、MID 分配（或预绑定校验）、设备主体创建、凭证保存、指纹保存。

#### Scenario: 未预绑定注册成功

- **WHEN** 提交合法激活码 + 合法 Ed25519 公钥 + 指纹
- **THEN** 返回 `{mid, key_id, device_type, status:"registered"}`，`wm_device`、`wm_device_credential`、`wm_device_fingerprint` 各新增记录，激活码置为已使用并记录 `used_mid` / `used_key_id`

#### Scenario: 预绑定注册成功

- **WHEN** 激活码带 `mid` 且该设备存在、类型匹配、无有效凭证
- **THEN** 复用该 MID，不消耗全局序号

#### Scenario: 预绑定校验失败

- **WHEN** 预绑定 MID 不存在 / 类型不匹配 / 设备已有有效凭证
- **THEN** 注册失败并整体回滚，不新增任何记录

#### Scenario: 非法公钥

- **WHEN** `public_key` 不是合法 Base64，或解码后长度不等于 32 字节
- **THEN** 返回 400，不做任何数据库写入

#### Scenario: 事务回滚

- **WHEN** 事务中任一步失败
- **THEN** 激活码仍为待使用，未提交的序号不被视为已分配

### Requirement: Ed25519 挑战应答

系统 SHALL 通过 `POST /api/device/v1/auth/challenge` 下发一次性 nonce，并通过 `POST /api/device/v1/auth/verify` 验证签名后签发 JWT。

#### Scenario: 获取 Challenge

- **WHEN** 提交存在的 `mid` + 有效 `key_id`
- **THEN** 返回 `{nonce, expires_in:60, algorithm:"Ed25519"}`，Redis 中存在 `dms:device:auth:challenge:{sha256(nonce)}` 且 TTL 为 60 秒

#### Scenario: 签名正确

- **WHEN** 设备用私钥对 `DMS-DEVICE-AUTH-V1\n{mid}\n{key_id}\n{nonce}` 签名并提交
- **THEN** 验签通过、原子消费 Challenge、返回设备 JWT（`type=device`、`aud=device-api`）

#### Scenario: 错误签名不消费 Challenge

- **WHEN** 提交错误签名
- **THEN** 返回 401，且 Redis 中该 Challenge 仍存在，可被正确签名再次使用

#### Scenario: 重复消费

- **WHEN** 同一 Challenge 被并发提交两次（签名均合法）
- **THEN** 仅一次成功，另一次返回 401

#### Scenario: 绑定不匹配

- **WHEN** 提交的 `mid` / `key_id` 与 Challenge 绑定的不一致
- **THEN** 返回 401 且不消费 Challenge

#### Scenario: 设备或凭证不可用

- **WHEN** 设备非 `active`、凭证已吊销、`key_id` 不属于该 MID、凭证不存在
- **THEN** 返回 401，统一错误文案，不区分具体原因

#### Scenario: Redis 不可用

- **WHEN** Redis 未启用或不可达
- **THEN** challenge / verify 均返回 503，认证失败（fail-closed），不降级为无状态认证

### Requirement: 设备访问令牌

系统 SHALL 在验签成功后签发有效期默认 `1h`（可配置）的设备专用 JWT，与 platform / merchant Token 双向隔离。

#### Scenario: Claims 正确

- **WHEN** 认证成功
- **THEN** Token 的 `aud=device-api`、`type=device`、`sub` 为数字设备 ID、`mid`、`key_id` 被填充、`exp-iat` 等于配置的 `device_auth.token_ttl`

#### Scenario: 跨端隔离

- **WHEN** 用设备 Token 访问平台端接口，或用平台 Token 访问设备接口
- **THEN** 分别返回 403（audience 不匹配）

#### Scenario: 令牌可用

- **WHEN** 使用设备 JWT 访问 `/api/device/v1/heartbeat`
- **THEN** 认证通过并正常返回（`sub` 语义与旧登录链路一致，不破坏 `devicecomm`）

### Requirement: 平台管理端设备治理

系统 SHALL 在 `/api/platform/v1` 下提供激活码、凭证、指纹、设备启停的管理接口，全部要求 `platform-api` 认证。

#### Scenario: 激活码管理

- **WHEN** 调用生成 / 列表 / 详情 / 撤销
- **THEN** 分别返回明文（仅生成时）、分页列表、详情（脱敏）、撤销后的状态

#### Scenario: 凭证管理

- **WHEN** 查询某 MID 的凭证列表并吊销某个 `key_id`
- **THEN** 列表含有效与已吊销凭证；吊销后该凭证不能再用于认证，且保留审计记录

#### Scenario: 指纹历史

- **WHEN** 查询某 MID 的指纹历史
- **THEN** 按时间倒序返回该设备全部指纹记录

#### Scenario: 设备启停

- **WHEN** 调用 disable / enable
- **THEN** `wm_device.status` 变为 `disabled` / `active`；禁用后不能签发新 Token

## MODIFIED Requirements

### Requirement: 设备登录（保留并存）

现有 `POST /api/device/v1/auth/login`（mid + `device_password_hash`）行为不变，继续签发 `device-api` audience Token。新增的 Ed25519 链路与之为并列关系；通过激活码注册的设备 `device_password_hash` 留空，因此无法走密码登录。

### Requirement: JWT Principal

`auth.Principal` 增加两个可选字段 `mid`、`key_id`（`omitempty`，仅设备主体填充）。`Manager` 新增 `SignAccessWithTTL(p, ttl)`；现有 `SignAccess` / `SignRefresh` / `Verify` 行为不变，平台端与商家端 Token 内容不受影响。

## REMOVED Requirements

无。
