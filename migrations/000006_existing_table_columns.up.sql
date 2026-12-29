-- 现有表改造：命令表增加 request_id，货道表增加第三方货道字段。
--
-- 说明：
--   1. wm_device_cmd_log.request_id 用于把厂商出货回调关联回本地命令；历史命令为 NULL，不受影响。
--   2. wm_device_box 复用承载第三方货道：
--      - uk_device_box_num(device_id, box_number) 降级为普通索引，避免厂商同设备重号货道插入失败；
--      - 唯一性改由 uk_device_box_id(device_id, box_id) 承担，box_id 可空使自有设备（NULL）不受约束。
--   3. 新增 idx_status_created 供命令超时补偿任务按状态扫描。

ALTER TABLE `wm_device_cmd_log`
    ADD COLUMN `request_id` VARCHAR(64) DEFAULT NULL COMMENT '厂商 requestId；本系统生成，回调据此关联' AFTER `device_id`,
    ADD UNIQUE KEY `uk_request_id` (`request_id`),
    ADD KEY `idx_status_created` (`status`, `created_at`);

ALTER TABLE `wm_device_box`
    DROP INDEX `uk_device_box_num`,
    ADD INDEX `idx_device_box_num` (`device_id`, `box_number`),
    ADD COLUMN `box_id` BIGINT UNSIGNED DEFAULT NULL COMMENT '厂商货道ID，批量更新定位键；自有设备为 NULL' AFTER `box_number`,
    ADD COLUMN `title` VARCHAR(128) NOT NULL DEFAULT '' AFTER `box_id`,
    ADD COLUMN `img_url` VARCHAR(500) NOT NULL DEFAULT '' AFTER `title`,
    ADD COLUMN `price` DECIMAL(10,2) NOT NULL DEFAULT 0 AFTER `img_url`,
    ADD COLUMN `cost` DECIMAL(10,2) NOT NULL DEFAULT 0 AFTER `price`,
    ADD COLUMN `remainder` INT NOT NULL DEFAULT 0 AFTER `cost`,
    ADD COLUMN `max_size` INT NOT NULL DEFAULT 0 AFTER `remainder`,
    ADD COLUMN `sort` INT NOT NULL DEFAULT 0 AFTER `max_size`,
    ADD COLUMN `is_bad` TINYINT NOT NULL DEFAULT 0 COMMENT '1 正常，0 故障（厂商 isBad 语义）' AFTER `sort`,
    ADD COLUMN `box_status` TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用（厂商 status）' AFTER `is_bad`,
    ADD COLUMN `last_synced_at` DATETIME DEFAULT NULL AFTER `box_status`,
    ADD COLUMN `provider_raw_data` JSON DEFAULT NULL AFTER `last_synced_at`,
    ADD UNIQUE KEY `uk_device_box_id` (`device_id`, `box_id`);
