-- 回滚 000006：删除新增列与索引，恢复货道原唯一键。
ALTER TABLE `wm_device_box`
    DROP INDEX `uk_device_box_id`,
    DROP INDEX `idx_device_box_num`,
    DROP COLUMN `provider_raw_data`,
    DROP COLUMN `last_synced_at`,
    DROP COLUMN `box_status`,
    DROP COLUMN `is_bad`,
    DROP COLUMN `sort`,
    DROP COLUMN `max_size`,
    DROP COLUMN `remainder`,
    DROP COLUMN `cost`,
    DROP COLUMN `price`,
    DROP COLUMN `img_url`,
    DROP COLUMN `title`,
    DROP COLUMN `box_id`,
    ADD UNIQUE KEY `uk_device_box_num` (`device_id`, `box_number`);

ALTER TABLE `wm_device_cmd_log`
    DROP INDEX `idx_status_created`,
    DROP INDEX `uk_request_id`,
    DROP COLUMN `request_id`;
