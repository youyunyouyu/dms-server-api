-- 回滚 000005：先清理种子，再按依赖倒序删表。
DELETE FROM `wm_device_type` WHERE `device_type` = 'caiyunjuan';

DROP TABLE IF EXISTS `wm_device_command_events`;
DROP TABLE IF EXISTS `wm_integration_callback_events`;
DROP TABLE IF EXISTS `wm_integration_faults`;
DROP TABLE IF EXISTS `wm_integration_incomes`;
DROP TABLE IF EXISTS `wm_integration_order_items`;
DROP TABLE IF EXISTS `wm_integration_orders`;
DROP TABLE IF EXISTS `wm_integration_products`;
DROP TABLE IF EXISTS `wm_integration_device_args`;
DROP TABLE IF EXISTS `wm_integration_device_mappings`;
DROP TABLE IF EXISTS `wm_integration_syncs`;
DROP TABLE IF EXISTS `wm_integration_accounts`;
DROP TABLE IF EXISTS `wm_integration_providers`;
DROP TABLE IF EXISTS `wm_merchant`;
