-- 回滚菜单权限系统表结构（仅删除本次新增的 sys_ 表）。
DROP TABLE IF EXISTS `sys_casbin_rule`;
DROP TABLE IF EXISTS `sys_menu_permissions`;
DROP TABLE IF EXISTS `sys_menus`;
DROP TABLE IF EXISTS `sys_permissions`;
DROP TABLE IF EXISTS `sys_roles`;
