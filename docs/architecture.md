# 架构与数据模型

> 配套文档：[需求与方案](requirements.md) · [接口清单](api.md) · [页面线框](ui.md)

## 1. 前后端解耦架构与进程结构

```text
reelmark
├── 后端 API 服务（internal/api，零 HTML / 零模板 / 零前端静态依赖）
│   ├── /healthz
│   ├── /api/* & /api/v1/*（JSON REST，双栈认证：Bearer Token + Cookie，可选 CORS）
│   ├── /api/v1/media/{id}/stream（GET / HEAD / Range / If-Range / ETag）
│   ├── /api/v1/events（SSE：扫描 / 整理 / 转码进度）
│   ├── /api/v1/openapi.yaml（面向 Android / 第三方客户端的 OpenAPI 3.0 契约）
│   ├── 扫描器（按需触发 / 可选定时，单 goroutine，流式）
│   ├── 整理执行器（单队列，串行执行 batch）
│   └── SQLite（单连接池，WAL）
├── 独立纯静态 Web 前端（web/，无任何 Go html/template 依赖）
│   ├── login.html / files.html / organize.html / settings.html / mobile.html
│   └── static/api.js（前端统一 API SDK，支持同源或跨源 REELMARK_API_BASE）+ 业务脚本
└── 静态前端托管层（internal/webui，可按需挂载或关闭）
    ├── 页面路由 & 移动端 UA 跳转（/ -> /m 或 /files）
    └── PWA 资源（manifest.webmanifest / sw.js / icons）
```

### 运行模式

- **默认一体化模式**（`reelmark`）：`internal/web` 装配 `internal/api` + 内嵌 `web/`，单容器开箱即用，同时服务 Web 浏览器与独立 Android App。
- **纯后端 API 模式**（`reelmark -api-only` 或 `REELMARK_API_ONLY=1`）：完全不挂载任何 Web 前端路由，仅提供 `/healthz`、`/api/*`、`/api/v1/*`，适合专供 Android App 或外置 Nginx/Caddy 托管静态前端。
- **外挂前端模式**（`reelmark -web-dir ./web` 或 `REELMARK_WEB_DIR=./web`）：直接从磁盘托管静态前端文件，修改前端无需重新编译 Go 二进制。

- 所有写操作串行化（`sync.Mutex` + 单写连接），避免 SQLite `SQLITE_BUSY`。
- 进程内无长驻 worker：扫描/整理/转码都是按需启动的 goroutine（转码后续是外部 ffmpeg 进程）。
- 优雅关闭：`signal.NotifyContext`，等待进行中的整理批次写完当前文件。

## 2. 配置 `config.toml`

```toml
[server]
listen       = "0.0.0.0:8099"
base_url     = ""            # 反代子路径，如 "/reelmark"
trust_proxy  = false
cors_origins = []            # 允许跨域访问 API 的前端源（如 ["http://localhost:5173"]）；原生 App 无需配置

[auth]
username      = "admin"
password_hash = ""          # argon2id；用 -set-password 或设置页写入

[[sources]]
id      = "main"
name    = "下载库"
path    = "/media/source1"
enabled = true
exclude = ["@eaDir", ".*"]  # 相对源根的 glob，命中则跳过（目录整棵跳过）

[[sources]]
id      = "disk2"
name    = "移动硬盘"
path    = "/media/source2"
enabled = true

[[targets]]
id              = "lib"
name            = "整理库"
path            = "/media/target1"
mode            = "move"          # move | copy
on_conflict     = "rename"        # rename | suffix | skip | overwrite
template        = "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}"
subdir_template = "{{ .Tag }}"      # 按分类建子目录；目标 path 只填库根

[organize]
default_target           = "lib"
require_watched          = true
min_stars                = 1
keep_organized_in_list   = true   # 整理后仍在列表显示（打「已整理」标签）
confirm_organize         = true   # 执行整理前弹确认框

[playback]
watched_threshold      = 0.9   # 0 = 一播就算；1 = 必须播完
save_progress          = true
reset_progress_on_unwatch = true

[scan]
on_start = true
interval = "0"                 # "0" 关闭定时；支持 "1h" / "30m"
follow_symlinks = false

[ui]
confirm_delete = true          # 删除前的二次确认（默认开）
theme          = "auto"

[transcode]                    # 预留，v1 不启用
enabled = false
```

**回写策略**：与 tgshelf 相同——**保留注释的原地改值**（按反射遍历字段、在 TOML 文本里定位 section 与 key，只改值；未变化的行一个字节都不动；缺失的键补进所属 section；原子写 = 同目录临时文件 + rename）。校验失败（`Config.Validate()`）不写文件。

## 3. 数据模型（SQLite）

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE source (
  id      TEXT PRIMARY KEY,
  name    TEXT NOT NULL,
  path    TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE media (
  id            INTEGER PRIMARY KEY,
  source_id     TEXT    NOT NULL,
  rel_path      TEXT    NOT NULL,      -- 相对源根，"/" 分隔
  size          INTEGER NOT NULL,
  mtime_ns      INTEGER NOT NULL,
  inode         INTEGER NOT NULL DEFAULT 0,
  ext           TEXT    NOT NULL,      -- 小写，含点，如 ".mp4"
  duration      REAL    NOT NULL DEFAULT 0,   -- 浏览器回传
  width         INTEGER NOT NULL DEFAULT 0,
  height        INTEGER NOT NULL DEFAULT 0,
  rating        INTEGER NOT NULL DEFAULT 0,   -- 0=未评，1..5
  rated_at      INTEGER NOT NULL DEFAULT 0,
  watched       INTEGER NOT NULL DEFAULT 0,
  watched_at    INTEGER NOT NULL DEFAULT 0,
  position      REAL    NOT NULL DEFAULT 0,   -- 续播秒数
  organized     INTEGER NOT NULL DEFAULT 0,   -- 1 = 已整理（copy 模式下源仍在）
  organized_to  TEXT    NOT NULL DEFAULT '',
  organized_at  INTEGER NOT NULL DEFAULT 0,
  status        TEXT    NOT NULL DEFAULT 'present',  -- present | missing | organized | deleted
  UNIQUE(source_id, rel_path)
);

CREATE INDEX idx_media_state ON media(status, watched, rating);
CREATE INDEX idx_media_scan  ON media(source_id, size, mtime_ns);
CREATE INDEX idx_media_inode ON media(source_id, inode);

CREATE TABLE organize_batch (
  id          INTEGER PRIMARY KEY,
  created_at  INTEGER NOT NULL,
  target_id   TEXT    NOT NULL,
  mode        TEXT    NOT NULL,        -- move | copy
  rule_json   TEXT    NOT NULL,        -- 当时的条件/模板/冲突策略快照
  ok_count    INTEGER NOT NULL DEFAULT 0,
  fail_count  INTEGER NOT NULL DEFAULT 0,
  status      TEXT    NOT NULL         -- running | done | failed | undone
);

CREATE TABLE organize_item (
  batch_id  INTEGER NOT NULL,
  media_id  INTEGER NOT NULL,
  src_path  TEXT    NOT NULL,
  dst_path  TEXT    NOT NULL,
  size      INTEGER NOT NULL,
  error     TEXT    NOT NULL DEFAULT '',
  undone_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE transcode (               -- 预留
  id         INTEGER PRIMARY KEY,
  media_id   INTEGER NOT NULL,
  profile    TEXT    NOT NULL,
  status     TEXT    NOT NULL,         -- queued | running | done | failed
  progress   REAL    NOT NULL DEFAULT 0,
  out_path   TEXT    NOT NULL DEFAULT '',
  error      TEXT    NOT NULL DEFAULT '',
  started_at INTEGER, finished_at INTEGER
);

CREATE TABLE setting (                 -- 仅存放无法进 config 的运行态（如上次浏览目录）
  key TEXT PRIMARY KEY, value TEXT NOT NULL
);
```

### 为什么用 `id` 而不是路径做身份

tgshelf 用相对路径当 key，文件一移动/改名，评分和已看就丢。reelmark 把 `id` 当身份，`rel_path` 只是「当前在哪」，扫描时按下面的规则把记录对上。

## 4. 扫描与身份识别

**触发**：启动（`scan.on_start`）、手动（`POST /api/scan`）、定时（`scan.interval > 0`）、整理/删除后本地增量更新。

**单源算法（流式，不建全量内存表）**

```text
walk(源根) 每个普通文件 f:
  rel  = f 相对源根
  ext  = 小写扩展名
  if 扩展名不在媒体白名单 且 不是需要记录的类型: skip
  if exclude 命中: skip

  row = SELECT id,size,mtime_ns,inode FROM media WHERE source_id=? AND rel_path=?
  if row 存在:
      if size==f.size && mtime_ns==f.mtime_ns: touch 跳过（不变）
      else: UPDATE size,mtime_ns,inode,duration=0(如容器变了)     ← 内容变了
  else:
      r2 = SELECT id FROM media WHERE source_id=? AND inode=? AND size=? AND status!='deleted'
      if r2 存在:  UPDATE rel_path=rel, mtime_ns=…  （改名/移动，继承评分/已看/进度）
      else:        INSERT 新记录（rating=0, watched=0）
```

**收尾**：遍历结束后，对「本次没见到的」`status='present'` 记录标 `missing`（不删行，文件回来时按 `(size, inode)` 或 `rel_path` 恢复）。`status='deleted'` 的记录保留 30 天后清理（可配）。

**并发/进度**：单 goroutine，每 500 条一个事务；通过 SSE 推 `{source, seen, total_estimate, phase}`。

**白名单**：视频 `mp4 m4v webm mov mkv ts avi flv wmv mpg mpeg`，音频 `mp3 m4a aac ogg oga opus flac wav`。可配置 `[scan] extra_ext`。

## 5. 播放与进度

- `GET /api/media/{id}/stream`：
  - `naming.SafeJoin(源根, rel_path)` 得到绝对路径，`os.Open` 后 `http.ServeContent`（自动处理 Range / If-Range / ETag）。
  - `Content-Type` 按扩展名精确映射；`Content-Disposition: inline`；`?download=1` → `attachment; filename*=UTF-8''…`。
  - 不存在的文件返回 404 并把记录标 `missing`。
- 浏览器 `loadedmetadata` → `POST /api/media/{id}/progress`（带 `duration/width/height`，首次写库，后续不再写）。
- `timeupdate` 节流（5 秒）上报 `position`；`pause` / `pagehide`（`navigator.sendBeacon`）也上报一次。
- 服务端：若 `duration > 0 && position / duration >= watched_threshold` → `watched=1, watched_at=now`；`ended` 事件直接 `watched=1`。
- 续播：打开时 `position` 落在 `(5s, duration-5s)` 区间则 `currentTime = position`。

## 6. 整理流程

```text
preview(条件)                 run(条件, target_id, 可覆盖 mode/template)
   │                             │
   ├─ 查 media（分页/流式）      ├─ 建 organize_batch(status=running)
   ├─ 计算目标名（模板）         ├─ 逐条：organizeOne()
   ├─ 检查冲突（os.Lstat）       │    ├─ 渲染名 → Sanitize → 加扩展名
   └─ 返回计划（不写盘）         │    ├─ 目标子目录 MkdirAll(0700)
                                 │    ├─ 冲突策略处理
                                 │    ├─ move: rename / 跨盘 copy+verify+remove
                                 │    ├─ copy: O_EXCL copy
                                 │    ├─ 写 organize_item
                                 │    └─ 更新 media（status/organized/organized_to）
                                 ├─ 每 N 条推 SSE 进度
                                 └─ 结束：status=done，回执 {ok, fail[]}
```

**单文件安全规则（沿用并加强 tgshelf 的做法）**

1. 源路径 `SafeJoin(源根, rel_path)`；目标路径 = `SafeJoin(目标根, subdir_template 渲染结果)` → 再 `SafeJoin(…, 工作区/整理中心传入的额外 subdir)` → 再拼模板渲染名。三段依次拼接，**目标根目录只应是库根**（如 `/media/target1`），按分类分层交给 `subdir_template = "{{ .Tag }}"`。
2. 渲染名过 `Sanitize`（`/ \ : * ? " < > |`、控制字符、BOM、尾部点空格、Windows 保留名、`..`、长度按字节截断且不切断 UTF-8）。
3. 模板输出再过一次 `SafeJoin` 校验（防止模板里写 `../`）。
4. 目标已存在：按 `on_conflict` 处理；`rename` 最多尝试 1000 次 ` (n)`；`suffix` 生成 6 位 `[a-z0-9]`，冲突重生成（最多 12 次）；`overwrite` 需显式配置。
5. `copy` 用 `O_CREATE|O_EXCL|O_WRONLY, 0600`，写完比对大小；失败删除半成品。
6. `move` 跨盘：复制到 `dst.tmp` → `fsync` → `rename` 到 `dst` → 校验大小 → 删源。
7. 权限：文件 `0600`，新目录 `0700`（与容器非 root uid 一致）。

**撤销**

- 逐条读 `organize_item`（`undone_at = 0`）：`move` → 把 `dst_path` 搬回 `src_path`（源目录不存在则重建）；`copy` → 删 `dst_path`，源不动。
- 目标不在了/被改过 → 记 `error` 跳过，不中断整批。
- 撤销后 `media.status = present`、`organized = 0`、`organized_to = ''`；`organize_batch.status = undone`。

## 7. 整理与命名

**模板**：Go `text/template`，`missingkey=error`。

| 变量 | 含义 |
|---|---|
| `{{ .Stars }}` | 1–5 |
| `{{ .Tag }}` | 文件所在目录名（根目录时 `未分类`） |
| `{{ .Name }}` | 原名去扩展名、去 `<频道ID>_<消息ID>_<文件ID>_` 前缀、去 ` (n)` 后缀；剥空则 `未命名` |
| `{{ .Original }}` | 原始文件名（去扩展名） |
| `{{ .Ext }}` | 扩展名（不含点） |
| `{{ .Date }}` | 整理日期 `2006-01-02` |
| `{{ .Duration }}` | 时长 `mm:ss`（未知为空） |
| `{{ .Width }}` / `{{ .Height }}` | 分辨率（未知为 0） |
| `{{ .Index }}` | 本批次内的序号（从 1 开始） |
| `{{ .Source }}` | 源 id / 名字 |

| 函数 | 作用 |
|---|---|
| `pad n s` | 左补零（`pad 2 .Index` → `01`） |
| `trunc n s` | 按字符截断 |
| `lower` / `upper` | 大小写 |
| `sanitize` | 显式净化（渲染后仍会统一净化一次） |
| `now` / `date` | 时间 |

- **子目录模板**：`subdir_template` 独立渲染（推荐 `{{ .Tag }}`，即按分类建子目录），每一级都过 `Sanitize`，再 `SafeJoin` 到目标根。
- **额外子目录**：工作区/移动端/整理中心传入的 `subdir` 参数会追加在子目录模板之后（同样 `Sanitize` + `SafeJoin`），留空则只有子目录模板这一层。
- **落点预览**：`POST /api/settings/preview-name` 接受 `target_id` + `subdir`，返回与实际整理完全一致的 `path`（相对目标根）与 `abs`（绝对路径）。
- **扩展名**：若渲染结果已带同名扩展名则不重复追加；否则追加原扩展名。
- **预览**：整理条上实时显示最终文件名（浏览器里用同一套规则的 JS 镜像；服务端 `preview` 接口是权威结果）。

## 8. 删除

- `DELETE /api/media/{id}?confirm=1`（批量走 `POST /api/media/batch` `action=delete`）。
- 服务端删除前**再校验一次** `SafeJoin` 与文件类型（只删普通文件，拒绝目录/符号链接）。
- 删物理文件 → `status='deleted'`、`deleted_at=now`；写审计日志（`/data/reelmark.log`，含路径/大小/时间）。
- 前端二次确认：`[ui] confirm_delete = true` 时弹窗（列出数量与总大小）；设为 `false` 时点击即删（仍写日志）。
- 目标目录里的文件（已整理的）v1 不提供删除入口。

## 9. 安全

| 面 | 措施 |
|---|---|
| 路径穿越 | 所有用户传入路径都是「源 id + 相对路径」或「目标 id + 相对路径」，统一 `SafeJoin`（拒绝 `..`、绝对路径、反斜杠、NUL、符号链接逃逸） |
| 鉴权 | 单用户 + argon2id；会话 cookie `HttpOnly; SameSite=Lax; Path=/`；`base_url` 下加 `Secure`（由反代 TLS 决定） |
| CSRF | 所有非 GET 请求要求 `X-Requested-With: fetch` 或同源 `Origin` 校验；表单带一次性 token |
| 暴力破解 | 登录失败计数，按 IP 限速（5 次/分钟，指数退避） |
| 限流 | 进度上报接口按 media_id 节流（最小 1s 间隔） |
| 上传 | 无上传功能 |
| 容器 | 非 root（65532），`read_only` 根文件系统 + 只挂必要目录（可选） |
| 日志 | 不记录密码/会话 cookie；记录整理与删除操作 |

## 10. 资源占用控制

- 单二进制，模板 embed；不引第三方前端库。
- SQLite 连接池 `MaxOpenConns(1)` + `SetMaxIdleConns(1)`，WAL，`busy_timeout=5000`。
- 扫描与整理都是流式 + 分批事务，内存恒定。
- 列表接口分页；SSE 无订阅者时不占资源。
- 不做后台定时任务除非用户配置了 `scan.interval`。
- 可选：`GOMEMLIMIT=64MiB`（compose 环境变量）防止内存峰值。

## 11. 按需转码（M4 已实现，默认关闭）

`[transcode] enabled = true` 后在播放器工具栏（或解码失败提示里）出现「转码播放」按钮。

1. `POST /api/media/{id}/transcode {profile, force}`：检查开关与 ffmpeg 可执行文件，写入/复用 `transcode` 表记录（唯一键 `media_id + profile`）并入内存队列；已完成且缓存文件仍在时直接复用。
2. 队列并发由 `transcode.concurrency` 控制（1–8）；外部按需拉起 `ffmpeg` 进程，输出 `/cache/{media_id}/{profile}/out.mp4`（先写 `.part`，成功后原子 rename）。编码统一 H.264 `yuv420p` + AAC 96k、`+faststart`，便于浏览器直接播放。
3. 解析 `ffmpeg -progress pipe:1` 的 `out_time_us`/`out_time_ms` 计算百分比，节流 500ms 写库并推 SSE `transcode` 事件；重启时把残留 `queued/running` 标为失败。
4. 前端轮询 `GET /api/media/{id}/transcode?profile=…` 显示百分比；完成后自动切到 `GET /api/media/{id}/stream?variant={profile}`，该变体同样支持 Range/206 与 ETag。
5. 档位：`540p`、`720p`、`1080p`；缩放高度取 `min(目标高度, 原高度)` 避免把小片放大，CRF 28/28/26。
6. 缓存 LRU：每次完成转码后检查总占用，超过 `cache_max_mb` 时按目录修改时间从旧到新删除，直到回到上限内。手动删除缓存目录不会报错，状态会显示为 `stale` 并可在下次触发时重转。
7. 纯直连部署可用 Docker `--build-arg INSTALL_FFMPEG=false` 得到不含 ffmpeg 的 slim 镜像。

## 12. 目录结构（代码布局，供实现参考）

```text
reelmark/
├── cmd/reelmark/main.go          # 入口、flag、信号
├── internal/
│   ├── config/                   # 加载 / 校验 / 保留注释回写
│   ├── store/                    # SQLite 打开、迁移、media/organize 查询
│   ├── scan/                     # 流式扫描、身份识别
│   ├── naming/                   # SafeJoin / Sanitize / 模板渲染 / UniquePath
│   ├── organize/                 # OrganizeFile / batch / undo
│   ├── media/                    # 扩展名白名单、MIME
│   ├── auth/                     # argon2id、cookie 会话、限速
│   └── web/                      # 路由、handlers、templates、SSE、PWA
├── docs/
├── deploy/Dockerfile
└── docker-compose.yml.example
```
