# 读写分离的双 SQLite 连接池（WAL 模式）

Reelmark 采用纯 Go SQLite（`modernc.org/sqlite`）持久化媒体索引、观看进度与整理批次。过去单一 `*sql.DB` 设置 `MaxOpenConns(1)` 会导致全量目录扫描、批量整理事务阻塞前台浏览、搜索与播放进度查询。参考 `stashapp/stash` 的 SQLite 访问层设计，我们将连接拆分为独立的单连接写池（`MaxOpenConns(1)` + `txlock=immediate`）与多连接只读池（`MaxOpenConns(8)` + `query_only=1`），共享 `journal_mode=WAL` 与 `synchronous=NORMAL`，使并发读请求在后台扫描与整理期间保持亚毫秒响应，且无需引入外部数据库依赖。
