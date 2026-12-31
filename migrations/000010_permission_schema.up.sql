-- 菜单权限系统：表结构。
--
-- 说明：
--   1. 本次仅新增 sys_ 前缀表，现有业务表（wm_*）不改名、不重建。
--   2. sys_casbin_rule 字段与 gorm-adapter 的 CasbinRule 结构一一对应；
--      应用侧调用 TurnOffAutoMigrate，表结构只由本迁移创建。
--   3. 用户与角色的关系由 wm_users.role 单值承载，不建用户角色关联表。

CREATE TABLE IF NOT EXISTS `sys_roles` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `code`        VARCHAR(64)     NOT NULL COMMENT '角色编码，wm_users.role 的合法取值',
    `name`        VARCHAR(100)    NOT NULL DEFAULT '' COMMENT '角色名称',
    `domain_type` VARCHAR(32)     NOT NULL COMMENT 'platform / merchant',
    `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '角色说明',
    `is_system`   TINYINT         NOT NULL DEFAULT 1 COMMENT '是否系统角色',
    `status`      TINYINT         NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
    `sort`        INT             NOT NULL DEFAULT 0,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_code` (`code`),
    KEY `idx_domain` (`domain_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='固定角色定义';

CREATE TABLE IF NOT EXISTS `sys_permissions` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `code`        VARCHAR(128)    NOT NULL COMMENT '权限编码 resource:action',
    `name`        VARCHAR(100)    NOT NULL DEFAULT '' COMMENT '权限名称',
    `domain_type` VARCHAR(32)     NOT NULL COMMENT 'platform / merchant',
    `resource`    VARCHAR(64)     NOT NULL COMMENT '资源',
    `action`      VARCHAR(64)     NOT NULL COMMENT '操作',
    `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '权限说明',
    `status`      TINYINT         NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_domain_code` (`domain_type`, `code`),
    KEY `idx_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='功能权限定义';

CREATE TABLE IF NOT EXISTS `sys_menus` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `parent_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '父级菜单 id，0 为根',
    `domain_type` VARCHAR(32)     NOT NULL COMMENT 'platform / merchant',
    `code`        VARCHAR(64)     NOT NULL COMMENT '菜单编码',
    `name`        VARCHAR(100)    NOT NULL DEFAULT '' COMMENT '菜单名称',
    `path`        VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '前端路由',
    `component`   VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '前端组件',
    `icon`        VARCHAR(100)    NOT NULL DEFAULT '' COMMENT '图标',
    `menu_type`   VARCHAR(32)     NOT NULL DEFAULT 'menu' COMMENT 'directory / menu / external',
    `sort`        INT             NOT NULL DEFAULT 0,
    `visible`     TINYINT         NOT NULL DEFAULT 1 COMMENT '1 显示 / 0 隐藏',
    `status`      TINYINT         NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_domain_code` (`domain_type`, `code`),
    KEY `idx_parent` (`parent_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='菜单定义';

CREATE TABLE IF NOT EXISTS `sys_menu_permissions` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `menu_id`       BIGINT UNSIGNED NOT NULL COMMENT '→ sys_menus.id',
    `permission_id` BIGINT UNSIGNED NOT NULL COMMENT '→ sys_permissions.id',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_menu_permission` (`menu_id`, `permission_id`),
    KEY `idx_permission` (`permission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='菜单权限关联（ANY 语义）';

CREATE TABLE IF NOT EXISTS `sys_casbin_rule` (
    `id`    BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `ptype` VARCHAR(100)    NOT NULL DEFAULT '',
    `v0`    VARCHAR(100)    NOT NULL DEFAULT '',
    `v1`    VARCHAR(100)    NOT NULL DEFAULT '',
    `v2`    VARCHAR(100)    NOT NULL DEFAULT '',
    `v3`    VARCHAR(100)    NOT NULL DEFAULT '',
    `v4`    VARCHAR(100)    NOT NULL DEFAULT '',
    `v5`    VARCHAR(100)    NOT NULL DEFAULT '',
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_sys_casbin_rule` (`ptype`, `v0`, `v1`, `v2`, `v3`, `v4`, `v5`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Casbin 策略（p 角色权限 / g 用户角色）';
