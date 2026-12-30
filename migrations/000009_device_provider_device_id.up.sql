-- 设备表补充厂商设备主键：与 provider_code + provider_mid 一起回溯厂商侧设备。

ALTER TABLE `wm_device`
    ADD COLUMN `provider_device_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '厂商设备id；自建设备为空字符串' AFTER `provider_mid`;
