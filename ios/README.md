# Reelmark iOS

独立原生 iOS 客户端，基于 Swift + SwiftUI + AVFoundation (`AVPlayer`) + `URLSession`，通过 `/api/v1/*` 与 Bearer Token 直接对接 Reelmark 后端，功能与 Android 客户端保持一致。

## 已实现功能

- **服务器连接与登录**：支持自定义服务器地址（局域网 HTTP / 公网 HTTPS）、连通性测试（`GET /api/v1/info`）与 30 天 Bearer Token 登录持久化（基于 `UserDefaults`，兼容 LiveContainer 无 Keychain Entitlement 环境）。
- **片库浏览与批量操作**：
  - 源切换（顶部下拉菜单 + 多源快捷切换条）
  - 目录层级浏览、面包屑导航与返回上级
  - 关键字搜索、状态筛选（全部 / 未看 / 已看 / 未评 / 已评）、下拉刷新
  - 多选模式：全选本页 / 清空、批量标记已看/未看、批量打分、批量整理（选择整理目标并轮询批次进度）
- **全屏竖滑播放 & 快速打分**：
  - **上下滑**：切换上一个 / 下一个视频
  - **左右滑 / 左右双击**：滑动预览进度拖动 / 双击快退 `-10s` 或快进 `+10s`
  - **单击**：播放 / 暂停切换
  - **顶部控制**：返回、整理后文件名预览、序号/已看/分辨率显示、倍速切换（`0.75x ~ 2.0x`）、单视频循环
  - **两侧快捷键**：已看切换、分类/名称编辑、「打分后自动切下一条」开关、直接删除
  - **底部快速打分条**：进度条拖动 + 1~5 星大热区一键打分（再次点击当前星级清零）；打 1~5 星自动持久化分类/标题并标记已看
  - **原生硬解流式播放**：`AVPlayer` + `AVURLAssetHTTPHeaderFieldsKey` 携带 Bearer Token 流式播放，支持 Range 拖动、续播进度保存与分辨率/时长上报
- **完整设置中心**：
  - 源路径管理（增删改、开关启用、容器内目录浏览与新建目录、路径可读检测、触发全库扫描）
  - 整理目标路径管理（增删改、移动/复制模式、冲突策略、子目录模板预设、文件名模板与实时落盘预览、路径可写检测）
  - 连接信息、客户端偏好（自动切下一条 / 单视频循环）、Token 续期 30 天、退出登录
  - 服务端播放与整理配置热生效保存

## 构建未签名 IPA（LiveContainer 安装）

GitHub Actions 工作流 `.github/workflows/ios-build.yml` 会在推送 `ios/` 变更或手动触发时自动在 macOS Runner 上编译出未签名的 `Reelmark-unsigned.ipa` 并上传为 Artifact。

### 本地 macOS 构建（可选）

```bash
cd ios
brew install xcodegen
xcodegen generate
xcodebuild \
  -project Reelmark.xcodeproj \
  -scheme Reelmark \
  -configuration Release \
  -sdk iphoneos \
  -destination 'generic/platform=iOS' \
  -derivedDataPath build \
  ARCHS=arm64 \
  ONLY_ACTIVE_ARCH=NO \
  CODE_SIGNING_ALLOWED=NO \
  CODE_SIGNING_REQUIRED=NO \
  CODE_SIGN_IDENTITY="" \
  DEVELOPMENT_TEAM="" \
  clean build

mkdir -p dist/Payload
cp -R build/Build/Products/Release-iphoneos/Reelmark.app dist/Payload/
rm -rf dist/Payload/Reelmark.app/_CodeSignature
cd dist && zip -qry ../Reelmark-unsigned.ipa Payload
```

下载或生成 `Reelmark-unsigned.ipa` 后，直接导入 **LiveContainer** 即可安装运行。
