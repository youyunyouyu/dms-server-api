-- 回滚菜单权限初始化数据（g 策略由应用派生，这里一并清理）。
DELETE FROM `sys_casbin_rule` WHERE `ptype` IN ('p', 'g');
DELETE FROM `sys_menu_permissions`;
DELETE FROM `sys_menus`;
DELETE FROM `sys_permissions`;
DELETE FROM `sys_roles`;
