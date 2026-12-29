-- 第三方（彩云卷）设备接入基础表。
--
-- 说明：
--   1. 全部 CREATE TABLE IF NOT EXISTS，种子幂等，可重复执行。
--   2. 遵循现有库策略：不建外键，仅建索引。
--   3. 货道数据复用 wm_device_box（见 000006），本迁移不建 wm_integration_boxes。

-- 商家主档：merchant_id 一律取本表 id
CREATE TABLE IF NOT EXISTS `wm_merchant` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(200)    NOT NULL,
    `code`          VARCHAR(64)     DEFAULT NULL COMMENT '商家编码，唯一；未编码时为 NULL',
    `contact_name`  VARCHAR(100)    NOT NULL DEFAULT '',
    `contact_phone` VARCHAR(50)     NOT NULL DEFAULT '',
    `contact_email` VARCHAR(200)    NOT NULL DEFAULT '',
    `address`       VARCHAR(500)    NOT NULL DEFAULT '',
    `status`        VARCHAR(20)     NOT NULL DEFAULT 'active' COMMENT 'active/disabled',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`    BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_code` (`code`, `deleted_at`),
    KEY `idx_status_deleted` (`status`, `deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商家主档';

-- 厂商注册
CREATE TABLE IF NOT EXISTS `wm_integration_providers` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `provider_code` VARCHAR(32)     NOT NULL COMMENT '厂商编码：caiyunjuan',
    `provider_name` VARCHAR(64)     NOT NULL,
    `status`        VARCHAR(20)     NOT NULL DEFAULT 'active',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_provider_code` (`provider_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方厂商注册';

INSERT INTO `wm_integration_providers` (`provider_code`, `provider_name`)
VALUES ('caiyunjuan', '彩云卷')
ON DUPLICATE KEY UPDATE `provider_name` = VALUES(`provider_name`);

-- 账号绑定（解绑写 deleted_at 释放唯一键，允许换绑）
CREATE TABLE IF NOT EXISTS `wm_integration_accounts` (
    `id`                  BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `provider_id`         BIGINT UNSIGNED NOT NULL,
    `merchant_id`         BIGINT UNSIGNED NOT NULL COMMENT '→ wm_merchant.id',
    `account_id`          BIGINT UNSIGNED NOT NULL COMMENT '厂商 accountId（profile.id）',
    `app_id`              VARCHAR(64)     NOT NULL,
    `app_secret_cipher`   VARCHAR(512)    NOT NULL COMMENT 'AES-256-GCM(base64)',
    `account_name`        VARCHAR(128)    NOT NULL DEFAULT '',
    `mobile`              VARCHAR(32)     NOT NULL DEFAULT '',
    `email`               VARCHAR(128)    NOT NULL DEFAULT '',
    `timezone`            SMALLINT        NOT NULL DEFAULT 8 COMMENT '厂商账号时区，token 内声明',
    `status`              VARCHAR(20)     NOT NULL DEFAULT 'active' COMMENT 'active/unbound/disabled',
    `bound_at`            DATETIME        DEFAULT NULL,
    `unbound_at`          DATETIME        DEFAULT NULL,
    `created_at`          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`          BIGINT          NOT NULL DEFAULT 0 COMMENT '解绑写时间戳，同时释放唯一键',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_provider_account` (`provider_id`, `account_id`, `deleted_at`),
    UNIQUE KEY `uk_provider_merchant` (`provider_id`, `merchant_id`, `deleted_at`),
    KEY `idx_merchant_status` (`merchant_id`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方账号绑定';

-- 同步进度与调度（替代 Asynq）
CREATE TABLE IF NOT EXISTS `wm_integration_syncs` (
    `id`                   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`           BIGINT UNSIGNED NOT NULL,
    `sync_type`            VARCHAR(32)     NOT NULL COMMENT 'devices/boxes/args/products/orders/incomes/faults',
    `status`               VARCHAR(20)     NOT NULL DEFAULT 'pending' COMMENT 'pending/running/success/failed/paused',
    `cursor_json`          JSON            DEFAULT NULL COMMENT '分页进度 / 时间窗口',
    `interval_seconds`     INT UNSIGNED    NOT NULL COMMENT '同步周期，可配置',
    `last_run_at`          DATETIME        DEFAULT NULL,
    `last_success_at`      DATETIME        DEFAULT NULL,
    `next_run_at`          DATETIME        NOT NULL,
    `locked_until`         DATETIME        DEFAULT NULL,
    `lock_owner`           VARCHAR(64)     NOT NULL DEFAULT '',
    `consecutive_failures` INT UNSIGNED    NOT NULL DEFAULT 0,
    `last_error`           VARCHAR(1000)   NOT NULL DEFAULT '',
    `created_at`           DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`           DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_account_type` (`account_id`, `sync_type`),
    KEY `idx_due` (`status`, `next_run_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方数据同步进度与调度';

-- 设备映射：machine_num 禁止对外暴露
CREATE TABLE IF NOT EXISTS `wm_integration_device_mappings` (
    `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`       BIGINT UNSIGNED NOT NULL,
    `device_id`        BIGINT          NOT NULL COMMENT '→ wm_device.id',
    `machine_num`      VARCHAR(64)     NOT NULL COMMENT '厂商机器编号',
    `machine_id`       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '厂商设备主键',
    `address_id`       BIGINT          NOT NULL DEFAULT 0,
    `address_name`     VARCHAR(128)    NOT NULL DEFAULT '',
    `address`          VARCHAR(500)    NOT NULL DEFAULT '',
    `online_status`    VARCHAR(20)     NOT NULL DEFAULT 'unknown',
    `last_synced_at`   DATETIME        DEFAULT NULL,
    `provider_raw_data` JSON           DEFAULT NULL,
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`       BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_account_machine` (`account_id`, `machine_num`),
    UNIQUE KEY `uk_device` (`device_id`),
    KEY `idx_account_address` (`account_id`, `address_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备与本地设备映射';

-- 设备参数（类型分组 + 动态 fieldname/fieldvalue）
CREATE TABLE IF NOT EXISTS `wm_integration_device_args` (
    `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`       BIGINT UNSIGNED NOT NULL,
    `device_id`        BIGINT          NOT NULL,
    `machine_num`      VARCHAR(64)     NOT NULL,
    `arg_id`           BIGINT UNSIGNED NOT NULL COMMENT '厂商参数ID，批量更新定位键',
    `type_id`          VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '厂商 typeId，可能为 null',
    `type_name`        VARCHAR(64)     NOT NULL DEFAULT '',
    `type_code`        VARCHAR(64)     NOT NULL DEFAULT '',
    `type_sort`        INT             NOT NULL DEFAULT 0,
    `fieldname`        VARCHAR(64)     NOT NULL DEFAULT '',
    `fieldtext`        VARCHAR(128)    NOT NULL DEFAULT '',
    `fieldvalue`       VARCHAR(512)    NOT NULL DEFAULT '',
    `last_synced_at`   DATETIME        DEFAULT NULL,
    `provider_raw_data` JSON           DEFAULT NULL,
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`       BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_arg` (`device_id`, `arg_id`),
    KEY `idx_device_type_sort` (`device_id`, `type_sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备参数';

-- 商品（不映射本地商品中心）
CREATE TABLE IF NOT EXISTS `wm_integration_products` (
    `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`       BIGINT UNSIGNED NOT NULL,
    `product_id`       BIGINT UNSIGNED NOT NULL COMMENT '厂商商品ID',
    `title`            VARCHAR(128)    NOT NULL DEFAULT '',
    `img_url`          VARCHAR(500)    NOT NULL DEFAULT '',
    `sell_price`       DECIMAL(10,2)   NOT NULL DEFAULT 0,
    `cost_price`       DECIMAL(10,2)   NOT NULL DEFAULT 0,
    `stock`            INT             NOT NULL DEFAULT 0,
    `sort`             INT             NOT NULL DEFAULT 0,
    `product_type`     VARCHAR(64)     NOT NULL DEFAULT '',
    `product_type_id`  VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '厂商为字符串',
    `last_synced_at`   DATETIME        DEFAULT NULL,
    `provider_raw_data` JSON           DEFAULT NULL,
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`       BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_account_product` (`account_id`, `product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方商品';

-- 订单（非支付流水）
CREATE TABLE IF NOT EXISTS `wm_integration_orders` (
    `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`       BIGINT UNSIGNED NOT NULL,
    `device_id`        BIGINT          NOT NULL DEFAULT 0 COMMENT '未匹配到设备时 0',
    `order_id`         BIGINT UNSIGNED NOT NULL COMMENT '厂商订单ID，去重主键',
    `order_no`         VARCHAR(64)     NOT NULL DEFAULT '',
    `machine_num`      VARCHAR(64)     NOT NULL DEFAULT '',
    `address_id`       BIGINT          NOT NULL DEFAULT 0,
    `amount`           DECIMAL(10,2)   NOT NULL DEFAULT 0,
    `item_count`       INT             NOT NULL DEFAULT 0,
    `payway`           VARCHAR(32)     NOT NULL DEFAULT '',
    `pay_time`         DATETIME        DEFAULT NULL,
    `last_synced_at`   DATETIME        DEFAULT NULL,
    `provider_raw_data` JSON           DEFAULT NULL,
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`       BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_account_order` (`account_id`, `order_id`),
    KEY `idx_account_paytime` (`account_id`, `pay_time`),
    KEY `idx_device_paytime` (`device_id`, `pay_time`),
    KEY `idx_order_no` (`account_id`, `order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方订单';

-- 订单行（厂商不返回行ID，用 seq 定位）
CREATE TABLE IF NOT EXISTS `wm_integration_order_items` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id` BIGINT UNSIGNED NOT NULL,
    `order_id`   BIGINT UNSIGNED NOT NULL COMMENT '→ wm_integration_orders.id',
    `seq`        INT             NOT NULL COMMENT '行序号，从 1 开始',
    `title`      VARCHAR(128)    NOT NULL DEFAULT '',
    `sell_price` DECIMAL(10,2)   NOT NULL DEFAULT 0,
    `count`      INT             NOT NULL DEFAULT 0,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_order_seq` (`order_id`, `seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方订单行';

-- 收入（按小时分桶，UTC）
CREATE TABLE IF NOT EXISTS `wm_integration_incomes` (
    `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`       BIGINT UNSIGNED NOT NULL,
    `device_id`        BIGINT          NOT NULL DEFAULT 0,
    `machine_num`      VARCHAR(64)     NOT NULL,
    `machine_type`     VARCHAR(32)     NOT NULL DEFAULT '',
    `address_name`     VARCHAR(128)    NOT NULL DEFAULT '',
    `group_time`       DATETIME        NOT NULL COMMENT '按小时分桶（UTC）',
    `amount`           DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `cost`             DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `profit`           DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `bank_card_amount` DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `cash_amount`      DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `refund_amount`    DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `coin_amount`      DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `online_amount`    DECIMAL(12,2)   NOT NULL DEFAULT 0,
    `last_synced_at`   DATETIME        DEFAULT NULL,
    `provider_raw_data` JSON           DEFAULT NULL,
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`       BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_account_machine_time` (`account_id`, `machine_num`, `group_time`),
    KEY `idx_device_time` (`device_id`, `group_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方收益';

-- 故障（厂商无唯一ID，用业务键去重）
CREATE TABLE IF NOT EXISTS `wm_integration_faults` (
    `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `account_id`         BIGINT UNSIGNED NOT NULL,
    `device_id`          BIGINT          NOT NULL DEFAULT 0,
    `machine_num`        VARCHAR(64)     NOT NULL,
    `box_num`            VARCHAR(8)      NOT NULL DEFAULT '',
    `fault_type`         INT             NOT NULL DEFAULT 0,
    `fault_type_text`    VARCHAR(128)    NOT NULL DEFAULT '',
    `fault_type_text_en` VARCHAR(128)    NOT NULL DEFAULT '',
    `content_time`       DATETIME        NOT NULL,
    `last_synced_at`     DATETIME        DEFAULT NULL,
    `provider_raw_data`  JSON            DEFAULT NULL,
    `created_at`         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`         BIGINT          NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_fault` (`account_id`, `machine_num`, `box_num`, `fault_type`, `content_time`),
    KEY `idx_device_time` (`device_id`, `content_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方设备故障';

-- 回调原始事件（先落库再处理）
CREATE TABLE IF NOT EXISTS `wm_integration_callback_events` (
    `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `provider_id`    BIGINT UNSIGNED NOT NULL,
    `account_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '未能识别账号时 0',
    `action`         VARCHAR(32)     NOT NULL COMMENT 'putout_r',
    `request_id`     VARCHAR(64)     NOT NULL,
    `machine_num`    VARCHAR(64)     NOT NULL,
    `box_s_json`     JSON            DEFAULT NULL,
    `box_f_json`     JSON            DEFAULT NULL,
    `payload`        JSON            NOT NULL COMMENT '原始报文',
    `process_status` VARCHAR(20)     NOT NULL DEFAULT 'received' COMMENT 'received/matched/unmatched/ignored/error',
    `command_id`     BIGINT          NOT NULL DEFAULT 0 COMMENT '→ wm_device_cmd_log.id',
    `error_message`  VARCHAR(500)    NOT NULL DEFAULT '',
    `received_at`    DATETIME        NOT NULL,
    `processed_at`   DATETIME        DEFAULT NULL,
    `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_dedup` (`provider_id`, `request_id`, `action`, `machine_num`),
    KEY `idx_command` (`command_id`),
    KEY `idx_status_received` (`process_status`, `received_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方回调事件';

-- 命令状态变更历史
CREATE TABLE IF NOT EXISTS `wm_device_command_events` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `command_id`  BIGINT          NOT NULL COMMENT '→ wm_device_cmd_log.id',
    `from_status` VARCHAR(20)     NOT NULL DEFAULT '',
    `to_status`   VARCHAR(20)     NOT NULL,
    `source`      VARCHAR(20)     NOT NULL COMMENT 'api/callback/job',
    `detail`      JSON            DEFAULT NULL,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_command_time` (`command_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备命令状态变更事件';

-- 设备类型种子：让第三方设备可被现有设备管理链路识别
INSERT INTO `wm_device_type` (`device_type`, `name`, `type_code`)
VALUES ('caiyunjuan', '彩云卷设备', 'CYJ')
ON DUPLICATE KEY UPDATE `name` = VALUES(`name`);
