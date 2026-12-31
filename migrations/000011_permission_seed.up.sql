-- 菜单权限系统：固定角色 / 权限编码 / 菜单 / 菜单权限 / Casbin p 策略 初始化。
--
-- 幂等性：全部使用 INSERT ... ON DUPLICATE KEY UPDATE 或 INSERT IGNORE，可重复执行。
-- 注意：g 策略（用户→角色）不在此初始化，由应用启动时按 wm_users 全量派生。

-- 1. 固定角色
INSERT INTO `sys_roles` (`code`, `name`, `domain_type`, `description`, `is_system`, `status`, `sort`) VALUES
    ('platform_super_admin',      '超级管理员',   'platform', '全部平台权限',           1, 1, 10),
    ('platform_operator',         '平台运营',     'platform', '商户、设备等运营管理',   1, 1, 20),
    ('platform_customer_service', '平台客服',     'platform', '商户和设备问题处理',     1, 1, 30),
    ('platform_finance',          '平台财务',     'platform', '财务及结算相关',         1, 1, 40),
    ('platform_auditor',          '平台审核',     'platform', '审核及查看相关数据',     1, 1, 50),
    ('merchant_owner',            '商户负责人',   'merchant', '商户最高权限',           1, 1, 10),
    ('merchant_admin',            '商户管理员',   'merchant', '商户日常管理',           1, 1, 20),
    ('merchant_operator',         '商户运营',     'merchant', '商品、订单等运营',       1, 1, 30),
    ('merchant_device_operator',  '设备运维',     'merchant', '设备管理和远程控制',     1, 1, 40),
    ('merchant_finance',          '商户财务',     'merchant', '财务和账单',             1, 1, 50),
    ('merchant_employee',         '普通员工',     'merchant', '基础查看权限',           1, 1, 60)
ON DUPLICATE KEY UPDATE
    `name`        = VALUES(`name`),
    `domain_type` = VALUES(`domain_type`),
    `description` = VALUES(`description`),
    `sort`        = VALUES(`sort`);

-- 2. 功能权限（resource:action）
INSERT INTO `sys_permissions` (`code`, `name`, `domain_type`, `resource`, `action`, `description`) VALUES
    ('user:list',       '查看用户列表', 'platform', 'user',        'list',       ''),
    ('user:detail',     '查看用户详情', 'platform', 'user',        'detail',     ''),
    ('user:create',     '创建用户',     'platform', 'user',        'create',     ''),
    ('user:update',     '更新用户',     'platform', 'user',        'update',     ''),
    ('user:delete',     '删除用户',     'platform', 'user',        'delete',     ''),
    ('merchant:list',   '查看商户列表', 'platform', 'merchant',    'list',       ''),
    ('merchant:detail', '查看商户详情', 'platform', 'merchant',    'detail',     ''),
    ('merchant:create', '创建商户',     'platform', 'merchant',    'create',     ''),
    ('merchant:update', '更新商户',     'platform', 'merchant',    'update',     ''),
    ('merchant:delete', '删除商户',     'platform', 'merchant',    'delete',     ''),
    ('device:list',     '查看设备列表', 'platform', 'device',      'list',       ''),
    ('device:detail',   '查看设备详情', 'platform', 'device',      'detail',     ''),
    ('device:create',   '创建设备',     'platform', 'device',      'create',     ''),
    ('device:update',   '更新设备',     'platform', 'device',      'update',     ''),
    ('device:delete',   '删除设备',     'platform', 'device',      'delete',     ''),
    ('device:control',  '设备启停',     'platform', 'device',      'control',    ''),
    ('device:credential', '设备凭证管理', 'platform', 'device',    'credential', ''),
    ('device_code:list',   '查看激活码', 'platform', 'device_code', 'list',      ''),
    ('device_code:create', '创建激活码', 'platform', 'device_code', 'create',    ''),
    ('device_code:revoke', '吊销激活码', 'platform', 'device_code', 'revoke',    ''),
    ('role:list',       '查看角色列表', 'platform', 'role',        'list',       ''),
    ('role:detail',     '查看角色详情', 'platform', 'role',        'detail',     ''),

    ('shop:list',       '查看店铺列表', 'merchant', 'shop',        'list',       ''),
    ('shop:detail',     '查看店铺详情', 'merchant', 'shop',        'detail',     ''),
    ('shop:create',     '创建店铺',     'merchant', 'shop',        'create',     ''),
    ('shop:update',     '更新店铺',     'merchant', 'shop',        'update',     ''),
    ('shop:delete',     '删除店铺',     'merchant', 'shop',        'delete',     ''),
    ('device:list',     '查看设备列表', 'merchant', 'device',      'list',       ''),
    ('device:detail',   '查看设备详情', 'merchant', 'device',      'detail',     ''),
    ('device:control',  '设备远程控制', 'merchant', 'device',      'control',    ''),
    ('product:list',    '查看商品',     'merchant', 'product',     'list',       ''),
    ('product:create',  '创建商品',     'merchant', 'product',     'create',     ''),
    ('product:update',  '更新商品',     'merchant', 'product',     'update',     ''),
    ('product:delete',  '删除商品',     'merchant', 'product',     'delete',     ''),
    ('order:list',      '查看订单',     'merchant', 'order',       'list',       ''),
    ('order:detail',    '查看订单详情', 'merchant', 'order',       'detail',     ''),
    ('order:update',    '处理订单',     'merchant', 'order',       'update',     ''),
    ('finance:list',    '查看财务',     'merchant', 'finance',     'list',       ''),
    ('finance:detail',  '查看财务详情', 'merchant', 'finance',     'detail',     ''),
    ('finance:export',  '导出财务数据', 'merchant', 'finance',     'export',     ''),
    ('profile:update',  '更新商户资料', 'merchant', 'profile',     'update',     ''),
    ('integration:list',   '查看接入账号', 'merchant', 'integration', 'list',    ''),
    ('integration:create', '绑定接入账号', 'merchant', 'integration', 'create',  ''),
    ('integration:delete', '解绑接入账号', 'merchant', 'integration', 'delete',  '')
ON DUPLICATE KEY UPDATE
    `name`   = VALUES(`name`),
    `action` = VALUES(`action`);

-- 3. 菜单（平台端 / 商户端各自独立，parent_id = 0 为根）
INSERT INTO `sys_menus` (`parent_id`, `domain_type`, `code`, `name`, `path`, `component`, `icon`, `menu_type`, `sort`, `visible`, `status`) VALUES
    (0, 'platform', 'platform_dashboard',    '工作台',     '/dashboard',               '', 'dashboard', 'menu', 10, 1, 1),
    (0, 'platform', 'platform_merchants',    '商户管理',   '/merchants',               '', 'shop',      'menu', 20, 1, 1),
    (0, 'platform', 'platform_devices',      '设备管理',   '/devices',                 '', 'device',    'menu', 30, 1, 1),
    (0, 'platform', 'platform_device_codes', '设备激活码', '/device-activation-codes', '', 'key',       'menu', 40, 1, 1),
    (0, 'platform', 'platform_users',        '用户管理',   '/users',                   '', 'user',      'menu', 50, 1, 1),
    (0, 'platform', 'platform_roles',        '角色管理',   '/roles',                   '', 'team',      'menu', 60, 1, 1),
    (0, 'merchant', 'merchant_dashboard',    '工作台',     '/dashboard',               '', 'dashboard', 'menu', 10, 1, 1),
    (0, 'merchant', 'merchant_devices',      '设备管理',   '/devices',                 '', 'device',    'menu', 20, 1, 1),
    (0, 'merchant', 'merchant_shops',        '店铺管理',   '/shops',                   '', 'shop',      'menu', 30, 1, 1),
    (0, 'merchant', 'merchant_finance',      '财务',       '/finance',                 '', 'money',     'menu', 40, 1, 1)
ON DUPLICATE KEY UPDATE
    `name` = VALUES(`name`),
    `path` = VALUES(`path`),
    `sort` = VALUES(`sort`);

-- 4. 菜单与权限关联（ANY 语义：拥有任意一个权限即显示菜单）。
--    工作台不关联权限，登录后始终显示。
INSERT IGNORE INTO `sys_menu_permissions` (`menu_id`, `permission_id`)
SELECT m.`id`, p.`id`
FROM (
              SELECT 'platform' AS domain_type, 'platform_merchants'    AS menu_code, 'merchant:list'    AS perm_code
    UNION ALL SELECT 'platform', 'platform_devices',      'device:list'
    UNION ALL SELECT 'platform', 'platform_device_codes', 'device_code:list'
    UNION ALL SELECT 'platform', 'platform_users',        'user:list'
    UNION ALL SELECT 'platform', 'platform_roles',        'role:list'
    UNION ALL SELECT 'merchant', 'merchant_devices',      'device:list'
    UNION ALL SELECT 'merchant', 'merchant_shops',        'shop:list'
    UNION ALL SELECT 'merchant', 'merchant_finance',      'finance:list'
) AS x
JOIN `sys_menus` m       ON m.`domain_type` = x.domain_type AND m.`code` = x.menu_code
JOIN `sys_permissions` p ON p.`domain_type` = x.domain_type AND p.`code` = x.perm_code;

-- 5. Casbin p 策略（角色 → 资源/操作，* 为通配）
INSERT IGNORE INTO `sys_casbin_rule` (`ptype`, `v0`, `v1`, `v2`) VALUES
    ('p', 'platform_super_admin', '*', '*'),

    ('p', 'platform_operator', 'user', 'list'),
    ('p', 'platform_operator', 'user', 'detail'),
    ('p', 'platform_operator', 'merchant', 'list'),
    ('p', 'platform_operator', 'merchant', 'detail'),
    ('p', 'platform_operator', 'merchant', 'create'),
    ('p', 'platform_operator', 'merchant', 'update'),
    ('p', 'platform_operator', 'merchant', 'delete'),
    ('p', 'platform_operator', 'device', 'list'),
    ('p', 'platform_operator', 'device', 'detail'),
    ('p', 'platform_operator', 'device', 'create'),
    ('p', 'platform_operator', 'device', 'update'),
    ('p', 'platform_operator', 'device', 'delete'),
    ('p', 'platform_operator', 'device', 'control'),
    ('p', 'platform_operator', 'device', 'credential'),
    ('p', 'platform_operator', 'device_code', 'list'),
    ('p', 'platform_operator', 'device_code', 'create'),
    ('p', 'platform_operator', 'device_code', 'revoke'),
    ('p', 'platform_operator', 'role', 'list'),

    ('p', 'platform_customer_service', 'user', 'list'),
    ('p', 'platform_customer_service', 'merchant', 'list'),
    ('p', 'platform_customer_service', 'merchant', 'detail'),
    ('p', 'platform_customer_service', 'device', 'list'),
    ('p', 'platform_customer_service', 'device', 'detail'),
    ('p', 'platform_customer_service', 'device_code', 'list'),

    ('p', 'platform_finance', 'merchant', 'list'),
    ('p', 'platform_finance', 'device', 'list'),
    ('p', 'platform_finance', 'device', 'detail'),

    ('p', 'platform_auditor', 'user', 'list'),
    ('p', 'platform_auditor', 'merchant', 'list'),
    ('p', 'platform_auditor', 'merchant', 'detail'),
    ('p', 'platform_auditor', 'device', 'list'),
    ('p', 'platform_auditor', 'device', 'detail'),
    ('p', 'platform_auditor', 'role', 'list'),
    ('p', 'platform_auditor', 'role', 'detail'),

    ('p', 'merchant_owner', '*', '*'),

    ('p', 'merchant_admin', 'shop', 'list'),
    ('p', 'merchant_admin', 'shop', 'detail'),
    ('p', 'merchant_admin', 'shop', 'create'),
    ('p', 'merchant_admin', 'shop', 'update'),
    ('p', 'merchant_admin', 'shop', 'delete'),
    ('p', 'merchant_admin', 'device', 'list'),
    ('p', 'merchant_admin', 'device', 'detail'),
    ('p', 'merchant_admin', 'device', 'control'),
    ('p', 'merchant_admin', 'product', 'list'),
    ('p', 'merchant_admin', 'product', 'create'),
    ('p', 'merchant_admin', 'product', 'update'),
    ('p', 'merchant_admin', 'order', 'list'),
    ('p', 'merchant_admin', 'order', 'detail'),
    ('p', 'merchant_admin', 'order', 'update'),
    ('p', 'merchant_admin', 'finance', 'list'),
    ('p', 'merchant_admin', 'finance', 'detail'),
    ('p', 'merchant_admin', 'finance', 'export'),
    ('p', 'merchant_admin', 'profile', 'update'),
    ('p', 'merchant_admin', 'integration', 'list'),
    ('p', 'merchant_admin', 'integration', 'create'),
    ('p', 'merchant_admin', 'integration', 'delete'),

    ('p', 'merchant_operator', 'shop', 'list'),
    ('p', 'merchant_operator', 'shop', 'detail'),
    ('p', 'merchant_operator', 'device', 'list'),
    ('p', 'merchant_operator', 'device', 'detail'),
    ('p', 'merchant_operator', 'product', 'list'),
    ('p', 'merchant_operator', 'product', 'create'),
    ('p', 'merchant_operator', 'product', 'update'),
    ('p', 'merchant_operator', 'product', 'delete'),
    ('p', 'merchant_operator', 'order', 'list'),
    ('p', 'merchant_operator', 'order', 'detail'),
    ('p', 'merchant_operator', 'order', 'update'),

    ('p', 'merchant_device_operator', 'shop', 'list'),
    ('p', 'merchant_device_operator', 'shop', 'detail'),
    ('p', 'merchant_device_operator', 'device', 'list'),
    ('p', 'merchant_device_operator', 'device', 'detail'),
    ('p', 'merchant_device_operator', 'device', 'control'),

    ('p', 'merchant_finance', 'device', 'list'),
    ('p', 'merchant_finance', 'device', 'detail'),
    ('p', 'merchant_finance', 'order', 'list'),
    ('p', 'merchant_finance', 'order', 'detail'),
    ('p', 'merchant_finance', 'finance', 'list'),
    ('p', 'merchant_finance', 'finance', 'detail'),
    ('p', 'merchant_finance', 'finance', 'export'),

    ('p', 'merchant_employee', 'device', 'list'),
    ('p', 'merchant_employee', 'device', 'detail'),
    ('p', 'merchant_employee', 'product', 'list'),
    ('p', 'merchant_employee', 'order', 'list');
