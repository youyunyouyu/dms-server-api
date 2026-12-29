# 彩云卷第三方设备接入 Spec

## Why

本地商家需要把彩云卷（第三方自动售货机厂商）的设备纳入统一设备管理后台，与自有设备同屏管理，但业务操作仍走厂商 Open API。当前仓库只做了自有设备链路（设备身份注册 / 心跳 / 配置），没有任何第三方接入能力。

## What Changes

- 新增第三方接入数据层：1 张商家主档 `wm_merchant` + 12 张 `wm_integration_*` 表 + 2 张现有表改造（`wm_device_box` / `wm_device_cmd_log`）。
- 新增厂商 Provider 抽象与彩云卷适配器（`integrations/device/caiyunjun`），封装 token 获取/刷新/撤销、机器、货道、参数、商品、订单、收入、故障、出货 API。
- 新增第三方账号绑定/解绑接口（商家端），AppSecret 使用 AES-256-GCM 加密落库，token 存 Redis 并加分布式锁防并发刷新。
- 新增异步同步任务：复用项目自有 `internal/worker` + MySQL 调度表 + Redis 锁（**不引入 Asynq**，仓库当前无此依赖）。
- 新增商家端统一设备查询 API（列表、详情、货道、参数、商品、订单、收入、故障、操作记录），全部读本地库。
- 新增设备远程操作 API（货道批量修改、补满库存、电机测试、参数修改、出货）与出货回调接收端点，命令落 `wm_device_cmd_log` 并记录状态变更事件。
- **BREAKING**：`wm_device` 新增一种设备类型 `caiyunjuan`，第三方设备写入该表（`device_mac` / `device_password_hash` 置空串、`shop_id = 0`）；`wm_device_box` 新增 12 列承载第三方货道字段；`wm_device_cmd_log` 新增 `request_id` 列与唯一索引。

## Impact

- Affected specs: 设备身份注册与认证（`add-device-identity-enrollment`）、API 四端架构规范、merchant 端 RBAC。
- Affected code: `migrations/`、`modules/integration/`（新）、`modules/device/`、`integrations/device/`（新）、`api/merchant/v1/devices/`（新）、`api/merchant/v1/integration-accounts/`（新）、`api/callback/v1/output/`（新）、`internal/worker`、`internal/bootstrap/routes.go`、`internal/config`。
- 已核实的环境事实（决定了上面的取舍）：

| 事实 | 结论 |
| --- | --- |
| `go.mod` 无 asynq / nats / centrifugo | 任务书「现有 Redis + Asynq」「现有 Centrifugo/NATS」不成立，改用 `internal/worker` |
| 真实库 `wm_dms` 有 20 张表，无商家表 / 商品表 / 订单表 / 收入表 | 商品、订单、收入只能新建表 |
| `wm_shop` 只有 `parent_id` / `user_id`，无商家主档表 | 新建 `wm_merchant` 作为商家主档，`merchant_id` 取其 `id` |
| 现有库 0 个外键约束 | 新增表同样不建外键，仅建索引 |
| `wm_device_box` 0 行，缺 price/cost/remainder/maxSize/title/imgUrl/sort/is_bad 等业务字段，另有 3 个语义不符的 NOT NULL 列 | **复用并加 12 列**（已确认决策 4） |
| `wm_device_cmd_log` 0 行，无 request_id 列 | 复用并加列 |
| 厂商出货回调报文：`{action:"putout_r", requestId, machineNum, box_s:[], box_f:[]}`，无签名字段 | 幂等靠 `(provider, request_id, action, machine_num)` 唯一键 |

## 数据库设计（阶段一交付物 · 待审核）

### 1. 复用分析结论

| 任务书要求 | 结论 | 理由 |
| --- | --- | --- |
| `device_boxes`（仅当不能复用） | **复用** `wm_device_box`，新增 12 列 | 已确认决策：强制复用现有表。代价是自有设备的格子语义（`template_id` / `row_position` / `col_position` / `product_id` / `spec_id`）与第三方货道混在一张表，第三方数据这 5 列恒为 0 |
| `device_parameters`（仅当不能复用） | **新建** `wm_integration_device_args` | 现有 `wm_device_config` 是自有设备 H5 展示配置（固定列），彩云卷参数是「类型分组 + 动态 fieldname/fieldvalue」，结构完全不同 |
| `device_commands`（优先复用） | **复用** `wm_device_cmd_log`，加 `request_id` | 现有表的 `action` / `request_params` / `status` / `result_payload` / `error_message` 已覆盖命令语义 |
| `integration_faults` | **新建** | `wm_device_error_log` 无 `box_num`、无厂商 fault id、无英文描述，无法形成去重唯一键 |
| `integration_orders` / `_order_items` / `integration_products` / `integration_incomes` | **新建** | 库中无对应表 |
| `devices` / `shops` / `merchants` | `wm_device` / `wm_shop` **复用**；商家主档 **新建** `wm_merchant` | `wm_device` 作为唯一设备主档；真实库无商家表，按已确认决策 3 新建 `wm_merchant` 作为商家主档，`merchant_id` 取其 `id` |

### 2. 现有表改造

```sql
-- 000005：设备类型种子（幂等）
INSERT INTO wm_device_type (device_type, name, type_code) VALUES ('caiyunjuan', '彩云卷设备', 'CYJ')
  ON DUPLICATE KEY UPDATE name = VALUES(name);

-- 000006：命令表加 request_id（出货请求与回调的关联键）
ALTER TABLE wm_device_cmd_log
  ADD COLUMN request_id VARCHAR(64) NULL COMMENT '厂商 requestId；本系统生成，回调据此关联' AFTER device_id,
  ADD UNIQUE KEY uk_request_id (request_id);

-- 000006：货道表加第三方货道字段（自有设备全部走默认值，不受影响）
-- 风险修正 1：原 uk_device_box_num(device_id, box_number) 降级为普通索引，避免厂商同设备重号货道插入失败；
--             唯一性改由 uk_device_box_id(device_id, box_id) 承担，box_id 可空使自有设备（NULL）不受约束。
ALTER TABLE wm_device_box
  DROP INDEX uk_device_box_num,
  ADD INDEX idx_device_box_num (device_id, box_number),
  ADD COLUMN box_id BIGINT UNSIGNED NULL DEFAULT NULL COMMENT '厂商货道ID，批量更新定位键；自有设备为 NULL' AFTER box_number,
  ADD COLUMN title VARCHAR(128) NOT NULL DEFAULT '' AFTER box_id,
  ADD COLUMN img_url VARCHAR(500) NOT NULL DEFAULT '' AFTER title,
  ADD COLUMN price DECIMAL(10,2) NOT NULL DEFAULT 0 AFTER img_url,
  ADD COLUMN cost DECIMAL(10,2) NOT NULL DEFAULT 0 AFTER price,
  ADD COLUMN remainder INT NOT NULL DEFAULT 0 AFTER cost,
  ADD COLUMN max_size INT NOT NULL DEFAULT 0 AFTER remainder,
  ADD COLUMN sort INT NOT NULL DEFAULT 0 AFTER max_size,
  ADD COLUMN is_bad TINYINT NOT NULL DEFAULT 0 COMMENT '1 正常，0 故障（厂商 isBad 语义）' AFTER sort,
  ADD COLUMN box_status TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用（厂商 status）' AFTER is_bad,
  ADD COLUMN last_synced_at DATETIME NULL AFTER box_status,
  ADD COLUMN provider_raw_data JSON NULL AFTER last_synced_at,
  ADD UNIQUE KEY uk_device_box_id (device_id, box_id);
```

`uk_device_box_num` 降级后，自有设备的 `box_number` 去重改由应用层保证（该表当前 0 行，自有设备链路尚未上线）。

货道字段映射：

| `wm_device_box` 列 | 来源 | 说明 |
| --- | --- | --- |
| `shop_id` / `device_id` | 本地映射 | 取 `wm_device.shop_id`（第三方设备为 0）与 `wm_device.id` |
| `box_number` | 厂商 `boxNum` | 改用普通索引 `idx_device_box_num`（风险修正 1：允许重号） |
| `box_id` | 厂商 `boxId` | 新增、可空；自有设备为 `NULL`；`uk_device_box_id` 用于同步 upsert |
| `template_id` / `row_position` / `col_position` / `product_id` / `spec_id` | 恒 `0` | 厂商无模板与行列概念，且本地无商品体系 |
| 其余新增列 | 厂商同名字段 | 见上面 ALTER |

不写 `wm_device_box_goods`：第三方商品只以 `title` / `img_url` / `price` 冗余在货道上，不映射本地商品（任务书 §13）。

第三方设备写 `wm_device` 的字段映射（不新增列，全部用现有列）：

| `wm_device` 列 | 取值 |
| --- | --- |
| `shop_id` | `0`（非门店直挂；归属由 `wm_integration_device_mappings.account_id` 决定） |
| `mid` | 复用 `wm_device_mid_sequence` 全局序列生成，与自有设备同一套 |
| `device_name` | 厂商 `addressName`，为空则用 `machineNum` |
| `device_type` | `caiyunjuan` |
| `device_mac` / `device_password_hash` | `''`（NOT NULL 允许空串；第三方设备不参与自有设备认证） |
| `online_status` | 厂商 `status`：0 → `offline`，1 → `online` |
| `status` | `active`，同步异常不改变设备状态 |
| 其余 NOT NULL 字符串 | `''`；数值列 `0` |
| `deleted_at` | `0`；账号解绑不清空设备档案（任务书 §2.8） |

### 3. 新建表（13 张：1 张 `wm_merchant` + 12 张 `wm_integration_*`，utf8mb4_unicode_ci / InnoDB，无外键）

```sql
-- 商家主档（已确认决策 3：merchant_id 取本表 id）
CREATE TABLE IF NOT EXISTS `wm_merchant` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name` VARCHAR(200) NOT NULL,
  `code` VARCHAR(64) NULL DEFAULT NULL COMMENT '商家编码，唯一；未编码时为 NULL（风险修正 2：避免多个空串撞唯一键）',
  `contact_name` VARCHAR(100) NOT NULL DEFAULT '',
  `contact_phone` VARCHAR(50) NOT NULL DEFAULT '',
  `contact_email` VARCHAR(200) NOT NULL DEFAULT '',
  `address` VARCHAR(500) NOT NULL DEFAULT '',
  `status` VARCHAR(20) NOT NULL DEFAULT 'active' COMMENT 'active/disabled',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`, `deleted_at`),
  KEY `idx_status_deleted` (`status`, `deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商家主档';

-- 厂商注册
CREATE TABLE IF NOT EXISTS `wm_integration_providers` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `provider_code` VARCHAR(32) NOT NULL COMMENT '厂商编码：caiyunjuan',
  `provider_name` VARCHAR(64) NOT NULL,
  `status` VARCHAR(20) NOT NULL DEFAULT 'active',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_code` (`provider_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方厂商注册';

-- 账号绑定
CREATE TABLE IF NOT EXISTS `wm_integration_accounts` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `provider_id` BIGINT UNSIGNED NOT NULL,
  `merchant_id` BIGINT UNSIGNED NOT NULL COMMENT '→ wm_merchant.id',
  `account_id` BIGINT UNSIGNED NOT NULL COMMENT '厂商 accountId（profile.id）',
  `app_id` VARCHAR(64) NOT NULL,
  `app_secret_cipher` VARCHAR(512) NOT NULL COMMENT 'AES-256-GCM(base64)',
  `account_name` VARCHAR(128) NOT NULL DEFAULT '',
  `mobile` VARCHAR(32) NOT NULL DEFAULT '',
  `email` VARCHAR(128) NOT NULL DEFAULT '',
  `timezone` SMALLINT NOT NULL DEFAULT 8 COMMENT '厂商账号时区，token 内声明',
  `status` VARCHAR(20) NOT NULL DEFAULT 'active' COMMENT 'active/unbound/disabled',
  `bound_at` DATETIME NULL,
  `unbound_at` DATETIME NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0 COMMENT '解绑写时间戳，同时释放唯一键',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_account` (`provider_id`, `account_id`, `deleted_at`),
  UNIQUE KEY `uk_provider_merchant` (`provider_id`, `merchant_id`, `deleted_at`),
  KEY `idx_merchant_status` (`merchant_id`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方账号绑定';

-- 同步进度 + 调度（替代 Asynq）
CREATE TABLE IF NOT EXISTS `wm_integration_syncs` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `sync_type` VARCHAR(32) NOT NULL COMMENT 'devices/boxes/args/products/orders/incomes/faults',
  `status` VARCHAR(20) NOT NULL DEFAULT 'pending' COMMENT 'pending/running/success/failed/paused',
  `cursor_json` JSON NULL COMMENT '分页进度 / 时间窗口',
  `interval_seconds` INT UNSIGNED NOT NULL COMMENT '同步周期，可配置',
  `last_run_at` DATETIME NULL,
  `last_success_at` DATETIME NULL,
  `next_run_at` DATETIME NOT NULL,
  `locked_until` DATETIME NULL,
  `lock_owner` VARCHAR(64) NOT NULL DEFAULT '',
  `consecutive_failures` INT UNSIGNED NOT NULL DEFAULT 0,
  `last_error` VARCHAR(1000) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_type` (`account_id`, `sync_type`),
  KEY `idx_due` (`status`, `next_run_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方数据同步进度与调度';

-- 设备映射
CREATE TABLE IF NOT EXISTS `wm_integration_device_mappings` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL COMMENT '→ wm_device.id',
  `machine_num` VARCHAR(64) NOT NULL COMMENT '厂商机器编号，禁止对外暴露',
  `machine_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '厂商设备主键',
  `address_id` BIGINT NOT NULL DEFAULT 0,
  `address_name` VARCHAR(128) NOT NULL DEFAULT '',
  `address` VARCHAR(500) NOT NULL DEFAULT '',
  `online_status` VARCHAR(20) NOT NULL DEFAULT 'unknown',
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_machine` (`account_id`, `machine_num`),
  UNIQUE KEY `uk_device` (`device_id`),
  KEY `idx_account_address` (`account_id`, `address_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备与本地设备映射';

-- 货道
CREATE TABLE IF NOT EXISTS `wm_integration_boxes` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL,
  `machine_num` VARCHAR(64) NOT NULL,
  `box_id` BIGINT UNSIGNED NOT NULL COMMENT '厂商货道ID，批量更新定位键',
  `box_num` VARCHAR(8) NOT NULL COMMENT '设备侧货道编号，通电测试与出货使用',
  `title` VARCHAR(128) NOT NULL DEFAULT '',
  `img_url` VARCHAR(500) NOT NULL DEFAULT '',
  `price` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `cost` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `remainder` INT NOT NULL DEFAULT 0,
  `max_size` INT NOT NULL DEFAULT 0,
  `sort` INT NOT NULL DEFAULT 0,
  `is_bad` TINYINT NOT NULL DEFAULT 0 COMMENT '1 正常，0 故障（厂商 isBad 语义）',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用',
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_device_box` (`device_id`, `box_id`),
  KEY `idx_device_sort` (`device_id`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备货道';

-- 参数
CREATE TABLE IF NOT EXISTS `wm_integration_device_args` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL,
  `machine_num` VARCHAR(64) NOT NULL,
  `arg_id` BIGINT UNSIGNED NOT NULL COMMENT '厂商参数ID，批量更新定位键',
  `type_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '厂商 typeId，可能为 null',
  `type_name` VARCHAR(64) NOT NULL DEFAULT '',
  `type_code` VARCHAR(64) NOT NULL DEFAULT '',
  `type_sort` INT NOT NULL DEFAULT 0,
  `fieldname` VARCHAR(64) NOT NULL DEFAULT '',
  `fieldtext` VARCHAR(128) NOT NULL DEFAULT '',
  `fieldvalue` VARCHAR(512) NOT NULL DEFAULT '',
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_device_arg` (`device_id`, `arg_id`),
  KEY `idx_device_type_sort` (`device_id`, `type_sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备参数';

-- 商品（不映射本地商品中心）
CREATE TABLE IF NOT EXISTS `wm_integration_products` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `product_id` BIGINT UNSIGNED NOT NULL COMMENT '厂商商品ID',
  `title` VARCHAR(128) NOT NULL DEFAULT '',
  `img_url` VARCHAR(500) NOT NULL DEFAULT '',
  `sell_price` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `cost_price` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `stock` INT NOT NULL DEFAULT 0,
  `sort` INT NOT NULL DEFAULT 0,
  `product_type` VARCHAR(64) NOT NULL DEFAULT '',
  `product_type_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '厂商为字符串',
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_product` (`account_id`, `product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方商品';

-- 订单（非支付流水）
CREATE TABLE IF NOT EXISTS `wm_integration_orders` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL DEFAULT 0 COMMENT '未匹配到设备时 0',
  `order_id` BIGINT UNSIGNED NOT NULL COMMENT '厂商订单ID，去重主键',
  `order_no` VARCHAR(64) NOT NULL DEFAULT '',
  `machine_num` VARCHAR(64) NOT NULL DEFAULT '',
  `address_id` BIGINT NOT NULL DEFAULT 0,
  `amount` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `item_count` INT NOT NULL DEFAULT 0,
  `payway` VARCHAR(32) NOT NULL DEFAULT '',
  `pay_time` DATETIME NULL,
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_order` (`account_id`, `order_id`),
  KEY `idx_account_paytime` (`account_id`, `pay_time`),
  KEY `idx_device_paytime` (`device_id`, `pay_time`),
  KEY `idx_order_no` (`account_id`, `order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方订单';

-- 订单行（厂商不返回行ID，用 seq 定位）
CREATE TABLE IF NOT EXISTS `wm_integration_order_items` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `order_id` BIGINT UNSIGNED NOT NULL COMMENT '→ wm_integration_orders.id',
  `seq` INT NOT NULL COMMENT '行序号，从 1 开始',
  `title` VARCHAR(128) NOT NULL DEFAULT '',
  `sell_price` DECIMAL(10,2) NOT NULL DEFAULT 0,
  `count` INT NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_seq` (`order_id`, `seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方订单行';

-- 收入（按小时分桶）
CREATE TABLE IF NOT EXISTS `wm_integration_incomes` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL DEFAULT 0,
  `machine_num` VARCHAR(64) NOT NULL,
  `machine_type` VARCHAR(32) NOT NULL DEFAULT '',
  `address_name` VARCHAR(128) NOT NULL DEFAULT '',
  `group_time` DATETIME NOT NULL COMMENT '按小时分桶（UTC）',
  `amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `cost` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `profit` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `bank_card_amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `cash_amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `refund_amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `coin_amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `online_amount` DECIMAL(12,2) NOT NULL DEFAULT 0,
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_machine_time` (`account_id`, `machine_num`, `group_time`),
  KEY `idx_device_time` (`device_id`, `group_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方收益';

-- 故障（厂商无唯一ID，用业务键去重）
CREATE TABLE IF NOT EXISTS `wm_integration_faults` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `device_id` BIGINT NOT NULL DEFAULT 0,
  `machine_num` VARCHAR(64) NOT NULL,
  `box_num` VARCHAR(8) NOT NULL DEFAULT '',
  `fault_type` INT NOT NULL DEFAULT 0,
  `fault_type_text` VARCHAR(128) NOT NULL DEFAULT '',
  `fault_type_text_en` VARCHAR(128) NOT NULL DEFAULT '',
  `content_time` DATETIME NOT NULL,
  `last_synced_at` DATETIME NULL,
  `provider_raw_data` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_fault` (`account_id`, `machine_num`, `box_num`, `fault_type`, `content_time`),
  KEY `idx_device_time` (`device_id`, `content_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备故障';

-- 回调原始事件（先落库再处理）
CREATE TABLE IF NOT EXISTS `wm_integration_callback_events` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `provider_id` BIGINT UNSIGNED NOT NULL,
  `account_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '未能识别账号时 0',
  `action` VARCHAR(32) NOT NULL COMMENT 'putout_r',
  `request_id` VARCHAR(64) NOT NULL,
  `machine_num` VARCHAR(64) NOT NULL,
  `box_s_json` JSON NULL,
  `box_f_json` JSON NULL,
  `payload` JSON NOT NULL COMMENT '原始报文',
  `process_status` VARCHAR(20) NOT NULL DEFAULT 'received' COMMENT 'received/matched/unmatched/ignored/error',
  `command_id` BIGINT NOT NULL DEFAULT 0 COMMENT '→ wm_device_cmd_log.id',
  `error_message` VARCHAR(500) NOT NULL DEFAULT '',
  `received_at` DATETIME NOT NULL,
  `processed_at` DATETIME NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_dedup` (`provider_id`, `request_id`, `action`, `machine_num`),
  KEY `idx_command` (`command_id`),
  KEY `idx_status_received` (`process_status`, `received_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方回调事件';

-- 命令状态变更历史
CREATE TABLE IF NOT EXISTS `wm_device_command_events` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `command_id` BIGINT NOT NULL COMMENT '→ wm_device_cmd_log.id',
  `from_status` VARCHAR(20) NOT NULL DEFAULT '',
  `to_status` VARCHAR(20) NOT NULL,
  `source` VARCHAR(20) NOT NULL COMMENT 'api/callback/job',
  `detail` JSON NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_command_time` (`command_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备命令状态变更事件';
```

### 4. 迁移与回滚

| 文件 | 内容 | down 行为 |
| --- | --- | --- |
| `000005_integration_foundation.up.sql` / `.down.sql` | `wm_merchant` + 12 张 `wm_integration_*` 表 + `wm_integration_providers` 种子（caiyunjuan）+ `wm_device_type` 种子（CYJ） | 按依赖倒序 `DROP TABLE`，删除两条种子记录 |
| `000006_existing_table_columns.up.sql` / `.down.sql` | `wm_device_cmd_log` 加 `request_id` + `uk_request_id`；`wm_device_box` 加 12 列、`uk_device_box_num` 降级为 `idx_device_box_num`、新增 `uk_device_box_id` | 删新增列；`DROP INDEX uk_device_box_id` / `idx_device_box_num` 后重建 `uk_device_box_num (device_id, box_number)` |

执行方式沿用现有 `internal/migrate`（`go-migrate` + `migrate up/down`）。`wm_device` 不改结构，只写数据。

### 5. 已确认的 5 个设计决策

1. **第三方设备写入 `wm_device`，`shop_id = 0`**。统一设备主档，platform 端现成 CRUD 直接可见；代价是 `device_mac` / `device_password_hash` 存空串，「按门店查设备」会混入第三方设备。
2. **解绑后可换绑**。`wm_integration_accounts` 唯一键带 `deleted_at`，解绑时写时间戳并释放唯一键，同一厂商账号可被另一商家重新绑定。
3. **`merchant_id` 取新建 `wm_merchant.id`**。不再借用 `wm_shop.user_id`。注意现有 [merchant.go](file:///e:/code/youyun/dms-server-api/modules/merchant/model/merchant.go) 映射的 `sys_merchants` 在真实库不存在，需随本期改为 `wm_merchant`；`MerchantClaims.MerchantID`（string）→ `uint64` 的转换在绑定服务里做。
4. **货道强制复用 `wm_device_box`**。新增 12 列 + `uk_device_box_id`；第三方数据的 `template_id` / `row_position` / `col_position` / `product_id` / `spec_id` 恒为 0。
5. **时间统一存 UTC**。厂商按 token 中声明的 `timezone` 返回「调用方本地时间」字符串，适配器写入时转 UTC，展示层按账号 `timezone` 转回。

遗留说明：`wm_shop` 仍只有 `user_id`，本期不加 `merchant_id`；若后续要「按商家查门店」，需另开变更给 `wm_shop` 加列并回填。

## ADDED Requirements

### Requirement: 第三方账号绑定与解绑

系统 SHALL 允许商家使用自己的彩云卷 AppId / AppSecret 绑定**一个**第三方账号，且同一第三方账号只能被**一个**商家绑定。

#### Scenario: 首次绑定成功
- **WHEN** 商家提交合法 AppId / AppSecret
- **THEN** 系统换取 token、拉取 profile 得到 accountId、加密保存 AppSecret、写入绑定记录，并为 7 类同步各创建一条待执行任务

#### Scenario: 账号已被其他商家绑定
- **WHEN** 提交的 accountId 已存在 `status = active` 的绑定记录且 `merchant_id` 不同
- **THEN** 返回明确冲突错误，不写任何数据

#### Scenario: 凭证无效
- **WHEN** 厂商返回 code 2002 / 2003
- **THEN** 绑定失败并透传可读错误，不落库

#### Scenario: 解绑
- **WHEN** 商家解绑
- **THEN** 系统停止该账号后续同步与操作、撤销 token、清理 Redis 缓存、写 `unbound_at` 与 `deleted_at`，保留设备档案与历史业务数据

### Requirement: 第三方设备统一纳管

系统 SHALL 把同步到的彩云卷设备写入本地设备主档，并在所有对外接口中只用本地 `mid` 标识设备。

#### Scenario: 同步新增设备
- **WHEN** 同步任务发现本地无映射的 `machineNum`
- **THEN** 生成新 `mid`、写入 `wm_device`（`device_type = caiyunjuan`）、写入映射记录

#### Scenario: 对外查询
- **WHEN** 商家查询设备详情
- **THEN** 响应只含 `mid`，不含 `machineNum`、`accountId`、`appId`

### Requirement: 后台异步同步

系统 SHALL 通过后台任务周期性同步第三方数据，普通查询请求不得实时调用厂商 API。

#### Scenario: 周期到达
- **WHEN** `next_run_at` 到期且未被其他实例加锁
- **THEN** 执行对应类型的同步，成功后推进 `cursor_json` 与 `next_run_at`，失败则记录 `last_error` 与 `consecutive_failures` 并按退避重排

#### Scenario: 分页未完成
- **WHEN** 某类型数据分页未全部成功
- **THEN** 不推进同步进度，下次仍从上一成功游标开始

#### Scenario: 同步失败
- **WHEN** 拉取失败或返回业务错误码
- **THEN** 保留本地已有数据，不清空、不删除

### Requirement: 设备远程操作

系统 SHALL 支持货道批量修改、补满库存、电机测试、参数修改、出货五类操作，每类操作先创建本地命令再调用厂商。

#### Scenario: 出货下发
- **WHEN** 商家对某设备发起出货
- **THEN** 系统创建 `wm_device_cmd_log` 记录并生成 `request_id`，以该 `request_id` 调用厂商，命令状态置为「已下发」，只有收到回调后才置为「成功/失败」

#### Scenario: 厂商返回 true
- **WHEN** 厂商接口返回 `data = true`
- **THEN** 命令状态仍为「已下发」，等待回调

#### Scenario: 越权操作
- **WHEN** 请求的设备 `mid` 不属于登录商家
- **THEN** 返回无权限错误，不调用厂商 API

### Requirement: 出货回调

系统 SHALL 提供出货回调接收端点，先持久化原始报文再处理业务。

#### Scenario: 首次回调
- **WHEN** 收到 `{action: putout_r, requestId, machineNum, box_s, box_f}`
- **THEN** 按 `requestId` 找到本地命令，`box_f` 为空则置成功，否则置失败并记录失败货道，写入事件流

#### Scenario: 重复回调
- **WHEN** 同一 `(provider, requestId, action, machineNum)` 再次到达
- **THEN** 返回 200 且不再改动业务数据

#### Scenario: 未知命令
- **WHEN** `requestId` 在本地无匹配
- **THEN** 落库为 `unmatched`，返回 200，人工可查

### Requirement: 数据隔离

系统 SHALL 从登录上下文取商家身份，所有第三方数据查询强制带商家条件。

#### Scenario: 查询隔离
- **WHEN** 商家 A 查询订单列表
- **THEN** 只能看到 A 名下账号的订单，任何前端传入的 `account_id` / `machineNum` 都被忽略

## MODIFIED Requirements

### Requirement: 商家主档

系统 SHALL 使用新建的 `wm_merchant` 表作为商家唯一主档，`merchant_id` 一律取该表 `id`。

#### Scenario: 绑定第三方账号
- **WHEN** 商家绑定彩云卷账号
- **THEN** 绑定的 `merchant_id` 取自 `wm_merchant.id`，不由前端传入

### Requirement: 设备类型字典

`wm_device_type` SHALL 包含一条 `device_type = caiyunjuan` / `type_code = CYJ` 的记录，使第三方设备可被现有设备管理链路识别。

### Requirement: 设备命令记录

`wm_device_cmd_log` SHALL 增加可空的 `request_id` 列（唯一索引），用于把厂商回调关联回本地命令；未携带 `request_id` 的历史命令不受影响。
