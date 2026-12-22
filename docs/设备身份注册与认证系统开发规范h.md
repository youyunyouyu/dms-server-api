# 设备身份注册与认证系统开发规范

## 1. 项目目标

为 DMS 设备管理平台建立一套安全、可扩展的设备身份注册与认证体系。

本方案采用：

- 一次性设备激活码：控制设备注册资格。
- 设备类型编码：决定 MID 的类型前缀。
- 全局递增序号：统一生成设备 MID。
- Ed25519 非对称密钥：证明设备身份。
- Redis Challenge：实现短期挑战应答和防重放。
- JWT：签发设备访问令牌。

核心原则：

1. 只有持有有效激活码的设备才能完成首次注册。
2. 设备自行生成密钥对，私钥始终保存在设备端。
3. 平台通过公钥验证设备身份。
4. 设备指纹只用于辅助识别，不能作为认证凭证。
5. 所有设备类型共用一个全局 MID 序号。
6. 设备认证体系与商家、平台管理员认证体系相互隔离。

***

# 2. 核心概念

| 名称               | 说明                              |
| :--------------- | :------------------------------ |
| mid              | 平台生成的设备唯一 ID                    |
| device\_type     | 设备类型标识，例如 mobile\_case\_machine |
| type\_code       | 设备类型编码，例如 SJK                   |
| fingerprint      | 设备指纹，用于辅助识别设备                   |
| key\_id          | 平台生成的设备密钥唯一编号                   |
| activation\_code | 一次性设备激活码                        |
| public\_key      | Ed25519 公钥，平台保存                 |
| private\_key     | Ed25519 私钥，设备本地保存               |
| challenge        | 服务端生成的一次性随机挑战                   |
| access\_token    | 认证成功后签发的 JWT                    |

特别说明：

- `mid` 是设备在平台中的唯一身份标识。
- `key_id` 用于定位设备的公钥凭证，不是密钥本身。
- `fingerprint` 不能代替激活码或密钥认证。
- `activation_code` 只用于首次注册，不能作为日常 API 认证凭证。

***

# 3. 设备类型与 MID 生成规则

## 3.1 设备类型编码

设备类型需要维护一个稳定的 `type_code`。

示例：

| device\_type          | 设备名称 | type\_code |
| :-------------------- | :--- | :--------- |
| mobile\_case\_machine | 手机壳机 | SJK        |
| puzzle\_machine       | 拼图机  | PTJ        |

规则：

1. `type_code` 使用设备类型中文名称的拼音首字母大写。
2. 编码由平台维护，不允许设备客户端自行提交并决定。
3. 每种设备类型的 `type_code` 必须唯一。
4. 设备类型创建后，原则上不允许修改 `type_code`。
5. 新增设备类型时，管理员需要检查编码是否与已有类型冲突。
6. 优先复用项目现有设备类型表，不要重复创建设备类型表。

如果现有设备类型表尚无编码字段，应增加：

```
ALTER TABLE wm_device_type
ADD COLUMN type_code varchar(10) NOT NULL DEFAULT '' COMMENT '设备类型编码',
ADD UNIQUE KEY uk_type_code (type_code);
```

以上表名仅为示例，实际开发必须先检查项目已有表结构，再确定迁移 SQL。

## 3.2 MID 格式

统一格式：

```
{type_code} + 6 + {5位全局递增序号}
```

例如：

```
{
  "mid": "SJK600548",
  "key_id": "uuid"
}
```

解释：

- `SJK`：手机壳机类型编码。
- `PTJ`：拼图机类型编码。
- `6`：固定标识位。
- `00001`：全局递增序号。

## 3.3 全局递增序号

**所有设备类型共用同一个全局递增序号，不允许按设备类型分别维护。**

例如：

| 注册顺序 | 设备类型 | type\_code | MID       |
| :--- | :--- | :--------- | :-------- |
| 1    | 手机壳机 | SJK        | SJK600001 |
| 2    | 拼图机  | PTJ        | PTJ600002 |
| 3    | 手机壳机 | SJK        | SJK600003 |
| 4    | 拼图机  | PTJ        | PTJ600004 |

即使不同设备类型的前缀不同，数字部分也必须全局唯一、严格递增。

## 3.4 全局序号表

新增：

`wm_device_mid_sequence`

```
CREATE TABLE `wm_device_mid_sequence` (
    `id` bigint unsigned NOT NULL,
    `current_value` int unsigned NOT NULL DEFAULT 0 COMMENT '全局当前序号',
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_unicode_ci
COMMENT='设备MID全局递增序号表';
```

初始化：

```
INSERT INTO wm_device_mid_sequence (id, current_value)
VALUES (1, 0);
```

约束：

- 全局序号表只允许存在一条有效记录，固定使用 `id=1`。
- 序号从 `00001` 开始。
- 最大值为 `99999`。
- 达到上限后必须拒绝分配，不允许溢出或循环。
- 已成功分配的序号永不回收。
- 设备注销、删除、禁用均不能回收序号。
- 预绑定 MID 不消耗新序号。

## 3.5 MID 分配逻辑

设备注册时，在 MySQL 事务中执行：

1. 锁定全局序号记录：

```
SELECT current_value
FROM wm_device_mid_sequence
WHERE id = 1
FOR UPDATE;
```

2. 判断当前值是否达到 `99999`。
3. 当前值加一。
4. 更新序号记录。
5. 根据激活码关联的设备类型获取 `type_code`。
6. 生成 MID：

```
mid := fmt.Sprintf("%s6%05d", typeCode, nextValue)
```

7. 在同一事务内创建设备主体、保存设备凭证、保存指纹、消费激活码。
8. 事务提交成功后，才能向设备返回注册成功结果。

禁止：

- 使用 `SELECT MAX(mid)+1` 生成序号。
- 使用 Redis INCR 生成 MID。
- 按设备类型分别维护序号。
- 在事务提交之前向外部暴露尚未提交的 MID。

并发注册必须通过 MySQL 行锁保证全局序号不会重复。

## 3.6 历史 MID 初始化

正式启用新规则前，必须扫描历史设备 MID。

初始化规则：

1. 识别符合新格式的 MID。
2. 提取数字部分。
3. 计算历史最大有效序号。
4. 将全局序号表的 `current_value` 初始化为不小于该最大值的数字。
5. 如果已经存在序号记录，不能将其覆盖为更小的数字。
6. 初始化脚本必须支持重复执行。

如果历史 MID 存在无法识别或冲突的情况，应先输出异常清单，由管理员处理，不能直接覆盖历史 MID。

***

# 4. 设备激活码系统

## 4.1 激活码的作用

激活码用于控制设备首次注册资格。

设备即使可以自行生成 Ed25519 密钥对，也不能在没有有效激活码的情况下注册到平台。

激活码必须满足：

- 高随机性。
- 一次性使用。
- 有效期限制。
- 可指定设备类型。
- 支持预绑定设备 MID。
- 支持管理员撤销。
- 防止并发重复消费。

## 4.2 激活码生成规则

由平台管理员在管理后台生成激活码。

生成时必须指定：

- 设备类型 `device_type`
- 生成数量 `quantity`
- 有效期 `expires_at`
- 可选预绑定 MID `mid`

示例：

```
{
  "device_type": "mobile_case_machine",
  "mid": null,
  "quantity": 100,
  "expires_at": "2027-01-01 00:00:00"
}
```

激活码生成规则：

1. 使用密码学安全随机数生成器。
2. 随机熵至少 128 bit。
3. 激活码不能使用简单自增数字。
4. 每个激活码必须唯一。
5. 数据库同时保存激活码的 SHA-256 摘要与明文（`code_hash` / `code_plain`）。
6. 明文激活码在生成响应中返回，并可通过列表、详情接口随时回查。
7. `code_hash` 仅用于注册时的索引与唯一性校验，不对外暴露。
8. 列表、详情接口返回完整明文激活码，需由平台端鉴权保护，禁止对未授权角色开放。

建议使用 Go：

```
crypto/rand
crypto/sha256
encoding/hex
```

激活码可以使用 Base32 或其他适合人工输入的编码格式，但必须保证足够的随机熵。

## 4.3 激活码与 MID 的关系

激活码分为两种类型。

### A. 未预绑定 MID

生成激活码时：

```
{
  "device_type": "mobile_case_machine",
  "mid": null
}
```

注册时：

1. 根据激活码获取设备类型。
2. 从设备类型表获取 `type_code`。
3. 从全局序号表分配下一个数字。
4. 生成新的 MID。
5. 创建设备主体。
6. 绑定设备凭证和指纹。
7. 消费激活码。

例如：

```
激活码设备类型：mobile_case_machine
type_code：SJK
全局序号：000548
最终 MID：SJK600548
```

设备客户端不需要提前知道 MID。

### B. 预绑定 MID

生成激活码时：

```
{
  "device_type": "mobile_case_machine",
  "mid": "SJK600548"
}
```

注册时：

1. 验证激活码有效。
2. 验证激活码关联的 MID 存在。
3. 验证 MID 对应设备类型与激活码的 `device_type` 一致。
4. 验证设备当前允许注册或绑定凭证。
5. 使用已有 MID，不生成新 MID。
6. 不消耗全局递增序号。
7. 保存设备凭证和指纹。
8. 消费激活码。

预绑定 MID 必须来自平台已有设备记录，不能通过激活码直接创建任意 MID。

## 4.4 激活码数据表

新增：

`wm_device_activation_code`

建议结构：

```
CREATE TABLE `wm_device_activation_code` (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `code_hash` char(64) NOT NULL COMMENT '激活码SHA-256摘要',
    `code_plain` varchar(64) NOT NULL DEFAULT '' COMMENT '激活码明文（可回查）',
    `device_type` varchar(50) NOT NULL COMMENT '设备类型',
    `mid` varchar(32) DEFAULT NULL COMMENT '预绑定设备MID',
    `status` tinyint unsigned NOT NULL DEFAULT 1 COMMENT '1待使用 2已使用 3已撤销 4已过期',
    `expires_at` datetime NOT NULL COMMENT '过期时间',
    `used_at` datetime DEFAULT NULL COMMENT '使用时间',
    `used_mid` varchar(32) DEFAULT NULL COMMENT '实际注册设备MID',
    `used_key_id` varchar(64) DEFAULT NULL COMMENT '使用时创建的密钥编号',
    `created_by` bigint unsigned DEFAULT NULL COMMENT '创建人',
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_code_hash` (`code_hash`),
    KEY `idx_device_type` (`device_type`),
    KEY `idx_mid` (`mid`),
    KEY `idx_status_expires` (`status`, `expires_at`)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_unicode_ci
COMMENT='设备一次性激活码';
```

注意：

- `code_hash` 是明文激活码的 SHA-256 摘要，注册时按它索引与校验唯一性。
- `code_plain` 保存激活码明文，供平台端列表 / 详情随时回查；本次改造前生成的历史数据为空串。
- `device_type` 必须关联项目已有设备类型。
- `mid` 为空代表未预绑定。
- `used_mid` 记录实际注册成功的 MID。
- `status` 以数据库状态和有效期共同判断。
- 过期激活码不能使用。
- 已使用、已撤销的激活码不能再次使用。

## 4.5 激活码并发消费

必须保证一个激活码只能成功注册一次。

注册事务中使用行锁：

```
SELECT *
FROM wm_device_activation_code
WHERE code_hash = ?
FOR UPDATE;
```

检查：

- 激活码是否存在。
- 状态是否为待使用。
- 是否已过期。
- 设备类型是否有效。
- 如果预绑定 MID，检查设备是否符合绑定条件。

注册成功时更新：

```
UPDATE wm_device_activation_code
SET status = 2,
    used_at = NOW(),
    used_mid = ?,
    used_key_id = ?
WHERE id = ? AND status = 1;
```

必须检查更新影响行数为 1。

激活码消费、全局序号分配、设备主体创建、凭证保存、指纹保存必须处于同一个 MySQL 事务中。

任何一步失败，整个事务回滚。

如果事务回滚，激活码仍可使用，未成功提交的序号也不会被视为已经成功分配。

***

# 5. 设备密钥系统

## 5.1 密钥生成

设备首次启动时，在本地生成 Ed25519 密钥对。

使用 Go：

```
publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
```

密钥保存规则：

| 密钥          | 保存位置  |
| :---------- | :---- |
| Private Key | 设备本地  |
| Public Key  | 平台数据库 |

私钥不能上传平台。

Windows 设备优先使用 DPAPI 加密保存私钥，未来可扩展 TPM。

设备必须确保：

- 私钥文件或密钥存储权限受保护。
- 私钥不写入普通日志。
- 私钥不通过 HTTP 上传。
- 私钥不通过普通配置文件明文保存。

## 5.2 key\_id

平台在设备注册时生成 `key_id`。

建议使用 UUID 或足够随机的唯一标识。

一个 MID 可以关联多个 key\_id，以支持：

- 密钥轮换。
- 多密钥管理。
- 密钥吊销。
- 历史认证追踪。

***

# 6. 设备注册流程

## 6.1 完整注册流程

```
设备首次启动
    |
    v
本地生成 Ed25519 密钥对
    |
    v
安全保存 Private Key
    |
    v
设备获取激活码
    |
    v
提交激活码、公钥、指纹、设备信息
    |
    v
平台计算激活码 SHA-256
    |
    v
开启 MySQL 事务
    |
    v
锁定并验证激活码
    |
    v
判断是否预绑定 MID
    |
    +---- 已预绑定 ----> 验证现有设备及类型
    |
    +---- 未预绑定 ----> 锁定全局序号并生成 MID
    |
    v
生成 key_id
    |
    v
创建或绑定设备凭证
    |
    v
保存设备指纹
    |
    v
原子消费激活码
    |
    v
提交 MySQL 事务
    |
    v
返回 MID、key_id、设备类型
    |
    v
进入 Challenge-Response 认证
```

## 6.2 注册请求

`POST /device/v1/enroll`

请求示例：

```
{
  "activation_code": "设备激活码明文",
  "public_key": "Base64编码的Ed25519公钥",
  "fingerprint": "SHA256设备指纹",
  "fingerprint_type": "windows",
  "device_info": {
    "os": "Windows",
    "version": "1.0.0",
    "serial_number": "DEVICE-SERIAL"
  }
}
```

说明：

- 客户端不负责决定最终 MID。
- 客户端不能通过请求修改激活码绑定的设备类型。
- 如果客户端提供 `device_type`，仅用于一致性校验，不能覆盖激活码记录。
- 公钥必须是合法的 Ed25519 公钥，解码后的长度必须符合标准。
- 不接受客户端上传私钥。

## 6.3 注册响应

```
{
  "mid": "SJK600548",
  "key_id": "uuid",
  "device_type": "mobile_case_machine",
  "status": "registered"
}
```

注册接口不直接返回长期访问凭证，设备随后执行挑战应答认证。

## 6.4 注册异常处理

至少覆盖：

- 激活码不存在。
- 激活码错误。
- 激活码已使用。
- 激活码已撤销。
- 激活码已过期。
- 激活码设备类型无效。
- 预绑定 MID 不存在。
- 预绑定 MID 与设备类型不匹配。
- 设备不允许重新绑定凭证。
- 公钥格式错误。
- 激活码并发消费。
- 全局 MID 序号达到上限。
- 数据库事务失败。

错误响应不得泄露激活码是否属于某个特定设备的敏感信息。

***

# 7. 设备指纹系统

项目已有设备指纹表：

`wm_device_fingerprint`

现有结构以 `mid` 为主键、`fingerprint` 为唯一索引。

建议调整为支持同一设备保存多条指纹历史记录。

设计要求：

- 增加独立自增主键。
- `mid` 改为普通索引。
- `fingerprint` 改为普通索引，不再唯一。
- 同一设备指纹变化时新增记录。
- 保留历史指纹。
- 允许不同设备出现相同指纹，但可以记录异常并触发风险检测。

参考结构：

```
CREATE TABLE `wm_device_fingerprint` (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `mid` varchar(32) NOT NULL COMMENT '设备MID',
    `fingerprint` varchar(128) NOT NULL COMMENT '设备指纹',
    `type` varchar(30) NOT NULL DEFAULT '' COMMENT '指纹类型/来源',
    `detail` json DEFAULT NULL COMMENT '完整指纹原始信息JSON',
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_mid` (`mid`),
    KEY `idx_fingerprint` (`fingerprint`)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_unicode_ci
COMMENT='设备指纹历史表';
```

正式迁移前必须检查已有数据、外键及业务查询，避免直接删除原有唯一约束造成数据问题。

**重要：设备指纹仅用于辅助识别，不能作为设备身份认证依据。**

***

# 8. 设备凭证数据表

新增：

`wm_device_credential`

```
CREATE TABLE `wm_device_credential` (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `mid` varchar(32) NOT NULL COMMENT '设备MID',
    `key_id` varchar(64) NOT NULL COMMENT '密钥唯一编号',
    `algorithm` varchar(20) NOT NULL DEFAULT 'Ed25519' COMMENT '签名算法',
    `public_key` varchar(128) NOT NULL COMMENT 'Base64编码的公钥',
    `status` tinyint unsigned NOT NULL DEFAULT 1 COMMENT '1有效 2已吊销',
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_key_id` (`key_id`),
    KEY `idx_mid` (`mid`),
    KEY `idx_mid_status` (`mid`, `status`)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_unicode_ci
COMMENT='设备认证凭证表';
```

规则：

- 一个 MID 可以拥有多个 key\_id。
- 一个 key\_id 只能对应一个 MID。
- 公钥必须与 Ed25519 算法匹配。
- 已吊销的凭证不能再用于认证。
- 密钥轮换不能直接覆盖原有公钥，应创建新凭证。
- 保留旧凭证记录用于审计。

***

# 9. Challenge-Response 认证

## 9.1 认证目的

设备注册后，使用 Ed25519 挑战应答证明自己持有对应私钥。

不需要每次 API 请求都进行签名。

只在获取或更新 JWT 时执行挑战应答。

## 9.2 获取 Challenge

接口：

`POST /device/v1/auth/challenge`

请求：

```
{
  "mid": "SJK600548",
  "key_id": "uuid"
}
```

服务端：

1. 检查设备是否存在。
2. 检查设备是否处于 active 状态。
3. 检查 key\_id 是否存在。
4. 检查凭证是否属于当前 MID。
5. 检查凭证是否有效。
6. 使用 CSPRNG 生成至少 32 字节随机 nonce。
7. 使用 Base64 编码 nonce。
8. 将 Challenge 写入 Redis。
9. 返回 nonce 和过期时间。

响应：

```
{
  "nonce": "Base64随机挑战字符串",
  "expires_in": 60,
  "algorithm": "Ed25519"
}
```

## 9.3 Redis Challenge 设计

Key：

```
dms:device:auth:challenge:{nonce_hash}
```

其中：

```
nonce_hash = SHA256(nonce)
```

Value：

```
{
  "mid": "SJK600548",
  "key_id": "uuid",
  "purpose": "device_auth"
}
```

TTL：

```
60 seconds
```

要求：

- nonce 必须足够随机。
- Challenge 必须绑定 mid。
- Challenge 必须绑定 key\_id。
- Challenge 必须有过期时间。
- Challenge 必须只能成功消费一次。
- Redis 不可用时必须认证失败，不能绕过认证。

## 9.4 设备签名

设备使用本地私钥签名以下标准化字符串：

```
DMS-DEVICE-AUTH-V1
{mid}
{key_id}
{nonce}
```

要求：

- UTF-8 编码。
- 每一项之间使用 LF（`\n`）分隔。
- 最后一项后面不添加换行符。
- nonce 使用服务端返回的 Base64 字符串原样参与签名。
- 签名算法使用 Ed25519。

## 9.5 提交签名验证

接口：

`POST /device/v1/auth/verify`

请求：

```
{
  "mid": "SJK600548",
  "key_id": "uuid",
  "nonce": "Base64随机挑战字符串",
  "signature": "Base64编码的签名"
}
```

服务端执行：

1. 查询设备及凭证。
2. 检查设备 active 状态。
3. 检查凭证有效状态及归属。
4. 根据 key\_id 获取公钥。
5. 重新构建标准化签名内容。
6. 验证 Ed25519 签名。
7. 签名验证成功后，原子消费 Redis Challenge。
8. 检查 Challenge 中的 mid、key\_id、purpose 是否与请求一致。
9. 消费成功后签发 JWT。
10. 返回访问令牌。

**必须先验签，再消费 Challenge。**

错误签名不能提前消费合法 Challenge。

## 9.6 Challenge 原子消费

禁止使用普通的：

```
GET
DEL
```

因为并发请求可能同时读取到相同 Challenge。

推荐使用 Redis 6.2+ `GETDEL`，但由于还需要检查 Challenge 与请求绑定信息，建议使用 Lua 脚本原子完成：

1. 读取 Challenge。
2. 检查绑定的 mid。
3. 检查绑定的 key\_id。
4. 检查 purpose。
5. 校验通过后删除 Key。
6. 返回消费结果。

并发请求只能有一个消费成功。

如果 Challenge 不存在、过期或绑定不匹配，认证失败。

***

# 10. JWT 访问令牌

## 10.1 签发规则

Challenge 验证成功后签发 JWT。

默认有效期：

```
1小时
```

应支持配置。

建议 Claims：

```
{
  "sub": "SJK600548",
  "mid": "SJK600548",
  "key_id": "uuid",
  "type": "device",
  "iat": 1790000000,
  "exp": 1790003600,
  "jti": "unique-token-id"
}
```

## 10.2 Token 使用

设备后续访问 API：

```
Authorization: Bearer {access_token}
```

Token 过期后，重新执行 Challenge-Response。

## 10.3 设备状态与 Token

- 已禁用设备不能签发新 Token。
- 已吊销凭证不能签发新 Token。
- 设备被删除或禁用后，应根据业务安全要求使已有 Token 失效。
- 如果只做无状态 JWT 验证，已经签发的 Token 在过期前可能仍然有效。
- 如果需要立即失效，必须在认证中间件增加设备状态检查或 Token 撤销机制。

## 10.4 身份隔离

设备 Token、商家 Token、平台管理员 Token 必须相互隔离。

至少通过以下维度区分：

- Token 类型。
- 签名密钥或密钥用途。
- Claims。
- 中间件。
- 权限体系。

设备 Token 不能访问商家或平台管理员专属接口。

***

# 11. API 接口规划

## 11.1 设备端接口

| Method | URL                         | 说明             |
| :----- | :-------------------------- | :------------- |
| POST   | `/device/v1/enroll`         | 激活码注册设备        |
| POST   | `/device/v1/auth/challenge` | 获取认证 Challenge |
| POST   | `/device/v1/auth/verify`    | 提交签名并获取 JWT    |

## 11.2 平台管理端接口

激活码管理：

| Method | URL                                                | 说明      |
| :----- | :------------------------------------------------- | :------ |
| POST   | `/platform/v1/device-activation-codes`             | 批量生成激活码 |
| GET    | `/platform/v1/device-activation-codes`             | 激活码列表   |
| GET    | `/platform/v1/device-activation-codes/{id}`        | 激活码详情   |
| POST   | `/platform/v1/device-activation-codes/{id}/revoke` | 撤销激活码   |

设备凭证管理：

| Method | URL                                                      | 说明     |
| :----- | :------------------------------------------------------- | :----- |
| GET    | `/platform/v1/devices/{mid}/credentials`                 | 查询设备凭证 |
| POST   | `/platform/v1/devices/{mid}/credentials/{key_id}/revoke` | 吊销设备凭证 |

设备管理：

| Method | URL                                       | 说明       |
| :----- | :---------------------------------------- | :------- |
| GET    | `/platform/v1/devices/{mid}/fingerprints` | 查询设备指纹历史 |
| POST   | `/platform/v1/devices/{mid}/disable`      | 禁用设备     |
| POST   | `/platform/v1/devices/{mid}/enable`       | 启用设备     |

具体路由应遵循项目现有的 API 版本、统一响应、错误码和 RBAC 规范。

管理端所有激活码操作、凭证吊销、设备禁用等敏感操作必须经过权限校验并记录审计日志。

***

# 12. Go 项目代码结构

优先遵循 `dms-server-api` 现有 Modular 架构，不要为了本功能重构整个项目。

参考结构：

```
internal/
  device/
    handler/
      enrollment_handler.go
      auth_handler.go
      activation_code_handler.go
      credential_handler.go

    service/
      enrollment_service.go
      auth_service.go
      activation_code_service.go
      mid_generator.go
      credential_service.go

    repository/
      device_repository.go
      activation_code_repository.go
      credential_repository.go
      fingerprint_repository.go
      mid_sequence_repository.go

    model/
      activation_code.go
      credential.go
      fingerprint.go

    dto/
      enrollment.go
      auth.go
      activation_code.go

    crypto/
      ed25519.go
      activation_code.go
      fingerprint.go

  infrastructure/
    redis/
      challenge_store.go
```

实际目录应根据项目现有结构调整，避免重复建设 Redis、JWT、数据库等基础设施。

## 12.1 职责划分

Handler：

- 接收请求。
- 参数校验。
- 调用 Service。
- 返回统一响应。

Service：

- 组织注册流程。
- 验证激活码。
- 分配 MID。
- 保存凭证。
- 处理挑战应答。
- 签发 JWT。

Repository：

- 访问 MySQL。
- 管理事务。
- 查询设备、激活码、凭证和指纹。
- 管理全局 MID 序号。

ChallengeStore：

- Redis Challenge 写入。
- Challenge 原子消费。
- Challenge 过期管理。

Crypto：

- Ed25519 签名验证。
- 激活码随机生成。
- 激活码摘要计算。
- nonce 哈希计算。

## 12.2 推荐使用的 Go 标准库

```
crypto/ed25519
crypto/rand
crypto/sha256
encoding/base64
encoding/hex
fmt
```

优先复用项目已有的：

- MySQL 数据访问组件。
- Redis 客户端。
- JWT 组件。
- 统一响应结构。
- 日志组件。
- RBAC 权限组件。

不要重复实现已有基础设施。

***

# 13. 安全要求

## 13.1 激活码安全

- 激活码至少 128 bit 随机熵。
- 数据库只保存 SHA-256 摘要。
- 激活码只能消费一次。
- 必须有过期时间。
- 支持管理员撤销。
- 注册接口需要限流。
- 对连续错误激活码请求进行防暴力猜测处理。
- 不在日志中记录激活码明文。

## 13.2 密钥安全

- 私钥只保存在设备端。
- 平台只保存公钥。
- 不允许通过 API 获取设备私钥。
- 支持凭证轮换。
- 支持凭证吊销。
- 设备凭证与设备 MID 必须严格绑定。

## 13.3 Challenge 安全

- 至少 32 字节随机数。
- TTL 默认 60 秒。
- 绑定 mid、key\_id、purpose。
- 只能消费一次。
- 必须原子消费。
- 错误签名不能消费 Challenge。
- Redis 故障必须 fail-closed。

## 13.4 Token 安全

- Token 使用有效期限制。
- 设备 Token 与其他身份 Token 隔离。
- 设备禁用后不能继续签发 Token。
- 需要支持 Token 撤销或状态检查策略。

## 13.5 审计安全

记录：

- 激活码生成、撤销、使用。
- 设备注册成功或失败。
- 设备认证成功或失败。
- 凭证创建、轮换、吊销。
- 设备启用、禁用。
- 设备指纹变化。

禁止记录：

- 设备私钥。
- 激活码明文。
- JWT 完整内容。
- 完整签名材料中的敏感信息（按需记录摘要或请求 ID）。

***

# 14. 测试要求

## 14.1 激活码测试

- 正常生成激活码。
- 批量生成时不重复。
- 激活码摘要验证正确。
- 错误激活码注册失败。
- 已使用激活码不能重复注册。
- 已撤销激活码不能注册。
- 过期激活码不能注册。
- 并发使用同一个激活码只能成功一次。
- 不同设备类型的激活码不能互相冒用。

## 14.2 MID 测试

- 手机壳机生成 `SJK6xxxxx`。
- 拼图机生成 `PTJ6xxxxx`。
- 不同设备类型共用全局序号。
- 并发注册 MID 不重复。
- 数字部分始终全局递增。
- 序号不足 5 位时左侧补零。
- 达到 `99999` 后拒绝生成。
- 已成功分配的序号不回收。
- 设备注销不回收序号。
- 预绑定 MID 不消耗新序号。
- 历史 MID 初始化不会产生冲突。
- 注册事务回滚后不产生已提交的设备记录。
- 多实例并发注册时序号仍然唯一。

## 14.3 Ed25519 测试

- 正常公钥注册成功。
- 非法公钥注册失败。
- 正确私钥签名验证成功。
- 错误私钥签名验证失败。
- 签名内容被篡改后验证失败。
- key\_id 与 MID 不匹配时验证失败。
- 已吊销凭证认证失败。
- 已禁用设备认证失败。

## 14.4 Redis Challenge 测试

- Challenge 正常生成。
- Challenge 正常过期。
- Challenge 不能重复消费。
- 错误签名不消费 Challenge。
- Challenge 与 MID 不匹配时失败。
- Challenge 与 key\_id 不匹配时失败。
- 并发消费同一个 Challenge 只能成功一次。
- Redis 不可用时认证失败。

## 14.5 JWT 测试

- 认证成功签发 JWT。
- JWT Claims 正确。
- JWT 过期后访问失败。
- 设备 Token 不能访问管理员接口。
- 管理员 Token 不能冒充设备 Token。
- 设备禁用后的 Token 按既定失效策略处理。

***

# 15. 数据库迁移与实施顺序

建议按以下顺序开发，避免一次性改动过多。

### 第一阶段：数据库基础

1. 检查现有设备主体表。
2. 检查现有设备类型表。
3. 为设备类型增加 `type_code`（如果尚不存在）。
4. 创建 `wm_device_mid_sequence`。
5. 初始化全局 MID 序号。
6. 创建 `wm_device_activation_code`。
7. 创建 `wm_device_credential`。
8. 调整 `wm_device_fingerprint`，支持历史记录。

### 第二阶段：激活码与 MID

1. 开发激活码生成。
2. 开发激活码列表和撤销。
3. 开发激活码校验。
4. 开发全局 MID 生成器。
5. 实现预绑定 MID。
6. 实现注册事务。
7. 完成激活码并发消费测试。
8. 完成 MID 并发生成测试。

### 第三阶段：设备注册

1. 设备端生成 Ed25519 密钥对。
2. 实现公钥注册。
3. 实现凭证保存。
4. 实现指纹保存。
5. 实现注册成功响应。
6. 验证私钥没有上传。

### 第四阶段：认证系统

1. 实现 Challenge 生成。
2. 实现 Redis ChallengeStore。
3. 实现 Ed25519 签名验证。
4. 实现 Challenge 原子消费。
5. 实现 JWT 签发。
6. 实现设备认证中间件。
7. 完成认证安全测试。

### 第五阶段：管理端

1. 激活码管理页面。
2. 激活码批量生成。
3. 激活码状态和使用记录。
4. 设备凭证管理。
5. 凭证吊销。
6. 设备指纹历史。
7. 设备禁用和启用。
8. 权限与审计日志。

***

# 16. 开发约束与验收标准

开发前必须先检查现有项目：

- 设备主体表及其字段。
- 设备类型表及其字段。
- 现有设备注册流程。
- Redis 初始化与封装。
- JWT 实现。
- 数据库事务封装。
- API 路由组织方式。
- 统一响应和错误码。
- RBAC 权限结构。

不允许未经检查直接创建重复的设备主体表或设备类型表。

必须保证：

1. 激活码是设备首次注册的必要条件。
2. 所有设备类型共用一个全局 MID 递增序号。
3. MID 由平台生成，客户端不能指定。
4. 预绑定设备不分配新 MID。
5. 设备私钥始终留在设备端。
6. 平台通过 Ed25519 公钥验证设备身份。
7. Challenge 使用 Redis 并保证原子消费。
8. 认证成功后签发设备专用 JWT。
9. 设备、凭证和激活码状态都必须经过服务端验证。
10. 不破坏现有商家及平台管理员认证体系。

**最终验收条件：**

使用两种不同设备类型的激活码，连续并发注册多台设备，最终 MID 的类型前缀正确，数字部分全局唯一且递增；激活码只能使用一次；设备私钥没有上传；设备能够通过 Challenge-Response 获取 JWT，并使用 JWT 正常访问设备 API。
