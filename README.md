# reelmark

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

本地/自建视频审片与整理 Web 服务：多源目录浏览 → 在线播放 → 5 星打分 → 标记已看 → 一键整理「已看且已打分」的视频（移动/复制、自定义命名模板、可撤销）。另带可选按需转码（H.264/AAC 低码率 MP4 + 缓存 + LRU），用于外网慢或浏览器不支持源格式时观看。

单用户、单 Go 二进制、纯 Go SQLite、无前端构建、Docker 部署。

## 功能一览

- **多源 / 多目标**：配置文件或设置页维护多个源目录与多个整理目标，保存即热生效并保留 TOML 注释。
- **在线播放**：`http.ServeContent` 原生 Range（206）、ETag、精确 MIME；支持浏览器解码的 MP4/WebM/MOV/MKV/TS 及常见音频。
- **5 星打分与已看状态**：全部存服务端 SQLite；行内/播放页/键盘打分；手动已看或未看；默认播到 **90%** 自动已看（阈值可配，`0` 为开播即算）；自动记录续播进度。
- **宿主机路径显示**：设置页源/目标路径下方自动显示对应宿主机路径（从容器 mountinfo 换算）；
- **路径聚焦下拉 + 子目录选择与记忆**：设置页的源路径/整理目标路径输入框一获得焦点，就在下方列出子文件夹供快速点选、下钻或新建；整理/设置路径时可弹窗浏览子文件夹或一键「新建并选中」；工作区的 `tag`、名字、目标目录和子目录自动记住上一次填写值。
- **服务端整理元数据**：已看文件的分类、名称和整理星级持久化到 SQLite，刷新/换浏览器/换设备不丢失；
- **整理与撤销**：预览计划（dry-run）→ 二次确认 → 后台队列执行 → 回执与历史 → 一键撤销。支持移动/复制、`rename`/`suffix`/`skip`/`overwrite` 冲突策略、Go `text/template` 文件名与子目录模板、6 位骰子随机后缀。
- **整理后列表**：默认保留并打「已整理」标签（设置里可关）。copy 模式源文件仍可播放。
- **彻底删除**：真实删除源文件并写审计日志；二次确认默认开启、可在设置里关闭。
- **手机客户端与 PWA**：`/m` 只做播放、打分、手动已看、一键整理已看已评、目标设置和删除；`manifest.webmanifest`、SW、图标齐全（HTTPS 下可安装到主屏幕）。
- **按需转码（M4）**：默认关闭；启用后可选择 `540p / 720p / 1080p` 转 H.264/AAC MP4，实时进度，完成后自动切流并支持 Range，超容量按 LRU 淘汰缓存。
- **单用户安全**：argon2id 密码哈希、HMAC 签名 HttpOnly Cookie、登录限速、CSRF 来源校验、`SafeJoin` 防路径穿越与符号链接逃逸。

## 快速开始（本地二进制）

```bash
# 编译（Go 1.24+）
make build

# 首次设置密码（写入 config/config.toml 的 argon2id 哈希后退出）
./bin/reelmark -config config/config.toml -set-password '你的密码'

# 编辑 config/config.toml 添加 [[sources]] / [[targets]]，然后启动
./bin/reelmark -config config/config.toml -data data
# 打开 http://127.0.0.1:8099
```

如果配置文件里没有设置有效密码，服务会拒绝启动并提示先运行 `-set-password`（故意避免无密码暴露文件删除接口）。

## Docker 部署

```bash
cp docker-compose.yml.example docker-compose.yml
mkdir -p config data cache
# 先本地构建镜像（compose 默认使用本地构建的 reelmark:latest）
docker compose build
# 容器 user 必须与源文件属主一致：若源视频是 zooter(1000) 且权限 0600，
# 把 compose 里的 user 改为 "1000:1000"，并执行：
sudo chown -R 1000:1000 config data cache
# 生成配置并写入密码（自动退出，不启动服务）
docker compose run --rm --entrypoint /usr/local/bin/reelmark reelmark \
  -config /config/config.toml -data /data -set-password '你的密码'
# 编辑 ./config/config.toml 的 [[sources]] / [[targets]]（容器内路径），然后启动
docker compose up -d
```

镜像分两种构建方式：

```bash
# 完整镜像：内置 ffmpeg，支持按需转码
docker build -t reelmark:latest .

# 极简镜像：不装 ffmpeg，只做直连播放，体积最小
docker build --build-arg INSTALL_FFMPEG=false -t reelmark:slim .
```

- `move` 模式与删除需要源目录**可写**；纯 `copy` 模式源目录可挂 `:ro`。
- 镜像默认以 uid/gid `65532` 运行；**media 挂载文件属主若是 `zooter(1000)` 且权限 `0600`/`0700`，必须把 compose 的 `user` 改成 `"1000:1000"`（或相应属主）并同样授权本地 `config/data/cache` 目录**，否则会出现能启动但扫不到/整理不动文件。
- 容器内路径必须与 `config.toml` 的 `path` 一致；本地路径写绝对路径或相对于 `config.toml` 所在目录的路径。
- 公网暴露建议放在 Caddy + HTTPS 后（可叠加 Authelia）。本服务自身已有登录鉴权；HTTPS 同时是 PWA 安装的必要条件。

## 配置文件速览

完整字段与模板变量见 [docs/architecture.md](docs/architecture.md)。

```toml
[server]
listen = "0.0.0.0:8099"

[auth]
username = "admin"
password_hash = "$argon2id$..."   # 用 -set-password 或设置页生成，不要手填明文

[[sources]]
id = "main"
name = "下载库"
path = "/media/source1"
enabled = true
exclude = [".*", "@eaDir"]

[[targets]]
id = "lib"
name = "整理库"
path = "/media/target1"
mode = "move"                 # move | copy
on_conflict = "rename"        # rename | suffix | skip | overwrite
template = "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}"
subdir_template = ""          # 如 "{{ .Stars }}星/{{ .Tag }}"

[playback]
watched_threshold = 0.9       # 播到 90% 算已看
save_progress = true

[ui]
confirm_delete = true         # 删除二次确认，可关
theme = "auto"

[organize]
require_watched = true
min_stars = 1
keep_organized_in_list = true

[transcode]
enabled = false               # 按需开启
ffmpeg = "ffmpeg"
cache_max_mb = 4096
concurrency = 1
```

环境变量：`REELMARK_CONFIG`、`REELMARK_DATA`、`REELMARK_CACHE`、`REELMARK_SET_PASSWORD`。

## 快捷键（PC 工作区，焦点不在输入框）

`↑`/`↓` 或 `k`/`j` 切换文件 · `空格` 播放/暂停 · `1`–`5` 打分、`0` 清除 · `w` 标已看/未看 · `f` 全屏 · `/` 搜索。

## 开发与测试

```bash
make test
make test-race
make vet

# 真实 Chrome 端到端（需要 ffmpeg 与 Chrome）
PLAYWRIGHT_PATH=/path/to/playwright node scripts/e2e.cjs
```

## 移动客户端（Android & iOS / LiveContainer）

- **Android 客户端**：见 [android/README.md](android/README.md)
- **iOS 原生客户端**：见 [ios/README.md](ios/README.md)（与 Android 功能一致，通过 GitHub Actions 自动编译未签名 IPA）

### LiveContainer 软件源（自动获取最新 IPA）

每次 `main` 分支的 iOS 构建完成后，GitHub Actions 会自动更新最新未签名 IPA 与 AltStore / LiveContainer 软件源清单（`source.json`）：

- **LiveContainer 源地址**：

  ```text
  https://github.com/1368129224/reelmark/releases/download/ios-latest/source.json
  ```

- **最新未签名 IPA 直链**：

  ```text
  https://github.com/1368129224/reelmark/releases/download/ios-latest/Reelmark-unsigned.ipa
  ```

**安装步骤（LiveContainer）**：

1. 打开 **LiveContainer** → `Apps` 页面点击左上角 **`+`** → 进入 **Sources（软件源）**。
2. 添加上方 **LiveContainer 源地址**（`source.json`）。
3. 在源中找到 **Reelmark** 点击安装；后续每次代码更新自动构建后，可直接在软件源内一键更新最新版本。

## 文档

| 文档 | 内容 |
|---|---|
| [docs/requirements.md](docs/requirements.md) | 需求与方案总纲、里程碑、部署、许可证 |
| [docs/architecture.md](docs/architecture.md) | 进程结构、配置、SQLite 数据模型、扫描/播放/整理/撤销/转码/安全 |
| [docs/api.md](docs/api.md) | `/api` 接口清单与约定 |
| [docs/ui.md](docs/ui.md) | 页面线框与交互 |

## 许可证

本项目采用 **MIT + No Capture License 1.1（MITNC-1.1）**，即 #DeClaude 运动发布的许可证，全文见 [LICENSE](LICENSE)。

- SPDX：`LicenseRef-MITNC-1.1`
- **源码可见（source-available），非 OSI 开源许可**：对普通使用者与 MIT 等价（可自由使用、修改、分发、商用、销售）；对「以公开数据训练基础模型、又对公众封锁科研或 VIP 门控前沿能力」的实体（Excluded Party）不授予任何权利，并保留全部文本与数据挖掘权利（EU 2019/790 Art. 4(3)）。
- 上游：[the-shop/mitnc](https://github.com/the-shop/mitnc)（`v1.1`）。第三方依赖保留各自许可。

Go 源文件头：

```text
SPDX-License-Identifier: LicenseRef-MITNC-1.1
Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
```
