-- 回滚：删除激活码明文列。
ALTER TABLE `wm_device_activation_code` DROP COLUMN `code_plain`;
