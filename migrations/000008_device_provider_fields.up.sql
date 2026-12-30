-- 设备表补充第三方厂商标识：本地设备可回溯到厂商侧的机器。
--
-- 说明：
--   1. provider_code 记录厂商编号（如 caiyunjuan），自建设备为空字符串。
--   2. provider_mid 记录厂商机器标识（彩云卷 machineNum），自建设备为空字符串。

ALTER TABLE `wm_device`
    ADD COLUMN `provider_code` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '厂商编号；自建设备为空字符串' AFTER `device_type`,
    ADD COLUMN `provider_mid` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '厂商机器标识（machineNum）；自建设备为空字符串' AFTER `provider_code`;
