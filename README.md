# reelmark

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

本地/自建视频审片与整理 Web 服务：多源目录浏览 → 在线播放 → 5 星打分 → 标记已看 → 一键整理「已看且已打分」的视频（移动/复制、自定义命名模板、可撤销）。

单用户、单二进制、低资源占用、Docker 部署。

> 状态：**需求与方案已定稿，尚未开始实现**。

## 文档

| 文档 | 内容 |
|---|---|
| [docs/requirements.md](docs/requirements.md) | 需求与方案总纲：功能规格、决策、里程碑、部署、许可证 |
| [docs/architecture.md](docs/architecture.md) | 进程结构、配置草案、SQLite 数据模型、扫描/播放/整理/撤销/安全、转码预留 |
| [docs/api.md](docs/api.md) | 接口清单与约定 |
| [docs/ui.md](docs/ui.md) | 页面线框与交互 |

## 许可证

本项目采用 **MIT + No Capture License 1.1（MITNC-1.1）**，即 #DeClaude 运动发布的许可证，全文见 [LICENSE](LICENSE)。

- SPDX：`LicenseRef-MITNC-1.1`
- **源码可见（source-available），非 OSI 开源许可**：对普通使用者与 MIT 等价（可自由使用、修改、分发、商用、销售）；对「以公开数据训练基础模型、又对公众封锁科研或 VIP 门控前沿能力」的实体（Excluded Party）不授予任何权利，并保留全部文本与数据挖掘权利（EU 2019/790 Art. 4(3)）。
- 完整条款与安全港见 [LICENSE](LICENSE) 与 [docs/requirements.md §9](docs/requirements.md#9-许可证)。
- 上游：[the-shop/mitnc](https://github.com/the-shop/mitnc)（`v1.1`）。

## 源码文件头

```text
SPDX-License-Identifier: LicenseRef-MITNC-1.1
Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
```
