# Checklist

## 数据库

- [x] `migrations/000003_device_identity.up.sql` / `.down.sql` 存在，且可重复执行（`CREATE TABLE IF NOT EXISTS` + `ON DUPLICATE KEY UPDATE` / `INSERT IGNORE` 种子数据）
- [x] `wm_device_type` 有 `uk_device_type`、`uk_type_code` 唯一索引，种子含 `mobile_case_machine→SJK`、`puzzle_machine→PTJ`
- [x] `wm_device_mid_sequence` 只有 `id=1` 一行，初始 `current_value=0`
- [x] `wm_device_activation_code` 唯一索引 `uk_code_hash`，只存 SHA-256 摘要，含 `status/expires_at/used_at/used_mid/used_key_id`
- [x] `wm_device_credential` 有 `uk_key_id`、`idx_credential_mid`、`idx_credential_mid_status`
- [x] `wm_device_fingerprint` 为自增主键 + `mid` / `fingerprint` 普通索引（非唯一），支持历史记录
- [x] 迁移未创建或删除 `wm_device` 存量表

## 激活码

- [x] 生成使用 `crypto/rand`，熵 ≥ 128 bit（160 bit），非自增数字
- [x] 明文只在生成响应返回一次；列表/详情接口无完整明文（单测断言 JSON 不含明文）
- [x] 注册时用行锁 `SELECT ... FOR UPDATE` 锁定激活码（MySQL；sqlite 单测跳过）
- [x] 消费用 `WHERE id=? AND status=1` 并校验 `RowsAffected==1`
- [x] 已使用 / 已撤销 / 已过期 / 不存在 / 类型无效 → 统一非敏感错误文案 `ErrActivationCodeInvalid`

## MID

- [x] 格式为 `{type_code}6{5位序号}`，不足 5 位左补零
- [x] 全局序号表单行、行锁、所有类型共用
- [x] `>= 99999` 拒绝分配，不溢出
- [x] 预绑定 MID 不消耗新序号
- [x] 未使用 `SELECT MAX(mid)+1`、未使用 Redis INCR 生成序号

## 注册

- [x] `POST /api/device/v1/enroll` 在单个事务内完成激活码消费 + MID 分配/校验 + 设备创建 + 凭证 + 指纹 + 激活码状态更新
- [x] 非法公钥（Base64 错误或非 32 字节）返回 400 且无任何写入（单测校验激活码仍为待使用、设备数为 0）
- [x] 预绑定 MID 不存在 / 类型不匹配 / 已有有效凭证 → 整体回滚
- [x] 事务失败后激活码仍为待使用（序号耗尽场景单测覆盖）
- [x] 注册响应为 `{mid, key_id, device_type, status}`，不含长期令牌
- [x] 设备 `device_password_hash` 留空，`status=active`

## 认证

- [x] `POST /api/device/v1/auth/challenge` 生成 32 字节 CSPRNG nonce，写 Redis，TTL 默认 60s
- [x] Redis key 为 `dms:device:auth:challenge:{sha256(nonce)}`，value 绑定 `mid` / `key_id` / `purpose`
- [x] 签名内容为 `DMS-DEVICE-AUTH-V1\n{mid}\n{key_id}\n{nonce}`，LF 分隔、末尾无换行
- [x] 先验签后消费 Challenge；错误签名不消费（单测覆盖）
- [x] Challenge 消费为 Lua 原子操作，并发只有一个成功
- [x] Challenge 的 `mid` / `key_id` 与请求不一致时失败且不消费（单测覆盖）
- [x] Redis 不可用时 challenge / verify 返回 503（fail-closed），不存在绕过路径
- [x] 设备非 `active`、凭证已吊销、`key_id` 不属于该 MID → 401 统一文案

## Token

- [x] 设备 JWT `aud=device-api`、`type=device`、`sub` 为数字设备 ID（`devicecomm` 解析不受影响）、含 `mid` / `key_id`
- [x] 有效期取 `device_auth.token_ttl`，默认 1h
- [x] 设备 Token 访问平台端接口返回 403；平台 Token 访问设备接口返回 403（middleware 对 `ErrAudienceMismatch` 返回 403，单测覆盖双向 mismatch）
- [x] 现有 `POST /api/device/v1/auth/login` 行为未改变（路由注册测试断言仍存在）

## 管理端

- [x] 9 个平台接口全部挂在 `platform-api` 认证之后（注册在 `protected` group 上）
- [x] 路径参数使用 `:id`（避免与既有 `/devices/:id` 的 gin wildcard 冲突），Handler 按 MID 语义处理；路由注册测试可复现「不 panic」
- [x] 凭证吊销后不能再用于认证，旧记录保留
- [x] 设备禁用后 `wm_device.status=disabled`，不能签发新 Token；启用后恢复
- [x] 敏感操作（生成/撤销激活码、吊销凭证、设备启停）有结构化审计日志，且日志不含明文激活码 / 私钥 / 完整 JWT

## 工程

- [x] `go build ./...`、`go vet ./...` 通过
- [x] `gofmt -l` 对本次新增文件无输出（说明：仓库存量文件在当前 Go 版本下基线即未 gofmt 干净，未做全仓重排以避免无关 diff）
- [x] `go test ./...` 全绿，原有测试无回归
- [x] 新增测试覆盖：激活码并发、MID 并发、签名验证、Challenge 原子消费、JWT 隔离
- [x] `miniredis` 仅在测试中使用，未进入生产依赖路径
- [x] 未修改 `internal/middleware/auth.go`、`modules/devicecomm`、`modules/deviceauth`
