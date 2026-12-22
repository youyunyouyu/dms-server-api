-- 设备身份注册与认证系统：回滚。
-- 按依赖倒序删除；不触碰 wm_device 存量表。
DROP TABLE IF EXISTS `wm_device_fingerprint`;
DROP TABLE IF EXISTS `wm_device_credential`;
DROP TABLE IF EXISTS `wm_device_activation_code`;
DROP TABLE IF EXISTS `wm_device_mid_sequence`;
DROP TABLE IF EXISTS `wm_device_type`;
