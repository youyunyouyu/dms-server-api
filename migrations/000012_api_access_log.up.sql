-- API 访问日志：四端（platform / merchant / device / open）共用一张表。
--
-- 说明：
--   1. 纯 append-only 日志表，不设 updated_at / deleted_at。
--   2. url 记录真实请求地址（query 已脱敏），route 记录路由模板，用于接口维度统计。
--   3. 未认证请求允许 actor_type / actor_id / merchant_id 为 NULL。

CREATE TABLE IF NOT EXISTS `sys_api_access_logs` (
    `id`                     BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `request_id`             VARCHAR(64)     NOT NULL COMMENT '请求追踪 ID',
    `audience`               VARCHAR(32)     NOT NULL COMMENT 'API 所属端：platform / merchant / device / open',
    `actor_type`             VARCHAR(32)              DEFAULT NULL COMMENT '调用者类型',
    `actor_id`               VARCHAR(64)              DEFAULT NULL COMMENT '调用者 ID',
    `merchant_id`            BIGINT UNSIGNED          DEFAULT NULL COMMENT '所属商家 ID',
    `method`                 VARCHAR(10)     NOT NULL COMMENT 'HTTP 请求方法',
    `url`                    VARCHAR(2048)   NOT NULL COMMENT '完整请求 URL',
    `route`                  VARCHAR(255)             DEFAULT NULL COMMENT '路由模板，不含具体参数值',
    `request_body`           MEDIUMTEXT               DEFAULT NULL COMMENT '请求内容（已脱敏）',
    `response`               MEDIUMTEXT               DEFAULT NULL COMMENT '响应内容（已脱敏）',
    `request_body_truncated` TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '请求体是否被截断',
    `response_truncated`     TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '响应体是否被截断',
    `status_code`            SMALLINT UNSIGNED NOT NULL COMMENT 'HTTP 响应状态码',
    `duration_ms`            INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '请求耗时（毫秒）',
    `client_ip`              VARCHAR(45)              DEFAULT NULL COMMENT '客户端 IP',
    `user_agent`             VARCHAR(512)             DEFAULT NULL COMMENT '客户端 User-Agent',
    `error_message`          VARCHAR(512)             DEFAULT NULL COMMENT '错误摘要',
    `created_at`             DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '请求发生时间',
    PRIMARY KEY (`id`),
    KEY `idx_request_id` (`request_id`),
    KEY `idx_audience_created` (`audience`, `created_at`),
    KEY `idx_actor_created` (`actor_type`, `actor_id`, `created_at`),
    KEY `idx_merchant_created` (`merchant_id`, `created_at`),
    KEY `idx_route_created` (`route`, `created_at`),
    KEY `idx_status_created` (`status_code`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='API访问日志';
