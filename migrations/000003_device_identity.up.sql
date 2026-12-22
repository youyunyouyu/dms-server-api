-- 设备身份注册与认证系统：数据库基础表。
--
-- 说明：
--   1. 本迁移不创建、不修改 wm_device 存量表。
--   2. 全部使用 CREATE TABLE IF NOT EXISTS + 幂等种子写入，可重复执行。
--   3. wm_device_fingerprint 在目标库若已存在（旧结构以 mid 为主键），
--      CREATE TABLE IF NOT EXISTS 不会破坏既有数据，需人工核对后再切换。

-- 设备类型 → 类型编码映射（MID 前缀由平台维护，客户端不可提交决定）
CREATE TABLE IF NOT EXISTS `wm_device_type` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `device_type` VARCHAR(50)     NOT NULL COMMENT '设备类型标识',
    `name`        VARCHAR(50)     NOT NULL DEFAULT '' COMMENT '设备类型名称',
    `type_code`   VARCHAR(10)     NOT NULL COMMENT '设备类型编码（MID 前缀）',
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_type` (`device_type`),
    UNIQUE KEY `uk_type_code` (`type_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备类型表';

INSERT INTO `wm_device_type` (`device_type`, `name`, `type_code`)
VALUES ('mobile_case_machine', '手机壳机', 'SJK'),
       ('puzzle_machine', '拼图机', 'PTJ')
ON DUPLICATE KEY UPDATE `name` = VALUES(`name`);

-- 全局 MID 递增序号（单行表，固定 id=1，所有设备类型共用）
CREATE TABLE IF NOT EXISTS `wm_device_mid_sequence` (
    `id`            BIGINT UNSIGNED NOT NULL,
    `current_value` INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '全局当前序号',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备MID全局递增序号表';

INSERT IGNORE INTO `wm_device_mid_sequence` (`id`, `current_value`) VALUES (1, 0);

-- 一次性设备激活码（只保存 SHA-256 摘要，明文仅在生成响应返回一次）
CREATE TABLE IF NOT EXISTS `wm_device_activation_code` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `code_hash`   CHAR(64)        NOT NULL COMMENT '激活码SHA-256摘要',
    `device_type` VARCHAR(50)     NOT NULL COMMENT '设备类型',
    `mid`         VARCHAR(32)     DEFAULT NULL COMMENT '预绑定设备MID',
    `status`      TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1待使用 2已使用 3已撤销 4已过期',
    `expires_at`  DATETIME        NOT NULL COMMENT '过期时间',
    `used_at`     DATETIME        DEFAULT NULL COMMENT '使用时间',
    `used_mid`    VARCHAR(32)     DEFAULT NULL COMMENT '实际注册设备MID',
    `used_key_id` VARCHAR(64)     DEFAULT NULL COMMENT '使用时创建的密钥编号',
    `created_by`  BIGINT UNSIGNED DEFAULT NULL COMMENT '创建人',
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_code_hash` (`code_hash`),
    KEY `idx_device_type` (`device_type`),
    KEY `idx_activation_code_mid` (`mid`),
    KEY `idx_status_expires` (`status`, `expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备一次性激活码';

-- 设备认证凭证（一个 MID 可有多个 key_id，支持轮换与吊销）
CREATE TABLE IF NOT EXISTS `wm_device_credential` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `mid`        VARCHAR(32)     NOT NULL COMMENT '设备MID',
    `key_id`     VARCHAR(64)     NOT NULL COMMENT '密钥唯一编号',
    `algorithm`  VARCHAR(20)     NOT NULL DEFAULT 'Ed25519' COMMENT '签名算法',
    `public_key` VARCHAR(128)    NOT NULL COMMENT 'Base64编码的公钥',
    `status`     TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1有效 2已吊销',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_key_id` (`key_id`),
    KEY `idx_credential_mid` (`mid`),
    KEY `idx_credential_mid_status` (`mid`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备认证凭证表';

-- 设备指纹历史（自增主键 + 普通索引，同一设备可保留多条历史）
CREATE TABLE IF NOT EXISTS `wm_device_fingerprint` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `mid`         VARCHAR(32)     NOT NULL COMMENT '设备MID',
    `fingerprint` VARCHAR(128)    NOT NULL COMMENT '设备指纹',
    `type`        VARCHAR(30)     NOT NULL DEFAULT '' COMMENT '指纹类型/来源',
    `detail`      JSON            DEFAULT NULL COMMENT '完整指纹原始信息JSON',
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_fingerprint_mid` (`mid`),
    KEY `idx_fingerprint_value` (`fingerprint`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='设备指纹历史表';
