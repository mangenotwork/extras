-- ---------------------------------------------------------------------------
-- extras / MySQL 初始化（mysql:8.0 官方镜像首次启动时按文件名顺序执行）
--
-- MYSQL_DATABASE 只会创建 imtest 一个库，IM-Msg / IM-User 还需要 imtest2，
-- 所以这里补建两个库（都使用 utf8mb4）。业务表由各服务启动时 gorm AutoMigrate
-- 自动创建，无需在这里建表。
--
-- 账号：MYSQL_ROOT_PASSWORD=root123，MYSQL_ROOT_HOST=%（允许容器网络内的其它
-- 容器以 root 连接；生产环境请改成专用账号并按最小权限授权）。
-- ---------------------------------------------------------------------------
CREATE DATABASE IF NOT EXISTS `imtest`  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS `imtest2` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
