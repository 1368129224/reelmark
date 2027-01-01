# Reelmark

单用户自建媒体审片、打分、在线播放与规则化归档整理系统，覆盖 Go 服务端、Web 桌面工作区、移动端 PWA 以及 Android / iOS 原生客户端。

## Language

### 媒体与目录

**Media（媒体项）**:
**Source** 下被扫描入库的单个视频或音频记录，承载播放元数据、**Watch State**、**Rating** 与 **Organize Metadata**。
_Avoid_: 视频（泛指全部媒体时）, 项, 条目

**Source（来源目录）**:
配置用于扫描发现待审阅 **Media** 的根文件夹。
_Avoid_: 源, 源范围, 媒体库

**Target（整理目标）**:
配置用于接收已整理 **Media** 的归档根文件夹及其默认命名与冲突规则。
_Avoid_: 目标位置, 导出目录

**Original Filename（原文件名）**:
**Media** 在 **Source** 磁盘上的原始文件名（不含扩展名时对应模板变量 `{{ .Original }}`）。
_Avoid_: 旧名, 源名

### 审片与播放

**Watch State（观看状态）**:
**Media** 的审阅进度三态：**Unwatched（未看）**（未标记已看且播放位置为 0）、**Watching（在看）**（未标记已看但已有续播位置）、**Watched（已看）**（手动标记或播放达到阈值）。
_Avoid_: 已观看（UI 标签统一用「已看 / 在看 / 未看」）

**Rating（评分）**:
用户对 **Media** 给出的 `0–5` 星唯一评分（`0` 表示未评），同时用于筛选与整理命名模板 `{{ .Stars }}`。
_Avoid_: 整理星级（`org_stars`）, 分数

**Poster（封面缩略图）**:
从视频关键帧按需抽取并缓存的静态预览图，用于卡片网格、画廊墙与列表预览。
_Avoid_: 截图, 快照

**Live HLS（实时切片流）**:
当源编码不受客户端直连支持或弱网省流时，按请求时间窗实时转码输出的 HLS 播放流。
_Avoid_: 在线压制

### 整理与归档

**Organize Metadata（整理元数据）**:
持久保存在服务端每个 **Media** 上的待归档属性，包含 **Tag**、**Title** 与 **Random Suffix** 偏好。
_Avoid_: 本地记忆表单

**Tag（分类）**:
归档时用于分组或命名的业务分类词（对应模板变量 `{{ .Tag }}`，缺省回退至父目录名）。
_Avoid_: 标签（当指代单一归档分类时）

**Title（标题）**:
归档时用于生成目标文件名的自定义名称（对应模板变量 `{{ .Name }}`，缺省回退至清洗后的 **Original Filename**）。
_Avoid_: 名字, 文件名称

**Subdir Template（子目录模板）**:
绑定在 **Target** 上、根据 **Media** 属性动态渲染相对子目录路径的模板。
_Avoid_: 动态目录

**Extra Subdir（附加子目录）**:
单次或批量整理时由用户临时指定、追加在 **Target** 根目录与 **Subdir Template** 之间的相对子目录。
_Avoid_: 额外目录, 目标根子路径

**Random Suffix（随机后缀）**:
用户主动开启、无条件追加在 **Title** 末尾的 6 位随机防重串（如 `-a3f9k2`）。
_Avoid_: 骰子后缀, 冲突后缀

**Conflict Policy（冲突策略）**:
当目标路径已存在同名文件时的处理规则，包含 `rename`（递增序号 `(1)`）、`suffix`（碰撞时追加随机串）、`skip`（跳过）与 `overwrite`（覆盖）。
_Avoid_: 重名模式

**Organize Batch（整理批次）**:
一次整理执行的原子审计单元，记录其下每个 **Media** 的源路径、目标路径与执行结果，用于进度追踪与 **Undo**。
_Avoid_: 整理任务, 队列项

**Undo（撤销）**:
按 **Organize Batch** 逆序将已移动的 **Media** 迁回 **Source**（或移除复制件）并恢复未整理状态的操作。
_Avoid_: 回滚, 还原
