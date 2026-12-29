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

## LiveContainer 软件源（推荐，自动获取最新 IPA）

每次 `main` 分支更新 `ios/` 或手动触发 `.github/workflows/ios-build.yml` 时，GitHub Actions 会自动编译最新未签名 `Reelmark-unsigned.ipa`，并同步更新 `ios-latest` Release 中的 `source.json` 与 IPA 资产（版本号按构建序号自动递增，方便 LiveContainer 检测更新）：

- **LiveContainer / AltStore 源地址**：

  ```text
  https://github.com/1368129224/reelmark/releases/download/ios-latest/source.json
  ```

- **最新未签名 IPA 直链**：

  ```text
  https://github.com/1368129224/reelmark/releases/download/ios-latest/Reelmark-unsigned.ipa
  ```

### 在 LiveContainer 中添加源

1. 打开 **LiveContainer** → `Apps` 页点击左上角 **`+`** → **Sources（软件源）**。
2. 点击添加并粘贴上方 `source.json` 地址。
3. 在源列表中点击 **Reelmark** 安装，后续有新构建时可直接一键升级。

## 构建未签名 IPA（手动 / 本地）

GitHub Actions 工作流 `.github/workflows/ios-build.yml` 除了发布到 `ios-latest` Release 外，也会将 `Reelmark-unsigned.ipa` 与 `source.json` 作为 Actions Artifact 上传（保留 30 天）。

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
