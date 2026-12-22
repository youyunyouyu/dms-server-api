# Tasks

- [x] Task 1: 数据库迁移与模型定义
  - [x] SubTask 1.1: 编写 `migrations/000003_device_identity.up.sql`：`wm_device_type`（含 `uk_device_type` / `uk_type_code` 唯一索引 + `INSERT ... ON DUPLICATE KEY UPDATE` 种子数据）、`wm_device_mid_sequence`（含 `INSERT IGNORE ... (1,0)`）、`wm_device_activation_code`、`wm_device_credential`、`wm_device_fingerprint`（自增主键 + `mid` / `fingerprint` 普通索引），全部 `CREATE TABLE IF NOT EXISTS`
  - [x] SubTask 1.2: 编写 `migrations/000003_device_identity.down.sql`（按依赖倒序 `DROP TABLE IF EXISTS`）
  - [x] SubTask 1.3: 在 `modules/deviceidentity/model/` 定义 GORM 模型：`DeviceType`、`MidSequence`、`ActivationCode`、`Credential`、`Fingerprint`，以及与 `wm_device` 交互所需的最小读取结构 `DeviceRow`（只含 `id/mid/device_type/shop_id/status`）与插入结构（日期列用 `*time.Time`，避免 NULL 扫描到 `time.Time` 失败）
  - [x] SubTask 1.4: 在同包定义请求/响应 DTO：`EnrollRequest` / `EnrollResponse`、`ChallengeRequest` / `ChallengeResponse`、`VerifyRequest` / `VerifyResponse`、`GenerateActivationCodesRequest` / `ActivationCodePlain` / `ListActivationCodesQuery` / `ActivationCodeListItem`、`CredentialItem`、`FingerprintItem`，沿用现有模块「DTO 与 Model 同包」约定

- [x] Task 2: 加密工具包 `modules/deviceidentity/crypto/`
  - [x] SubTask 2.1: 激活码生成与摘要：`crypto/rand` 20 字节随机 → Base32(无 padding)，`HashActivationCode` 返回小写十六进制 SHA-256（并对小写/空格/连字符归一化）
  - [x] SubTask 2.2: Ed25519：`ParsePublicKey(b64) (ed25519.PublicKey, error)` 严格校验解码后 32 字节；`VerifySignature(pub, payload, sigB64) bool`
  - [x] SubTask 2.3: 标准化签名内容 `BuildAuthPayload(mid, keyID, nonce)`：`DMS-DEVICE-AUTH-V1\n{mid}\n{key_id}\n{nonce}`，LF 分隔、末尾无换行
  - [x] SubTask 2.4: nonce：`NewNonce() (string, error)` 32 字节 CSPRNG → 标准 Base64；`HashNonce(nonce) string` 返回小写十六进制 SHA-256（用作 Redis key 片段）
  - [x] SubTask 2.5: 单元测试覆盖：激活码唯一性与熵、摘要稳定性、合法/非法公钥、正确/错误签名、payload 字节内容断言

- [x] Task 3: Repository 层 `modules/deviceidentity/repository/`
  - [x] SubTask 3.1: `Repository` 持有 `*gorm.DB`，提供 `Transaction(ctx, fn func(*Repository) error)`（基于 `db.Transaction`，回调内传入绑定 tx 的新实例）
  - [x] SubTask 3.2: 设备类型与 MID 序号：`FindDeviceType`、`NextMIDSequence(tx)` —— 用 `clause.Locking{Strength:"UPDATE"}` 锁定 `id=1`（仅 MySQL 生效），`>= 99999` 返回 `ErrMIDSequenceExhausted`，否则 `current_value+1` 并更新，返回序号
  - [x] SubTask 3.3: 激活码：`CreateActivationCodes`、`FindActivationCodeByHashForUpdate`（行锁）、`FindActivationCodeByID`、`ListActivationCodes`（按 `status` / `device_type` 过滤 + 分页）、`RevokeActivationCode`、`ConsumeActivationCode(id, mid, keyID)`（`WHERE id=? AND status=1`，校验 `RowsAffected==1`）
  - [x] SubTask 3.4: 凭证：`CreateCredential`、`FindCredentialByKeyID`、`ListCredentialsByMid`、`RevokeCredential`、`HasActiveCredential(mid)`
  - [x] SubTask 3.5: 指纹：`CreateFingerprint`、`ListFingerprintsByMid`
  - [x] SubTask 3.6: 设备主体：`FindDeviceByMid`（最小列）、`FindDeviceByID`、`CreateDevice`（显式填充 `wm_device` 全部 NOT NULL 列）、`UpdateDeviceStatus`
  - [x] SubTask 3.7: Repository 单元测试（`glebarez/sqlite` 内存库 + `AutoMigrate`）

- [x] Task 4: 激活码服务与管理端接口（平台端）
  - [x] SubTask 4.1: `service/activation_code_service.go`：`Generate`（校验 `device_type` 存在、`quantity>0`、`expires_at` 必须晚于当前时间；预绑定 `mid` 时校验设备存在且类型一致）、`List`、`Get`、`Revoke`
  - [x] SubTask 4.2: `handler/activation_code_handler.go`：错误映射 + 统一 `response.OK/Error/Fail`，详情/列表不返回明文
  - [x] SubTask 4.3: 审计日志：生成 / 撤销写结构化 zap 日志（不含明文激活码）

- [x] Task 5: 设备注册服务 `service/enrollment_service.go` + `handler/enrollment_handler.go`
  - [x] SubTask 5.1: 预校验：`public_key` 解析（失败 400）、`activation_code` 非空、`fingerprint` 非空
  - [x] SubTask 5.2: 事务内流程：锁激活码 → 校验存在/`status=1`/未过期 → 取 `type_code`（缺失即失败）→ 分支（预绑定校验 vs 分配新 MID）→ `CreateDevice`（未预绑定时）/ 复用设备（预绑定时）→ 生成 `key_id`（`github.com/google/uuid`）→ 保存凭证 → 保存指纹（`detail` 存 `device_info` JSON）→ 原子消费激活码
  - [x] SubTask 5.3: 哨兵错误设计：`ErrActivationCodeInvalid`（存在/状态/过期/类型/并发消费统一文案）、`ErrPreboundDeviceUnavailable`（不存在/类型不匹配/已有有效凭证）、`ErrInvalidPublicKey`、`ErrMIDSequenceExhausted`、`ErrServiceUnavailable`；Handler 映射为 400 / 400 / 400 / 409 / 503，错误文案不泄露设备归属
  - [x] SubTask 5.4: 注册成功/失败审计日志（不含公钥之外敏感材料）

- [x] Task 6: Redis ChallengeStore + 认证服务
  - [x] SubTask 6.1: `internal/redis/challenge_store.go`：`ChallengeStore` 包装 `*redis.Client`（nil 安全），key = `dms:device:auth:challenge:{sha256(nonce)}`，value = 固定结构 JSON（`mid` / `key_id` / `purpose`），`Save(ctx, nonceHash, ch, ttl)` 与 `Consume(ctx, nonceHash, ch)` 使用 `redis.NewScript` Lua 脚本：`GET` → 整串比对 → 不匹配返回 `-1` 不删除 → 匹配 `DEL` 返回 `1`；client 为 nil 时返回明确错误
  - [x] SubTask 6.2: `service/auth_service.go`：`CreateChallenge`（设备存在 + `active` + 凭证存在/属于该 MID/有效 → 生成 nonce → 写入 → 返回 `expires_in`）；`VerifyChallenge`（重复设备/凭证校验 → 构建 payload → 验签 → 消费 Challenge → 签发 Token）
  - [x] SubTask 6.3: JWT 签发：`Principal{ID: 数字设备ID, Type:"device", Audience: auth.AudienceDevice, ShopIDs:[shopID], Mid, KeyID}`，用 `SignAccessWithTTL(p, tokenTTL)`；返回值与旧 `TokenPair` 结构对齐（`access_token` / `token_type` / `expires_in`）
  - [x] SubTask 6.4: `handler/auth_handler.go`：`fail-closed` —— Redis 不可用 → 503；认证类失败统一 401 文案

- [x] Task 7: 平台端设备治理接口
  - [x] SubTask 7.1: `service/credential_service.go`：`ListCredentials(mid)`、`RevokeCredential(mid, keyID)`（校验凭证归属，幂等处理已吊销）、`ListFingerprints(mid)`、`DisableDevice(mid)`、`EnableDevice(mid)`
  - [x] SubTask 7.2: `handler/credential_handler.go`：凭证列表/吊销、指纹历史、设备启停；路由参数从 `c.Param("id")` 读取并作为 MID 使用（规避 gin wildcard 名称冲突）
  - [x] SubTask 7.3: 敏感操作审计日志（凭证吊销、设备启停）

- [x] Task 8: 接线（配置 / JWT 扩展 / 路由）
  - [x] SubTask 8.1: `internal/auth/jwt.go`：`Principal` 增加 `Mid`/`KeyID`（`omitempty`）；新增 `SignAccessWithTTL`
  - [x] SubTask 8.2: `internal/config/config.go`：新增 `DeviceAuthOptions{ChallengeTTL, TokenTTL}` + `setDefaults`（`60s` / `1h`）+ `Validate`（`token_ttl<=0` 或 `challenge_ttl<=0` 报错）；同步 `configs/config.sample.yaml`
  - [x] SubTask 8.3: `modules/deviceidentity/routes.go`：`RegisterDeviceRoutes(parent, Options)`（`/enroll`、`/auth/challenge`、`/auth/verify`，免认证）与 `RegisterPlatformRoutes(parent, Options)`（9 个管理接口）；`Options` 聚合 `DB/JWT/Redis/Logger/ChallengeTTL/TokenTTL`
  - [x] SubTask 8.4: `api/device/v1/routes.go` 注册设备端新接口（使用独立 `parent.Group("/auth")`，避免被 `deviceauth` 的 `Use` 影响）；`api/platform/v1/routes.go` 注册管理端接口
  - [x] SubTask 8.5: `internal/bootstrap/routes.go` 同步更新两处 `RegisterRoutes` 调用，传入 `deps.Redis`、`deps.Logger`、`deps.Cfg.DeviceAuth`

- [x] Task 9: 测试
  - [x] SubTask 9.1: 引入 `github.com/alicebob/miniredis/v2`（test-only），覆盖 ChallengeStore：写入+TTL、正确消费一次、重复消费失败、`mid`/`key_id` 不匹配不删除、过期、nil client fail-closed
  - [x] SubTask 9.2: 激活码测试：批量不重复、摘要正确、已使用/已撤销/过期均失败、错误激活码失败、跨设备类型不可冒用
  - [x] SubTask 9.3: MID 测试：`SJK6xxxxx` / `PTJ6xxxxx` 前缀、跨类型全局递增、左侧补零、`99999` 拒绝、预绑定不消耗序号
  - [x] SubTask 9.4: Ed25519 / 认证测试：正确签名成功、错误私钥失败、payload 被篡改失败、`key_id` 与 MID 不匹配失败、已吊销凭证失败、禁用设备失败
  - [x] SubTask 9.5: JWT 测试：Claims 正确（`aud`/`type`/`mid`/`key_id`/`exp`）、设备 Token 访问平台 audience 返回 403 语义、平台 Token 访问设备 audience 返回 403 语义
  - [x] SubTask 9.6: 并发测试：同一激活码并发注册仅一次成功、并发注册 MID 不重复

- [x] Task 10: 构建与全量验证
  - [x] SubTask 10.1: `go build ./...` 通过
  - [x] SubTask 10.2: `go vet ./...` 通过；新增文件 `gofmt -l` 无输出
  - [x] SubTask 10.3: `go test ./...` 全绿（原有测试不回归）

# 实施记录（与 spec 的偏差 / 补充）

1. **修复 JWT `exp` 解析缺陷**：`Principal.ExpiresAt` 是 `time.Time`，序列化后 `exp` 为 RFC3339 字符串，而 `Manager.Verify` 原先把 `exp` 直接反序列化为 `int64`，导致任何 Token 校验都会返回 `ErrTokenMalformed`（既有链路同样受影响）。已在 `Verify` 中新增 `parseExpClaim`，同时兼容 Unix 秒与 RFC3339 字符串，Token 格式不变。
2. **索引命名按表加前缀**（`idx_activation_code_mid` / `idx_credential_mid` / `idx_fingerprint_mid` 等）：MySQL 索引名是表级作用域，但 sqlite 是库级作用域，统一加前缀后单测 `AutoMigrate` 不再冲突，语义不变。
3. **`NextMIDSequence` 在 sqlite 下不加行锁**：`clause.Locking` 只在 MySQL dialector 下生效；单测通过 `MaxOpenConns(1)` 串行化验证并发语义。
4. **`device_auth` 未出现在 `configs/config.sample.yaml` 的 jwt 段附近**，而是独立成段，与 `config.DeviceAuthOptions` 的 `mapstructure:"device_auth"` 对应。
