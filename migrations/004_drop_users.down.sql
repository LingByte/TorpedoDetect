-- Recreate users table only if you intentionally restore the legacy auth module.
CREATE TABLE IF NOT EXISTS `users` (
    `id`            BIGINT UNSIGNED NOT NULL,
    `username`      VARCHAR(50)  NOT NULL DEFAULT '',
    `email`         VARCHAR(200) NOT NULL DEFAULT '',
    `phone`         VARCHAR(20)  NOT NULL DEFAULT '',
    `password`      VARCHAR(255) NOT NULL DEFAULT '',
    `avatar`        VARCHAR(500) NOT NULL DEFAULT '',
    `role`          VARCHAR(20)  NOT NULL DEFAULT 'user',
    `status`        TINYINT      NOT NULL DEFAULT 1,
    `last_login_at` BIGINT       NULL,
    `created_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`    DATETIME     NULL,
    `create_by`     VARCHAR(128) NOT NULL DEFAULT '',
    `update_by`     VARCHAR(128) NOT NULL DEFAULT '',
    `remark`        VARCHAR(128) NOT NULL DEFAULT '',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_username` (`username`),
    UNIQUE KEY `uk_email` (`email`),
    KEY `idx_deleted_at` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
