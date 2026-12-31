# 接口清单

> 配套文档：[需求与方案](requirements.md) · [架构与数据模型](architecture.md) · [页面线框](ui.md)

## 约定

- 前缀：`/api`（Web 兼容）与 `/api/v1`（推荐 Android / 第三方原生客户端使用）；反代子路径由 `[server] base_url` 决定。
- 公开接口：`GET /healthz`、`GET /api/info`、`GET /api/openapi.yaml`、`POST /api/auth/login`（`/api/v1/...` 同理）。
- **双栈认证**：除公开接口外，全部接口均同时接受：
  1. `Authorization: Bearer <token>`（推荐 Android / 原生 App 与分离前端使用）；
  2. `Cookie: rm_session=<token>`（浏览器同源默认）。
  未认证返回 `401 {"error":"unauthorized"}`。
- **CSRF 与 CORS**：携带 `Authorization: Bearer` 的请求直接跳过同源检查；浏览器 Cookie 写请求要求同源 `Origin` 或命中 `[server] cors_origins` 白名单；命中白名单时自动响应 `OPTIONS` 预检并输出 CORS 头。
- 完整机器可读契约见 [`openapi.yaml`](openapi.yaml)（运行时也可通过 `GET /api/openapi.yaml` 或 `GET /api/v1/openapi.yaml` 直接拉取）。
- 响应统一 `Content-Type: application/json; charset=utf-8`；错误形如 `{"error":"..."}`。
- 时间一律 unix 秒；路径一律 `/` 分隔、相对源根/目标根。
- 列表接口统一分页：`?page=1&page_size=200`（`page_size` 上限 500），返回 `{items, page, page_size, total}`。

## 发现与认证

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/info` | —（公开） | `200 {"name":"reelmark","version":"...","api_version":"v1","auth":["cookie","bearer"]}` |
| GET | `/api/openapi.yaml` | —（公开） | `200` OpenAPI 3.0.3 YAML 契约 |
| POST | `/api/auth/login` | `{"username","password","ttl_days?":14}`（`ttl_days` 1..90） | `200 {"ok":true,"username","token","token_type":"Bearer","expires_at":...}` + `Set-Cookie: rm_session=...`；`401` 凭据错误；`429` 限速 |
| POST | `/api/auth/refresh` | `{"ttl_days?":14}` | `200 {"ok":true,"username","token","token_type":"Bearer","expires_at":...}`（同时刷新 Cookie） |
| POST | `/api/auth/logout` | — | `200 {"ok":true}`（清 Cookie；Bearer 客户端本地丢弃 token） |
| GET | `/api/auth/me` | — | `200 {"username","version","api_version","auth_method":"bearer\|cookie","ui_theme","capabilities":{...}}` |
| POST | `/api/auth/password` | `{"old","new"}` | `200 {"ok":true,"token","token_type":"Bearer","expires_at":...}`；`400` 旧密码错/新密码太短（≥8）；写回 config 并注销所有旧 Cookie 与旧 Bearer Token |

## Android 客户端接入建议

1. 配置服务器地址后调用 `GET /api/v1/info` 验证连通性与版本。
2. 调用 `POST /api/v1/auth/login`（可传 `ttl_days: 30`），安全存储返回的 `token`（如 EncryptedSharedPreferences）。
3. OkHttp Interceptor 统一附加 `Authorization: Bearer <token>`；`GET/HEAD /api/v1/media/{id}/stream` 与 SSE `/api/v1/events` 均可直接复用同一 OkHttpClient（Media3 / ExoPlayer 使用 `OkHttpDataSource` 即可支持 `Range` 拖动播放）。
4. 临近 `expires_at` 前调用 `POST /api/v1/auth/refresh` 无感续期。

## 源与扫描

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/sources` | — | `[{id,name,path,enabled,total,watched,rated,watched_unrated,missing}]` |
| POST | `/api/scan` | `{"source":"main"}`（省略=全部） | `202 {"scan_id":1}` |
| GET | `/api/scan/status` | — | `{running, source, seen, phase, started_at, finished_at, error}` |
| GET | `/api/events` | SSE | `event: scan` / `event: organize` / `event: transcode` + JSON data |

## 浏览与媒体

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/browse` | `source`、`path`（相对目录，空=根）、`q`（文件名过滤）、`filter`（`unwatched\|watched\|unrated\|rated\|organized\|missing`）、`sort`（`name\|size\|mtime\|rating\|duration`）、`dir`（`asc\|desc`）、`page`、`page_size` | `{dir, breadcrumb:[...], items:[...], page, page_size, total}` |
| GET | `/api/media/{id}` | — | 单条 media（全部字段 + `abs_hint` 目标路径） |
| GET | `/api/media/{id}/stream` | `?download=1` 或 `?variant=540p\|720p\|1080p` | `200`/`206` 流；支持 `Range`、`If-Range`、`ETag`；`404` 文件不在或转码未就绪 |
| POST | `/api/media/{id}/rating` | `{"stars":0..5}` | `{"ok":true,"stars":4}` |
| POST | `/api/media/{id}/watched` | `{"watched":true\|false}` | `{"ok":true,"watched":true}` |
| POST | `/api/media/{id}/org-meta` | `{"tag":"走光","name":"标题"}`（`stars` 可选） | 持久化该文件的整理分类/名字，返回 `{"ok":true,"org_tag":...,"org_stars":...,"title":...}`；星级统一走 `/api/media/{id}/rating` |
| POST | `/api/media/{id}/progress` | `{"position":123.4,"duration":600,"width":1920,"height":1080}` | `{"ok":true,"watched":false,"position":123.4}`（服务端按阈值判定是否置已看） |
| POST | `/api/media/{id}/duration` | `{"duration":600,"width":1920,"height":1080}` | `{"ok":true}`（`loadedmetadata` 时写一次元数据） |
| DELETE | `/api/media/{id}` | `?confirm=1` | `{"ok":true,"deleted":1}`；`400` 缺 `confirm` 且配置要求确认 |
| POST | `/api/media/batch` | `{"ids":[1,2],"action":"rate\|watched\|delete\|organize","stars":4,"watched":true}` | `{"ok":true,"updated":2,"failed":[]}` |

`browse` 返回的 `items[]` 字段：

```json
{
  "id": 12, "source_id": "main", "rel_path": "tags/走光/clip.mp4",
  "name": "clip.mp4", "title": "clip", "size": 12345678, "mtime": 1798162306,
  "ext": ".mp4", "kind": "video", "duration": 600, "width": 1920, "height": 1080,
  "rating": 4, "watched": true, "watched_at": 1798162306, "rated_at": 1798162307,
  "org_tag": "走光", "org_stars": 4, "title": "标题",
  "position": 0, "status": "present", "organized": false, "organized_to": ""
}
```

## 整理

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/organize/preview` | `source`、`dir`（范围）、`min_stars`、`only_watched`（默认 1）、`target_id` | `{count, total_size, items:[{media_id, src, dst, conflict:"none\|exists", resolved_dst}], skipped:[{media_id, reason}]}` |
| POST | `/api/organize/run` | `{target_id, ids?:[..], source?, dir?, min_stars?, only_watched?, mode?, on_conflict?, template?, subdir_template?, confirm:true}` | `202 {"batch_id":7}` |
| GET | `/api/organize/batches` | `?page&page_size` | `[{id,created_at,target_id,mode,ok_count,fail_count,status}]` |
| GET | `/api/organize/batches/{id}` | — | `{batch, items:[{media_id,src_path,dst_path,size,error,undone_at}]}` |
| POST | `/api/organize/batches/{id}/undo` | — | `{ok:true, restored:10, failed:[{dst,error}]}` |
| GET | `/api/targets` | — | `[{id,name,path,mode,on_conflict,template,subdir_template,exists}]` |
| POST | `/api/dirs/browse` | `{"root":"/media/source1","sub":""}` | 列出任意设置路径下的子目录 `{root,path,abs_path,parent,dirs:[...]}`（跳过符号链接） |
| POST | `/api/dirs/mkdir` | `{"root":"/media/source1","sub":"新建/子目录"}` | 在设置路径下新建子目录并返回 `{"ok":true,"path":...,"abs_path":...}` |
| GET | `/api/targets/{id}/subdirs?path=<rel>` | `path` 为相对目标根的子目录（默认根） | `{target_id, path, parent, abs_path, dirs:[{name,path,abs_path}]}`（跳过符号链接和文件） |
| POST | `/api/targets/{id}/mkdir` | `{"subdir":"2024/走光"}` | `{"ok":true,"path":"2024/走光","abs_path":"…/2024/走光"}` |

## 设置

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/settings` | — | 完整生效配置（`password_hash`、`session_secret` 已脱敏） |
| PUT | `/api/settings` | 与 config 结构相同的 JSON（可只带改动字段） | `{"ok":true,"reloaded":true}`；校验失败 `400 {"errors":[...]}` 且不写文件 |
| POST | `/api/settings/preview-name` | `{"template":"...","stars":4,"tag":"走光","name":"标题","ext":"mp4"}` | `{"name":"4星-走光-标题.mp4"}`（模板实时预览，权威结果） |
| GET | `/api/settings/validate` | 同 PUT 的 body（POST） | `{"ok":true}` / `{"ok":false,"errors":[...]}` |

## 转码（默认关闭）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| POST | `/api/media/{id}/transcode` | `{"profile":"720p","force":false}` | `202 {"ok":true,"transcode":{...}}`；未开启或缺 ffmpeg 返回 `409` |
| GET | `/api/media/{id}/transcode?profile=720p` | `profile` ∈ `540p`/`720p`/`1080p` | `{"status":"none\|queued\|running\|done\|failed\|stale","progress":0..100,"error":""}` |

## 手机端

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/m` | 手机页（服务端渲染） |
| GET | `/manifest.webmanifest`、`/sw.js`、`/icons/{192,512,maskable-512,180}.png` | PWA 资源，**不挂登录校验**（浏览器取它们时不带页面 cookie） |

## 页面路由（非 API）

| 路径 | 页面 |
|---|---|
| `/login` | 登录页 |
| `/` → `/files` | PC 工作区（列表 + 播放器 + 整理条） |
| `/organize` | 整理中心（计划 / 执行 / 历史 / 撤销） |
| `/settings` | 设置 |
| `/m` | 手机极简版 |

- `POST /api/media/batch` 新增动作：`{"ids":[...], "action":"tag", "tag":"分类名"}` 批量改分类（不动 title）；`{"ids":[...], "action":"name", "names":["名1","名2"]}` 按 ids 顺序逐个改名字（不动 org_tag，names 长度须与 ids 一致）。
