-- 激活码明文可回查：wm_device_activation_code 增加 code_plain 列。
--
-- 背景：原设计只保存 SHA-256 摘要、明文仅在生成响应返回一次。
-- 现改为明文一并入库，平台端列表 / 详情接口可随时查看。
--
-- 注意：
--   1. code_hash 保留，注册时仍按摘要索引校验，明文列不参与唯一性约束。
--   2. 历史数据无法回填：code_plain = '' 表示该条为本次改造前生成，
--      只能撤销后重新生成。

ALTER TABLE `wm_device_activation_code`
    ADD COLUMN `code_plain` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '激活码明文（可回查）' AFTER `code_hash`;
