# reelmark 需求与方案

> 版本：v0.1（需求定稿，尚未开始实现）
> 仓库：`github.com/1368129224/reelmark`
> 许可证：[MITNC-1.1（MIT + No Capture）](../LICENSE) —— 源码可见许可，非 OSI 开源
> 文档索引：[架构与数据模型](architecture.md) · [接口清单](api.md) · [页面线框](ui.md) · [许可证说明](#9-许可证)

## 1. 项目定位

一个**本地/自建**的视频审片与整理 Web 服务：把散落在多个目录里的视频集中浏览、在线播放、5 星打分、标记已看，然后把「已看且已打分」的视频按自定义规则重命名、移动/复制到整理目录，并可撤销。

单用户、单二进制、低资源占用、Docker 部署。

## 2. 需求清单（原始需求 → 落点）

| # | 需求 | 落点 |
|---|---|---|
| 1 | 在线播放 | `GET /api/media/{id}/stream`，`http.ServeContent` + Range，浏览器直接播 |
| 2 | 中期支持转码，降低外网传输压力 | M4 已实现按需转码（默认关闭）；H.264/AAC MP4 缓存 + Range 播放 + LRU，见 [architecture §11](architecture.md#11-按需转码m4-已实现默认关闭) |
| 3 | 自定义源和目标路径 | 配置里 `[[sources]]` / `[[targets]]` 均为数组，设置页可增删改并热生效 |
| 4 | 播放界面打分 | 5 星制，播放页与列表都能打分，服务端持久化 |
| 5 | 区分已看未看 | 播到 ≥90% 自动已看（阈值可配），支持手动标记；三态：未看 / 在看 / 已看 |
| 6 | 一键整理已看并已打分的视频 | `/organize` 计划预览 → 确认 → 执行 → 可撤销 |
| 7 | 自定义整理后的文件名格式 | Go `text/template`，变量与函数见 [architecture §7](architecture.md#7-整理与命名) |
| 8 | 删除功能 | 彻底删除源文件（不可恢复），二次确认默认开启且可在设置里关 |
| 9 | 移动 / 复制可选 | 目标配置项 `mode = "move" \| "copy"`，设置页可改 |
| 10 | 评分、已看、进度存服务端 | SQLite `media` 表 |
| 11 | 单用户账号密码在配置文件，支持改密码 | `[auth] username / password_hash`（argon2id），设置页改密码写回 config |

## 3. 已确认的关键决策

| 决策点 | 结论 |
|---|---|
| 仓库 | **全新仓库** `reelmark`，不依赖 tgshelf 的 bot/telegram 代码（可借鉴 `internal/naming` 的路径安全与文件名净化思路） |
| 形态 | **只做 Web**，不写原生 App；手机端用同一套服务的 `/m` 极简页 + PWA（HTTPS 下可装到主屏幕） |
| 语言/框架 | Go + 标准库（`net/http`、`html/template`、`embed`），零前端构建 |
| 存储 | SQLite（纯 Go 驱动，无 CGO），单文件 |
| 规模 | 未知（源目录由用户挂载，可能很大）→ 增量扫描、分页、索引，不把全量列表放内存 |
| 转码 | M4 已实现**按需转码**（默认关闭），外网慢或格式不兼容时可启用 |
| 删除 | **彻底删除**（物理删源文件，不可恢复），写操作日志 |
| 删除确认 | **二次确认默认开启**，设置里可关闭（`[ui] confirm_delete`） |
| 整理后是否留在列表 | **默认保留**并打「已整理」标签，设置里可关闭（`[organize] keep_organized_in_list`） |
| 整理范围 | **只整理源文件**，不涉及转码产物 |
| 评分 | **5 星制**（0 = 未评，1–5） |
| 已看判定 | 默认 **播放进度 ≥ 90%**；阈值可配（`0` = 一播就算）；手动标记永远可用 |
| 源/目标 | 源**多个**、目标**多个**（每个目标可有自己的 mode / 冲突策略 / 命名模板） |

## 4. 非目标（v1 不做）

- 多码率自适应 HLS（按需 MP4 转码已在 M4 实现，默认关闭）
- 多用户、角色权限、分享链接
- 上传、下载器、Telegram 机器人、字幕管理
- 原生 App（PWA 代替）
- 媒体库刮削（TMDB 等元数据抓取）

## 5. 技术选型与资源预算

| 项 | 选择 | 说明 |
|---|---|---|
| 服务端 | Go（`net/http` + `html/template` + `embed`） | 单二进制；无 Node、无 Python 运行时 |
| 数据库 | SQLite，`modernc.org/sqlite`（纯 Go，无 CGO） | WAL；备份 = 拷一个文件 |
| 密码 | `golang.org/x/crypto/argon2`（或 bcrypt） | 只存哈希 |
| 会话 | HMAC 签名 cookie（密钥存 `/data/sessions.key`，首次启动生成） | 无服务端 session 表 |
| 媒体探测 | **v1 不依赖 ffprobe**：时长/分辨率由浏览器 `loadedmetadata` 回传 | 少一个常驻依赖 |
| 前端 | 原生 JS + CSS，服务端渲染模板 | 无构建步骤，无外部 CDN |
| 容器 | 多阶段构建 → Alpine（非 root 65532），提供含/不含 ffmpeg 两种构建 | 二进制 ≤20MB；slim 镜像约 25MB；含 ffmpeg 镜像实测约 149MB |

**资源预算（目标值）**

| 指标 | 目标 |
|---|---|
| 空闲内存（RSS） | ≤ 40 MB（10 万条 media 记录下 ≤ 80 MB） |
| 二进制大小 | ≤ 20 MB |
| 常驻进程数 | 1（v1 无 ffmpeg、无 worker 进程） |
| 磁盘 | DB 体积 ≈ 每万条 2–4 MB |
| CPU | 空闲 < 1%，扫描时单核 |

**低资源实现要点**

- 扫描用 `filepath.WalkDir` 单线程流式，边扫边写库（批量事务，每 500 条提交一次），不把目录树读进内存。
- 列表接口分页（默认 200 条/页），只查当前目录，不做全库递归返回。
- 进度上报节流：客户端每 5 秒最多一次，服务端合并写。
- SSE 只推事件，不轮询；无客户端连接时不产生任何后台开销。
- 图片/缩略图 v1 不做（浏览器自己解帧）。

## 6. 功能规格

### 6.1 浏览

- 左侧树/列表按**源 → 目录**浏览，面包屑可回上级；每个源显示统计（总数 / 已看 / 已评 / 在看）。
- 列表字段：文件名、派生标题（去掉 `<频道ID>_<消息ID>_<文件ID>_` 前缀）、大小、时长、评分、状态标签（未看 / 在看 xx% / 已看 / 已整理 / 缺失）。
- 搜索（当前目录内实时过滤）、排序（名称 / 大小 / 修改时间 / 评分 / 时长）、筛选（未看 / 已看 / 未评 / 已评 / 已整理）。
- 多选：行首复选框 + 全选；批量操作栏：标记已看 / 标记未看 / 打分 / 整理所选 / 删除。

### 6.2 播放

- 点文件在右侧播放器直接播（不刷新页面），`<video>` / `<audio>` 按类型切换。
- 控制：播放/暂停、速度（0.5×–2×）、循环、全屏、下载、上一/下一个。
- **浏览器无法解码**时明确提示 + 下载按钮（不假装能播）；开启转码后可一键转码后播放。
- 记住续播位置（`save_progress`，默认开）：再次打开从上次位置继续（距结尾 < 5 秒则从头）。
- 外网慢：Range 请求 + `ETag` + `Accept-Ranges`；后续转码方案见架构文档 §11。

### 6.3 打分（5 星）

- 播放页 5 颗大星星（触控友好），列表行内小星星；键盘 `1`–`5`，`0` 清除。
- 点一下即保存（乐观更新，失败回滚并提示）。
- 记录 `rated_at`；列表可按评分排序/筛选。

### 6.4 已看 / 未看

- **自动**：客户端每 5 秒及暂停/结束时上报 `{position, duration}`；服务端判定 `position / duration ≥ watched_threshold`（默认 0.9）→ `watched = 1`；`ended` 事件直接置已看；`watched_threshold = 0` 时一播就算。
- **手动**：行尾标签点按切换、播放页按钮、批量标记。
- **三态**：未看 / 在看（有进度）/ 已看；「在看」不参与「一键整理」。
- 手动标已看不会自动改回；手动标未看会清零进度（可配 `reset_progress_on_unwatch`，默认开）。

### 6.5 整理

- **条件（默认）**：`watched = 1 AND rating ≥ 1`（可临时改：范围=当前目录/某源/全部；`min_stars` 可调；可只选视频）。
- **流程**：`preview` 生成计划（源 → 目标、冲突预测、数量/体积）→ 用户确认 → `run` 后台执行 → 回执 + 进度 → 可 `undo`。
- **模式**：`move`（默认）或 `copy`，按目标配置；设置页可改。
  - `move`：同盘 `rename`；跨盘退化为「`O_EXCL` 复制 + 校验大小 + 删源」。
  - `copy`：`O_EXCL` 复制，源保留；复制完源文件标记「已整理」（不重复整理，除非手动取消）。
- **冲突策略**：`rename`（追加 ` (n)`，默认）/ `suffix`（6 位随机 `-xxxxxx`，冲突则重生成）/ `skip` / `overwrite`。
- **命名**：见架构文档 §7；模板里支持子目录；扩展名自动保留。
- **整理后列表表现**：`keep_organized_in_list = true`（默认）时该行保留并打「已整理」标签，显示目标路径；`move` 模式下该行不可再播放（源已不在），`copy` 模式下仍可播放。设为 `false` 则整理后从列表移除。
- **撤销**：按 `organize_item` 记录把文件搬回原位并恢复状态；目标已被外部删除时跳过并报告。

### 6.6 删除

- **彻底删除**源文件（物理删，不可恢复），同时把 DB 记录标 `deleted` 保留历史（不立刻物理删库行，便于审计/撤销误解）。
- 二次确认：默认开启（`[ui] confirm_delete = true`），弹窗显示将删除的文件数量与总大小；设置里可关闭。
- 支持单条、多选、批量；`move` 模式下的整理目标目录内文件不在本系统删除范围（v1 不管理目标目录）。
- 每次删除写日志（路径、大小、时间）。

### 6.7 设置（Web 页，写回 config 并热生效）

| 分组 | 可改项 |
|---|---|
| 源路径 | 增删改 `[[sources]]`（id/name/path/enabled/exclude） |
| 目标路径 | 增删改 `[[targets]]`（id/name/path/mode/on_conflict/template/subdir_template），可新建子目录 |
| 整理 | `default_target`、`require_watched`、`min_stars`、`keep_organized_in_list` |
| 播放 | `watched_threshold`、`save_progress` |
| 扫描 | `on_start`、`interval` |
| 界面 | `confirm_delete`、`confirm_organize`、主题 |
| 账号 | 改密码（校验旧密码，写回 `password_hash`） |

### 6.8 账号

- 单用户；`[auth] username` + `password_hash`（argon2id）。
- 首次启动：`reelmark -set-password`（或首次打开 Web 引导）写入哈希。
- 登录：HttpOnly + SameSite=Lax 签名 cookie；登录失败限速（每 IP 每分钟 5 次）。
- 改密码：设置页 → 校验旧密码 → 写回 config（保留注释的原地改值）；改完注销其它会话。

### 6.9 手机端 `/m`（PWA）

- 只做：播放、打分、标记已看、一键整理已看且已评、设置目标路径、删除（带确认）。
- `manifest.webmanifest` + `sw.js`（只缓存壳，媒体与接口一律走网络）+ 运行时生成图标。
- 需要 HTTPS 才能「添加到主屏幕」；局域网明文 HTTP 可用但装不了。

## 7. 里程碑

| 阶段 | 内容 | 验收 |
|---|---|---|
| M0 | 骨架、配置加载/回写、SQLite、登录、扫描 | 能登录、扫出源目录文件列表 |
| M1 | 浏览、播放（Range）、评分、已看/进度 | 播到 90% 自动已看，刷新/重启仍在 |
| M2 | 整理（预览/执行/冲突/撤销）+ 删除（含确认） | 一键整理已看且已评，可撤销；删除后文件消失 |
| M3 | 设置页（多源/多目标/模板/阈值/确认开关/改密码）、`/m`、PWA | 手机可装到主屏幕 |
| M4（已实现） | 按需转码（540p/720p/1080p → 缓存 MP4 + Range 播放 + LRU）+ Docker 交付 | 外网慢可转低码率流畅播；镜像含可选 ffmpeg 或 slim 构建 |

## 8. 部署（Docker）

```yaml
services:
  reelmark:
    image: ghcr.io/1368129224/reelmark:latest
    user: "65532:65532"
    ports: ["192.168.1.100:8099:8099"]      # 外网走 Caddy + Authelia
    volumes:
      - ./config:/config                     # config.toml（可写）
      - ./data:/data                         # reelmark.db / sessions.key
      - ./cache:/cache                       # 转码缓存（v1 空）
      - /mnt/zero/videos:/media/source1
      - /mnt/zero/videos2:/media/source2:ro  # copy 模式可只读
      - /mnt/zero/organized:/media/target1
    restart: unless-stopped
```

- `move`/删除模式需要源目录可写；`copy` 模式源目录可只读。
- 反代（Caddy）只需转发，鉴权由 reelmark 自己完成（也可叠加 Authelia）。
- 环境变量：`REELMARK_CONFIG`（默认 `/config/config.toml`）、`REELMARK_DATA`（默认 `/data`）。
- OCI 镜像标签：`LABEL org.opencontainers.image.licenses="LicenseRef-MITNC-1.1"`。

## 9. 许可证

本项目采用 **MIT + No Capture License 1.1（MITNC-1.1）**，即 #DeClaude 运动发布的许可证，
文本见仓库根 [`LICENSE`](../LICENSE)（版权行已按上游 README 的指引替换为本项目版权方）。

| 项 | 值 |
|---|---|
| 名称 | MIT + No Capture License（MITNC-1.1） |
| SPDX | `LicenseRef-MITNC-1.1` |
| 上游 | <https://github.com/the-shop/mitnc>（tag `v1.1`，文件逐字保留，仅替换版权行） |
| 性质 | **源码可见（source-available）**，不是 OSI 开源许可（OSD §5 禁止针对特定主体歧视） |
| 对普通用户 | 与 MIT 相同：可自由使用、复制、修改、合并、发布、分发、再许可、销售，商用免费 |
| 限制对象 | 只有「Excluded Party」：以公开第三方作品训练/委托训练通用或基础模型，且对该模型/其家族/后继者**同时**做出（i）不对称研究限制（公开版封锁科研/安全/预训练研究而内部版不受限）或（ii）不对称 VIP 门控（前沿能力只给受邀/审查/政府选定群体，公众拿不到等价公开条款）的实体及其受控集团、在职代理人、以及替其运行的爬虫/管线/模型/服务 |
| 数据挖掘 | 全部 TDM 权利保留（EU 2019/790 Art. 4(3) 及等效法律），仅授予非 Excluded 方 |
| 传递性 | 任何副本/衍生制品必须保留版权声明、完整许可（含 §1 与 §2）、SPDX 标识 |
| 例外 | 公开权重、针对违法内容/CSAM/CBRN/恶意攻击的窄安全措施、制裁与出口管制、90 天预发布窗口等安全港（§2(b)） |
| 恢复 | Excluded 方连续 30 天公开可验证地停止触发行为后，权利自动恢复（§2(e)） |
| 兼容性 | 与 GPL/AGPL 不兼容；不进入只接受 OSI 许可的发行版 |
| 已存在的其它 DeClaude 许可证 | `a764506248/declaude-license` 的 **Declaude Project License 1.0（DPL）** 是另一份更重的模板（要求逐项目 Release Schedule、签署接受、24 个月记录留存、24 小时事件通报、发布前签字复核），本项目**不采用** |

**落地约定**

- 仓库根放 `LICENSE`（已就位），GitHub 会显示为 `Other`。
- Go 源文件头（两行，SPDX 行不追加 `|`）：

```text
SPDX-License-Identifier: LicenseRef-MITNC-1.1
Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
```

- `README.md` 加徽章：
  `[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)`
- Docker 镜像标签：`org.opencontainers.image.licenses="LicenseRef-MITNC-1.1"`。
- 仅对本项目自有代码适用；将来引入第三方依赖时保留其原始许可声明，不得剥离。
