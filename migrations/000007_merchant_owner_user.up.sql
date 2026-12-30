-- 商户主档绑定店主账号：wm_merchant.user_id → wm_users.id。
--
-- 说明：
--   1. 创建商户时同事务创建店主用户，回填该列；历史商户未绑定店主，保持 0。
--   2. 商户归属统一以 wm_users.merchant_id 为准，不再依赖 sys_merchant_members。

ALTER TABLE `wm_merchant`
    ADD COLUMN `user_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '店主用户id（→ wm_users.id）；历史商户为 0' AFTER `code`,
    ADD KEY `idx_user` (`user_id`);
